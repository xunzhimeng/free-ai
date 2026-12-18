package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

type codexAccountIdentityRepoStub struct {
	AccountRepository
	account *Account
}

func (s *codexAccountIdentityRepoStub) GetByID(_ context.Context, _ int64) (*Account, error) {
	return s.account, nil
}

func TestCodexRequestBodyIdentityNamespaceIsStablePerOAuthAccount(t *testing.T) {
	body := []byte(`{"model":"gpt-5.6-codex","prompt_cache_key":"client-session","client_metadata":{"x-codex-installation-id":"client-installation","session_id":"client-session","thread_id":"client-thread","x-codex-window-id":"client-window","x-codex-turn-metadata":"{\"installation_id\":\"client-installation\",\"session_id\":\"client-session\",\"thread_id\":\"client-thread\",\"turn_id\":\"client-turn\",\"window_id\":\"client-window\"}"}}`)
	account11 := &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "chatgpt-account-11"}}
	account19 := &Account{ID: 19, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "chatgpt-account-19"}}

	original := bytes.Clone(body)
	first, changed, err := applyCodexAccountIdentityClientMetadataRaw(body, account11, 77, "")
	require.NoError(t, err)
	require.True(t, changed)
	firstAgain, changed, err := applyCodexAccountIdentityClientMetadataRaw(body, account11, 77, "")
	require.NoError(t, err)
	require.True(t, changed)
	second, changed, err := applyCodexAccountIdentityClientMetadataRaw(body, account19, 77, "")
	require.NoError(t, err)
	require.True(t, changed)
	require.JSONEq(t, string(first), string(firstAgain))

	paths := []string{
		"prompt_cache_key",
		"client_metadata.x-codex-installation-id",
		"client_metadata.session_id",
		"client_metadata.thread_id",
		"client_metadata.x-codex-window-id",
	}
	for _, path := range paths {
		require.NotEqual(t, gjson.GetBytes(body, path).String(), gjson.GetBytes(first, path).String(), path)
		require.NotEqual(t, gjson.GetBytes(first, path).String(), gjson.GetBytes(second, path).String(), path)
	}
	require.Equal(t, gjson.GetBytes(first, "prompt_cache_key").String(), gjson.GetBytes(first, "client_metadata.session_id").String())

	var embeddedFirst map[string]any
	var embeddedSecond map[string]any
	require.NoError(t, json.Unmarshal([]byte(gjson.GetBytes(first, "client_metadata.x-codex-turn-metadata").String()), &embeddedFirst))
	require.NoError(t, json.Unmarshal([]byte(gjson.GetBytes(second, "client_metadata.x-codex-turn-metadata").String()), &embeddedSecond))
	for _, field := range []string{"installation_id", "session_id", "thread_id", "turn_id", "window_id"} {
		require.NotEqual(t, embeddedFirst[field], embeddedSecond[field], field)
	}
	require.Equal(t, original, body)
	saved := bytes.Clone(first)
	clear(body)
	require.Equal(t, saved, first, "rewritten body must survive reuse of the input")
}

func BenchmarkCodexAccountIdentityMetadataHistory(b *testing.B) {
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "fixture-account"}}
	for _, tc := range []struct {
		name   string
		size   int
		fields string
	}{
		{"4KiB", 4 << 10, ""},
		{"1MiB", 1 << 20, ""},
		{"1MiBPromptCacheKey", 1 << 20, `,"prompt_cache_key":"fixture-session"`},
	} {
		body := []byte(`{"input":[{"role":"user","content":"` + strings.Repeat("x", tc.size) + `"}]` + tc.fields + `}`)
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for b.Loop() {
				_, changed, err := applyCodexAccountIdentityClientMetadataRaw(body, account, 77)
				if err != nil || changed != (tc.fields != "") {
					b.Fatalf("changed=%t, err=%v", changed, err)
				}
			}
		})
	}
}

