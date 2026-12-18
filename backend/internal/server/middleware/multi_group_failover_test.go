//go:build unit

package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type failoverTestKeyRepo struct {
	service.APIKeyRepository
	keys map[string]*service.APIKey
}

func (r failoverTestKeyRepo) GetByKeyForAuth(_ context.Context, key string) (*service.APIKey, error) {
	if k := r.keys[key]; k != nil {
		cp := *k
		if k.User != nil {
			u := *k.User
			cp.User = &u
		}
		return &cp, nil
	}
	return nil, service.ErrAPIKeyNotFound
}

func (r failoverTestKeyRepo) UpdateLastUsed(context.Context, int64, time.Time) error { return nil }

func setupMultiGroupFailoverServer(
	t *testing.T,
	groupIDs []int64,
	handlerFn func(c *gin.Context, groupID int64, body []byte),
) (http.Handler, *service.APIKeyService) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	groups := map[int64]*service.Group{
		1: {ID: 1, Name: "primary-expensive", Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.075},
		2: {ID: 2, Name: "backup-cheaper", Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.055},
		3: {ID: 3, Name: "backup-third", Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.100},
	}
	primary := groupIDs[0]
	apiKey := &service.APIKey{
		ID:       77,
		UserID:   8,
		Key:      "sk-ordered-failover",
		Status:   service.StatusActive,
		GroupID:  &primary,
		GroupIDs: groupIDs,
		Group:    groups[primary],
		User:     &service.User{ID: 8, Status: service.StatusActive, Balance: 100},
	}
	repo := failoverTestKeyRepo{keys: map[string]*service.APIKey{apiKey.Key: apiKey}}
	svc := service.NewAPIKeyService(repo, nil, creditFallbackGroups{groups: groups}, nil, nil, nil, cfg)
	svc.SetGroupRouter(&balanceGroupRouter{available: true})

	r := gin.New()
	r.POST("/v1/responses", gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)), func(c *gin.Context) {
		k, ok := GetAPIKeyFromContext(c)
		require.True(t, ok)
		require.NotNil(t, k.GroupID)
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		handlerFn(c, *k.GroupID, body)
	})
	return MultiGroupFailoverHandler(r), svc
}

