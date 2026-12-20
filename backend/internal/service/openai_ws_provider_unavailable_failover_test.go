package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type providerUnavailableTestRepo struct {
	openAIWSIngressCapacityShedRepo
}

func (r *providerUnavailableTestRepo) SetTempUnschedulable(_ context.Context, id int64, until time.Time, reason string) error {
	for i := range r.accounts {
		if r.accounts[i].ID == id {
			u := until
			r.accounts[i].TempUnschedulableUntil = &u
			r.accounts[i].TempUnschedulableReason = reason
		}
	}
	return nil
}

func TestOpenAIWSProviderUnavailableHelpers(t *testing.T) {
	const payload = `{"type":"error","error":{"type":"server_error","code":"no_available_provider","message":"The gateway found no eligible account for this request."}}`

	code, errType, msg := parseOpenAIWSErrorEventFields([]byte(payload))
	require.True(t, isOpenAIWSProviderUnavailableError(code, errType, msg))
	require.Equal(t, http.StatusServiceUnavailable, openAIWSPayloadTransientStatus([]byte(payload)))
	require.Equal(t, http.StatusServiceUnavailable, openAIWSErrorHTTPStatusFromRaw(code, errType))
	require.True(t, openAIStreamErrorEventShouldFailover([]byte(payload), msg))

	const otherErr = `{"type":"error","error":{"type":"server_error","code":"internal_error","message":"boom"}}`
	c2, t2, m2 := parseOpenAIWSErrorEventFields([]byte(otherErr))
	require.False(t, isOpenAIWSProviderUnavailableError(c2, t2, m2))
}