func TestCodexAccountIdentityNamespaceUsesStableCredentialSource(t *testing.T) {
	firstRow := &Account{ID: 8, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "shared-upstream-account"}}
	secondRow := &Account{ID: 19, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "shared-upstream-account"}}
	require.Equal(t, codexAccountIdentityNamespace(firstRow), codexAccountIdentityNamespace(secondRow))

	firstUser := &Account{ID: 20, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "team-account", "chatgpt_user_id": "user-1"}}
	sameUser := &Account{ID: 21, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "team-account", "chatgpt_user_id": "user-1"}}
	secondUser := &Account{ID: 22, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "team-account", "chatgpt_user_id": "user-2"}}
	require.Equal(t, codexAccountIdentityNamespace(firstUser), codexAccountIdentityNamespace(sameUser))
	require.NotEqual(t, codexAccountIdentityNamespace(firstUser), codexAccountIdentityNamespace(secondUser))

	seed := "11111111-1111-4111-8111-111111111111"
	seeded := &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Extra: map[string]any{codexFingerprintSeedExtraKey: seed}}
	require.Equal(t, "seed:"+seed, codexAccountIdentityNamespace(seeded))

	// Local row IDs repeat across independent deployments, so they are not a
	// safe fallback for upstream identity.
	require.Empty(t, codexAccountIdentityNamespace(&Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeOAuth}))

	setupTokenA := &Account{ID: 30, Platform: PlatformOpenAI, Type: AccountTypeSetupToken, Credentials: map[string]any{"access_token": "setup-token-a"}}
	setupTokenADuplicate := &Account{ID: 31, Platform: PlatformOpenAI, Type: AccountTypeSetupToken, Credentials: map[string]any{"access_token": "setup-token-a"}}
	setupTokenB := &Account{ID: 32, Platform: PlatformOpenAI, Type: AccountTypeSetupToken, Credentials: map[string]any{"access_token": "setup-token-b"}}
	setupNamespace := codexAccountIdentityNamespace(setupTokenA)
	require.NotEmpty(t, setupNamespace)
	require.NotContains(t, setupNamespace, "setup-token-a")
	require.Equal(t, setupNamespace, codexAccountIdentityNamespace(setupTokenADuplicate))
	require.NotEqual(t, setupNamespace, codexAccountIdentityNamespace(setupTokenB))
}

func TestCodexAccountIdentitySourceResolvesShadowAndOverwritesFailoverContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	parentID := int64(11)
	parent := &Account{ID: parentID, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{
		"chatgpt_account_id": "team-account",
		"chatgpt_user_id":    "user-1",
	}}
	shadow := &Account{ID: 111, ParentAccountID: &parentID, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	service := &OpenAIGatewayService{accountRepo: &codexAccountIdentityRepoStub{account: parent}}

	resolved, err := service.prepareCodexAccountIdentitySource(context.Background(), c, shadow)
	require.NoError(t, err)
	require.Same(t, parent, resolved)
	require.Same(t, parent, codexAccountIdentitySource(c, shadow))

	req, err := service.buildUpstreamRequest(
		context.Background(), c, shadow,
		[]byte(`{"model":"gpt-5.6-codex","stream":true,"prompt_cache_key":"client-session"}`),
		"token", true, "client-session", true,
	)
	require.NoError(t, err)
	require.Equal(t, isolateOpenAIUpstreamSessionID(0, parent, "client-session"), req.Header.Get("session_id"))

	next := &Account{ID: 19, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{
		"chatgpt_account_id": "other-account",
		"chatgpt_user_id":    "user-2",
	}}
	resolved, err = service.prepareCodexAccountIdentitySource(context.Background(), c, next)
	require.NoError(t, err)
	require.Same(t, next, resolved)
	require.Same(t, next, codexAccountIdentitySource(c, shadow))
}

