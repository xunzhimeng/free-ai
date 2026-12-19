//go:build unit

package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type clientTierCapturingHTTPUpstream struct {
	lastReq  *http.Request
	bodyJSON string
}

func (u *clientTierCapturingHTTPUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.lastReq = req.Clone(req.Context())
	body := u.bodyJSON
	if body == "" {
		body = `{"id":"chatcmpl-test","choices":[]}`
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func (u *clientTierCapturingHTTPUpstream) DoWithTLS(req *http.Request, proxyURL string, accountID int64, accountConcurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxyURL, accountID, accountConcurrency)
}

func requireNoHeaderEqualFold(t *testing.T, headers http.Header, name string) {
	t.Helper()
	for key, values := range headers {
		if strings.EqualFold(strings.TrimSpace(key), name) {
			t.Fatalf("expected no header matching %q, found key %q with values %v", name, key, values)
		}
	}
}

func requireHeaderValueEqualFold(t *testing.T, headers http.Header, name, want string) {
	t.Helper()
	var got []string
	for key, values := range headers {
		if strings.EqualFold(strings.TrimSpace(key), name) {
			got = append(got, values...)
		}
	}
	require.Equal(t, []string{want}, got, "header %q", name)
}

func TestOpenAIClientTierWhitelistsExcludeHeader(t *testing.T) {
	require.False(t, openaiAllowedHeaders["x-jx-client-tier"])
	require.False(t, openaiPassthroughAllowedHeaders["x-jx-client-tier"])
	require.False(t, openaiCCRawAllowedHeaders["x-jx-client-tier"])
	require.True(t, isHeaderOverrideBlockedName("x-jx-client-tier"))
}

func TestResolveOpenAIClientTier(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		cfg        *config.Config
		ua         string
		inbound    map[string][]string
		want       string
	}{
		{name: "absent ua and header", remoteAddr: "127.0.0.1:1234", want: ""},
		{name: "codex exec ua", remoteAddr: "203.0.113.10:1234", ua: "codex_exec/0.179.0 (Ubuntu 24.4.0; aarch64) unknown", want: "auto"},
		{name: "orca desktop ua", remoteAddr: "203.0.113.10:1234", ua: "orca_desktop/0.179.0 (Ubuntu 24.4.0; aarch64) unknown", want: "orca"},
		{name: "codex desktop ua", remoteAddr: "203.0.113.10:1234", ua: "Codex Desktop/0.179.0 (Mac OS; arm64)", want: "interactive"},
		{name: "codex cli rs ua", remoteAddr: "203.0.113.10:1234", ua: "codex_cli_rs/0.179.0 (Linux; x86_64)", want: "interactive"},
		{name: "auto prefix with dash", remoteAddr: "203.0.113.10:1234", ua: "agentbox-runner/1.0", want: "auto"},
		{name: "auto prefix exact", remoteAddr: "203.0.113.10:1234", ua: "cns_harness", want: "auto"},
		{
			name:       "codex exec cannot spoof interactive from trusted peer",
			remoteAddr: "127.0.0.1:1234",
			ua:         "codex_exec/0.179.0 (Ubuntu 24.4.0; aarch64)",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"interactive"}},
			want:       "auto",
		},
		{
			name:       "codex exec cannot spoof orca",
			remoteAddr: "127.0.0.1:1234",
			ua:         "codex_exec/0.179.0 (Ubuntu 24.4.0; aarch64)",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"orca"}},
			want:       "auto",
		},
		{
			name:       "orca desktop cannot spoof interactive",
			remoteAddr: "127.0.0.1:1234",
			ua:         "orca_desktop/0.179.0 (Ubuntu 24.4.0; aarch64)",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"interactive"}},
			want:       "orca",
		},
		{
			name:       "trusted loopback preserves stricter auto downgrade from jx-guard",
			remoteAddr: "127.0.0.1:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "trusted ipv6 loopback preserves stricter auto downgrade",
			remoteAddr: "[::1]:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "untrusted ipv6 peer ignored by default",
			remoteAddr: "[2001:db8::1]:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "explicit ipv6 trusted proxy CIDR allows matching peer",
			remoteAddr: "[2001:db8::1]:54321",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"2001:db8::/64"}}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "explicit ipv6 trusted proxy CIDR rejects non-matching peer",
			remoteAddr: "[2001:db8:1::1]:54321",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"2001:db8::/64"}}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "ipv4-mapped ipv6 loopback matches default loopback trust",
			remoteAddr: "[::ffff:127.0.0.1]:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "trusted loopback preserves lowercase map key downgrade",
			remoteAddr: "127.0.0.1:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"x-jx-client-tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "untrusted peer cannot downgrade interactive via spoofed header",
			remoteAddr: "203.0.113.10:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "untrusted peer inbound header without ua ignored",
			remoteAddr: "203.0.113.10:1234",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"orca"}},
			want:       "",
		},
		{
			name:       "explicit trusted proxy CIDR allows configured bridge",
			remoteAddr: "172.19.0.1:54321",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"172.19.0.1/32"}}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "auto",
		},
		{
			name:       "non-matching peer rejected when explicit trusted proxy configured",
			remoteAddr: "172.19.0.2:54321",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"172.19.0.1/32"}}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "explicit empty trusted proxies disables loopback trust",
			remoteAddr: "127.0.0.1:1234",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "malformed trusted proxies fails closed",
			remoteAddr: "127.0.0.1:1234",
			cfg:        &config.Config{Server: config.ServerConfig{TrustedProxiesConfigured: true, TrustedProxies: []string{"127.0.0.1", "not-a-cidr"}}},
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"auto"}},
			want:       "interactive",
		},
		{
			name:       "multi value selects strictest valid tier",
			remoteAddr: "127.0.0.1:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"interactive", "auto"}},
			want:       "auto",
		},
		{
			name:       "comma joined ignores invalid and uppercase and picks strictest",
			remoteAddr: "127.0.0.1:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"interactive, bogus, ORCA, orca"}},
			want:       "orca",
		},
		{
			name:       "comma joined selects auto over orca and interactive",
			remoteAddr: "127.0.0.1:1234",
			inbound:    map[string][]string{"X-JX-Client-Tier": {" interactive , orca , auto "}},
			want:       "auto",
		},
		{
			name:       "ignores invalid and non-lowercase inbound values",
			remoteAddr: "127.0.0.1:1234",
			ua:         "Codex Desktop/0.179.0",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"AUTO, admin, vip"}},
			want:       "interactive",
		},
		{
			name:       "valid inbound header from trusted peer without ua",
			remoteAddr: "127.0.0.1:1234",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"orca"}},
			want:       "orca",
		},
		{
			name:       "invalid inbound header without ua omitted",
			remoteAddr: "127.0.0.1:1234",
			inbound:    map[string][]string{"X-JX-Client-Tier": {"AUTO"}},
			want:       "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.ua != "" {
				req.Header.Set("User-Agent", tc.ua)
			}
			for k, vals := range tc.inbound {
				req.Header[k] = append([]string(nil), vals...)
			}
			require.Equal(t, tc.want, resolveOpenAIClientTier(req, tc.cfg))
		})
	}
}