func TestMultiGroupFailover_OrderedInRequestFailoverAndCooldown(t *testing.T) {
	var attempts []int64
	var receivedBodies []string
	h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2, 3}, func(c *gin.Context, groupID int64, body []byte) {
		attempts = append(attempts, groupID)
		receivedBodies = append(receivedBodies, string(body))
		if groupID == 1 {
			service.SetOpsUpstreamError(c, http.StatusTooManyRequests, "usage_limit_reached", "")
			c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"message": "upstream 429"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"served_by": groupID})
	})

	// Request 1: hits group 1 -> fails with upstream 429 -> seamlessly retries group 2 in the same HTTP request!
	req1 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hello"}`))
	req1.Header.Set("Authorization", "Bearer sk-ordered-failover")
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, req1)

	require.Equal(t, http.StatusOK, w1.Code)
	require.Equal(t, []int64{1, 2}, attempts)
	require.Equal(t, []string{`{"model":"gpt-5.4","input":"hello"}`, `{"model":"gpt-5.4","input":"hello"}`}, receivedBodies)
	var resp1 map[string]any
	require.NoError(t, json.Unmarshal(w1.Body.Bytes(), &resp1))
	require.EqualValues(t, 2, resp1["served_by"])

	// Request 2: group 1 is now in cooldown -> skips group 1 completely and goes straight to group 2!
	attempts = nil
	req2 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"second"}`))
	req2.Header.Set("Authorization", "Bearer sk-ordered-failover")
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req2)

	require.Equal(t, http.StatusOK, w2.Code)
	require.Equal(t, []int64{2}, attempts)
}

func TestMultiGroupFailover_ChainsAcrossThreeGroupsAndHandlesGzipBody(t *testing.T) {
	var attempts []int64
	var finalBody string
	h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2, 3}, func(c *gin.Context, groupID int64, body []byte) {
		attempts = append(attempts, groupID)
		if groupID == 1 || groupID == 2 {
			c.Set(service.OpsRoutingCapacityLimitedKey, true)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": "group down"}})
			return
		}
		finalBody = string(body)
		c.JSON(http.StatusOK, gin.H{"served_by": groupID})
	})

	payload := `{"model":"gpt-5.4","input":"gzip-payload"}`
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, err := zw.Write([]byte(payload))
	require.NoError(t, err)
	require.NoError(t, zw.Close())

	req := httptest.NewRequest(http.MethodPost, "/v1/responses", &gz)
	req.Header.Set("Authorization", "Bearer sk-ordered-failover")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, []int64{1, 2, 3}, attempts)
	require.Equal(t, payload, finalBody)
}

func TestMultiGroupFailover_DoesNotRetryUserQuota429OrClient400OrPreserveOwner(t *testing.T) {
	t.Run("user_quota_429_without_upstream_error", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			// User RPM / concurrency 429 does NOT set OpsUpstreamError or OpsRoutingCapacityLimited.
			c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"type": "rate_limit_exceeded", "message": "user limit"}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusTooManyRequests, w.Code)
		require.Equal(t, []int64{1}, attempts, "user-level 429 must not fail over to group 2")
		require.Contains(t, w.Body.String(), "user limit")
	})

	t.Run("client_400_bad_request", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"message": "bad payload"}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"bad"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Equal(t, []int64{1}, attempts)
	})

	t.Run("previous_response_id_disables_cross_group_replay", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": "owner busy"}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","previous_response_id":"resp_123"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		require.Equal(t, []int64{1}, attempts)
	})

	t.Run("all_groups_fail_returns_last_error", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"message": "down", "group": groupID}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusBadGateway, w.Code)
		require.Equal(t, []int64{1, 2}, attempts)
		require.Contains(t, w.Body.String(), `"group":2`)
	})

	t.Run("partial_usage_recorded_prevents_double_billing_replay", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			service.MarkGroupFailoverUsageRecorded(c.Request.Context())
			service.SetOpsUpstreamError(c, http.StatusTooManyRequests, "quota_after_usage", "")
			c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"message": "partial usage billed"}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusTooManyRequests, w.Code)
		require.Equal(t, []int64{1}, attempts, "must never replay once usage was recorded")
	})

	t.Run("streaming_200_flushes_directly_without_buffering", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			c.Header("Content-Type", "text/event-stream")
			c.Status(http.StatusOK)
			_, _ = c.Writer.Write([]byte("data: hello\n\n"))
			c.Writer.Flush()
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","stream":true}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.True(t, w.Flushed)
		require.Equal(t, "data: hello\n\n", w.Body.String())
		require.Equal(t, []int64{1}, attempts)
	})

	t.Run("local_503_without_upstream_or_capacity_signal_does_not_failover", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": "local billing unavailable"}})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusServiceUnavailable, w.Code)
		require.Equal(t, []int64{1}, attempts, "local/pod 503 must not fail over or cool down group 1")
	})

	t.Run("http_529_overloaded_triggers_failover", func(t *testing.T) {
		var attempts []int64
		h, _ := setupMultiGroupFailoverServer(t, []int64{1, 2}, func(c *gin.Context, groupID int64, _ []byte) {
			attempts = append(attempts, groupID)
			if groupID == 1 {
				c.JSON(529, gin.H{"error": gin.H{"type": "overloaded_error"}})
				return
			}
			c.JSON(http.StatusOK, gin.H{"served_by": groupID})
		})
		req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hi"}`))
		req.Header.Set("Authorization", "Bearer sk-ordered-failover")
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, []int64{1, 2}, attempts)
	})
}

