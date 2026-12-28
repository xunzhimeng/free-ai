//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestCheckSubsiteUser_StrictBidirectionalIsolation(t *testing.T) {
	siteA := &Subsite{ID: 10, Status: "active", SiteName: "Tenant A"}
	siteB := &Subsite{ID: 20, Status: "active", SiteName: "Tenant B"}
	suspended := &Subsite{ID: 30, Status: "suspended", SiteName: "Suspended"}

	idA := int64(10)
	idB := int64(20)
	idS := int64(30)

	mainUser := &User{ID: 1, SubsiteID: nil}
	userA := &User{ID: 2, SubsiteID: &idA}
	userB := &User{ID: 3, SubsiteID: &idB}
	userS := &User{ID: 4, SubsiteID: &idS}

	mainCtx := WithMainSiteTenant(context.Background())
	ctxA := WithSubsiteTenant(context.Background(), siteA)
	ctxB := WithSubsiteTenant(context.Background(), siteB)
	ctxS := WithSubsiteTenant(context.Background(), suspended)

	// Main site HTTP request: accepts main users, rejects subsite users.
	require.NoError(t, CheckSubsiteUser(mainCtx, mainUser))
	require.ErrorIs(t, CheckSubsiteUser(mainCtx, userA), ErrSubsiteForbidden)
	require.ErrorIs(t, CheckSubsiteUser(mainCtx, userB), ErrSubsiteForbidden)

	// Tenant A HTTP request: accepts only Tenant A users.
	require.ErrorIs(t, CheckSubsiteUser(ctxA, mainUser), ErrSubsiteForbidden)
	require.NoError(t, CheckSubsiteUser(ctxA, userA))
	require.ErrorIs(t, CheckSubsiteUser(ctxA, userB), ErrSubsiteForbidden)

	// Tenant B HTTP request: accepts only Tenant B users.
	require.ErrorIs(t, CheckSubsiteUser(ctxB, userA), ErrSubsiteForbidden)
	require.NoError(t, CheckSubsiteUser(ctxB, userB))

	// Suspended tenant: rejects even its own users.
	require.ErrorIs(t, CheckSubsiteUser(ctxS, userS), ErrSubsiteForbidden)

	// Bare internal context (no HTTP tenant middleware): stays permissive for internal jobs/tests.
	require.NoError(t, CheckSubsiteUser(context.Background(), mainUser))
	require.NoError(t, CheckSubsiteUser(context.Background(), userA))
}

func TestSubsiteExclusiveGroupsVisibilityAndDisplayName(t *testing.T) {
	siteID := int64(9)
	site := &Subsite{ID: siteID, Status: "active", SiteName: "Partner AI"}
	subsiteCtx := WithSubsiteTenant(context.Background(), site)
	mainCtx := WithMainSiteTenant(context.Background())

	subsiteUser := &User{ID: 101, SubsiteID: &siteID}
	mainUser := &User{ID: 102, SubsiteID: nil}

	// Group 5 is an EXCLUSIVE group dedicated to the subsite (invisible to main site users).
	// Group 6 is a public main-site group (invisible to subsite users).
	groups := &siteCatalogGroupRepo{visibilityGroupRepo{groups: []Group{
		{ID: 5, Name: "B-Internal-Claude", RateMultiplier: 1.8, IsExclusive: true},
		{ID: 6, Name: "Main-Public-Claude", RateMultiplier: 1.0, IsExclusive: false},
	}}}
	sites := &siteCatalogRepo{
		status: "active",
		groups: []SubsiteGroup{
			{GroupID: 5, Enabled: true, DisplayName: "Claude Pro", PurchaseMultiplier: 1.0, SellMultiplier: 1.0},
		},
	}
	settings := NewSettingService(&stubTeamSettingRepo{values: map[string]string{"subsites_enabled": "true"}}, nil)
	subsiteSvc := NewSubsiteService(sites, settings)

	// Subsite user sees ONLY Group 5 (even though IsExclusive=true and AllowedGroups is empty), with DisplayName applied.
	subSvc := &APIKeyService{userRepo: &visibilityUserRepo{user: subsiteUser}, groupRepo: groups, userSubRepo: &visibilitySubRepo{}, subsites: subsiteSvc}
	availSub, err := subSvc.GetAvailableGroups(subsiteCtx, subsiteUser.ID)
	require.NoError(t, err)
	require.Len(t, availSub, 1)
	require.Equal(t, int64(5), availSub[0].ID)
	require.Equal(t, "Claude Pro", availSub[0].Name)
	require.True(t, subSvc.canUserBindGroup(subsiteCtx, subsiteUser, &groups.groups[0]))
	require.False(t, subSvc.canUserBindGroup(subsiteCtx, subsiteUser, &groups.groups[1]))
	require.True(t, subSvc.IsSubsiteGroupAllowed(subsiteCtx, subsiteUser, 5))
	require.False(t, subSvc.IsSubsiteGroupAllowed(subsiteCtx, subsiteUser, 6))

	visSub, restrictedSub, err := subSvc.GetUserGroupVisibility(subsiteCtx, subsiteUser.ID)
	require.NoError(t, err)
	require.True(t, restrictedSub)
	require.Equal(t, map[int64]struct{}{5: {}}, visSub)

	// Main-site user sees ONLY Group 6 (cannot see exclusive Group 5).
	mainSvc := &APIKeyService{userRepo: &visibilityUserRepo{user: mainUser}, groupRepo: groups, userSubRepo: &visibilitySubRepo{}, subsites: subsiteSvc}
	availMain, err := mainSvc.GetAvailableGroups(mainCtx, mainUser.ID)
	require.NoError(t, err)
	require.Len(t, availMain, 1)
	require.Equal(t, int64(6), availMain[0].ID)
	require.False(t, mainSvc.canUserBindGroup(mainCtx, mainUser, &groups.groups[0]))
	require.True(t, mainSvc.canUserBindGroup(mainCtx, mainUser, &groups.groups[1]))
}

