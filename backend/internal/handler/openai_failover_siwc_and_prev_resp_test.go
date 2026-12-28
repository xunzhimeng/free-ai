//go:build unit

package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type scriptedOpenAIUpstream struct {
	service.HTTPUpstream
	mu      sync.Mutex
	calls   []int64
	bodies  [][]byte
	handler func(req *http.Request, accountID int64, callIndex int, body []byte) (*http.Response, error)
}

func (u *scriptedOpenAIUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	u.mu.Lock()
	idx := len(u.calls)
	u.calls = append(u.calls, accountID)
	u.bodies = append(u.bodies, append([]byte(nil), body...))
	u.mu.Unlock()
	return u.handler(req, accountID, idx, body)
}

func (u *scriptedOpenAIUpstream) snapshot() ([]int64, [][]byte) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]int64(nil), u.calls...), append([][]byte(nil), u.bodies...)
}

func postTestResponses(t *testing.T, h *OpenAIGatewayHandler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("session-id", "test-session-fixed")
	groupID := int64(3131)
	c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{
		ID:               77,
		UserID:           100,
		GroupID:          &groupID,
		AllowLongContext: true,
		Group: &service.Group{
			ID:       groupID,
			Platform: service.PlatformOpenAI,
			Status:   service.StatusActive,
			Hydrated: true,
		},
		User: &service.User{ID: 100},
	})
	c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 100, Concurrency: 0})
	h.Responses(c)
	return rec
}

