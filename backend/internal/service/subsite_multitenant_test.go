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

	// Public settings inherit main-site menus and balance recharge toggles while
	// still isolating main-site endpoints, subscriptions, and referral/lottery modules.
	pub, err := svc.GetPublicSettings(tenantCtx)
	require.NoError(t, err)
	require.Equal(t, "TenantTwo", pub.SiteName)
	require.Equal(t, "data:image/png;base64,iVBORw0KGgo=", pub.SiteLogo)
	require.Equal(t, "Private Gateway", pub.SiteSubtitle)
	require.Equal(t, "support@tenant2.com", pub.ContactInfo)
	require.Equal(t, "", pub.APIBaseURL)
	require.Equal(t, "[]", pub.CustomEndpoints)
	require.Equal(t, `[{"id":"m1","label":"MainMenu","url":"https://main.example.com/m"}]`, pub.CustomMenuItems)
	require.True(t, pub.PaymentEnabled)
	require.False(t, pub.PaymentBalanceDisabled)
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

	// Admin scoped to subsite sees ONLY that subsite's cards; admin scoped to main excludes subsite cards.
	adminSubsite := ChannelMonitorV3Viewer{
		Admin:         true,
		StrictGroups:  true,
		AllowedGroups: map[int64]bool{52: true},
	}
	require.False(t, adminSubsite.canSee(mainPublicCard))
	require.True(t, adminSubsite.canSee(subsiteCard))

	adminMain := ChannelMonitorV3Viewer{
		Admin:          true,
		ExcludedGroups: map[int64]bool{52: true},
	}
	require.True(t, adminMain.canSee(mainPublicCard))
	require.False(t, adminMain.canSee(subsiteCard))

	adminAll := ChannelMonitorV3Viewer{Admin: true}
	require.True(t, adminAll.canSee(mainPublicCard))
	require.True(t, adminAll.canSee(subsiteCard))
}

func TestCheckSubsiteUser_AllowsPlatformSuperAdminAcrossSubsites(t *testing.T) {
	siteA := &Subsite{ID: 10, Status: "active", SiteName: "Tenant A"}
	suspended := &Subsite{ID: 30, Status: "suspended", SiteName: "Suspended"}
	idA := int64(10)

	superAdmin := &User{ID: 1, Role: RoleAdmin, SubsiteID: nil}
	subsiteAdminLike := &User{ID: 2, Role: RoleAdmin, SubsiteID: &idA}
	regularMain := &User{ID: 3, Role: RoleUser, SubsiteID: nil}

	ctxA := WithSubsiteTenant(context.Background(), siteA)
	ctxS := WithSubsiteTenant(context.Background(), suspended)

	// Platform super-admin (role=admin, subsite_id=NULL) may sign into any subsite domain.
	require.NoError(t, CheckSubsiteUser(ctxA, superAdmin))
	require.NoError(t, CheckSubsiteUser(ctxS, superAdmin))
	// Regular main-site users stay blocked.
	require.ErrorIs(t, CheckSubsiteUser(ctxA, regularMain), ErrSubsiteForbidden)
	// Subsite-bound users stay scoped to their own active subsite.
	require.NoError(t, CheckSubsiteUser(ctxA, subsiteAdminLike))
	require.ErrorIs(t, CheckSubsiteUser(ctxS, subsiteAdminLike), ErrSubsiteForbidden)
}

func TestParseAdminSubsiteScope(t *testing.T) {
	site := &Subsite{ID: 2, Status: "active", SiteName: "Nova AI"}
	// Empty header defaults to current subsite when on a subsite domain, else all.
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: 2}, ParseAdminSubsiteScope("", site))
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, ParseAdminSubsiteScope("", nil))
	// Explicit overrides work on both main site and subsite domains.
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, ParseAdminSubsiteScope("all", site))
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeMain}, ParseAdminSubsiteScope("main", site))
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: 5}, ParseAdminSubsiteScope("5", nil))
	// Malformed value falls back cleanly.
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: 2}, ParseAdminSubsiteScope("invalid", site))
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, ParseAdminSubsiteScope("invalid", nil))

	// AdminSubsiteScopeInContext distinguishes absent scope from explicit "all".
	scope, ok := AdminSubsiteScopeInContext(context.Background())
	require.False(t, ok)
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, scope)
	explicitCtx := WithAdminSubsiteScope(context.Background(), AdminSubsiteScope{Kind: AdminSubsiteScopeAll})
	scope, ok = AdminSubsiteScopeInContext(explicitCtx)
	require.True(t, ok)
	require.Equal(t, AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, scope)
}

