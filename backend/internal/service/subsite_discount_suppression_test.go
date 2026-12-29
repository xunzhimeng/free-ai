//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSubsiteUserSuppressesMainTimedDiscountWithoutSubsiteContext(t *testing.T) {
	now := time.Now().UTC()
	discountRate := 0.5
	expiresAt := now.Add(time.Hour)
	subsiteID := int64(19)
	groupID := int64(55)

	discountedGroup := &Group{
		ID:                     groupID,
		Platform:               PlatformAnthropic,
		Status:                 StatusActive,
		Hydrated:               true,
		RateMultiplier:         2.0,
		DiscountEnabled:        true,
		DiscountRateMultiplier: &discountRate,
		DiscountExpiresAt:      &expiresAt,
	}

	t.Run("GatewayService recordUsageCore and recordUsageMultipliers suppress discount for subsite user", func(t *testing.T) {
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		users := &openAIRecordUsageUserRepoStub{}
		gw := newGatewayRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{})
		gw.resolver = NewModelPricingResolver(nil, gw.billingService)

		subsiteUser := &User{ID: 301, SubsiteID: &subsiteID}
		apiKey := &APIKey{
			ID:           91,
			UserID:       subsiteUser.ID,
			User:         subsiteUser,
			GroupID:      &groupID,
			Group:        discountedGroup,
			AgentPricing: nil, // default 1.0 / 1.0 subsite group
		}
		account := &Account{ID: 12, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive}

		// Background context has NO subsiteContextKey{} (e.g. pool-stopped sync fallback or background worker).
		err := gw.RecordUsage(context.Background(), &RecordUsageInput{
			Result: &ForwardResult{
				RequestID: "req-subsite-discount-1",
				Model:     "claude-sonnet-4-5",
				Usage:     ClaudeUsage{InputTokens: 1000, OutputTokens: 500},
			},
			APIKey:    apiKey,
			User:      subsiteUser,
			Account:   account,
			PricingAt: now,
		})
		require.NoError(t, err)
		require.NotNil(t, logs.lastLog)
		require.InDelta(t, 2.0, logs.lastLog.RateMultiplier, 1e-9, "subsite user must pay base 2.0x, not discounted 0.5x")
		require.InDelta(t, logs.lastLog.TotalCost*2.0, logs.lastLog.ActualCost, 1e-9)

		// recordUsageMultipliers must also suppress discount even when user arg is nil (via apiKey.User.SubsiteID).
		mult, _, _ := gw.recordUsageMultipliers(context.Background(), apiKey, nil, now)
		require.InDelta(t, 2.0, mult, 1e-9)

		// Main-site user (SubsiteID == nil) still receives active timed discount (0.5x).
		mainUser := &User{ID: 302}
		mainKey := &APIKey{ID: 92, UserID: mainUser.ID, User: mainUser, GroupID: &groupID, Group: discountedGroup}
		mainMult, _, _ := gw.recordUsageMultipliers(context.Background(), mainKey, mainUser, now)
		require.InDelta(t, 0.5, mainMult, 1e-9)
	})

	t.Run("OpenAIGatewayService RecordUsage and MiniMax H3 video suppress discount for subsite user", func(t *testing.T) {
		openAIGroup := *discountedGroup
		openAIGroup.Platform = PlatformOpenAI
		subsiteUser := &User{ID: 401, SubsiteID: &subsiteID}
		apiKey := &APIKey{
			ID:           93,
			UserID:       subsiteUser.ID,
			User:         subsiteUser,
			GroupID:      &groupID,
			Group:        &openAIGroup,
			AgentPricing: nil,
		}
		account := &Account{ID: 14, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive}

		// Regular token billing
		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		users := &openAIRecordUsageUserRepoStub{}
		svc := newOpenAIRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{}, nil)
		err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &OpenAIForwardResult{
				RequestID: "req-openai-subsite-1",
				Model:     "gpt-4o",
				Usage:     OpenAIUsage{InputTokens: 1000, OutputTokens: 500},
			},
			APIKey:    apiKey,
			User:      subsiteUser,
			Account:   account,
			PricingAt: now,
		})
		require.NoError(t, err)
		require.NotNil(t, logs.lastLog)
		require.InDelta(t, 2.0, logs.lastLog.RateMultiplier, 1e-9)

		// MiniMax H3 video branch (openai_gateway_usage.go:367)
		baseCost := 1.0
		logsVideo := &openAIRecordUsageLogRepoStub{inserted: true}
		usersVideo := &openAIRecordUsageUserRepoStub{}
		svcVideo := newOpenAIRecordUsageServiceForTest(logsVideo, usersVideo, &openAIRecordUsageSubRepoStub{}, nil)
		err = svcVideo.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
			Result: &OpenAIForwardResult{
				RequestID:            "req-minimax-subsite-1",
				Model:                "MiniMax-Hailuo-2.3",
				VideoCount:           1,
				VideoDurationSeconds: 5,
				MiniMaxH3BaseCost:    &baseCost,
			},
			APIKey:    apiKey,
			User:      subsiteUser,
			Account:   account,
			PricingAt: now,
		})
		require.NoError(t, err)
		require.NotNil(t, logsVideo.lastLog)
		require.InDelta(t, 2.0, logsVideo.lastLog.ActualCost, 1e-9, "MiniMax H3 video for subsite user must use base 2.0x, not discounted 0.5x")
	})

	t.Run("BatchImagePublicService suppresses discount when owner.SubsiteID != nil", func(t *testing.T) {
		geminiGroup := *discountedGroup
		geminiGroup.Platform = PlatformGemini
		geminiGroup.AllowBatchImageGeneration = true
		geminiGroup.BatchImageDiscountMultiplier = 0.5
		geminiGroup.BatchImageHoldMultiplier = 0.6
		imgPrice := 0.2
		geminiGroup.ImagePrice1K = &imgPrice

		svc := &BatchImagePublicService{
			GroupRepo: stubBatchImageGroupPricingRepo{group: &geminiGroup},
		}
		account := &Account{ID: 15, Platform: PlatformGemini}
		req := BatchImageSubmitRequest{Model: "gemini-2.5-flash-image", ImageSize: "1K", Items: []BatchImageSubmitItem{{Prompt: "cat", OutputCount: 1}}}

		subsiteSnap, err := svc.resolvePricingSnapshot(context.Background(), BatchImageOwner{
			UserID:    501,
			APIKeyID:  95,
			GroupID:   &groupID,
			SubsiteID: &subsiteID,
		}, req, BatchImageProviderGeminiAPI, account)
		require.NoError(t, err)
		require.InDelta(t, 2.0, subsiteSnap.GroupRateMultiplier, 1e-9)

		mainSnap, err := svc.resolvePricingSnapshot(context.Background(), BatchImageOwner{
			UserID:   502,
			APIKeyID: 96,
			GroupID:  &groupID,
		}, req, BatchImageProviderGeminiAPI, account)
		require.NoError(t, err)
		require.InDelta(t, 0.5, mainSnap.GroupRateMultiplier, 1e-9)
	})
}

type stubBatchImageGroupPricingRepo struct {
	group *Group
}

func (r stubBatchImageGroupPricingRepo) GetByIDLite(context.Context, int64) (*Group, error) {
	return r.group, nil
}
