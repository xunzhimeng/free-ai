//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const upstreamSessionBlockedBody = `{"error":{"code":"session_blocked_by_cyber_policy","message":"该会话已被网络安全策略屏蔽，请开启新会话 / This session is blocked by cyber-security policy, please start a new session","type":"permission_error"}}`

func TestUpstreamSessionBlockedNeverPenalizesCredential(t *testing.T) {
	for _, accountType := range []string{AccountTypeAPIKey, AccountTypeOAuth} {
		t.Run(accountType, func(t *testing.T) {
			h := newOpenAI403TestHarness(t, 551, 1, 2, 3, 4)
			h.account.Type = accountType
			gateway := &OpenAIGatewayService{rateLimitService: h.svc}
			for i := 0; i < openAI403DisableThreshold+1; i++ {
				require.False(t, h.handle(upstreamSessionBlockedBody))
				require.False(t, gateway.handleOpenAIAccountUpstreamError(
					context.Background(), h.account, http.StatusForbidden, nil, []byte(upstreamSessionBlockedBody), "gpt-6.1-sol",
				))
			}
			h.requireNoAccountPenalty(t)
			require.False(t, gateway.isOpenAIAccountRuntimeBlocked(h.account))

			// Genuine credential-level denials must still receive their first
			// strike, unaffected by the frozen conversation's repeated failures.
			require.True(t, h.handle(`{"error":{"code":"account_deactivated","message":"Account disabled"}}`))
			require.Equal(t, 1, h.counter.increments)
			require.Equal(t, 1, h.repo.tempCalls)
			require.Zero(t, h.repo.setErrorCalls)
		})
	}
}

func TestUpstreamSessionBlockedBypassesCustomAccountPolicies(t *testing.T) {
	for _, credentials := range []map[string]any{
		{"custom_error_codes_enabled": true, "custom_error_codes": []any{float64(http.StatusForbidden)}},
		{
			"temp_unschedulable_enabled": true,
			"temp_unschedulable_rules": []any{map[string]any{
				"error_code": float64(http.StatusForbidden), "keywords": []any{"session"}, "duration_minutes": float64(10),
			}},
		},
	} {
		h := newOpenAI403TestHarness(t, 551, 1)
		h.account.Type = AccountTypeAPIKey
		h.account.Credentials = credentials
		require.Equal(t, ErrorPolicySkipped, h.svc.CheckErrorPolicy(
			context.Background(), h.account, http.StatusForbidden, []byte(upstreamSessionBlockedBody),
		))
		require.False(t, h.handle(upstreamSessionBlockedBody))
		h.requireNoAccountPenalty(t)
	}
}