func TestSubsiteBrandingClearsMainSiteLeaksAndOverridesEmailSiteName(t *testing.T) {
	repo := &settingPublicRepoStub{values: map[string]string{
		SettingKeySiteName:                "MainFreeAI",
		SettingKeyAPIBaseURL:              "https://main.example.com",
		SettingKeyCustomEndpoints:         `[{"name":"MainNode","url":"https://node.main.example.com"}]`,
		SettingKeyCustomMenuItems:         `[{"id":"m1","label":"MainMenu","url":"https://main.example.com/m"}]`,
		"payment_enabled":                 "true",
		SettingKeySubscriptionEnabled:     "true",
		SettingKeyAffiliateEnabled:        "true",
		SettingKeyAgentResellerEnabled:    "true",
		SettingKeyLotteryEnabled:          "true",
		SettingKeyPelicanShowcaseEnabled:  "true",
		"subsites_enabled":                "true",
	}}
	svc := NewSettingService(repo, &config.Config{})
	site := &Subsite{ID: 7, Status: "active", SiteName: "TenantTwo", LogoURL: "data:image/png;base64,iVBORw0KGgo=", SiteSubtitle: "Private Gateway", ContactURL: "support@tenant2.com"}
	tenantCtx := WithSubsiteTenant(context.Background(), site)

	// Email site name uses tenant brand without hitting main-site repo,
	// while main-site context falls back to stored SettingKeySiteName.
	require.Equal(t, "TenantTwo", svc.GetSiteName(tenantCtx))
	mainNameSvc := NewSettingService(&stubTeamSettingRepo{values: map[string]string{SettingKeySiteName: "MainFreeAI"}}, &config.Config{})
	require.Equal(t, "MainFreeAI", mainNameSvc.GetSiteName(context.Background()))

	// Public settings strip all main-site leaks
	pub, err := svc.GetPublicSettings(tenantCtx)
	require.NoError(t, err)
	require.Equal(t, "TenantTwo", pub.SiteName)
	require.Equal(t, "data:image/png;base64,iVBORw0KGgo=", pub.SiteLogo)
	require.Equal(t, "Private Gateway", pub.SiteSubtitle)
	require.Equal(t, "support@tenant2.com", pub.ContactInfo)
	require.Equal(t, "", pub.APIBaseURL)
	require.Equal(t, "[]", pub.CustomEndpoints)
	require.Equal(t, "[]", pub.CustomMenuItems)
	require.False(t, pub.PaymentEnabled)
	require.True(t, pub.PaymentBalanceDisabled)
	require.False(t, pub.SubscriptionEnabled)
	require.False(t, pub.AffiliateEnabled)
	require.False(t, pub.AgentResellerEnabled)
	require.False(t, pub.LotteryEnabled)
	require.False(t, pub.PelicanShowcaseEnabled)
}

func TestSanitizeAdminSubsiteLogo(t *testing.T) {
	got, err := SanitizeAdminSubsiteLogo("data:image/png;base64,iVBORw0KGgo=")
	require.NoError(t, err)
	require.Equal(t, "data:image/png;base64,iVBORw0KGgo=", got)

	got, err = SanitizeAdminSubsiteLogo("https://cdn.example.com/logo.webp")
	require.NoError(t, err)
	require.Equal(t, "https://cdn.example.com/logo.webp", got)

	for _, bad := range []string{
		"data:image/svg+xml;base64,PHN2Zz4=",
		"javascript:alert(1)",
		"http://cdn.example.com/logo.png",
		"https://cdn.example.com/logo.svg",
	} {
		_, err := SanitizeAdminSubsiteLogo(bad)
		require.Error(t, err, "expected %q to be rejected", bad)
	}
}

func TestChannelMonitorV3Viewer_StrictGroupsBlocksMainSitePublicCards(t *testing.T) {
	mainPublicCard := ChannelMonitorV3Component{
		ID: 4, Name: "国模全家桶", GroupID: 25, GroupStatus: StatusActive,
		Visibility: ChannelMonitorV3VisibilityPublic, Enabled: true,
	}
	subsiteCard := ChannelMonitorV3Component{
		ID: 99, Name: "GPT 0.5x", GroupID: 52, GroupStatus: StatusActive,
		Visibility: ChannelMonitorV3VisibilityGroup, Enabled: true,
	}

	// Subsite user (StrictGroups=true) cannot see main-site public components.
	subsiteViewer := ChannelMonitorV3Viewer{
		StrictGroups:  true,
		AllowedGroups: map[int64]bool{52: true},
	}
	require.False(t, subsiteViewer.canSee(mainPublicCard))
	require.True(t, subsiteViewer.canSee(subsiteCard))

	// Main-site user (StrictGroups=false) sees main-site public card, not subsite exclusive card.
	mainViewer := ChannelMonitorV3Viewer{
		StrictGroups:  false,
		AllowedGroups: map[int64]bool{25: true, 33: true},
	}
	require.True(t, mainViewer.canSee(mainPublicCard))
	require.False(t, mainViewer.canSee(subsiteCard))
}