func TestOpenAIResponses_PassthroughSIWCFailoverToSecondAccountWithoutDisablingFirst(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const (
		siwcUnsupportedBody = `{"error":{"message":"User subscription sharing currently supports only text, image, and file messages. Remove unsupported input items or use an API key instead.","type":"invalid_request_error","param":"input","code":"subscription_sharing_unsupported_capability"}}`
		siwcUsageLimitBody  = `{"error":{"message":"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the user to try again after their usage limit resets or use an API key instead.","type":"invalid_request_error","param":null,"code":"subscription_sharing_usage_limit_exceeded"}}`
	)

	makeRelayAccounts := func() []service.Account {
		return []service.Account{
			{
				ID: 39, Name: "crs-plus", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 1,
				Credentials: map[string]any{"api_key": "sk-crs-1"},
				Extra: map[string]any{
					"openai_passthrough":                   true,
					"openai_responses_supported":           true,
					service.OpenAIOAuthRelayFastBillingKey: true,
				},
			},
			{
				ID: 40, Name: "crs-plus-2", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 10,
				Credentials: map[string]any{"api_key": "sk-crs-2"},
				Extra: map[string]any{
					"openai_passthrough":                   true,
					"openai_responses_supported":           true,
					service.OpenAIOAuthRelayFastBillingKey: true,
				},
			},
		}
	}

	for _, tc := range []struct {
		name              string
		firstStatus       int
		firstContentType  string
		firstBody         string
		stream            bool
		wantExhaustedCode string
		wantExhaustedStat int
	}{
		{
			name:              "http400_unsupported_capability",
			firstStatus:       http.StatusBadRequest,
			firstContentType:  "application/json",
			firstBody:         siwcUnsupportedBody,
			stream:            false,
			wantExhaustedCode: "subscription_sharing_unsupported_capability",
			wantExhaustedStat: http.StatusBadRequest,
		},
		{
			name:              "http400_usage_limit_exceeded",
			firstStatus:       http.StatusBadRequest,
			firstContentType:  "application/json",
			firstBody:         siwcUsageLimitBody,
			stream:            false,
			wantExhaustedCode: "subscription_sharing_usage_limit_exceeded",
			wantExhaustedStat: http.StatusTooManyRequests,
		},
		{
			name:              "sse_pre_output_unsupported_capability",
			firstStatus:       http.StatusOK,
			firstContentType:  "text/event-stream",
			firstBody:         "event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_fail\",\"status\":\"failed\",\"error\":" + gjson.Get(siwcUnsupportedBody, "error").Raw + "}}\n\n",
			stream:            true,
			wantExhaustedCode: "subscription_sharing_unsupported_capability",
			wantExhaustedStat: http.StatusBadRequest,
		},
		{
			name:              "sse_pre_output_usage_limit_exceeded",
			firstStatus:       http.StatusOK,
			firstContentType:  "text/event-stream",
			firstBody:         "event: response.failed\ndata: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_fail\",\"status\":\"failed\",\"error\":" + gjson.Get(siwcUsageLimitBody, "error").Raw + "}}\n\n",
			stream:            true,
			wantExhaustedCode: "subscription_sharing_usage_limit_exceeded",
			wantExhaustedStat: http.StatusTooManyRequests,
		},
	} {
		t.Run(tc.name+"/fails_over_to_second_account_without_disabling_first", func(t *testing.T) {
			accounts := makeRelayAccounts()
			upstream := &scriptedOpenAIUpstream{
				handler: func(_ *http.Request, accountID int64, _ int, _ []byte) (*http.Response, error) {
					if accountID == 39 {
						return &http.Response{
							StatusCode: tc.firstStatus,
							Header:     http.Header{"Content-Type": []string{tc.firstContentType}},
							Body:       io.NopCloser(strings.NewReader(tc.firstBody)),
						}, nil
					}
					if tc.stream {
						return &http.Response{
							StatusCode: http.StatusOK,
							Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
							Body:       io.NopCloser(strings.NewReader("event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_ok_40\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-6.3-astra\",\"output\":[],\"usage\":{\"input_tokens\":3,\"output_tokens\":2}}}\n\n")),
						}, nil
					}
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"id":"resp_ok_40","object":"response","status":"completed","model":"gpt-6.3-astra","output":[],"usage":{"input_tokens":3,"output_tokens":2}}`)),
					}, nil
				},
			}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)
			reqBody, _ := json.Marshal(map[string]any{
				"model":  "gpt-6.3-astra",
				"input":  []map[string]any{{"type": "message", "role": "user", "content": "hi"}},
				"stream": tc.stream,
			})
			rec := postTestResponses(t, h, string(reqBody))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			calls, _ := upstream.snapshot()
			require.Equal(t, []int64{39, 40}, calls)
			require.Equal(t, service.StatusActive, accounts[0].Status)
			require.True(t, accounts[0].Schedulable)
		})

		t.Run(tc.name+"/exhausted_returns_typed_siwc_client_status", func(t *testing.T) {
			accounts := makeRelayAccounts()
			upstream := &scriptedOpenAIUpstream{
				handler: func(_ *http.Request, _ int64, _ int, _ []byte) (*http.Response, error) {
					return &http.Response{
						StatusCode: tc.firstStatus,
						Header:     http.Header{"Content-Type": []string{tc.firstContentType}},
						Body:       io.NopCloser(strings.NewReader(tc.firstBody)),
					}, nil
				},
			}
			h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)
			reqBody, _ := json.Marshal(map[string]any{
				"model":  "gpt-6.3-astra",
				"input":  []map[string]any{{"type": "message", "role": "user", "content": "hi"}},
				"stream": tc.stream,
			})
			rec := postTestResponses(t, h, string(reqBody))
			require.Equal(t, tc.wantExhaustedStat, rec.Code, rec.Body.String())
			require.Equal(t, tc.wantExhaustedCode, gjson.GetBytes(rec.Body.Bytes(), "error.code").String())
			calls, _ := upstream.snapshot()
			require.Equal(t, []int64{39, 40}, calls)
		})
	}
}

func TestOpenAIResponses_APIKeyPreviousResponseIDNeverLeaksAcrossAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeAccounts := func(poolMode bool) []service.Account {
		credsA := map[string]any{"api_key": "sk-crs"}
		if poolMode {
			credsA["pool_mode"] = true
			credsA["pool_mode_retry_count"] = 1
		}
		return []service.Account{
			{
				ID: 39, Name: "crs-plus", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 1,
				Credentials: credsA,
				Extra: map[string]any{
					"openai_passthrough":         true,
					"openai_responses_supported": true,
				},
			},
			{
				ID: 35, Name: "fallback-us-xigong", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
				Status: service.StatusActive, Schedulable: true, Concurrency: 10, Priority: 25,
				Credentials: map[string]any{"api_key": "sk-fallback"},
				Extra:       map[string]any{"openai_responses_supported": true},
			},
		}
	}

	t.Run("cross_account_failover_after_owner_502_never_sends_foreign_previous_response_id_to_fallback", func(t *testing.T) {
		accounts := makeAccounts(false)
		turn2Failed := false
		upstream := &scriptedOpenAIUpstream{
			handler: func(_ *http.Request, accountID int64, _ int, body []byte) (*http.Response, error) {
				prev := gjson.GetBytes(body, "previous_response_id").String()
				if prev == "" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"id":"resp_owned_by_39","object":"response","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":4,"output_tokens":2}}`)),
					}, nil
				}
				require.Equal(t, int64(39), accountID, "foreign previous_response_id must never be forwarded to fallback account 35")
				turn2Failed = true
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"type":"upstream_error","message":"Bad gateway"}}`)),
				}, nil
			},
		}
		h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)

		// Turn 1 binds resp_owned_by_39 -> account 39.
		rec1 := postTestResponses(t, h, `{"model":"gpt-5.1","input":"hello","stream":false}`)
		require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())

		// Turn 2 sends previous_response_id: account 39 returns 502.
		// Must NOT forward to fallback account 35 and must preserve retryable 502 (not permanent 409/400).
		rec2 := postTestResponses(t, h, `{"model":"gpt-5.1","previous_response_id":"resp_owned_by_39","input":"continue","stream":false}`)
		require.True(t, turn2Failed)
		require.Equal(t, http.StatusBadGateway, rec2.Code, rec2.Body.String())
		calls, _ := upstream.snapshot()
		require.Equal(t, []int64{39, 39}, calls, "fallback account 35 must never be called with account 39's previous_response_id")
	})

	t.Run("same_account_retry_preserves_previous_response_id_and_succeeds", func(t *testing.T) {
		accounts := makeAccounts(true)
		turn2Attempts := 0
		upstream := &scriptedOpenAIUpstream{
			handler: func(_ *http.Request, accountID int64, _ int, body []byte) (*http.Response, error) {
				require.Equal(t, int64(39), accountID)
				prev := gjson.GetBytes(body, "previous_response_id").String()
				if prev == "" {
					return &http.Response{
						StatusCode: http.StatusOK,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(strings.NewReader(`{"id":"resp_pool_39","object":"response","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":4,"output_tokens":2}}`)),
					}, nil
				}
				require.Equal(t, "resp_pool_39", prev)
				turn2Attempts++
				if turn2Attempts == 1 {
					return &http.Response{
						StatusCode: http.StatusTooManyRequests,
						Header:     http.Header{"Content-Type": []string{"application/json"}},
						Body:       io.NopCloser(bytes.NewBufferString(`{"error":{"type":"rate_limit_error","message":"temporary rate limit"}}`)),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"id":"resp_pool_39_turn2","object":"response","status":"completed","model":"gpt-5.1","output":[],"usage":{"input_tokens":5,"output_tokens":3}}`)),
				}, nil
			},
		}
		h := newOpenAIResponsesFailoverTestHandler(t, upstream, accounts...)

		rec1 := postTestResponses(t, h, `{"model":"gpt-5.1","input":"hello","stream":false}`)
		require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())

		rec2 := postTestResponses(t, h, `{"model":"gpt-5.1","previous_response_id":"resp_pool_39","input":"continue","stream":false}`)
		require.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())
		require.Equal(t, 2, turn2Attempts)
		calls, bodies := upstream.snapshot()
		require.Equal(t, []int64{39, 39, 39}, calls)
		require.Equal(t, "resp_pool_39", gjson.GetBytes(bodies[1], "previous_response_id").String())
		require.Equal(t, "resp_pool_39", gjson.GetBytes(bodies[2], "previous_response_id").String())
	})
}