func TestApplyOpenAIClientTierHeader_ScopingAndStripping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	makeCtx := func(ua, tier string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		if tier != "" {
			req.Header.Set(openAIClientTierHeader, tier)
		}
		c.Request = req
		return c
	}

	legacyRelay := &Account{
		ID:       1,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra:    map[string]any{OpenAIOAuthRelayFastBillingKey: true},
	}
	explicitEnabledRelay := &Account{
		ID:       2,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra:    map[string]any{OpenAIClientTierRelayEnabledKey: true},
	}
	explicitDisabledRelay := &Account{
		ID:       3,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey:  true,
			OpenAIClientTierRelayEnabledKey: false,
		},
	}
	nonBoolFlagRelay := &Account{
		ID:       4,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey:  true,
			OpenAIClientTierRelayEnabledKey: "true",
		},
	}
	untrustedAPIKey := &Account{
		ID:       5,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
	}
	oauthAccount := &Account{
		ID:       6,
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey:  true,
			OpenAIClientTierRelayEnabledKey: true,
		},
	}
	grokAccount := &Account{
		ID:       7,
		Platform: PlatformGrok,
		Type:     AccountTypeAPIKey,
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey:  true,
			OpenAIClientTierRelayEnabledKey: true,
		},
	}

	for _, acct := range []*Account{legacyRelay, explicitEnabledRelay} {
		headers := http.Header{"x-jx-client-tier": []string{"interactive"}}
		applyOpenAIClientTierHeader(headers, makeCtx("codex_exec/0.179.0", "interactive"), acct, nil)
		require.Equal(t, "auto", headers.Get(openAIClientTierHeader))
		require.Empty(t, headers["x-jx-client-tier"])
	}

	for _, acct := range []*Account{nil, explicitDisabledRelay, nonBoolFlagRelay, untrustedAPIKey, oauthAccount, grokAccount} {
		out := http.Header{"x-jx-client-tier": []string{"auto"}, "X-Jx-Client-Tier": []string{"interactive"}}
		applyOpenAIClientTierHeader(out, makeCtx("codex_exec/0.179.0", "auto"), acct, nil)
		requireNoHeaderEqualFold(t, out, openAIClientTierHeader)
		require.Empty(t, out)
	}
}