func TestBuildOpenAIWSHeadersNamespacesCodexIdentityByOAuthAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
	c.Set("api_key_id", int64(77))
	c.Request.Header.Set("x-codex-installation-id", "client-installation")
	c.Request.Header.Set("thread-id", "client-thread")
	c.Request.Header.Set("x-codex-window-id", "client-window")
	c.Request.Header.Set("x-client-request-id", "client-request")

	account11 := &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "chatgpt-account-11"}}
	account19 := &Account{ID: 19, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Credentials: map[string]any{"chatgpt_account_id": "chatgpt-account-19"}}
	service := &OpenAIGatewayService{}
	build := func(account *Account) http.Header {
		headers, _, err := service.buildOpenAIWSHeaders(
			context.Background(), c, account, "token",
			OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
			true, "", "", "client-session", "", "",
		)
		require.NoError(t, err)
		return headers
	}

	first := build(account11)
	firstAgain := build(account11)
	second := build(account19)
	for _, header := range []string{"session_id", "x-codex-installation-id", "thread-id", "x-codex-window-id", "x-client-request-id"} {
		require.NotEmpty(t, first.Get(header), header)
		require.Equal(t, first.Get(header), firstAgain.Get(header), header)
		require.NotEqual(t, first.Get(header), second.Get(header), header)
	}

	httpRequest, err := service.buildUpstreamRequest(
		context.Background(), c, account11,
		[]byte(`{"model":"gpt-5.6-codex","stream":true,"prompt_cache_key":"client-session"}`),
		"token", true, "client-session", true,
	)
	require.NoError(t, err)
	require.Equal(t, httpRequest.Header.Get("session_id"), first.Get("session_id"), "HTTP and WS must derive the same identity from the raw client key")
}

func TestBuildUpstreamRequestOAuthHeaderOnlySession(t *testing.T) {
	for _, tc := range []struct {
		name, underscore, hyphen, cache, seed string
		rebuild                               bool
	}{
		{name: "underscore", underscore: "client-session", seed: "client-session", rebuild: true},
		{name: "hyphen", hyphen: "client-session", seed: "client-session", rebuild: true},
		{name: "hyphen_priority", underscore: "other-session", hyphen: "client-session", seed: "client-session", rebuild: true},
		{name: "cache_priority", underscore: "client-session", cache: "explicit-cache", seed: "explicit-cache", rebuild: true},
		{name: "no_client_identity", rebuild: true},
		{name: "ordinary_wire_unchanged", underscore: "client-session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &OpenAIGatewayService{}
			body := []byte(`{"model":"gpt-5.1","input":[],"stream":true}`)
			build := func(keyID int64, upstream string) http.Header {
				t.Helper()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
				c.Set("api_key", &APIKey{ID: keyID})
				c.Request.Header.Set("session_id", tc.underscore)
				c.Request.Header.Set("session-id", tc.hyphen)
				c.Request.Header.Set("conversation_id", "old-provider-state-is-not-a-client-session")
				c.Request.Header.Set("thread-id", "unchanged-client-thread")
				original := c.Request.Header.Clone()
				account := &Account{ID: 11, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
					Credentials: map[string]any{"chatgpt_account_id": upstream},
					Extra:       map[string]any{"codex_fingerprint_mode": "off"}}
				ctx := context.WithValue(context.Background(), openAIAgentRecoveryContextKey{}, &openAIAgentRecoveryRequest{omittedHistory: tc.rebuild})
				req, err := svc.buildUpstreamRequest(ctx, c, account, body, "fixture-token", true, tc.cache, false)
				require.NoError(t, err)
				require.Equal(t, original, c.Request.Header, "upstream projection must not mutate the client identity")
				if tc.seed == "" {
					require.Empty(t, req.Header.Get("session_id"))
					require.Empty(t, req.Header.Get("conversation_id"), "do not reuse a provider pointer as client intent or identity")
				} else {
					require.Equal(t, isolateOpenAIUpstreamSessionID(keyID, account, tc.seed), req.Header.Get("session_id"))
					require.Equal(t, req.Header.Get("session_id"), req.Header.Get("conversation_id"))
					require.NotEqual(t, tc.seed, req.Header.Get("session_id"))
				}
				return req.Header
			}
			first := build(77, "fixture-account-A")
			require.Equal(t, first, build(77, "fixture-account-A"), "same client/account identity stays stable")
			otherAccount, otherKey := build(77, "fixture-account-B"), build(88, "fixture-account-A")
			if tc.seed != "" {
				require.NotEqual(t, first.Get("session_id"), otherAccount.Get("session_id"))
				require.NotEqual(t, first.Get("session_id"), otherKey.Get("session_id"))
			}
		})
	}
}

