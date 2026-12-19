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

func TestProxyResponsesWebSocketFromClient_BuffersLeadingMetadataBeforeQuotaFailover(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const quotaErrFrame = `{"type":"error","status":429,"error":{"type":"usage_limit_reached","code":"usage_limit_reached","message":"No eligible gateway account has quota for this request."}}`
	const completedFrame = `{"type":"response.completed","response":{"id":"resp_meta_ok","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`

	tests := []struct {
		name         string
		upstream     []string
		wantFailover bool
		wantFrames   []string
	}{
		{
			name: "response_metadata_then_quota_error_fails_over",
			upstream: []string{
				`{"type":"response.metadata","headers":{"x-request-id":"req_meta_1"}}`,
				quotaErrFrame,
			},
			wantFailover: true,
		},
		{
			name: "mixed_control_metadata_then_quota_error_fails_over",
			upstream: []string{
				`{"type":"codex.rate_limits","rate_limits":{"primary":{"used_percent":1}}}`,
				`{"type":"codex.response.metadata","headers":{"x-codex-turn-state":"ts_1"}}`,
				`{"type":"response.metadata","headers":{"x-request-id":"req_meta_2"}}`,
				quotaErrFrame,
			},
			wantFailover: true,
		},
		{
			name: "response_metadata_then_completed_preserves_order",
			upstream: []string{
				`{"type":"response.metadata","headers":{"x-request-id":"req_meta_3"}}`,
				completedFrame,
			},
			wantFailover: false,
			wantFrames: []string{
				`{"type":"response.metadata","headers":{"x-request-id":"req_meta_3"}}`,
				completedFrame,
			},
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
				ID: 5412, Name: "openai-ingress-metadata-failover", Platform: PlatformOpenAI,
				Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1,
				Credentials: map[string]any{"api_key": "sk-test"},
				Extra:       map[string]any{"responses_websockets_v2_enabled": true},
			}
			repo := &openAIWSIngressCapacityShedRepo{stubOpenAIAccountRepo: stubOpenAIAccountRepo{accounts: []Account{account}}}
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
			require.NoError(t, clientConn.Write(writeCtx, coderws.MessageText, []byte(`{"type":"response.create","model":"gpt-5.1","stream":true}`)))
			cancelWrite()

			if tt.wantFailover {
				var proxyErr error
				select {
				case proxyErr = <-serverErrCh:
				case <-time.After(5 * time.Second):
					t.Fatal("waiting for ingress websocket failover error timed out")
				}
				var failover *UpstreamFailoverError
				require.ErrorAs(t, proxyErr, &failover)
				require.Equal(t, http.StatusTooManyRequests, failover.StatusCode)

				readCtx, cancelRead := context.WithTimeout(context.Background(), 150*time.Millisecond)
				_, msg, readErr := clientConn.Read(readCtx)
				cancelRead()
				require.Error(t, readErr, "buffered metadata must not be written before failover, got frame: %s", string(msg))
				return
			}

			var frames []string
			for len(frames) < len(tt.wantFrames) {
				readCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_, message, readErr := clientConn.Read(readCtx)
				cancel()
				require.NoError(t, readErr)
				frames = append(frames, string(message))
			}
			require.Equal(t, tt.wantFrames, frames)
			_ = clientConn.CloseNow()
			select {
			case proxyErr := <-serverErrCh:
				require.NoError(t, proxyErr)
			case <-time.After(5 * time.Second):
				t.Fatal("waiting for ingress websocket shutdown timed out")
			}
		})
	}
}