func TestAccountHeaderOverridesBlockAndStripClientTier(t *testing.T) {
	acctWithOverride := &Account{
		ID:       1,
		Platform: PlatformOpenAI,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"header_override_enabled": true,
			"header_overrides": map[string]any{
				"X-JX-Client-Tier": "interactive",
				"X-Custom-Relay":   "ok",
			},
		},
	}
	overrides := acctWithOverride.GetHeaderOverrides()
	require.Equal(t, "ok", overrides["x-custom-relay"])
	_, hasTierOverride := overrides["x-jx-client-tier"]
	require.False(t, hasTierOverride)

	hdrs := http.Header{
		"x-jx-client-tier": []string{"auto"},
		"X-JX-Client-Tier": []string{"interactive"},
		"X-Jx-Client-Tier": []string{"orca"},
	}
	acctWithOverride.ApplyHeaderOverridesWithContext(context.Background(), hdrs)
	requireNoHeaderEqualFold(t, hdrs, openAIClientTierHeader)
	requireHeaderValueEqualFold(t, hdrs, "X-Custom-Relay", "ok")

	// Even when header_overrides is disabled/empty, ApplyHeaderOverridesWithContext
	// still strips any pre-existing casing variant of the reserved header.
	plainAcct := &Account{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	hdrs2 := http.Header{"x-jx-client-tier": []string{"auto"}, "X-Jx-Client-Tier": []string{"interactive"}}
	plainAcct.ApplyHeaderOverridesWithContext(context.Background(), hdrs2)
	requireNoHeaderEqualFold(t, hdrs2, openAIClientTierHeader)
}