func TestUpstreamSessionBlockedIsTerminalAndPreservesClientGuidance(t *testing.T) {
	svc := &OpenAIGatewayService{cfg: &config.Config{}}
	account := &Account{ID: 551, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	for _, status := range []int{http.StatusForbidden, http.StatusBadGateway} {
		require.False(t, svc.shouldFailoverOpenAIUpstreamResponse(account, status, "", []byte(upstreamSessionBlockedBody)))
		c, rec := newOpenAIUpstreamErrorTestContext(t)
		_, err := svc.handleErrorResponse(context.Background(), newOpenAIUpstreamErrorResponse(status, upstreamSessionBlockedBody), c, account, nil)
		require.Error(t, err)
		var failover *UpstreamFailoverError
		require.False(t, errors.As(err, &failover))
		require.Equal(t, status, rec.Code)
		require.Equal(t, "session_blocked_by_cyber_policy", gjson.Get(rec.Body.String(), "error.code").String())
		require.Contains(t, gjson.Get(rec.Body.String(), "error.message").String(), "开启新会话")
		require.True(t, IsResponseCommitted(c))
		require.Nil(t, GetOpsCyberPolicy(c), "an already blocked session is not a new local cyber violation")

		compatCtx, _ := newOpenAIUpstreamErrorTestContext(t)
		called := false
		_, err = svc.handleCompatErrorResponse(newOpenAIUpstreamErrorResponse(status, upstreamSessionBlockedBody), compatCtx, account,
			func(_ *gin.Context, code int, errorType, message string) {
				called = true
				require.Equal(t, status, code)
				require.Equal(t, "permission_error", errorType)
				require.Contains(t, message, "开启新会话")
			})
		require.Error(t, err)
		require.False(t, errors.As(err, &failover))
		require.True(t, called)
		require.True(t, IsResponseCommitted(compatCtx))
		require.Nil(t, GetOpsCyberPolicy(compatCtx))
	}
}

func TestOAuthPassthroughSessionBlockedNeverEntersAffinityRetry(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, rec := newOpenAIUpstreamErrorTestContext(t)
	upstream := &httpUpstreamRecorder{resp: newOpenAIUpstreamErrorResponse(http.StatusBadGateway, upstreamSessionBlockedBody)}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
	account := &Account{
		ID: 551, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"access_token": "fixture-access", "chatgpt_account_id": "fixture-account"},
		Extra:       map[string]any{"openai_passthrough": true},
	}
	require.False(t, shouldFailoverOpenAIPassthroughResponse(account, 502, []byte(upstreamSessionBlockedBody)))
	_, err := svc.Forward(context.Background(), c, account, []byte(`{"model":"gpt-5.1","input":"synthetic","stream":false}`))
	require.Error(t, err)
	var failover *UpstreamFailoverError
	require.False(t, errors.As(err, &failover))
	require.Equal(t, http.StatusBadGateway, rec.Code)
	require.True(t, IsResponseCommitted(c))
	require.Len(t, upstream.requests, 1)
}

func TestUpstreamSessionBlockedRequiresExactErrorCode(t *testing.T) {
	for _, body := range []string{
		`{"error":{"code":"cyber_policy","message":"blocked"}}`,
		`{"error":{"code":"account_deactivated","message":"session_blocked_by_cyber_policy"}}`,
		`{"error":{"code":"permission_error","message":"session blocked"},"input":{"error":{"code":"session_blocked_by_cyber_policy"}}}`,
		`{"error":{"code":"permission_error","message":"session_account_auth_failed"}}`,
	} {
		require.False(t, isOpenAIUpstreamSessionBlocked([]byte(body)))
	}
}