func TestBuildUpstreamRequestNamespacesCodexIdentityByOAuthAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &OpenAIGatewayService{}
	body := []byte(`{"model":"gpt-5.6-codex","stream":true,"prompt_cache_key":"client-session"}`)

	build := func(accountID int64, chatgptAccountID string) http.Header {
		t.Helper()
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		c.Set("api_key", &APIKey{ID: 77})
		c.Request.Header.Set("User-Agent", "codex_cli_rs/0.144.0")
		c.Request.Header.Set("x-codex-installation-id", "client-installation")
		c.Request.Header.Set("x-codex-window-id", "client-window")
		c.Request.Header.Set("session-id", "client-session")
		c.Request.Header.Set("thread-id", "client-thread")
		c.Request.Header.Set("x-client-request-id", "client-request")
		c.Request.Header.Set("x-codex-turn-metadata", `{"installation_id":"client-installation","session_id":"client-session","thread_id":"client-thread","turn_id":"client-turn","window_id":"client-window"}`)

		account := &Account{
			ID:       accountID,
			Platform: PlatformOpenAI,
			Type:     AccountTypeOAuth,
			Credentials: map[string]any{
				"chatgpt_account_id": chatgptAccountID,
			},
		}
		req, err := svc.buildUpstreamRequest(
			context.Background(), c, account, body, "oauth-token", true, "client-session", true,
		)
		require.NoError(t, err)
		return req.Header
	}

	first := build(11, "chatgpt-account-11")
	firstAgain := build(11, "chatgpt-account-11")
	second := build(19, "chatgpt-account-19")

	identityHeaders := []string{
		"x-codex-installation-id",
		"x-codex-window-id",
		"session-id",
		"session_id",
		"conversation_id",
		"thread-id",
		"x-client-request-id",
		"x-codex-turn-metadata",
	}
	checked := 0
	for _, header := range identityHeaders {
		if first.Get(header) == "" && second.Get(header) == "" {
			continue
		}
		checked++
		require.NotEmpty(t, first.Get(header), header)
		require.Equal(t, first.Get(header), firstAgain.Get(header), "same account must retain stable identity: %s", header)
		require.NotEqual(t, first.Get(header), second.Get(header), "account failover must rotate upstream identity: %s", header)
	}
	require.GreaterOrEqual(t, checked, 5, "test must exercise the real outbound identity surface")
}

// An ephemeral Codex fork, such as thread/sample, names itself in
// client_metadata.session_id but keeps its parent's session-id header and
// prompt_cache_key. Upstream, the fork must keep the parent's cache key.
func TestCodexForkKeepsParentPromptCacheKeyUpstream(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		t.Run(map[bool]string{false: "transformed", true: "passthrough"}[passthrough], func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			forward := func(promptCacheKey, bodySessionID string) (http.Header, []byte) {
				t.Helper()
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(nil))
				c.Request.Header.Set("User-Agent", "codex_cli_rs/0.167.0")
				c.Request.Header.Set("originator", "codex_cli_rs")
				c.Request.Header.Set("session-id", "parent-session")
				body := []byte(`{"model":"gpt-5.6-sol","stream":false,"input":[{"type":"message","role":"user","content":"hi"}]}`)
				body, err := sjson.SetBytes(body, "prompt_cache_key", promptCacheKey)
				require.NoError(t, err)
				body, err = sjson.SetBytes(body, "client_metadata.session_id", bodySessionID)
				require.NoError(t, err)

				upstream := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"rid"}},
					Body:       io.NopCloser(strings.NewReader("data: [DONE]\n\n")),
				}}
				svc := &OpenAIGatewayService{
					cfg:           &config.Config{},
					httpUpstream:  upstream,
					toolCorrector: NewCodexToolCorrector(),
				}
				account := newTestOAuthAccount(4501, map[string]any{"openai_oauth_passthrough": passthrough})
				account.Status = StatusActive
				account.Schedulable = true
				account.Concurrency = 1
				account.Credentials = map[string]any{"access_token": "oauth-token", "chatgpt_account_id": "chatgpt-acc"}

				_, err = svc.Forward(context.Background(), c, account, body)
				require.NoError(t, err)
				require.NotNil(t, upstream.lastReq)
				return upstream.lastReq.Header, upstream.lastBody
			}

			parentHeader, parentBody := forward("parent-session", "parent-session")
			parentKey := gjson.GetBytes(parentBody, "prompt_cache_key").String()
			require.NotEqual(t, "parent-session", parentKey, "the key is account-scoped")
			require.Equal(t, gjson.GetBytes(parentBody, "client_metadata.session_id").String(), parentKey)

			forkHeader, forkBody := forward("parent-session", "fork-session")
			require.Equal(t, parentKey, gjson.GetBytes(forkBody, "prompt_cache_key").String(),
				"a fork keeps its parent's upstream cache key")
			require.Equal(t, parentHeader.Get("session_id"), forkHeader.Get("session_id"))
			require.NotEqual(t,
				gjson.GetBytes(parentBody, "client_metadata.session_id").String(),
				gjson.GetBytes(forkBody, "client_metadata.session_id").String(),
				"the fork keeps its own session identity",
			)

			_, customBody := forward("caller-cache-key", "parent-session")
			require.NotEqual(t, parentKey, gjson.GetBytes(customBody, "prompt_cache_key").String(),
				"a caller-chosen key keeps its own namespace")
		})
	}
}