func TestOpenAIForwardersApplyClientTierAndStripReservedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := &clientTierCapturingHTTPUpstream{}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	relayAccount := &Account{
		ID:          1,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"base_url":                "https://relay.example.com/v1",
			"api_key":                 "sk-test",
			"header_override_enabled": true,
			"header_overrides": map[string]any{
				"X-JX-Client-Tier": "interactive",
				"X-Custom-Relay":   "ok",
			},
		},
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey: true,
			"openai_passthrough":           true,
		},
	}
	// Verify override config is genuinely active while reserved x-jx-client-tier is blocked.
	activeOverrides := relayAccount.GetHeaderOverrides()
	require.Equal(t, "ok", activeOverrides["x-custom-relay"])
	_, blocked := activeOverrides["x-jx-client-tier"]
	require.False(t, blocked)

	oauthAccount := &Account{
		ID:       2,
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey:  true,
			OpenAIClientTierRelayEnabledKey: true,
		},
	}

	newCtx := func(remoteAddr, ua, spoofTier string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		req.RemoteAddr = remoteAddr
		req.Header.Set("User-Agent", ua)
		req.Header.Set("session-id", "parent-session-123")
		req.Header.Set("thread-id", "subagent-thread-456")
		req.Header.Set("x-codex-window-id", "subagent-window-789")
		if spoofTier != "" {
			req.Header.Set(openAIClientTierHeader, spoofTier)
		}
		c.Request = req
		return c
	}

	body := []byte(`{"model":"gpt-6.3-astra","input":"hi","stream":true}`)

	// Non-passthrough HTTP builder: outbound UA is rewritten, yet X-JX-Client-Tier reflects original UA
	// and beats both inbound spoof and blocked Credentials.header_overrides.
	req, err := svc.buildUpstreamRequest(context.Background(), newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "interactive"), relayAccount, body, "tok", true, "", true)
	require.NoError(t, err)
	require.Equal(t, "auto", req.Header.Get(openAIClientTierHeader))
	requireHeaderValueEqualFold(t, req.Header, "X-Custom-Relay", "ok")
	require.Equal(t, "parent-session-123", req.Header.Get("session-id"))
	require.Equal(t, "subagent-thread-456", req.Header.Get("thread-id"))
	require.Equal(t, "subagent-window-789", req.Header.Get("x-codex-window-id"))

	// Passthrough HTTP builder (also used by WS HTTP bridge): preserves session/thread/window verbatim.
	ptReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), newCtx("127.0.0.1:1234", "orca_desktop/0.179.0 (Ubuntu)", "interactive"), relayAccount, body, "tok")
	require.NoError(t, err)
	require.Equal(t, "orca", ptReq.Header.Get(openAIClientTierHeader))
	requireHeaderValueEqualFold(t, ptReq.Header, "X-Custom-Relay", "ok")
	require.Equal(t, "parent-session-123", ptReq.Header.Get("session-id"))
	require.Equal(t, "subagent-thread-456", ptReq.Header.Get("thread-id"))
	require.Equal(t, "subagent-window-789", ptReq.Header.Get("x-codex-window-id"))

	// WS header builder: sets X-JX-Client-Tier on trusted relay and omits on OAuth.
	wsHeaders, _, err := svc.buildOpenAIWSHeaders(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "interactive"),
		relayAccount,
		"tok",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
		true,
		"",
		"",
		"",
		"gpt-6.3-astra",
		"",
	)
	require.NoError(t, err)
	require.Equal(t, "auto", wsHeaders.Get(openAIClientTierHeader))
	requireHeaderValueEqualFold(t, wsHeaders, "X-Custom-Relay", "ok")
	require.Equal(t, "parent-session-123", wsHeaders.Get("session-id"))
	require.Equal(t, "subagent-thread-456", wsHeaders.Get("thread-id"))

	oauthWSHeaders, _, err := svc.buildOpenAIWSHeaders(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		oauthAccount,
		"tok",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
		true,
		"",
		"",
		"",
		"gpt-6.3-astra",
		"",
	)
	require.NoError(t, err)
	requireNoHeaderEqualFold(t, oauthWSHeaders, openAIClientTierHeader)

	oauthReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"), oauthAccount, body, "tok")
	require.NoError(t, err)
	requireNoHeaderEqualFold(t, oauthReq.Header, openAIClientTierHeader)

	// Absent UA and header keeps header unset (zero breaking change).
	emptyCtx := func() *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		return c
	}()
	absentReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), emptyCtx, relayAccount, body, "tok")
	require.NoError(t, err)
	requireNoHeaderEqualFold(t, absentReq.Header, openAIClientTierHeader)

	// Non-Responses outbound paths must strip every casing variant of X-JX-Client-Tier
	// even when inbound header and Credentials.header_overrides both supply it.
	ccBody := []byte(`{"model":"gpt-6.3-astra","messages":[{"role":"user","content":"hi"}]}`)
	resp, err := svc.sendCCUpstreamRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		"https://relay.example.com/v1/chat/completions",
		ccBody,
		false,
		"tok",
		"",
		"",
	)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.NotNil(t, upstream.lastReq)
	requireHeaderValueEqualFold(t, upstream.lastReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, upstream.lastReq.Header, openAIClientTierHeader)

	countReq, err := svc.buildInputTokensUpstreamRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		body,
		"tok",
	)
	require.NoError(t, err)
	requireHeaderValueEqualFold(t, countReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, countReq.Header, openAIClientTierHeader)

	imgReq, err := svc.buildOpenAIImagesRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		[]byte(`{"model":"gpt-image-1","prompt":"cat"}`),
		"application/json",
		"tok",
		openAIImagesGenerationsEndpoint,
	)
	require.NoError(t, err)
	requireHeaderValueEqualFold(t, imgReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, imgReq.Header, openAIClientTierHeader)

	alphaWSReq, err := svc.buildOpenAIAlphaSearchResponsesWebSearchRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		[]byte(`{"id":"search-1"}`),
		body,
		"tok",
	)
	require.NoError(t, err)
	requireHeaderValueEqualFold(t, alphaWSReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, alphaWSReq.Header, openAIClientTierHeader)

	alphaReq, err := svc.buildOpenAIAlphaSearchRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		[]byte(`{"query":"hello"}`),
		"tok",
	)
	require.NoError(t, err)
	requireHeaderValueEqualFold(t, alphaReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, alphaReq.Header, openAIClientTierHeader)

	embedUpstream := &clientTierCapturingHTTPUpstream{
		bodyJSON: `{"object":"list","data":[{"object":"embedding","embedding":[0.1],"index":0}],"model":"text-embedding-3-small","usage":{"prompt_tokens":1,"total_tokens":1}}`,
	}
	embedSvc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: embedUpstream}
	_, err = embedSvc.ForwardEmbeddings(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		[]byte(`{"model":"text-embedding-3-small","input":"hello"}`),
		"",
	)
	require.NoError(t, err)
	require.NotNil(t, embedUpstream.lastReq)
	requireHeaderValueEqualFold(t, embedUpstream.lastReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, embedUpstream.lastReq.Header, openAIClientTierHeader)

	nativeAnthropicReq, _, err := svc.buildNativeAnthropicUpstreamRequest(
		context.Background(),
		newCtx("127.0.0.1:1234", "codex_exec/0.179.0 (Ubuntu)", "auto"),
		relayAccount,
		[]byte(`{"model":"claude-sonnet-4","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`),
		"sk-test",
		"https://relay.example.com/v1/messages",
	)
	require.NoError(t, err)
	requireHeaderValueEqualFold(t, nativeAnthropicReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, nativeAnthropicReq.Header, openAIClientTierHeader)

	probeAccount := Account{
		ID:          96,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Concurrency: 1,
		Credentials: map[string]any{
			"api_key":                 "sk-test",
			"base_url":                "https://compat-upstream.example/v1",
			"header_override_enabled": true,
			"header_overrides": map[string]any{
				"X-JX-Client-Tier": "auto",
				"X-Custom-Relay":   "ok",
			},
		},
		Extra: map[string]any{
			OpenAIOAuthRelayFastBillingKey: true,
		},
	}
	updateCalls := make(chan map[string]any, 1)
	probeUpstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"output":[{"type":"function_call","name":"probe_ping"}]}`)),
	}}
	probeSvc := &AccountTestService{
		accountRepo: &snapshotUpdateAccountRepo{
			stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{probeAccount}},
			updateExtraCalls:      updateCalls,
		},
		httpUpstream: probeUpstream,
		cfg:          &config.Config{Security: config.SecurityConfig{URLAllowlist: config.URLAllowlistConfig{Enabled: false}}},
	}
	probeSvc.ProbeOpenAIAPIKeyResponsesSupport(context.Background(), probeAccount.ID)
	require.NotNil(t, probeUpstream.lastReq)
	requireHeaderValueEqualFold(t, probeUpstream.lastReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, probeUpstream.lastReq.Header, openAIClientTierHeader)

	videoAccount := openAIVideoCreatePathTestAccount()
	videoAccount.Credentials["base_url"] = "https://relay.example.com"
	videoAccount.Credentials["header_override_enabled"] = true
	videoAccount.Credentials["header_overrides"] = map[string]any{
		"X-JX-Client-Tier": "auto",
		"X-Custom-Relay":   "ok",
	}
	videoAccount.Extra = map[string]any{OpenAIOAuthRelayFastBillingKey: true}
	videoUpstream := &grokMediaContentUpstreamStub{response: grokMediaContentStatusResponse(`{"id":"upstream-task","status":"queued"}`)}
	videoSvc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: videoUpstream}
	videoCtx, _ := grokMediaContentTestContext(http.MethodPost, "https://gateway.example/v1/videos", nil)
	videoCtx.Request.Header.Set(openAIClientTierHeader, "auto")
	_, _, err = videoSvc.ForwardOpenAIVideo(
		context.Background(),
		videoCtx,
		videoAccount,
		OpenAIVideoEndpointCreate,
		"",
		"",
		[]byte(`{"model":"video-test","seconds":5}`),
		"application/json",
		GrokMediaRequestInfo{Model: "video-test", DurationSeconds: 5},
	)
	require.NoError(t, err)
	require.NotNil(t, videoUpstream.request)
	requireHeaderValueEqualFold(t, videoUpstream.request.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, videoUpstream.request.Header, openAIClientTierHeader)

	modelsUpstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"models":[]}`)),
	}}
	modelsSvc := &OpenAIGatewayService{
		cfg:          &config.Config{},
		httpUpstream: modelsUpstream,
		accountRepo:  &stubOpenAIAccountRepo{accounts: []Account{*relayAccount}},
	}
	_, err = modelsSvc.fetchNativeCodexModelsManifestWithPolicy(context.Background(), relayAccount, "0.179.0", "", openAIModelsReadWhitelist)
	require.NoError(t, err)
	require.NotNil(t, modelsUpstream.lastReq)
	requireHeaderValueEqualFold(t, modelsUpstream.lastReq.Header, "X-Custom-Relay", "ok")
	requireNoHeaderEqualFold(t, modelsUpstream.lastReq.Header, openAIClientTierHeader)
}

