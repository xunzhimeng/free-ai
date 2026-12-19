package service

import (
	"net"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

const (
	// OpenAIClientTierRelayEnabledKey explicitly opts an OpenAI API-key account
	// into or out of receiving the internal X-JX-Client-Tier coordination header.
	// When unset, isTrustedOpenAIClientTierAccount falls back to
	// OpenAIOAuthRelayFastBillingKey for compatibility with existing live relay
	// accounts that have not yet migrated to this dedicated key. Never infer
	// relay trust from base_url or account name.
	OpenAIClientTierRelayEnabledKey = "openai_client_tier_relay_enabled"

	openAIClientTierHeader      = "X-JX-Client-Tier"
	openAIClientTierInteractive = "interactive"
	openAIClientTierOrca        = "orca"
	openAIClientTierAuto        = "auto"
)

var openAIAutoClientUAPrefixes = []string{
	"codex_exec",
	"agentbox",
	"cc-connect-codex-agent",
	"memoh",
	"cns_harness",
}

func isTrustedOpenAIClientTierAccount(account *Account) bool {
	if account == nil || !account.IsOpenAIApiKey() || account.Extra == nil {
		return false
	}
	if raw, exists := account.Extra[OpenAIClientTierRelayEnabledKey]; exists {
		enabled, ok := raw.(bool)
		return ok && enabled
	}
	return account.Extra[OpenAIOAuthRelayFastBillingKey] == true
}

func isTrustedOpenAIClientTierSource(req *http.Request, cfg *config.Config) bool {
	if req == nil {
		return false
	}
	remoteAddr := strings.TrimSpace(req.RemoteAddr)
	if remoteAddr == "" {
		return false
	}
	host := remoteAddr
	if parsedHost, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = parsedHost
	}
	peerIP := net.ParseIP(host)
	if peerIP == nil {
		return false
	}
	var proxies []string
	if cfg != nil {
		proxies = cfg.Server.EffectiveTrustedProxies()
	} else {
		proxies = (config.ServerConfig{}).EffectiveTrustedProxies()
	}
	if len(proxies) == 0 {
		return false
	}
	matched := false
	for _, entry := range proxies {
		// Match Gin / IPRiskTrustedProxiesConfigured strict parsing: validate
		// every entry and reject whitespace or malformed entries so invalid
		// config fails closed instead of trusting earlier matches.
		if ip := net.ParseIP(entry); ip != nil {
			if ip.Equal(peerIP) {
				matched = true
			}
			continue
		}
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return false
		}
		if network.Contains(peerIP) {
			matched = true
		}
	}
	return matched
}

func normalizeOpenAIClientUAProduct(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if idx := strings.IndexByte(s, '('); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if idx := strings.IndexByte(s, '/'); idx > 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ToLower(s)
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func matchesOpenAIUAPrefix(uaProduct, prefix string) bool {
	return uaProduct == prefix || strings.HasPrefix(uaProduct, prefix+"-") || strings.HasPrefix(uaProduct, prefix+"_")
}

// classifyOpenAIClientTierFromUA mirrors jx-guard's coarse client tier
// classification from the original client User-Agent before outbound identity
// normalization rewrites User-Agent to codex_cli_rs.
func classifyOpenAIClientTierFromUA(rawUA string) string {
	uaProduct := normalizeOpenAIClientUAProduct(rawUA)
	if uaProduct == "" {
		return ""
	}
	if matchesOpenAIUAPrefix(uaProduct, "orca_desktop") {
		return openAIClientTierOrca
	}
	for _, prefix := range openAIAutoClientUAPrefixes {
		if matchesOpenAIUAPrefix(uaProduct, prefix) {
			return openAIClientTierAuto
		}
	}
	return openAIClientTierInteractive
}

func openAIClientTierRank(tier string) int {
	switch tier {
	case openAIClientTierInteractive:
		return 1
	case openAIClientTierOrca:
		return 2
	case openAIClientTierAuto:
		return 3
	default:
		return 0
	}
}

func stricterOpenAIClientTier(a, b string) string {
	if openAIClientTierRank(b) > openAIClientTierRank(a) {
		return b
	}
	if openAIClientTierRank(a) > 0 {
		return a
	}
	return ""
}

func strictestOpenAIClientTierHeaderValue(clientHeaders http.Header) string {
	resolved := ""
	for key, values := range clientHeaders {
		if !strings.EqualFold(strings.TrimSpace(key), openAIClientTierHeader) {
			continue
		}
		for _, raw := range values {
			for _, part := range strings.Split(raw, ",") {
				candidate := strings.TrimSpace(part)
				if openAIClientTierRank(candidate) == 0 {
					continue
				}
				resolved = stricterOpenAIClientTier(resolved, candidate)
			}
		}
	}
	return resolved
}

// resolveOpenAIClientTier computes the outbound X-JX-Client-Tier from the
// original inbound client request. UA classification always applies. Inbound
// X-JX-Client-Tier values (including comma-joined multi-values) are merged only
// when RemoteAddr belongs to EffectiveTrustedProxies (defaulting to loopback
// when cfg is nil), picking the strictest exact-lowercase tier so untrusted
// peers cannot spoof priority or downgrade traffic via forged headers while
// trusted jx-guard downgrades remain intact.
func resolveOpenAIClientTier(req *http.Request, cfg *config.Config) string {
	if req == nil || req.Header == nil {
		return ""
	}
	resolved := classifyOpenAIClientTierFromUA(req.Header.Get("User-Agent"))
	if isTrustedOpenAIClientTierSource(req, cfg) {
		if inbound := strictestOpenAIClientTierHeaderValue(req.Header); inbound != "" {
			resolved = stricterOpenAIClientTier(resolved, inbound)
		}
	}
	return resolved
}

// applyOpenAIClientTierHeader strips any inbound/override spelling of
// X-JX-Client-Tier and sets the validated value only on opted-in OAuth relay
// API-key accounts so it never leaks to ChatGPT OAuth or third-party providers.
func applyOpenAIClientTierHeader(headers http.Header, c *gin.Context, account *Account, cfg *config.Config) {
	if headers == nil {
		return
	}
	deleteOpenAIHeaderEqualFold(headers, openAIClientTierHeader)
	if !isTrustedOpenAIClientTierAccount(account) || c == nil || c.Request == nil {
		return
	}
	if tier := resolveOpenAIClientTier(c.Request, cfg); tier != "" {
		headers.Set(openAIClientTierHeader, tier)
	}
}
