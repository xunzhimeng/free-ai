//go:build unit

package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupDiscountAdminServiceStub struct {
	service.AdminService
	lastGroupID int64
	lastInput   *service.UpdateGroupInput
	returnGroup *service.Group
}

func (s *groupDiscountAdminServiceStub) UpdateGroup(_ context.Context, id int64, input *service.UpdateGroupInput) (*service.Group, error) {
	s.lastGroupID = id
	s.lastInput = input
	return s.returnGroup, nil
}

func TestGroupHandler_CancelDiscountAndNullableClear(t *testing.T) {
	gin.SetMode(gin.TestMode)

	stub := &groupDiscountAdminServiceStub{
		returnGroup: &service.Group{
			ID:              15,
			Name:            "gpt-pro",
			Platform:        "openai",
			RateMultiplier:  1.25,
			Status:          "active",
			DiscountEnabled: false,
		},
	}
	h := &GroupHandler{adminService: stub}

	router := gin.New()
	router.PUT("/api/v1/admin/groups/:id", h.Update)
	router.DELETE("/api/v1/admin/groups/:id/discount", h.CancelDiscount)

	// 1. DELETE /api/v1/admin/groups/15/discount clears all 3 nullable discount fields and sets discount_enabled=false
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/groups/15/discount", nil)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, int64(15), stub.lastGroupID)
	require.NotNil(t, stub.lastInput)
	require.NotNil(t, stub.lastInput.DiscountEnabled)
	require.False(t, *stub.lastInput.DiscountEnabled)
	require.True(t, stub.lastInput.ClearDiscountRateMultiplier)
	require.True(t, stub.lastInput.ClearDiscountStartsAt)
	require.True(t, stub.lastInput.ClearDiscountExpiresAt)

	var resp struct {
		Code int `json:"code"`
		Data struct {
			RateMultiplier          float64 `json:"rate_multiplier"`
			EffectiveRateMultiplier float64 `json:"effective_rate_multiplier"`
			DiscountActive          bool    `json:"discount_active"`
			ServerTime              string  `json:"server_time"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.InDelta(t, 1.25, resp.Data.RateMultiplier, 1e-9)
	require.InDelta(t, 1.25, resp.Data.EffectiveRateMultiplier, 1e-9)
	require.False(t, resp.Data.DiscountActive)
	require.NotEmpty(t, resp.Data.ServerTime)

	// 2. PUT /api/v1/admin/groups/15 with active timed discount payload sets values and exposes discount_active=true
	discRate := 0.75
	futureExp := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second)
	stub.returnGroup = &service.Group{
		ID:                     15,
		Name:                   "gpt-pro",
		Platform:               "openai",
		RateMultiplier:         1.25,
		Status:                 "active",
		DiscountEnabled:        true,
		DiscountRateMultiplier: &discRate,
		DiscountExpiresAt:      &futureExp,
	}

	payload, err := json.Marshal(map[string]any{
		"discount_enabled":         true,
		"discount_rate_multiplier": 0.75,
		"discount_starts_at":       nil,
		"discount_expires_at":      futureExp.Format(time.RFC3339),
	})
	require.NoError(t, err)

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/groups/15", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.NotNil(t, stub.lastInput.DiscountEnabled)
	require.True(t, *stub.lastInput.DiscountEnabled)
	require.NotNil(t, stub.lastInput.DiscountRateMultiplier)
	require.InDelta(t, 0.75, *stub.lastInput.DiscountRateMultiplier, 1e-9)
	require.True(t, stub.lastInput.ClearDiscountStartsAt)
	require.False(t, stub.lastInput.ClearDiscountExpiresAt)

	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.InDelta(t, 1.25, resp.Data.RateMultiplier, 1e-9)
	require.InDelta(t, 0.75, resp.Data.EffectiveRateMultiplier, 1e-9)
	require.True(t, resp.Data.DiscountActive)
}