func TestMultiGroupFailover_WorksWithAPIKeyConcurrencyLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	groups := map[int64]*service.Group{
		1: {ID: 1, Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.075},
		2: {ID: 2, Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.055},
	}
	primary := int64(1)
	apiKey := &service.APIKey{
		ID:               88,
		UserID:           8,
		Key:              "sk-concurrency-failover",
		Status:           service.StatusActive,
		ConcurrencyLimit: 2,
		GroupID:          &primary,
		GroupIDs:         []int64{1, 2},
		Group:            groups[1],
		User:             &service.User{ID: 8, Status: service.StatusActive, Balance: 100},
	}
	repo := failoverTestKeyRepo{keys: map[string]*service.APIKey{apiKey.Key: apiKey}}
	svc := service.NewAPIKeyService(repo, nil, creditFallbackGroups{groups: groups}, nil, nil, nil, cfg)
	svc.SetGroupRouter(&balanceGroupRouter{available: true})

	var attempts []int64
	r := gin.New()
	r.POST("/v1/responses", gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)), func(c *gin.Context) {
		k, ok := GetAPIKeyFromContext(c)
		require.True(t, ok)
		attempts = append(attempts, *k.GroupID)
		if *k.GroupID == 1 {
			service.SetOpsUpstreamError(c, http.StatusTooManyRequests, "usage_limit_reached", "")
			c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"message": "upstream 429"}})
			return
		}
		c.JSON(http.StatusOK, gin.H{"served_by": *k.GroupID})
	})
	h := MultiGroupFailoverHandler(r)

	req1 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hello"}`))
	req1.Header.Set("Authorization", "Bearer sk-concurrency-failover")
	req1.Header.Set("Content-Type", "application/json")
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, req1)

	require.Equal(t, http.StatusOK, w1.Code)
	require.Equal(t, []int64{1, 2}, attempts, "ConcurrencyLimit > 0 must still fail over to group 2")

	// Second request skips cooled-down group 1 immediately.
	attempts = nil
	req2 := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"second"}`))
	req2.Header.Set("Authorization", "Bearer sk-concurrency-failover")
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, req2)

	require.Equal(t, http.StatusOK, w2.Code)
	require.Equal(t, []int64{2}, attempts)
}

type selectiveGroupRouter struct {
	avail map[int64]service.APIKeyGroupAvailability
}

func (r selectiveGroupRouter) ProbeAPIKeyGroup(_ context.Context, g *service.Group, _, _ string) (service.APIKeyGroupAvailability, error) {
	return r.avail[g.ID], nil
}

func TestMultiGroupFailover_PreservesPrimaryErrorAndRetryAfterWhenBackupUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{RunMode: config.RunModeSimple}
	groups := map[int64]*service.Group{
		1: {ID: 1, Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.075},
		2: {ID: 2, Status: service.StatusActive, Platform: service.PlatformOpenAI, RateMultiplier: 0.055},
	}
	primary := int64(1)
	apiKey := &service.APIKey{
		ID:       89,
		UserID:   8,
		Key:      "sk-backup-unavailable",
		Status:   service.StatusActive,
		GroupID:  &primary,
		GroupIDs: []int64{1, 2},
		Group:    groups[1],
		User:     &service.User{ID: 8, Status: service.StatusActive, Balance: 100},
	}
	repo := failoverTestKeyRepo{keys: map[string]*service.APIKey{apiKey.Key: apiKey}}
	svc := service.NewAPIKeyService(repo, nil, creditFallbackGroups{groups: groups}, nil, nil, nil, cfg)
	// Group 1 available, Group 2 has 0 schedulable accounts.
	svc.SetGroupRouter(selectiveGroupRouter{avail: map[int64]service.APIKeyGroupAvailability{
		1: {Available: true},
		2: {Available: false},
	}})

	r := gin.New()
	r.POST("/v1/responses", gin.HandlerFunc(NewAPIKeyAuthMiddleware(svc, nil, cfg)), func(c *gin.Context) {
		service.SetOpsUpstreamError(c, http.StatusTooManyRequests, "usage_limit_reached", "")
		c.Header("Retry-After", "42")
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{"message": "primary rate limited"}})
	})
	h := MultiGroupFailoverHandler(r)

	req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.4","input":"hello"}`))
	req.Header.Set("Authorization", "Bearer sk-backup-unavailable")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Equal(t, "42", w.Header().Get("Retry-After"))
	require.Contains(t, w.Body.String(), "primary rate limited")
}

type flushErrorDeadlineWriter struct {
	*httptest.ResponseRecorder
	flushErr        error
	writeDeadlineAt time.Time
}

func (w *flushErrorDeadlineWriter) FlushError() error { return w.flushErr }
func (w *flushErrorDeadlineWriter) SetWriteDeadline(t time.Time) error {
	w.writeDeadlineAt = t
	return nil
}

func TestFailoverResponseWriter_PropagatesFlushErrorAndResponseControllerDeadlines(t *testing.T) {
	dst := &flushErrorDeadlineWriter{
		ResponseRecorder: httptest.NewRecorder(),
		flushErr:         io.ErrClosedPipe,
	}
	aw := newFailoverResponseWriter(dst, &service.GroupFailoverState{}, false, false)

	deadline := time.Now().Add(5 * time.Second)
	rc := http.NewResponseController(aw)
	require.NoError(t, rc.SetWriteDeadline(deadline))
	require.Equal(t, deadline, dst.writeDeadlineAt)
	require.ErrorIs(t, rc.Flush(), io.ErrClosedPipe)
}

func TestEligibleForMultiGroupFailover_ExcludesNonIdempotentRoutes(t *testing.T) {
	excluded := []string{
		"/v1beta/cachedContents",
		"/antigravity/v1beta/cachedContents",
		"/contents/generations/tasks",
		"/v1/contents/generations/tasks",
		"/v3/contents/generations/tasks",
		"/api/v3/contents/generations/tasks",
		"/custom-voices",
		"/v1/custom-voices",
		"/v1/files",
		"/v1/videos",
		"/v1/images/generations/async",
	}
	for _, p := range excluded {
		req := httptest.NewRequest(http.MethodPost, p, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		require.False(t, eligibleForMultiGroupFailover(req), "path %s must be excluded", p)
	}
	for _, p := range []string{"/v1/responses", "/v1/chat/completions", "/v1/messages", "/v1beta/models/gemini:generateContent"} {
		req := httptest.NewRequest(http.MethodPost, p, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		require.True(t, eligibleForMultiGroupFailover(req), "path %s should be eligible", p)
	}
}
