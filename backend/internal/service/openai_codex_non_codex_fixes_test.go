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
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestPropagateOpenAIAPIKeySessionHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	apiKeyAccount := &Account{
		ID:          5101,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"api_key": "relay-key", "base_url": "https://relay.example.com/v1"},
		Extra:       map[string]any{"openai_passthrough": true},
	}
	oauthAccount := &Account{
		ID:          5102,
		Platform:    PlatformOpenAI,
		Type:        AccountTypeOAuth,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"access_token": "tok-a", "chatgpt_account_id": "chatgpt-acc-a"},
		Extra:       map[string]any{"openai_oauth_passthrough": true},
	}
	anthropicAccount := &Account{
		ID:          5103,
		Platform:    PlatformAnthropic,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Schedulable: true,
		Credentials: map[string]any{"api_key": "ant-key", "base_url": "https://api.anthropic.com"},
	}
	body := []byte(`{"model":"gpt-5.4","input":"hello","stream":true}`)

	newCtx := func(headers map[string]string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		for k, v := range headers {
			c.Request.Header.Set(k, v)
		}
		return c
	}

	t.Run("normalizes X-Session-Id and X-Conversation-ID onto canonical headers without leaking X-* headers", func(t *testing.T) {
		c := newCtx(map[string]string{
			"X-Session-Id":      "sess-from-x-header",
			"X-Conversation-ID": "conv-from-codebuddy",
		})
		ptReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), c, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Equal(t, "sess-from-x-header", ptReq.Header.Get("session-id"))
		require.Equal(t, "conv-from-codebuddy", ptReq.Header.Get("conversation_id"))
		require.Empty(t, ptReq.Header.Get("x-session-id"))
		require.Empty(t, ptReq.Header.Get("x-conversation-id"))

		stdReq, err := svc.buildUpstreamRequest(context.Background(), c, apiKeyAccount, body, "relay-key", false, "", false)
		require.NoError(t, err)
		require.Equal(t, "sess-from-x-header", stdReq.Header.Get("session-id"))
		require.Equal(t, "conv-from-codebuddy", stdReq.Header.Get("conversation_id"))
		require.Empty(t, stdReq.Header.Get("x-session-id"))
		require.Empty(t, stdReq.Header.Get("x-conversation-id"))
	})

	t.Run("respects session header priority and never overwrites explicit canonical headers", func(t *testing.T) {
		cAffinity := newCtx(map[string]string{
			"X-Session-Affinity": "sess-affinity",
			"X-OpenCode-Session": "sess-opencode",
		})
		req, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cAffinity, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Equal(t, "sess-affinity", req.Header.Get("session-id"))

		cOpenCode := newCtx(map[string]string{"X-OpenCode-Session": "sess-opencode"})
		req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cOpenCode, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Equal(t, "sess-opencode", req.Header.Get("session-id"))

		cExplicit := newCtx(map[string]string{
			"session-id":        "explicit-session",
			"conversation_id":   "explicit-conv",
			"X-Session-Id":      "ignored-x-session",
			"X-Conversation-ID": "ignored-x-conv",
		})
		req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cExplicit, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Equal(t, "explicit-session", req.Header.Get("session-id"))
		require.Equal(t, "explicit-conv", req.Header.Get("conversation_id"))

		cUnderscore := newCtx(map[string]string{
			"session_id":   "explicit-underscore",
			"X-Session-Id": "ignored-x-session",
		})
		req, err = svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cUnderscore, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Equal(t, "explicit-underscore", req.Header.Get("session_id"))
		require.Empty(t, req.Header.Get("session-id"))
	})

	t.Run("drops invalid control characters and does not run on OAuth or non-OpenAI accounts", func(t *testing.T) {
		cInvalid := newCtx(map[string]string{
			"X-Session-Id":      "bad\r\nvalue",
			"X-Conversation-ID": strings.Repeat("a", 300),
		})
		req, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cInvalid, apiKeyAccount, body, "relay-key")
		require.NoError(t, err)
		require.Empty(t, req.Header.Get("session-id"))
		require.Empty(t, req.Header.Get("conversation_id"))

		cValid := newCtx(map[string]string{
			"X-Session-Id":      "sess-x",
			"X-Conversation-ID": "conv-x",
		})
		oauthReq, err := svc.buildUpstreamRequestOpenAIPassthrough(context.Background(), cValid, oauthAccount, body, "tok-a")
		require.NoError(t, err)
		require.Empty(t, oauthReq.Header.Get("session-id"))
		require.Empty(t, oauthReq.Header.Get("x-session-id"))
		require.Empty(t, oauthReq.Header.Get("x-conversation-id"))
		require.Empty(t, oauthReq.Header.Get("conversation_id"))

		nonOpenAIHeaders := make(http.Header)
		propagateOpenAIAPIKeySessionHeaders(cValid, anthropicAccount, nonOpenAIHeaders)
		require.Empty(t, nonOpenAIHeaders.Get("session-id"))
		require.Empty(t, nonOpenAIHeaders.Get("conversation_id"))
	})
}