func TestSubsiteBrandingPopulatesOwnAPIBaseURL(t *testing.T) {
	repo := &settingPublicRepoStub{values: map[string]string{
		SettingKeySiteName:   "MainFreeAI",
		SettingKeyAPIBaseURL: "https://ai.nmascoding.xyz/v1",
		"subsites_enabled":   "true",
	}}
	svc := NewSettingService(repo, &config.Config{})
	site := &Subsite{ID: 2, Status: "active", SiteName: "Nova AI"}
	ctx := WithSubsiteTenant(context.Background(), site)
	ctx = WithSubsiteRequestOrigin(ctx, "https://nova.nmasai.online")

	pub, err := svc.GetPublicSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, "https://nova.nmasai.online/v1", pub.APIBaseURL)
}

type singleSubsiteRepoStub struct {
	SubsiteRepository
	site *Subsite
}

func (r *singleSubsiteRepoStub) Get(_ context.Context, _ int64) (*Subsite, error) {
	return r.site, nil
}

func TestSubsiteFeatureToggles_PaymentAndCustomMenusIndependent(t *testing.T) {
	repo := &settingPublicRepoStub{values: map[string]string{
		SettingKeySiteName:                    "MainFreeAI",
		SettingKeyAPIBaseURL:                  "https://main.example.com/v1",
		SettingKeyCustomMenuItems:             `[{"id":"buy","label":"购买额度","url":"https://shop.example.com","visibility":"user"}]`,
		SettingKeyPurchaseSubscriptionEnabled: "true",
		SettingKeyPurchaseSubscriptionURL:     "https://shop.example.com/sub",
		SettingKeyCatfkEnabled:                "true",
		SettingKeyCatfkShopURL:                "https://catfk.com/shop/demo/cat1",
		SettingPaymentEnabled:                 "true",
		SettingBalancePayDisabled:             "false",
		SettingKeyBalanceLowNotifyRechargeURL: "https://main.example.com/purchase",
		"subsites_enabled":                    "true",
	}}
	svc := NewSettingService(repo, &config.Config{})

	t.Run("payment off keeps inherited custom menus", func(t *testing.T) {
		site := &Subsite{
			ID:                 11,
			Status:             "active",
			SiteName:           "NoPay Site",
			PaymentEnabled:     boolPtr(false),
			CustomMenusEnabled: boolPtr(true),
		}
		ctx := WithSubsiteRequestOrigin(WithSubsiteTenant(context.Background(), site), "https://nopay.example.com")
		pub, err := svc.GetPublicSettings(ctx)
		require.NoError(t, err)
		require.False(t, pub.PaymentEnabled)
		require.True(t, pub.PaymentBalanceDisabled)
		require.False(t, pub.CatfkEnabled)
		require.Equal(t, "", pub.BalanceLowNotifyRechargeURL)
		require.Equal(t, repo.values[SettingKeyCustomMenuItems], pub.CustomMenuItems)

		injected, err := svc.GetPublicSettingsForInjection(ctx)
		require.NoError(t, err)
		payload, ok := injected.(*PublicSettingsInjectionPayload)
		require.True(t, ok)
		require.False(t, payload.PaymentEnabled)
		require.True(t, payload.PaymentBalanceDisabled)
		require.False(t, payload.CatfkEnabled)
		require.Contains(t, string(payload.CustomMenuItems), `"id":"buy"`)
	})

	t.Run("custom menus off keeps online payment and catfk", func(t *testing.T) {
		site := &Subsite{
			ID:                 12,
			Status:             "active",
			SiteName:           "NoMenu Site",
			PaymentEnabled:     boolPtr(true),
			CustomMenusEnabled: boolPtr(false),
		}
		ctx := WithSubsiteRequestOrigin(WithSubsiteTenant(context.Background(), site), "https://nomenu.example.com")
		pub, err := svc.GetPublicSettings(ctx)
		require.NoError(t, err)
		require.True(t, pub.PaymentEnabled)
		require.False(t, pub.PaymentBalanceDisabled)
		require.True(t, pub.CatfkEnabled)
		require.Equal(t, "https://nomenu.example.com", pub.BalanceLowNotifyRechargeURL)
		require.Equal(t, "[]", pub.CustomMenuItems)
		require.False(t, pub.PurchaseSubscriptionEnabled)
		require.Equal(t, "", pub.PurchaseSubscriptionURL)

		injected, err := svc.GetPublicSettingsForInjection(ctx)
		require.NoError(t, err)
		payload, ok := injected.(*PublicSettingsInjectionPayload)
		require.True(t, ok)
		require.True(t, payload.PaymentEnabled)
		require.True(t, payload.CatfkEnabled)
		require.Equal(t, "[]", string(payload.CustomMenuItems))
	})

	t.Run("both off leaves main site unaffected", func(t *testing.T) {
		site := &Subsite{
			ID:                 13,
			Status:             "active",
			SiteName:           "Redeem Only Site",
			PaymentEnabled:     boolPtr(false),
			CustomMenusEnabled: boolPtr(false),
		}
		ctx := WithSubsiteRequestOrigin(WithSubsiteTenant(context.Background(), site), "https://redeem.example.com")
		pub, err := svc.GetPublicSettings(ctx)
		require.NoError(t, err)
		require.False(t, pub.PaymentEnabled)
		require.True(t, pub.PaymentBalanceDisabled)
		require.False(t, pub.CatfkEnabled)
		require.Equal(t, "[]", pub.CustomMenuItems)
		require.False(t, pub.PurchaseSubscriptionEnabled)
		require.Equal(t, "", pub.BalanceLowNotifyRechargeURL)

		mainPub, err := svc.GetPublicSettings(context.Background())
		require.NoError(t, err)
		require.True(t, mainPub.PaymentEnabled)
		require.True(t, mainPub.CatfkEnabled)
		require.Equal(t, repo.values[SettingKeyCustomMenuItems], mainPub.CustomMenuItems)
	})
}

