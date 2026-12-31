package service

import (
	"context"
	"net/url"
	"strings"
)

func resolveSubsiteAPIBaseURL(ctx context.Context, tenant *Subsite, mainBaseURL string) string {
	origin := SubsiteRequestOriginFromContext(ctx)
	if origin == "" && tenant != nil {
		for _, d := range tenant.Domains {
			if d.Status == "active" && strings.TrimSpace(d.Domain) != "" {
				origin = "https://" + strings.TrimSpace(d.Domain)
				break
			}
		}
	}
	if origin == "" {
		return ""
	}
	suffix := "/v1"
	if trimmed := strings.TrimSpace(mainBaseURL); trimmed != "" {
		if parsed, err := url.Parse(trimmed); err == nil {
			p := strings.TrimRight(parsed.Path, "/")
			if p != "" {
				suffix = p
			}
		}
	}
	return strings.TrimRight(origin, "/") + suffix
}

// Brand settings are request-local; no tenant may mutate the shared main-site cache.
func (s *SettingService) GetPublicSettings(ctx context.Context) (*PublicSettings, error) {
	base, err := s.getBasePublicSettings(ctx)
	if err != nil {
		return nil, err
	}
	v := *base
	if tenant, ok := SubsiteTenantFromContext(ctx); ok {
		if !v.SubsitesEnabled || !tenant.IsActive() {
			return nil, ErrSubsiteUnavailable
		}
		v.SiteName = tenant.SiteName
		v.SiteLogo = tenant.LogoURL
		v.SiteSubtitle = tenant.SiteSubtitle
		v.ContactInfo = tenant.ContactURL
		v.HomeContent = ""
		v.DocURL = ""
		v.APIBaseURL = resolveSubsiteAPIBaseURL(ctx, tenant, base.APIBaseURL)
		v.CustomEndpoints = "[]"
		// Main-site subscription plans remain disabled on subsites to avoid cross-tenant
		// group subscriptions.
		v.SubscriptionEnabled = false
		if !tenant.IsPaymentEnabled() {
			v.PaymentEnabled = false
			v.PaymentBalanceDisabled = true
			v.CatfkEnabled = false
			v.BalanceLowNotifyRechargeURL = ""
		} else if subOrigin := SubsiteRequestOriginFromContext(ctx); subOrigin != "" && strings.TrimSpace(v.BalanceLowNotifyRechargeURL) != "" {
			if mainParsed, err1 := url.Parse(strings.TrimSpace(base.APIBaseURL)); err1 == nil && mainParsed.Hostname() != "" {
				if lowParsed, err2 := url.Parse(strings.TrimSpace(v.BalanceLowNotifyRechargeURL)); err2 == nil && strings.EqualFold(lowParsed.Hostname(), mainParsed.Hostname()) {
					v.BalanceLowNotifyRechargeURL = subOrigin
				}
			}
		}
		if !tenant.IsCustomMenusEnabled() {
			v.CustomMenuItems = "[]"
			v.PurchaseSubscriptionEnabled = false
			v.PurchaseSubscriptionURL = ""
		}
		v.PelicanShowcaseEnabled = false
		v.LotteryEnabled = false
		v.AffiliateEnabled = false
		v.AgentResellerEnabled = false
		v.SubsiteID = &tenant.ID
		// A bound callback broker is required for third-party login on custom domains;
		// ordinary email/password registration remains tenant-scoped.
		v.LinuxDoOAuthEnabled = false
		v.GitHubOAuthEnabled = false
		v.GoogleOAuthEnabled = false
		v.QQOAuthEnabled = false
		v.DingTalkOAuthEnabled = false
		v.WeChatOAuthEnabled = false
		v.WeChatOAuthOpenEnabled = false
		v.WeChatOAuthMPEnabled = false
		v.WeChatOAuthMobileEnabled = false
		v.OIDCOAuthEnabled = false
	}
	return &v, nil
}