func TestForwardSIWCSendsMappedModelAndIsolatedPromptCacheKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	reauth, reader, repo, _, _, _ := newReauthTestService("acct-1")
	defer reauth.oauth.Stop()
	store := &siwcTestRepo{reauthTestRepo: repo}
	reauth.repo = store
	grant := siwcGrant{
		AccessToken:  "siwc-access-token",
		RefreshToken: "siwc-refresh",
		ClientID:     "issued",
		Subject:      "subscriber",
		Workspace:    "acct-1",
		Email:        "user@example.com",
		Scope:        openai.SIWCDirectScope,
		ExpiresAt:    time.Now().Add(time.Hour).Unix(),
	}
	rawGrant, err := json.Marshal(grant)
	require.NoError(t, err)
	store.ciphertext = "encrypted:" + string(rawGrant)

	reader.account.Extra = map[string]any{OpenAISIWCEnabledKey: true}
	reader.account.Credentials["model_mapping"] = map[string]any{"gpt-5.4": "gpt-5.4-mapped"}

	sseResp := "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_siwc_1\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-5.4-mapped\",\"output\":[],\"usage\":{\"input_tokens\":5,\"output_tokens\":3}}}\n\n"
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"req-siwc-1"}},
		Body:       io.NopCloser(strings.NewReader(sseResp)),
	}}
	gateway := openAIClientToolsTestService(upstream)
	gateway.excelOAuthReauth = reauth

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	body := []byte(`{"model":"gpt-5.4","prompt_cache_key":"client-cache-key","max_tokens":128,"input":"hello","stream":false}`)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
	c.Set("api_key", &APIKey{ID: 77})
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

	result, err := gateway.Forward(context.Background(), c, reader.account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Len(t, upstream.requests, 1)

	require.Equal(t, "https://api.openai.com/v1/responses", upstream.lastReq.URL.String())
	require.Equal(t, "gpt-5.4-mapped", gjson.GetBytes(upstream.lastBody, "model").String(), "forwardSIWC must send mapped upstream model")
	expectedCacheKey := isolateOpenAIUpstreamSessionID(77, reader.account, "client-cache-key")
	require.Equal(t, expectedCacheKey, gjson.GetBytes(upstream.lastBody, "prompt_cache_key").String(), "forwardSIWC must send isolated prompt_cache_key")
	require.NotEqual(t, "client-cache-key", gjson.GetBytes(upstream.lastBody, "prompt_cache_key").String())
	require.False(t, gjson.GetBytes(upstream.lastBody, "max_tokens").Exists(), "normalizeSIWCBody must strip max_tokens")
	require.True(t, gjson.GetBytes(upstream.lastBody, "stream").Bool())
	require.False(t, gjson.GetBytes(upstream.lastBody, "store").Bool())
	require.Equal(t, "gpt-5.4", result.Model)
	require.Equal(t, "gpt-5.4-mapped", result.UpstreamModel)
	require.Equal(t, "gpt-5.4", gjson.GetBytes(rec.Body.Bytes(), "model").String(), "downstream response must restore client model")
}