func TestOpenAIWSConnPool_AcquireDoesNotReuseAcrossClientTiers(t *testing.T) {
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 3
	cfg.Gateway.OpenAIWS.MinIdlePerAccount = 0
	cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 3

	pool := newOpenAIWSConnPool(cfg)
	dialer := &openAIWSCountingDialer{}
	pool.setClientDialerForTest(dialer)

	account := &Account{ID: 129, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	baseReq := openAIWSAcquireRequest{
		Account: account,
		WSURL:   "wss://example.com/v1/responses",
	}

	autoHeaders := make(http.Header)
	autoHeaders.Set("session-id", "s1")
	autoHeaders.Set(openAIClientTierHeader, "auto")
	autoReq := baseReq
	autoReq.Headers = autoHeaders
	autoLease, err := pool.Acquire(context.Background(), autoReq)
	require.NoError(t, err)
	autoConnID := autoLease.ConnID()
	autoLease.Release()

	interactiveHeaders := make(http.Header)
	interactiveHeaders.Set("session-id", "s1")
	interactiveHeaders.Set(openAIClientTierHeader, "interactive")
	interactiveReq := baseReq
	interactiveReq.Headers = interactiveHeaders
	interactiveLease, err := pool.Acquire(context.Background(), interactiveReq)
	require.NoError(t, err)
	require.False(t, interactiveLease.Reused())
	require.NotEqual(t, autoConnID, interactiveLease.ConnID())
	interactiveLease.Release()

	// Comma-joined header normalizing to "auto" reuses the auto socket.
	commaAutoHeaders := http.Header{"Session-Id": {"s1"}, openAIClientTierHeader: {"interactive, auto"}}
	commaAutoReq := baseReq
	commaAutoReq.Headers = commaAutoHeaders
	commaAutoLease, err := pool.Acquire(context.Background(), commaAutoReq)
	require.NoError(t, err)
	require.True(t, commaAutoLease.Reused())
	require.Equal(t, autoConnID, commaAutoLease.ConnID())
	commaAutoLease.Release()

	// ForcePreferredConn cannot cross tiers.
	_, err = pool.Acquire(context.Background(), openAIWSAcquireRequest{
		Account:            account,
		WSURL:              baseReq.WSURL,
		Headers:            interactiveHeaders,
		PreferredConnID:    autoConnID,
		ForcePreferredConn: true,
	})
	require.ErrorIs(t, err, errOpenAIWSPreferredConnUnavailable)

	// Absent tier stays isolated from auto/interactive and reuses absent.
	absentReq := baseReq
	absentReq.Headers = http.Header{"Session-Id": {"s1"}}
	absentLease, err := pool.Acquire(context.Background(), absentReq)
	require.NoError(t, err)
	require.False(t, absentLease.Reused())
	absentConnID := absentLease.ConnID()
	absentLease.Release()

	absentLease2, err := pool.Acquire(context.Background(), absentReq)
	require.NoError(t, err)
	require.True(t, absentLease2.Reused())
	require.Equal(t, absentConnID, absentLease2.ConnID())
	absentLease2.Release()

	require.Equal(t, 3, dialer.DialCount())
}

func TestNormalizeOpenAIWSHandshakeCompatibility_ClientTier(t *testing.T) {
	acct := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	hAuto := make(http.Header)
	hAuto.Set("session-id", "s1")
	hAuto.Set(openAIClientTierHeader, "auto")
	hInteractive := make(http.Header)
	hInteractive.Set("session-id", "s1")
	hInteractive.Set(openAIClientTierHeader, "interactive")
	hRawCommaAuto := http.Header{"Session-Id": {"s1"}, openAIClientTierHeader: {"interactive, bogus, auto"}}
	hAbsentA := http.Header{"Session-Id": {"s1"}}
	hAbsentB := http.Header{"Session-Id": {"s1"}}

	kAuto := normalizeOpenAIWSHandshakeCompatibility(acct, hAuto)
	kInteractive := normalizeOpenAIWSHandshakeCompatibility(acct, hInteractive)
	require.NotEqual(t, kAuto, kInteractive)
	require.Equal(t, kAuto, normalizeOpenAIWSHandshakeCompatibility(acct, hRawCommaAuto))
	require.Equal(t, normalizeOpenAIWSHandshakeCompatibility(acct, hAbsentA), normalizeOpenAIWSHandshakeCompatibility(acct, hAbsentB))
}