func TestUpstreamSessionAuthIsolationCodesAcrossHTTPPassthroughAndWS(t *testing.T) {
	cases := []struct {
		name            string
		status          int
		code            string
		errType         string
		message         string
		retryAfter      string
		wantWSCloseCode int
	}{
		{
			name:            "cyber_policy",
			status:          http.StatusForbidden,
			code:            "session_blocked_by_cyber_policy",
			errType:         "permission_error",
			message:         "This session is blocked by cyber-security policy",
			wantWSCloseCode: 1008,
		},
		{
			name:            "session_account_auth_failed",
			status:          http.StatusBadRequest,
			code:            "session_account_auth_failed",
			errType:         "invalid_request_error",
			message:         "Bound upstream account authentication failed; start a new session",
			wantWSCloseCode: 1008,
		},
		{
			name:            "upstream_account_auth_failed",
			status:          http.StatusBadGateway,
			code:            "upstream_account_auth_failed",
			errType:         "upstream_error",
			message:         "Upstream sub-account authentication failed",
			wantWSCloseCode: 1008,
		},
		{
			name:            "session_account_auth_refreshing",
			status:          http.StatusServiceUnavailable,
			code:            "session_account_auth_refreshing",
			errType:         "server_error",
			message:         "Bound upstream account credentials are refreshing, retry shortly",
			retryAfter:      "2",
			wantWSCloseCode: 1013,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"error":{"type":"` + tc.errType + `","code":"` + tc.code + `","message":"` + tc.message + `"}}`
			wsErrorJSON := []byte(`{"type":"error","error":{"type":"` + tc.errType + `","code":"` + tc.code + `","message":"` + tc.message + `"}}`)
			wsFailedJSON := []byte(`{"type":"response.failed","response":{"error":{"type":"` + tc.errType + `","code":"` + tc.code + `","message":"` + tc.message + `"}}}`)

			require.True(t, isOpenAIUpstreamSessionBlocked([]byte(body)))
			require.True(t, isOpenAIUpstreamSessionBlocked(wsErrorJSON))
			require.True(t, isOpenAIUpstreamSessionBlocked(wsFailedJSON))

			h := newOpenAI403TestHarness(t, 552, 1, 2, 3)
			h.account.Type = AccountTypeAPIKey
			gateway := &OpenAIGatewayService{cfg: &config.Config{}, rateLimitService: h.svc}

			// Never penalize account, never failover on HTTP / passthrough / SSE / WS.
			require.False(t, gateway.shouldFailoverOpenAIUpstreamResponse(h.account, tc.status, tc.message, []byte(body)))
			require.False(t, shouldFailoverOpenAIPassthroughResponse(h.account, tc.status, []byte(body)))
			require.False(t, openAIStreamFailedEventShouldFailover(wsFailedJSON, tc.message))
			require.False(t, openAIStreamErrorEventShouldFailover(wsErrorJSON, tc.message))
			require.False(t, gateway.handleOpenAIAccountUpstreamError(context.Background(), h.account, tc.status, nil, []byte(body), "gpt-5.4"))
			require.Zero(t, openAIWSPayloadTransientStatus(wsErrorJSON))
			require.Zero(t, openAIWSPayloadTransientStatus(wsFailedJSON))
			require.False(t, gateway.handleOpenAIWSErrorEventTransientFailure(context.Background(), h.account, "gpt-5.4", nil, wsErrorJSON))
			require.False(t, gateway.handleOpenAIWSFailureAccountSideEffects(context.Background(), h.account, "gpt-5.4", nil, wsFailedJSON))
			gateway.handleOpenAIWSDialTransientFailure(context.Background(), h.account, "gpt-5.4", &openAIWSDialError{
				StatusCode:   tc.status,
				ResponseBody: []byte(body),
				Err:          errors.New("dial failed"),
			})
			h.requireNoAccountPenalty(t)
			require.False(t, gateway.isOpenAIAccountRuntimeBlocked(h.account))

			// Passthrough HTTP must preserve original status, error.code, message, and Retry-After.
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			resp := newOpenAIUpstreamErrorResponse(tc.status, body)
			if tc.retryAfter != "" {
				resp.Header.Set("Retry-After", tc.retryAfter)
			}
			err := gateway.handleErrorResponsePassthrough(context.Background(), resp, c, h.account, nil, []byte(body))
			require.Error(t, err)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover))
			require.Equal(t, tc.status, rec.Code)
			require.Equal(t, tc.code, gjson.Get(rec.Body.String(), "error.code").String())
			require.Equal(t, tc.message, gjson.Get(rec.Body.String(), "error.message").String())
			require.Equal(t, tc.retryAfter, rec.Header().Get("Retry-After"))
			h.requireNoAccountPenalty(t)

			// WS dial failure must map to terminal OpenAIWSClientCloseError (never generic retry/failover).
			dialErr := &openAIWSDialError{
				StatusCode:   tc.status,
				ResponseBody: []byte(body),
				Err:          errors.New("dial failed"),
			}
			require.False(t, canFallbackOpenAIWSSSEHandshake(context.Background(), c, dialErr), "session-blocked WS handshake must not fall back to HTTP SSE")
			mapped := gateway.mapOpenAIWSPassthroughDialError(dialErr, tc.status, nil)
			var closeErr *OpenAIWSClientCloseError
			require.ErrorAs(t, mapped, &closeErr)
			require.Equal(t, tc.wantWSCloseCode, int(closeErr.StatusCode()))
			require.ErrorIs(t, mapped, errOpenAIUpstreamSessionBlocked)

			// Prewarm session-blocked error must be terminal (not wrapOpenAIWSFallback) and skip scheduler penalty.
			prewarmErr := &openAIWSSessionBlockedError{payload: wsErrorJSON, message: tc.message}
			var wsFallbackErr *openAIWSFallbackError
			require.False(t, errors.As(prewarmErr, &wsFallbackErr))
			require.ErrorIs(t, prewarmErr, errOpenAIUpstreamSessionBlocked)
			require.False(t, gateway.ReportOpenAIAccountScheduleResult(h.account, "gpt-5.4", false, nil, prewarmErr))
			require.False(t, gateway.ReportOpenAIAccountScheduleResult(h.account, "gpt-5.4", false, nil, mapped))

			// WS error payload without explicit status falls back to semantic HTTP status.
			require.Equal(t, tc.status, openAIUpstreamSessionBlockedStatus(wsErrorJSON, 0))
			require.Equal(t, tc.status, openAIWSErrorHTTPStatusFromRaw(tc.code, ""))

			// Compat /v1/chat/completions preserves status, error.code, message, Retry-After, and sentinel.
			chatCtx, chatRec := newOpenAIUpstreamErrorTestContext(t)
			chatResp := newOpenAIUpstreamErrorResponse(tc.status, body)
			if tc.retryAfter != "" {
				chatResp.Header.Set("Retry-After", tc.retryAfter)
			}
			_, chatErr := gateway.handleChatCompletionsErrorResponse(chatResp, chatCtx, h.account, "gpt-5.4")
			require.ErrorIs(t, chatErr, errOpenAIUpstreamSessionBlocked)
			require.True(t, IsOpenAIUpstreamSessionBlockedError(chatErr))
			require.Equal(t, tc.status, chatRec.Code)
			require.Equal(t, tc.code, gjson.Get(chatRec.Body.String(), "error.code").String())
			require.Equal(t, tc.message, gjson.Get(chatRec.Body.String(), "error.message").String())
			require.Equal(t, tc.retryAfter, chatRec.Header().Get("Retry-After"))
			require.False(t, gateway.ReportOpenAIAccountScheduleResult(h.account, "gpt-5.4", false, nil, chatErr))
			require.False(t, gateway.ObserveOpenAIAccountHealthFailure(context.Background(), h.account, chatErr))

			// Compat /v1/chat/completions with already-started SSE stream also preserves error.code.
			chatStreamCtx, chatStreamRec := newOpenAIUpstreamErrorTestContext(t)
			chatStreamCtx.Writer.Header().Set("Content-Type", "text/event-stream")
			chatStreamCtx.Writer.WriteHeader(http.StatusOK)
			_, chatStreamErr := gateway.handleChatCompletionsErrorResponse(newOpenAIUpstreamErrorResponse(tc.status, body), chatStreamCtx, h.account, "gpt-5.4")
			require.ErrorIs(t, chatStreamErr, errOpenAIUpstreamSessionBlocked)
			require.Contains(t, chatStreamRec.Body.String(), `"code":"`+tc.code+`"`)

			// WS->HTTP bridge error event preserves error.code when source body is supplied.
			bridgeEvent := buildOpenAIWSHTTPBridgeErrorEvent(tc.status, tc.message, []byte(body))
			require.Equal(t, tc.code, gjson.GetBytes(bridgeEvent, "error.code").String())

			// WS handshake session-blocked HTTP helper writes status, code, and Retry-After cleanly,
			// including when given a response.failed envelope.
			wsHTTP, wsHTTPRec := newOpenAIUpstreamErrorTestContext(t)
			wsHeaders := http.Header{}
			if tc.retryAfter != "" {
				wsHeaders.Set("Retry-After", tc.retryAfter)
			}
			_, wsHTTPErr := gateway.writeOpenAIUpstreamSessionBlockedHTTPResponse(wsHTTP, tc.status, wsHeaders, []byte(body))
			require.ErrorIs(t, wsHTTPErr, errOpenAIUpstreamSessionBlocked)
			require.Equal(t, tc.status, wsHTTPRec.Code)
			require.Equal(t, tc.code, gjson.Get(wsHTTPRec.Body.String(), "error.code").String())
			require.Equal(t, tc.retryAfter, wsHTTPRec.Header().Get("Retry-After"))
			require.True(t, IsResponseCommitted(wsHTTP))

			wsFailedHTTP, wsFailedHTTPRec := newOpenAIUpstreamErrorTestContext(t)
			_, wsFailedErr := gateway.writeOpenAIUpstreamSessionBlockedHTTPResponse(wsFailedHTTP, 0, wsHeaders, wsFailedJSON)
			require.ErrorIs(t, wsFailedErr, errOpenAIUpstreamSessionBlocked)
			require.Equal(t, tc.status, wsFailedHTTPRec.Code)
			require.Equal(t, tc.code, gjson.Get(wsFailedHTTPRec.Body.String(), "error.code").String())
			require.Equal(t, tc.message, gjson.Get(wsFailedHTTPRec.Body.String(), "error.message").String())
		})
	}
}

type sessionBlockedWSTestDialer struct {
	conn    openAIWSClientConn
	status  int
	headers http.Header
	body    []byte
	err     error
	calls   atomic.Int32
}

func (d *sessionBlockedWSTestDialer) Dial(context.Context, string, http.Header, string) (openAIWSClientConn, int, http.Header, error) {
	d.calls.Add(1)
	if d.err != nil {
		return nil, d.status, cloneHeader(d.headers), &openAIWSHandshakeError{
			Body: append([]byte(nil), d.body...),
			Err:  d.err,
		}
	}
	return d.conn, http.StatusSwitchingProtocols, cloneHeader(d.headers), nil
}

func TestForwardOpenAIWSV2_SessionBlockedHandshakeAndPrewarmNoRetryNoFallback(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("handshake_session_blocked_never_retries_or_falls_back_to_http", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			status     int
			code       string
			errType    string
			retryAfter string
		}{
			{
				name:       "503_refreshing_with_retry_after",
				status:     http.StatusServiceUnavailable,
				code:       "session_account_auth_refreshing",
				errType:    "server_error",
				retryAfter: "2",
			},
			{
				name:    "502_upstream_account_auth_failed",
				status:  http.StatusBadGateway,
				code:    "upstream_account_auth_failed",
				errType: "upstream_error",
			},
			{
				name:    "400_session_account_auth_failed",
				status:  http.StatusBadRequest,
				code:    "session_account_auth_failed",
				errType: "invalid_request_error",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cfg := newOpenAIWSV2TestConfig()
				cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
				cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
				headers := http.Header{}
				if tc.retryAfter != "" {
					headers.Set("Retry-After", tc.retryAfter)
				}
				body := []byte(`{"error":{"type":"` + tc.errType + `","code":"` + tc.code + `","message":"session blocked handshake"}}`)
				dialer := &sessionBlockedWSTestDialer{
					status:  tc.status,
					headers: headers,
					body:    body,
					err:     errors.New("ws handshake rejected"),
				}
				pool := newOpenAIWSConnPool(cfg)
				pool.setClientDialerForTest(dialer)
				t.Cleanup(pool.Close)

				httpUpstream := &httpUpstreamRecorder{}
				svc := &OpenAIGatewayService{
					cfg:              cfg,
					httpUpstream:     httpUpstream,
					cache:            &stubGatewayCache{},
					openaiWSResolver: NewOpenAIWSProtocolResolver(cfg),
					toolCorrector:    NewCodexToolCorrector(),
					openaiWSPool:     pool,
				}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

				_, err := svc.Forward(context.Background(), c, wsSSETestAccount(), []byte(wsSSETestRequest))
				require.ErrorIs(t, err, errOpenAIUpstreamSessionBlocked)
				var wsFallbackErr *openAIWSFallbackError
				require.False(t, errors.As(err, &wsFallbackErr), "must not wrap as fallback error")
				var failoverErr *UpstreamFailoverError
				require.False(t, errors.As(err, &failoverErr), "must not wrap as failover error")
				require.EqualValues(t, 1, dialer.calls.Load(), "must not retry WS handshake")
				require.Empty(t, httpUpstream.requests, "must not fall back to HTTP")
				require.Equal(t, tc.status, rec.Code)
				require.Equal(t, tc.code, gjson.Get(rec.Body.String(), "error.code").String())
				require.Equal(t, tc.retryAfter, rec.Header().Get("Retry-After"))
				require.True(t, IsResponseCommitted(c))
			})
		}
	})

	t.Run("prewarm_session_blocked_error_and_failed_frames_are_terminal", func(t *testing.T) {
		for _, tc := range []struct {
			name       string
			frame      []byte
			wantStatus int
			wantCode   string
		}{
			{
				name:       "error_frame_refreshing",
				frame:      []byte(`{"type":"error","error":{"type":"server_error","code":"session_account_auth_refreshing","message":"refreshing"}}`),
				wantStatus: http.StatusServiceUnavailable,
				wantCode:   "session_account_auth_refreshing",
			},
			{
				name:       "response_failed_frame_auth_failed",
				frame:      []byte(`{"type":"response.failed","response":{"error":{"type":"invalid_request_error","code":"session_account_auth_failed","message":"bound auth failed"}}}`),
				wantStatus: http.StatusBadRequest,
				wantCode:   "session_account_auth_failed",
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cfg := newOpenAIWSV2TestConfig()
				cfg.Gateway.OpenAIWS.PrewarmGenerateEnabled = true
				cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
				cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
				captureConn := &openAIWSCaptureConn{events: [][]byte{tc.frame}}
				headers := http.Header{}
				if tc.wantStatus == http.StatusServiceUnavailable {
					headers.Set("Retry-After", "3")
				}
				dialer := &sessionBlockedWSTestDialer{conn: captureConn, headers: headers}
				pool := newOpenAIWSConnPool(cfg)
				pool.setClientDialerForTest(dialer)
				t.Cleanup(pool.Close)

				httpUpstream := &httpUpstreamRecorder{}
				svc := &OpenAIGatewayService{
					cfg:              cfg,
					httpUpstream:     httpUpstream,
					cache:            &stubGatewayCache{},
					openaiWSResolver: NewOpenAIWSProtocolResolver(cfg),
					toolCorrector:    NewCodexToolCorrector(),
					openaiWSPool:     pool,
				}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)

				_, err := svc.Forward(context.Background(), c, wsSSETestAccount(), []byte(wsSSETestRequest))
				require.ErrorIs(t, err, errOpenAIUpstreamSessionBlocked)
				var wsFallbackErr *openAIWSFallbackError
				require.False(t, errors.As(err, &wsFallbackErr))
				require.EqualValues(t, 1, dialer.calls.Load(), "prewarm session-blocked must not reconnect or retry")
				require.Empty(t, httpUpstream.requests, "prewarm session-blocked must not fall back to HTTP")
				require.Equal(t, tc.wantStatus, rec.Code)
				require.Equal(t, tc.wantCode, gjson.Get(rec.Body.String(), "error.code").String())
				if tc.wantStatus == http.StatusServiceUnavailable {
					require.Equal(t, "3", rec.Header().Get("Retry-After"))
				}
				require.True(t, IsResponseCommitted(c))
			})
		}
	})
}