func TestSIWCUnsupportedCapabilityAndUsageLimitFailoverWithoutPenalizingRelay(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		liveUnsupportedItemsBody   = `{"error":{"message":"User subscription sharing currently supports only text, image, and file messages, item references, additional tools, compaction triggers and summaries, reasoning and timing items, Web Search calls, tool search calls and outputs, developer function and custom tool call items, and programmatic tool calling items. Remove unsupported input items or use an API key instead.","type":"invalid_request_error","param":"input","code":"subscription_sharing_unsupported_capability"}}`
		liveUnsupportedContentBody = `{"error":{"message":"User subscription sharing supports text, image, and file input. Remove unsupported content or use an API key instead.","type":"invalid_request_error","param":"input","code":"subscription_sharing_unsupported_capability"}}`
		liveUsageLimitBody         = `{"error":{"message":"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the user to try again after their usage limit resets or use an API key instead.","type":"invalid_request_error","param":null,"code":"subscription_sharing_usage_limit_exceeded"}}`
	)

	newRelayAccount := func(passthrough bool) *Account {
		return &Account{
			ID:          39,
			Name:        "crs-plus",
			Platform:    PlatformOpenAI,
			Type:        AccountTypeAPIKey,
			Status:      StatusActive,
			Schedulable: true,
			Concurrency: 10,
			Credentials: map[string]any{"api_key": "sk-relay", "base_url": "https://crsai.example.com/v1"},
			Extra: map[string]any{
				"openai_passthrough":           passthrough,
				"openai_responses_supported":   true,
				OpenAIOAuthRelayFastBillingKey: true,
			},
		}
	}

	cases := []struct {
		name             string
		errorBody        string
		wantReason       GatewayFailureReason
		wantClientStatus int
	}{
		{"unsupported_input_items", liveUnsupportedItemsBody, OpenAISIWCUnsupportedCapabilityReason, http.StatusBadRequest},
		{"unsupported_content_modality", liveUnsupportedContentBody, OpenAISIWCUnsupportedCapabilityReason, http.StatusBadRequest},
		{"usage_limit_exceeded", liveUsageLimitBody, OpenAISIWCUsageLimitExceededReason, http.StatusTooManyRequests},
	}

	for _, tc := range cases {
		for _, passthrough := range []bool{true, false} {
			mode := "passthrough"
			if !passthrough {
				mode = "standard"
			}
			t.Run(tc.name+"/"+mode+"/http_400", func(t *testing.T) {
				upstream := &httpUpstreamRecorder{resp: &http.Response{
					StatusCode: http.StatusBadRequest,
					Header:     http.Header{"Content-Type": []string{"application/json"}, "x-request-id": []string{"req-siwc-err"}},
					Body:       io.NopCloser(strings.NewReader(tc.errorBody)),
				}}
				cfg := &config.Config{}
				svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream}
				account := newRelayAccount(passthrough)
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				reqBody := []byte(`{"model":"gpt-6.3-astra","input":[{"type":"message","role":"user","content":"hi"}],"stream":false}`)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

				_, err := svc.Forward(context.Background(), c, account, reqBody)
				require.Error(t, err)
				var failoverErr *UpstreamFailoverError
				require.ErrorAs(t, err, &failoverErr)
				require.True(t, failoverErr.ShouldRetryNextAccount())
				require.False(t, failoverErr.RetryableOnSameAccount)
				require.False(t, failoverErr.ShouldReportAccountScheduleFailure(), "SIWC relay failover must not penalize scheduler health")
				require.Equal(t, tc.wantReason, failoverErr.Reason)
				require.Equal(t, tc.wantClientStatus, failoverErr.ClientStatusCode)
				require.Equal(t, StatusActive, account.Status)
				require.True(t, account.Schedulable)
				require.False(t, svc.handleOpenAIAccountUpstreamError(context.Background(), account, http.StatusBadRequest, http.Header{}, []byte(tc.errorBody), "gpt-6.3-astra"))
				require.Zero(t, rec.Body.Len(), "pre-failover error must not commit downstream response")
			})
		}

		t.Run(tc.name+"/passthrough_pre_output_sse", func(t *testing.T) {
			errObj := gjson.Get(tc.errorBody, "error").Raw
			ssePayloads := map[string]string{
				"response_failed":                "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\",\"status\":\"in_progress\"}}\n\nevent: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_1\",\"status\":\"failed\",\"error\":" + errObj + "}}\n\n",
				"bare_error_then_generic_failed": "event: error\ndata: {\"type\":\"error\",\"error\":" + errObj + "}\n\nevent: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_1\",\"status\":\"failed\",\"error\":{\"code\":\"upstream_error\",\"message\":\"Upstream request failed\"}}}\n\n",
			}
			for sseKind, sseBody := range ssePayloads {
				t.Run(sseKind, func(t *testing.T) {
					upstream := &httpUpstreamRecorder{resp: &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"text/event-stream"}, "x-request-id": []string{"req-sse-siwc"}},
						Body:       io.NopCloser(strings.NewReader(sseBody)),
					}}
					svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
					account := newRelayAccount(true)
					rec := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(rec)
					reqBody := []byte(`{"model":"gpt-6.3-astra","input":[{"type":"message","role":"user","content":"hi"}],"stream":true}`)
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(reqBody))
					SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

					_, err := svc.Forward(context.Background(), c, account, reqBody)
					require.Error(t, err)
					var failoverErr *UpstreamFailoverError
					require.ErrorAs(t, err, &failoverErr)
					require.True(t, failoverErr.ShouldRetryNextAccount())
					require.False(t, failoverErr.RetryableOnSameAccount)
					require.False(t, failoverErr.ShouldReportAccountScheduleFailure())
					require.Equal(t, tc.wantReason, failoverErr.Reason)
					require.Equal(t, tc.wantClientStatus, failoverErr.ClientStatusCode)
					require.NotContains(t, failoverErr.ClientMessage, "Upstream request failed")
				})
			}
		})
	}

	t.Run("mediaRejection recognizes live 'currently supports only' wording for audio only", func(t *testing.T) {
		require.Equal(t, mediaAudio, mediaRejection(http.StatusBadRequest, []byte(liveUnsupportedItemsBody), mediaAudio))
		require.Equal(t, openAIMediaCapability(0), mediaRejection(http.StatusBadRequest, []byte(liveUnsupportedItemsBody), mediaClientVideo))
	})

	t.Run("echoed SIWC code inside non-error input never triggers failover", func(t *testing.T) {
		echoed := []byte(`{"input":"subscription_sharing_unsupported_capability subscription_sharing_usage_limit_exceeded"}`)
		require.False(t, isSIWCFailoverResponse(http.StatusBadRequest, echoed))
		require.False(t, isSIWCFailoverBody(echoed))
		require.False(t, shouldFailoverOpenAIPassthroughResponse(newRelayAccount(true), http.StatusBadRequest, echoed))
	})
}

