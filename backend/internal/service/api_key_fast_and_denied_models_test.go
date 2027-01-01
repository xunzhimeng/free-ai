//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyForcedOpenAIServiceTierResolution(t *testing.T) {
	apiKeyAccount := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}

	t.Run("key ultrafast forces supported models even when group has no forced tier", func(t *testing.T) {
		ctx := WithAPIKeyForcedOpenAITiers(context.Background(), &APIKey{ForceOpenAIUltrafast: true})
		require.Equal(t, OpenAIFastTierUltrafast, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6.2-sol"))
		require.Equal(t, OpenAIFastTierUltrafast, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6-astra"))
		require.Empty(t, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6.3-astra"))
		require.Empty(t, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-5.4"))
	})

	t.Run("key ultrafast plus fast falls back to priority for models without ultrafast", func(t *testing.T) {
		ctx := WithAPIKeyGroupConstraint(context.Background(), &APIKey{
			ForceOpenAIFast:      true,
			ForceOpenAIUltrafast: true,
		})
		require.Equal(t, OpenAIFastTierUltrafast, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6.1-sol"))
		require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6.3-astra"))
		require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-5.4"))
	})

	t.Run("key fast forces priority on all OpenAI models", func(t *testing.T) {
		ctx := WithAPIKeyForcedOpenAITiers(context.Background(), &APIKey{ForceOpenAIFast: true})
		require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-6.2-sol"))
		require.Equal(t, OpenAIFastTierPriority, openAIGroupForcedServiceTier(ctx, apiKeyAccount, "gpt-5.4"))
	})
}

func TestAPIKeyDeniedModelsWildcardAndAuthSnapshotRoundtrip(t *testing.T) {
	normalized, err := NormalizeAPIKeyDeniedModels([]string{" *Astra* ", "gpt-5.4-mini", "*astra*", ""})
	require.NoError(t, err)
	require.Equal(t, []string{"*Astra*", "gpt-5.4-mini"}, normalized)

	key := &APIKey{
		ID:                   42,
		UserID:               7,
		Key:                  "sk-key-filter-test",
		Name:                 "filtered-key",
		Status:               StatusActive,
		AllowLongContext:     true,
		ForceOpenAIFast:      true,
		ForceOpenAIUltrafast: true,
		DeniedModels:         normalized,
		User: &User{
			ID:                    7,
			Status:                StatusActive,
			Role:                  RoleUser,
			UserGroupDeniedModels: []string{"claude-opus-4-5"},
		},
	}

	svc := &APIKeyService{}
	snap := svc.snapshotFromAPIKey(context.Background(), key)
	require.NotNil(t, snap)
	require.True(t, snap.ForceOpenAIFast)
	require.True(t, snap.ForceOpenAIUltrafast)
	require.Equal(t, []string{"*Astra*", "gpt-5.4-mini"}, snap.DeniedModels)

	materialized := svc.snapshotToAPIKey(key.Key, snap)
	require.True(t, materialized.ForceOpenAIFast)
	require.True(t, materialized.ForceOpenAIUltrafast)
	require.Equal(t, []string{"claude-opus-4-5", "*Astra*", "gpt-5.4-mini"}, materialized.DeniedModelsInGroup())

	require.Equal(t, "gpt-6.3-astra", FirstUserGroupDeniedModel(materialized.DeniedModelsInGroup(), []string{"gpt-6.2-sol", "gpt-6.3-astra"}))
	require.Equal(t, "gpt-6.2-astra-high", FirstUserGroupDeniedModel(materialized.DeniedModelsInGroup(), []string{"gpt-6.2-astra-high"}))
	require.Equal(t, "", FirstUserGroupDeniedModel(materialized.DeniedModelsInGroup(), []string{"gpt-6.2-sol", "gpt-5.4"}))
	require.Equal(t, []string{"gpt-6.2-sol", "gpt-5.4"}, FilterUserGroupDeniedModelIDs(
		[]string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.3-astra", "gpt-5.4", "gpt-5.4-mini", "claude-opus-4-5"},
		materialized.DeniedModelsInGroup(),
	))
}
