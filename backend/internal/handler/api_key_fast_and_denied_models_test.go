//go:build unit

package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type keyFilterTestGroupRepo struct {
	service.GroupRepository
	groups map[int64]service.Group
}

func (r *keyFilterTestGroupRepo) GetByID(_ context.Context, id int64) (*service.Group, error) {
	g, ok := r.groups[id]
	if !ok {
		return nil, service.ErrGroupNotFound
	}
	copy := g
	return &copy, nil
}

func (r *keyFilterTestGroupRepo) ListActive(_ context.Context) ([]service.Group, error) {
	out := make([]service.Group, 0, len(r.groups))
	for _, g := range r.groups {
		if g.Status == service.StatusActive {
			out = append(out, g)
		}
	}
	return out, nil
}

func TestAPIKeyUserCreateUpdateFastTiersAndDeniedModelsAndGroupModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyRepo := &modelPolicyUserKeyRepository{}
	groupRepo := &keyFilterTestGroupRepo{
		groups: map[int64]service.Group{
			1: {
				ID:               1,
				Name:             "OpenAI Public",
				Platform:         service.PlatformOpenAI,
				Status:           service.StatusActive,
				IsExclusive:      false,
				SubscriptionType: service.SubscriptionTypeStandard,
				ModelAllowlist: service.GroupModelAllowlist{
					Enabled: true,
					Models:  []string{"gpt-5.4", "gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.3-astra"},
				},
			},
			2: {
				ID:               2,
				Name:             "VIP Exclusive",
				Platform:         service.PlatformOpenAI,
				Status:           service.StatusActive,
				IsExclusive:      true,
				SubscriptionType: service.SubscriptionTypeStandard,
			},
		},
	}
	svc := service.NewAPIKeyService(keyRepo, &modelPolicyUserRepository{}, groupRepo, nil, nil, nil, &config.Config{})
	h := NewAPIKeyHandler(svc)

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set(string(middleware2.ContextKeyUser), middleware2.AuthSubject{UserID: 2})
		c.Set(string(middleware2.ContextKeyUserRole), service.RoleUser)
		c.Next()
	})
	router.POST("/api/v1/keys", h.Create)
	router.PUT("/api/v1/keys/:id", h.Update)
	router.GET("/api/v1/keys/group-models", h.GetGroupModels)

	// 1. Group models for allowed public group 1
	gmReq := httptest.NewRequest(http.MethodGet, "/api/v1/keys/group-models?group_ids=1", nil)
	gmRec := httptest.NewRecorder()
	router.ServeHTTP(gmRec, gmReq)
	require.Equal(t, http.StatusOK, gmRec.Code, gmRec.Body.String())
	var gmResp struct {
		Data struct {
			Models []string `json:"models"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(gmRec.Body.Bytes(), &gmResp))
	require.Equal(t, []string{"gpt-5.4", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.3-astra"}, gmResp.Data.Models)

	// 2. Unauthorized exclusive group 2 is rejected
	gmForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/keys/group-models?group_ids=2", nil)
	gmForbiddenRec := httptest.NewRecorder()
	router.ServeHTTP(gmForbiddenRec, gmForbidden)
	require.Equal(t, http.StatusForbidden, gmForbiddenRec.Code)

	// 3. Create key with force_openai_fast, force_openai_ultrafast, and denied_models (*astra*)
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/keys", bytes.NewBufferString(`{
		"name":"fast-no-astra",
		"group_id":1,
		"force_openai_fast":true,
		"force_openai_ultrafast":true,
		"denied_models":["*astra*"," gpt-6.3-astra "]
	}`))
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	require.Equal(t, http.StatusOK, createRec.Code, createRec.Body.String())
	require.True(t, keyRepo.key.ForceOpenAIFast)
	require.True(t, keyRepo.key.ForceOpenAIUltrafast)
	require.Equal(t, []string{"*astra*", "gpt-6.3-astra"}, keyRepo.key.DeniedModels)

	// 4. Update clearing force_openai_ultrafast and replacing denied_models
	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/keys/10", bytes.NewBufferString(`{
		"force_openai_ultrafast":false,
		"denied_models":["gpt-6.2-astra"]
	}`))
	updateReq.Header.Set("Content-Type", "application/json")
	updateRec := httptest.NewRecorder()
	router.ServeHTTP(updateRec, updateReq)
	require.Equal(t, http.StatusOK, updateRec.Code, updateRec.Body.String())
	require.Equal(t, service.APIKeyUpdateFields{
		ForceOpenAIUltrafast: true,
		DeniedModels:         true,
	}, keyRepo.fields)
	require.True(t, keyRepo.key.ForceOpenAIFast)
	require.False(t, keyRepo.key.ForceOpenAIUltrafast)
	require.Equal(t, []string{"gpt-6.2-astra"}, keyRepo.key.DeniedModels)
}