func TestOpenAIHTTPAllowedHeadersAlignWithWSAndRecognizeHyphenatedSessionID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, h := range []string{"session-id", "thread-id", "x-client-request-id", "x-codex-parent-thread-id"} {
		require.True(t, openaiAllowedHeaders[h], "openaiAllowedHeaders missing %s", h)
		require.True(t, openaiPassthroughAllowedHeaders[h], "openaiPassthroughAllowedHeaders missing %s", h)
	}

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	apiKeyAccount := &Account{
		ID:          4601,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"api_key": "relay-key", "base_url": "https://relay.example.com/v1"},
	}

	makeCtx := func() *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("session-id", "client-session-hyphen")
		c.Request.Header.Set("thread-id", "client-thread-1")
		c.Request.Header.Set("x-client-request-id", "client-req-1")
		c.Request.Header.Set("x-codex-parent-thread-id", "client-parent-thread-1")
		return c
	}

	body := []byte(`{"model":"gpt-5.4","input":"hello","stream":true}`)
	nonPassthroughReq, err := svc.buildUpstreamRequest(context.Background(), makeCtx(), apiKeyAccount, body, "relay-key", true, "", false)
	require.NoError(t, err)
	require.Equal(t, "client-session-hyphen", nonPassthroughReq.Header.Get("session-id"))
	require.Equal(t, "client-thread-1", nonPassthroughReq.Header.Get("thread-id"))
	require.Equal(t, "client-req-1", nonPassthroughReq.Header.Get("x-client-request-id"))
	require.Equal(t, "client-parent-thread-1", nonPassthroughReq.Header.Get("x-codex-parent-thread-id"))

	passthroughReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), makeCtx(), apiKeyAccount, body, "relay-key")
	require.NoError(t, err)
	require.Equal(t, "client-session-hyphen", passthroughReq.Header.Get("session-id"))
	require.Equal(t, "client-thread-1", passthroughReq.Header.Get("thread-id"))
	require.Equal(t, "client-req-1", passthroughReq.Header.Get("x-client-request-id"))
	require.Equal(t, "client-parent-thread-1", passthroughReq.Header.Get("x-codex-parent-thread-id"))

	// OAuth passthrough must extract session-id (hyphenated) and scope x-codex-parent-thread-id per account.
	oauthA := &Account{
		ID:          4602,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"access_token": "tok-a", "chatgpt_account_id": "chatgpt-acc-a"},
		Extra:       map[string]any{"openai_oauth_passthrough": true},
	}
	oauthB := &Account{
		ID:          4603,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"access_token": "tok-b", "chatgpt_account_id": "chatgpt-acc-b"},
		Extra:       map[string]any{"openai_oauth_passthrough": true},
	}
	oauthReqA, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), makeCtx(), oauthA, body, "tok-a")
	require.NoError(t, err)
	oauthReqB, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), makeCtx(), oauthB, body, "tok-b")
	require.NoError(t, err)
	require.Equal(t, isolateOpenAIUpstreamSessionID(0, oauthA, "client-session-hyphen"), oauthReqA.Header.Get("session_id"))
	require.Empty(t, oauthReqA.Header.Get("session-id"), "OAuth passthrough must strip raw/conflicting hyphenated session-id")
	require.NotEqual(t, "client-parent-thread-1", oauthReqA.Header.Get("x-codex-parent-thread-id"))
	require.NotEmpty(t, oauthReqA.Header.Get("x-codex-parent-thread-id"))
	require.NotEqual(t, oauthReqA.Header.Get("x-codex-parent-thread-id"), oauthReqB.Header.Get("x-codex-parent-thread-id"))

	// OAuth account without identity namespace must still strip raw hyphenated session-id on both non-passthrough and passthrough HTTP.
	oauthNoNamespace := &Account{
		ID:          4604,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"access_token": "tok-no-ns"},
		Extra:       map[string]any{"openai_oauth_passthrough": true},
	}
	oauthNoNSReq, err := svc.buildUpstreamRequest(context.Background(), makeCtx(), oauthNoNamespace, body, "tok-no-ns", true, "", false)
	require.NoError(t, err)
	require.Empty(t, oauthNoNSReq.Header.Get("session-id"))
	oauthNoNSPassthroughReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), makeCtx(), oauthNoNamespace, body, "tok-no-ns")
	require.NoError(t, err)
	require.Empty(t, oauthNoNSPassthroughReq.Header.Get("session-id"))
	require.Empty(t, oauthNoNSPassthroughReq.Header.Get("x-codex-parent-thread-id"))
	require.Equal(t, isolateOpenAIUpstreamSessionID(0, oauthNoNamespace, "client-session-hyphen"), oauthNoNSPassthroughReq.Header.Get("session_id"))

	// Harvest ticket foreign-identity headers and fingerprint convergence strip x-codex-parent-thread-id.
	require.Contains(t, boundCodexTicketForeignIdentityHeaders, "x-codex-parent-thread-id")
	fpHeaders := http.Header{"X-Codex-Parent-Thread-Id": []string{"client-parent-thread-1"}}
	applyCodexFingerprintHeaders(fpHeaders, &codexFingerprintIDs{
		mode:           codexFingerprintSession,
		installationID: "inst-1",
		sessionID:      "sess-1",
		threadID:       "thr-1",
		windowID:       "win-1",
	})
	require.Empty(t, fpHeaders.Get("x-codex-parent-thread-id"))

	// Compact session extraction also recognizes hyphenated session-id.
	compactCtx := makeCtx()
	require.Equal(t, "client-session-hyphen", resolveOpenAICompactSessionID(compactCtx))

	// WS headers copy and scope x-codex-parent-thread-id for OAuth and preserve raw for API key.
	wsHeadersAPIKey, _, err := svc.buildOpenAIWSHeaders(
		context.Background(), makeCtx(), apiKeyAccount, "relay-key",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
		true, "", "", "", "", "",
	)
	require.NoError(t, err)
	require.Equal(t, "client-parent-thread-1", wsHeadersAPIKey.Get("x-codex-parent-thread-id"))

	wsHeadersOAuthA, _, err := svc.buildOpenAIWSHeaders(
		context.Background(), makeCtx(), oauthA, "tok-a",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
		true, "", "", "client-session-hyphen", "", "",
	)
	require.NoError(t, err)
	require.Equal(t, oauthReqA.Header.Get("x-codex-parent-thread-id"), wsHeadersOAuthA.Get("x-codex-parent-thread-id"))
	require.NotEmpty(t, wsHeadersOAuthA.Get("session-id"))
	require.NotEqual(t, "client-session-hyphen", wsHeadersOAuthA.Get("session-id"))
	require.Equal(t, wsHeadersOAuthA.Get("session-id"), wsHeadersOAuthA.Get("session_id"), "OAuth WS must not emit conflicting session-id and session_id")

	wsHeadersOAuthNoNS, _, err := svc.buildOpenAIWSHeaders(
		context.Background(), makeCtx(), oauthNoNamespace, "tok-no-ns",
		OpenAIWSProtocolDecision{Transport: OpenAIUpstreamTransportResponsesWebsocketV2},
		true, "", "", "client-session-hyphen", "", "",
	)
	require.NoError(t, err)
	require.Empty(t, wsHeadersOAuthNoNS.Get("session-id"))
	require.Empty(t, wsHeadersOAuthNoNS.Get("x-codex-parent-thread-id"))
	require.Equal(t, isolateOpenAIUpstreamSessionID(0, oauthNoNamespace, "client-session-hyphen"), wsHeadersOAuthNoNS.Get("session_id"))
}