func TestProxyResponsesWebSocketFromClient_ProviderUnavailableFailoverAndTempUnsched(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const unavailableFrame = `{"type":"error","error":{"type":"server_error","code":"no_available_provider","message":"The gateway found no eligible account for this request."}}`

	tests := []struct {
		name               string
		firstClientMessage string
		upstream           []string
		wantFailover       bool
		wantTempUnsched    bool
	}{
		{
			name:               "fresh_turn_buffers_metadata_triggers_temp_unsched_and_fails_over_503",
			firstClientMessage: `{"type":"response.create","model":"gpt-5.1","stream":true}`,
			upstream: []string{
				`{"type":"response.metadata","headers":{"x-request-id":"req_unavail_1"}}`,
				unavailableFrame,
			},
			wantFailover:    true,
			wantTempUnsched: true,
		},
		{
			name:               "turn_with_previous_response_id_does_not_fail_over",
			firstClientMessage: `{"type":"response.create","model":"gpt-5.1","previous_response_id":"resp_bound_1","stream":true}`,
			upstream: []string{
				unavailableFrame,
			},
			wantFailover:    false,
			wantTempUnsched: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := newOpenAIWSV2TestConfig()
			cfg.Security.URLAllowlist.Enabled = false
			cfg.Security.URLAllowlist.AllowInsecureHTTP = true
			cfg.Gateway.OpenAIWS.MaxConnsPerAccount = 1
			cfg.Gateway.OpenAIWS.MinIdlePerAccount = 0
			cfg.Gateway.OpenAIWS.MaxIdlePerAccount = 1
			cfg.Gateway.OpenAIWS.QueueLimitPerConn = 8
			cfg.Gateway.OpenAIWS.DialTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.ReadTimeoutSeconds = 3
			cfg.Gateway.OpenAIWS.WriteTimeoutSeconds = 3

			events := make([][]byte, 0, len(tt.upstream))
			for _, e := range tt.upstream {
				events = append(events, []byte(e))
			}
			pool := newOpenAIWSConnPool(cfg)
			pool.setClientDialerForTest(&openAIWSCaptureDialer{conn: &openAIWSCaptureConn{events: events}})
			account := Account{
				ID: 5499, Name: "openai-ingress-provider-unavailable", Platform: PlatformOpenAI,
				Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1,
				Credentials: map[string]any{
					"api_key":                    "sk-test",
					"pool_mode":                  true,
					"temp_unschedulable_enabled": true,
					"temp_unschedulable_rules": []any{
						map[string]any{
							"error_code":             503,
							"keywords":               []any{"no_available_provider", "no eligible"},
							"scope":                  "account",
							"trigger_count":          1,
							"duration_minutes":       3,
							"trigger_window_minutes": 1,
						},
					},
				},
				Extra: map[string]any{"responses_websockets_v2_enabled": true},
			}
			repo := &providerUnavailableTestRepo{
				openAIWSIngressCapacityShedRepo: openAIWSIngressCapacityShedRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{account}}},
			}
			svc := &OpenAIGatewayService{
				accountRepo: repo, rateLimitService: &RateLimitService{accountRepo: repo},
				httpUpstream: &httpUpstreamRecorder{}, cache: &stubGatewayCache{}, cfg: cfg,
				openaiWSResolver: NewOpenAIWSProtocolResolver(cfg), toolCorrector: NewCodexToolCorrector(),
				openaiWSPool: pool,
			}

			serverErrCh := make(chan error, 1)
			wsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := coderws.Accept(w, r, &coderws.AcceptOptions{CompressionMode: coderws.CompressionContextTakeover})
				if err != nil {
					serverErrCh <- err
					return
				}
				defer func() { _ = conn.CloseNow() }()
				rec := httptest.NewRecorder()
				ginCtx, _ := gin.CreateTestContext(rec)
				req := r.Clone(r.Context())
				req.Header = req.Header.Clone()
				req.Header.Set("User-Agent", "unit-test-agent/1.0")
				ginCtx.Request = req
				readCtx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
				_, firstMessage, readErr := conn.Read(readCtx)
				cancel()
				if readErr != nil {
					serverErrCh <- readErr
					return
				}
				serverErrCh <- svc.ProxyResponsesWebSocketFromClient(r.Context(), ginCtx, conn, &account, "sk-test", firstMessage, nil)
			}))
			defer wsServer.Close()

			dialCtx, cancelDial := context.WithTimeout(context.Background(), 3*time.Second)
			clientConn, _, err := coderws.Dial(dialCtx, "ws"+strings.TrimPrefix(wsServer.URL, "http"), nil)
			cancelDial()
			require.NoError(t, err)
			defer func() { _ = clientConn.CloseNow() }()

			writeCtx, cancelWrite := context.WithTimeout(context.Background(), 3*time.Second)
			require.NoError(t, clientConn.Write(writeCtx, coderws.MessageText, []byte(tt.firstClientMessage)))
			cancelWrite()

			if tt.wantFailover {
				var proxyErr error
				select {
				case proxyErr = <-serverErrCh:
				case <-time.After(5 * time.Second):
					t.Fatal("waiting for ingress websocket provider unavailable failover timed out")
				}
				var failover *UpstreamFailoverError
				require.ErrorAs(t, proxyErr, &failover)
				require.Equal(t, http.StatusServiceUnavailable, failover.StatusCode)

				readCtx, cancelRead := context.WithTimeout(context.Background(), 150*time.Millisecond)
				_, msg, readErr := clientConn.Read(readCtx)
				cancelRead()
				require.Error(t, readErr, "buffered metadata must not be written before failover, got frame: %s", string(msg))
			} else {
				readCtx, cancelRead := context.WithTimeout(context.Background(), 3*time.Second)
				_, msg, readErr := clientConn.Read(readCtx)
				cancelRead()
				require.NoError(t, readErr)
				require.Contains(t, string(msg), "no_available_provider")
				_ = clientConn.CloseNow()
				select {
				case <-serverErrCh:
				case <-time.After(5 * time.Second):
					t.Fatal("waiting for ingress websocket exit timed out")
				}
			}

			if tt.wantTempUnsched {
				require.NotNil(t, repo.accounts[0].TempUnschedulableUntil, "expected temp_unschedulable_until to be set by 503 rule")
			}
		})
	}
}