func TestOpenAIGatewayService_Forward_OAuthStripsMaxTokensWithoutReintroducingMaxOutputTokens(t *testing.T) {
	gin.SetMode(gin.TestMode)

	runOAuthForward := func(t *testing.T, forceCodexCLI bool, userAgent string) []byte {
		t.Helper()
		upstream := &httpUpstreamRecorder{resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_oauth_1\",\"model\":\"gpt-5.4\",\"status\":\"completed\",\"usage\":{\"input_tokens\":1,\"output_tokens\":2}}}\n\n")),
		}}
		cfg := &config.Config{}
		cfg.Gateway.ForceCodexCLI = forceCodexCLI
		svc := &OpenAIGatewayService{cfg: cfg, httpUpstream: upstream, toolCorrector: NewCodexToolCorrector()}
		account := newTestOAuthAccount(5201, nil)
		account.Status = StatusActive
		account.Schedulable = true
		account.Credentials = map[string]any{"access_token": "oauth-tok", "chatgpt_account_id": "chatgpt-acc"}

		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		body := []byte(`{"model":"gpt-5.4","stream":false,"max_tokens":256,"input":"hello"}`)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
		c.Request.Header.Set("User-Agent", userAgent)
		SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

		_, err := svc.Forward(context.Background(), c, account, body)
		require.NoError(t, err)
		require.Len(t, upstream.requests, 1)
		return upstream.lastBody
	}

	t.Run("non-Codex client on OAuth strips max_tokens and does not re-add max_output_tokens", func(t *testing.T) {
		out := runOAuthForward(t, false, "OpenAI/Python 1.99.0")
		require.False(t, gjson.GetBytes(out, "max_tokens").Exists())
		require.False(t, gjson.GetBytes(out, "max_output_tokens").Exists())
	})

	t.Run("ForceCodexCLI on OAuth also strips max_tokens", func(t *testing.T) {
		out := runOAuthForward(t, true, "OpenAI/Python 1.99.0")
		require.False(t, gjson.GetBytes(out, "max_tokens").Exists())
		require.False(t, gjson.GetBytes(out, "max_output_tokens").Exists())
	})
}