func TestSubsitePaymentDisabledEnforcedInServices(t *testing.T) {
	vals := map[string]string{
		SettingPaymentEnabled:                 "true",
		SettingBalancePayDisabled:             "false",
		SettingFirstRechargeEnabled:           "true",
		SettingKeyCatfkEnabled:                "true",
		SettingKeyCatfkShopURL:                "https://catfk.com/shop/demo/cat1",
		SettingKeyBalanceLowNotifyEnabled:     "true",
		SettingKeyBalanceLowNotifyThreshold:   "10",
		SettingKeyBalanceLowNotifyRechargeURL: "https://main.example.com/purchase",
	}
	settingRepo := &stubTeamSettingRepo{values: vals}
	paymentCfgSvc := NewPaymentConfigService(nil, settingRepo, nil)

	disabledSite := &Subsite{ID: 88, Status: "active", SiteName: "ClosedPay", PaymentEnabled: boolPtr(false)}
	enabledSite := &Subsite{ID: 89, Status: "active", SiteName: "OpenPay", PaymentEnabled: boolPtr(true)}
	disabledCtx := WithSubsiteTenant(context.Background(), disabledSite)
	enabledCtx := WithSubsiteTenant(context.Background(), enabledSite)

	require.False(t, paymentCfgSvc.IsPaymentEnabled(disabledCtx))
	require.True(t, paymentCfgSvc.IsPaymentEnabled(enabledCtx))
	require.True(t, paymentCfgSvc.IsPaymentEnabled(context.Background()))

	cfgDisabled, err := paymentCfgSvc.GetPaymentConfig(disabledCtx)
	require.NoError(t, err)
	require.False(t, cfgDisabled.Enabled)
	require.True(t, cfgDisabled.BalanceDisabled)
	require.False(t, cfgDisabled.FirstRechargeEnabled)

	cfgEnabled, err := paymentCfgSvc.GetPaymentConfig(enabledCtx)
	require.NoError(t, err)
	require.True(t, cfgEnabled.Enabled)
	require.False(t, cfgEnabled.BalanceDisabled)

	// Catfk shop is blocked on payment-disabled subsites.
	catfkSvc := NewCatfkService(NewSettingService(settingRepo, &config.Config{}), nil)
	_, err = catfkSvc.Products(disabledCtx)
	require.Error(t, err)
	require.Contains(t, err.Error(), "CATFK_DISABLED")

	// Balance low notification strips recharge URL for users on payment-disabled subsites.
	subRepo := &singleSubsiteRepoStub{
		site: disabledSite,
	}
	subSvc := NewSubsiteService(subRepo, NewSettingService(settingRepo, &config.Config{}))
	bnSvc := NewBalanceNotifyService(nil, settingRepo, nil)
	bnSvc.SetSubsiteService(subSvc)

	subID := disabledSite.ID
	subUser := &User{ID: 501, SubsiteID: &subID, BalanceNotifyEnabled: true}
	threshold, rechargeURL, ok := bnSvc.resolveUserEffectiveThreshold(context.Background(), subUser)
	require.True(t, ok)
	require.Equal(t, 10.0, threshold)
	require.Equal(t, "", rechargeURL)

	// Main-site user keeps the recharge URL.
	mainUser := &User{ID: 502, SubsiteID: nil, BalanceNotifyEnabled: true}
	_, mainRechargeURL, ok := bnSvc.resolveUserEffectiveThreshold(context.Background(), mainUser)
	require.True(t, ok)
	require.Equal(t, "https://main.example.com/purchase", mainRechargeURL)
}