func TestOpenAICodexRelayStripsDefaultServiceTierWhileOfficialAPIKeyPreserves(t *testing.T) {
	gin.SetMode(gin.TestMode)

	newCompletedSSE := func() *http.Response {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_st_1\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-5.4\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":{\"input_tokens\":2,\"output_tokens\":1}}}\n\n")),
		}
	}

	fallbackRelay := &Account{
		ID: 35, Name: "fallback-relay", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "sk-fallback", "base_url": "https://us.xigong.cloud/v1"},
		Extra: map[string]any{
			"openai_responses_supported":                    true,
			OpenAIIgnoreDefaultServiceTierDowngradeExtraKey: true,
		},
	}
	cprRelay := &Account{
		ID: 39, Name: "crs-plus", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "sk-cpr", "base_url": "https://crsai.example.com/v1"},
		Extra: map[string]any{
			"openai_passthrough":           true,
			"openai_responses_supported":   true,
			OpenAIOAuthRelayFastBillingKey: true,
		},
	}
	officialAPIKey := &Account{
		ID: 99, Name: "official-openai", Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"api_key": "sk-official", "base_url": "https://api.openai.com/v1"},
		Extra:       map[string]any{"openai_responses_supported": true},
	}
	oauthAccount := newTestOAuthAccount(100, nil)
	oauthAccount.Status = StatusActive
	oauthAccount.Schedulable = true
	oauthAccount.Credentials = map[string]any{"access_token": "oauth-tok", "chatgpt_account_id": "chatgpt-acc"}

	for _, tier := range []string{"auto", "default"} {
		t.Run("chat_to_responses_strips_"+tier+"_on_codex_relays_and_oauth", func(t *testing.T) {
			for _, acct := range []*Account{fallbackRelay, cprRelay, oauthAccount} {
				upstream := &httpUpstreamRecorder{resp: newCompletedSSE()}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, toolCorrector: NewCodexToolCorrector()}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				body := []byte(`{"model":"gpt-5.4","service_tier":"` + tier + `","messages":[{"role":"user","content":"hi"}],"stream":false}`)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

				_, err := svc.ForwardAsChatCompletions(context.Background(), c, acct, body, "", "")
				require.NoError(t, err, acct.Name)
				require.Len(t, upstream.requests, 1, acct.Name)
				require.False(t, gjson.GetBytes(upstream.lastBody, "service_tier").Exists(), "%s should omit default tier %q", acct.Name, tier)
			}
		})

		t.Run("chat_to_responses_preserves_"+tier+"_on_official_api_key", func(t *testing.T) {
			upstream := &httpUpstreamRecorder{resp: newCompletedSSE()}
			svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			body := []byte(`{"model":"gpt-5.4","service_tier":"` + tier + `","messages":[{"role":"user","content":"hi"}],"stream":false}`)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

			_, err := svc.ForwardAsChatCompletions(context.Background(), c, officialAPIKey, body, "", "")
			require.NoError(t, err)
			require.Equal(t, tier, gjson.GetBytes(upstream.lastBody, "service_tier").String())
		})

		t.Run("responses_strips_"+tier+"_on_codex_relays_and_preserves_on_official_api_key", func(t *testing.T) {
			for _, tc := range []struct {
				account *Account
				want    string
			}{
				{fallbackRelay, ""},
				{cprRelay, ""},
				{oauthAccount, ""},
				{officialAPIKey, tier},
			} {
				upstream := &httpUpstreamRecorder{resp: newCompletedSSE()}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream, toolCorrector: NewCodexToolCorrector()}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				body := []byte(`{"model":"gpt-5.4","service_tier":"` + tier + `","input":"hi","stream":false}`)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body))
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

				_, err := svc.Forward(context.Background(), c, tc.account, body)
				require.NoError(t, err, tc.account.Name)
				require.Equal(t, tc.want, gjson.GetBytes(upstream.lastBody, "service_tier").String(), tc.account.Name)
			}
		})
	}

	t.Run("explicit priority and group ForceOpenAIFast remain intact on codex relays", func(t *testing.T) {
		upstream := &httpUpstreamRecorder{resp: newCompletedSSE()}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		body := []byte(`{"model":"gpt-5.4","service_tier":"default","messages":[{"role":"user","content":"hi"}],"stream":false}`)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
		SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
		ctx := context.WithValue(context.Background(), ctxkey.Group, &Group{
			ID: 4, Platform: PlatformOpenAI, Status: StatusActive, Hydrated: true, ForceOpenAIFast: true,
		})

		_, err := svc.ForwardAsChatCompletions(ctx, c, fallbackRelay, body, "", "")
		require.NoError(t, err)
		require.Equal(t, OpenAIFastTierPriority, gjson.GetBytes(upstream.lastBody, "service_tier").String())
	})
}
