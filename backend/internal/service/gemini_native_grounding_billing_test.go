//go:build unit

package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestGeminiNativeGroundingBilling(t *testing.T) {
	const model = "gemini-3-flash-preview"
	const tokens = 0.01068850
	const groupRate = 2.20
	const pricePerThousand = 14.0
	const queryCost = 3 * pricePerThousand / 1000

	body := []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}],"tools":[{"googleSearch":{}}]}`)
	usage := `"usageMetadata":{"promptTokenCount":617,"candidatesTokenCount":3460}`
	grounded := `{"candidates":[{"content":{"parts":[{"text":"answer"}]},"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["alpha","beta","alpha"]}},{"groundingMetadata":{"webSearchQueries":["  beta  ","","gamma"]}}],` + usage + `}`
	functionOnly := `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"local_tool","args":{}}}]},"finishReason":"STOP"}],` + usage + `}`
	first := `{"candidates":[{"content":{"parts":[{"text":"answer"}]},"groundingMetadata":{"webSearchQueries":["alpha","beta"]}}]}`
	last := `{"candidates":[{"finishReason":"STOP","groundingMetadata":{"webSearchQueries":["  beta  ","","gamma"]}}],` + usage + `}`

	tests := []struct {
		name           string
		model          string
		response       string
		earlyFrame     string
		stream         bool
		bufferUpstream bool
		price          *float64
		wantSearch     float64
	}{
		{name: "json", model: model, response: grounded, price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
		{name: "sse", model: model, response: last, earlyFrame: first, stream: true, price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
		{name: "buffered_sse", model: model, response: last, earlyFrame: first, bufferUpstream: true, price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
		{name: "unset_price", model: model, response: grounded},
		{name: "zero_price", model: model, response: grounded, price: testPtrFloat64(0)},
		{name: "client_tool", model: model, response: functionOnly, price: testPtrFloat64(pricePerThousand)},
		{name: "older_model", model: "gemini-2.5-flash", response: grounded, price: testPtrFloat64(pricePerThousand)},
		{name: "older_response_model", model: model, response: `{"modelVersion":"gemini-2.5-flash",` + grounded[1:], price: testPtrFloat64(pricePerThousand)},
		{name: "alias_with_response_model", model: "gateway-flash", response: `{"modelVersion":"gemini-3-flash-preview",` + grounded[1:], price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
		{name: "gemini_helium", model: "gemini-helium", response: grounded, price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
		{name: "gemini_4_helium", model: "gemini-4-helium", response: `{"modelVersion":"gemini-helium",` + grounded[1:], price: testPtrFloat64(pricePerThousand), wantSearch: queryCost},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			account := geminiSignalTestAccount()
			action := "generateContent"
			if tc.stream {
				action = "streamGenerateContent"
			}

			response, contentType := tc.response, "application/json"
			if tc.stream || tc.bufferUpstream {
				early, terminal := tc.earlyFrame, tc.response
				if tc.bufferUpstream {
					account.Type = AccountTypeOAuth
					account.Credentials["project_id"] = "test-project"
					account.Credentials["access_token"] = "test-token"
					early = `{"response":` + early + `}`
					terminal = `{"response":` + terminal + `}`
				}
				contentType = "text/event-stream"
				response = "data: " + early + "\n\ndata: " + terminal + "\n\n"
			}
			upstream := &queuedHTTPUpstreamStub{responses: []*http.Response{{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{contentType}},
				Body:       io.NopCloser(strings.NewReader(response)),
			}}}
			service := &GeminiMessagesCompatService{
				httpUpstream: upstream, cfg: &config.Config{}, tokenProvider: &GeminiTokenProvider{},
			}

			groupID := int64(77)
			apiKey := &APIKey{ID: 10, GroupID: &groupID, Group: &Group{
				ID: groupID, Platform: PlatformGemini, Status: StatusActive, Hydrated: true,
				RateMultiplier: groupRate, SearchPricePer1k: tc.price,
				ModelPricing: []ChannelModelPricing{{
					Models: []string{tc.model}, BillingMode: BillingModeToken,
					InputPrice: testPtrFloat64(0.50 / 1_000_000), OutputPrice: testPtrFloat64(3.00 / 1_000_000),
				}},
			}}
			c, recorder := newAntigravityCompatContext(http.MethodPost, "/v1beta/models/"+tc.model+":"+action, body)
			c.Set("api_key", apiKey)
			result, err := service.ForwardNative(context.Background(), c, account, tc.model, action, tc.stream, body)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, recorder.Code)
			require.Len(t, upstream.requestBodies, 1)
			require.Equal(t, 617, result.Usage.InputTokens)
			require.Equal(t, 3460, result.Usage.OutputTokens)

			logs := &openAIRecordUsageLogRepoStub{inserted: true}
			users := &openAIRecordUsageUserRepoStub{}
			gateway := newGatewayRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{})
			gateway.resolver = NewModelPricingResolver(nil, gateway.billingService)
			require.NoError(t, gateway.RecordUsage(context.Background(), &RecordUsageInput{
				Result: result, APIKey: apiKey, User: &User{ID: 20}, Account: account,
			}))
			require.NotNil(t, logs.lastLog)
			require.InDelta(t, tokens+tc.wantSearch, logs.lastLog.TotalCost, 1e-12)
			require.InDelta(t, (tokens+tc.wantSearch)*groupRate, logs.lastLog.ActualCost, 1e-12)
			require.InDelta(t, logs.lastLog.ActualCost, users.lastAmount, 1e-12)
		})
	}
}

func TestGeminiNativeGrounding_CompositeGroup_DiscountAndCap_AndUsageCounterZeroGuard(t *testing.T) {
	t.Run("geminiPerQueryGrounding recognizes gemini-helium and gemini-4 variants", func(t *testing.T) {
		require.True(t, geminiPerQueryGrounding("gemini-helium"))
		require.True(t, geminiPerQueryGrounding("models/gemini-helium"))
		require.True(t, geminiPerQueryGrounding("gemini-helium-high"))
		require.True(t, geminiPerQueryGrounding("gemini-4-helium"))
		require.True(t, geminiPerQueryGrounding("gemini-4-carbon"))
		require.True(t, geminiPerQueryGrounding("gemini-3-flash-preview"))
		require.False(t, geminiPerQueryGrounding("gemini-2.5-flash"))
		require.False(t, geminiPerQueryGrounding("gemini-pro"))
	})

	t.Run("composite group routing Gemini account bills grounding; non-Gemini account does not", func(t *testing.T) {
		price := 14.0
		groupID := int64(88)
		compositeKey := &APIKey{
			ID:      11,
			GroupID: &groupID,
			Group: &Group{
				ID:               groupID,
				Platform:         PlatformComposite,
				Status:           StatusActive,
				Hydrated:         true,
				RateMultiplier:   1.5,
				SearchPricePer1k: &price,
				ModelPricing: []ChannelModelPricing{{
					Models:      []string{"gemini-helium"},
					BillingMode: BillingModeToken,
					InputPrice:  testPtrFloat64(0.50 / 1_000_000),
					OutputPrice: testPtrFloat64(3.00 / 1_000_000),
				}},
			},
		}
		geminiAccount := geminiSignalTestAccount()
		openaiAccount := &Account{ID: 99, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive}

		require.NotNil(t, configuredGeminiGroundingPrice(context.Background(), compositeKey, geminiAccount))
		require.Nil(t, configuredGeminiGroundingPrice(context.Background(), compositeKey, openaiAccount))

		logs := &openAIRecordUsageLogRepoStub{inserted: true}
		users := &openAIRecordUsageUserRepoStub{}
		gw := newGatewayRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{})
		gw.resolver = NewModelPricingResolver(nil, gw.billingService)

		err := gw.RecordUsage(context.Background(), &RecordUsageInput{
			Result: &ForwardResult{
				RequestID:                 "req-composite-grounding",
				Model:                     "gemini-helium",
				Usage:                     ClaudeUsage{InputTokens: 1000, OutputTokens: 1000},
				geminiGroundingQueryCount: 2,
			},
			APIKey:  compositeKey,
			User:    &User{ID: 21},
			Account: geminiAccount,
		})
		require.NoError(t, err)
		require.NotNil(t, logs.lastLog)
		wantTokens := 1000*(0.50/1_000_000) + 1000*(3.00/1_000_000)
		wantGrounding := 2 * price / 1000
		require.InDelta(t, wantTokens+wantGrounding, logs.lastLog.TotalCost, 1e-12)
		require.InDelta(t, (wantTokens+wantGrounding)*1.5, logs.lastLog.ActualCost, 1e-12)
	})

	t.Run("geminiGroundingQueryCount blocks responseModelBillingDeclaration override and applyUsageDiscount", func(t *testing.T) {
		require.Empty(t, responseModelBillingDeclaration(BillingModelSourceResponse, "gemini-2.5-flash", false, true))

		price := 14.0
		groupID := int64(89)
		apiKey := &APIKey{
			ID:      12,
			GroupID: &groupID,
			Group: &Group{
				ID:               groupID,
				Platform:         PlatformGemini,
				Status:           StatusActive,
				Hydrated:         true,
				RateMultiplier:   2.0,
				SearchPricePer1k: &price,
			},
		}
		account := geminiSignalTestAccount()
		account.Extra = map[string]any{AccountCostMultiplierExtraKey: 0.2}

		runCase := func(groundingCount int) *UsageLog {
			logs := &groundingDiscountUsageLogRepoStub{openAIRecordUsageLogRepoStub: &openAIRecordUsageLogRepoStub{inserted: true}, rate: 0.5}
			users := &openAIRecordUsageUserRepoStub{}
			gw := newGatewayRecordUsageServiceForTest(logs, users, &openAIRecordUsageSubRepoStub{})
			gw.billingService = NewBillingService(gw.cfg, &PricingService{pricingData: map[string]*LiteLLMModelPricing{
				"gemini-3-flash-preview": {InputCostPerToken: 0.50 / 1_000_000, OutputCostPerToken: 3.00 / 1_000_000},
				"gemini-2.5-flash":       {InputCostPerToken: 0.15 / 1_000_000, OutputCostPerToken: 0.60 / 1_000_000},
			}})
			gw.resolver = NewModelPricingResolver(nil, gw.billingService)
			err := gw.RecordUsage(context.Background(), &RecordUsageInput{
				Result: &ForwardResult{
					RequestID:                 fmt.Sprintf("req-grounding-discount-%d", groundingCount),
					Model:                     "gemini-3-flash-preview",
					UpstreamResponseModel:     "gemini-2.5-flash",
					Usage:                     ClaudeUsage{InputTokens: 1000, OutputTokens: 1000},
					geminiGroundingQueryCount: groundingCount,
				},
				APIKey:             apiKey,
				User:               &User{ID: 22},
				Account:            account,
				BillingModelSource: BillingModelSourceResponse,
			})
			require.NoError(t, err)
			require.NotNil(t, logs.lastLog)
			return logs.lastLog
		}

		// Control: without grounding queries, response_model override (gemini-2.5-flash pricing) and live usage discount both apply (0.5x).
		withoutGrounding := runCase(0)
		require.InDelta(t, 0.5, withoutGrounding.RateMultiplier, 1e-9)
		require.InDelta(t, 1000*(0.15/1_000_000)+1000*(0.60/1_000_000), withoutGrounding.TotalCost, 1e-12)

		// With grounding queries: response_model override AND live usage discount are both suppressed (stays 2.0x).
		withGrounding := runCase(2)
		require.InDelta(t, 2.0, withGrounding.RateMultiplier, 1e-9, "usage discount must not apply when geminiGroundingQueryCount > 0")
		require.Equal(t, "gemini-3-flash-preview", withGrounding.Model, "response_model override must not apply when geminiGroundingQueryCount > 0")
		require.InDelta(t, 1000*(0.50/1_000_000)+1000*(3.00/1_000_000)+2*price/1000, withGrounding.TotalCost, 1e-12)
	})

	t.Run("geminiGroundingQueries observe caps at 128 unique queries", func(t *testing.T) {
		var queries geminiGroundingQueries
		parts := make([]string, 0, 200)
		for i := range 200 {
			parts = append(parts, fmt.Sprintf(`"query-%d"`, i))
		}
		payload := []byte(`{"candidates":[{"groundingMetadata":{"webSearchQueries":[` + strings.Join(parts, ",") + `]}}]}`)
		queries.observe(payload)
		require.Len(t, queries, maxGeminiGroundingQueries)
		require.Equal(t, 128, len(queries))
	})

	t.Run("geminiUsageCounters preserves positive promptTokenCount against trailing 0", func(t *testing.T) {
		var c geminiUsageCounters
		first := c.observe([]byte(`{"usageMetadata":{"promptTokenCount":1200,"candidatesTokenCount":40}}`))
		require.NotNil(t, first)
		require.Equal(t, 1200, first.InputTokens)
		require.Equal(t, 40, first.OutputTokens)

		trailing := c.observe([]byte(`{"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":120}}`))
		require.NotNil(t, trailing)
		require.Equal(t, 1200, trailing.InputTokens, "trailing 0 must not wipe previously observed positive promptTokenCount")
		require.Equal(t, 120, trailing.OutputTokens)

		// Initial explicit 0 still produces a valid zero counter.
		var fresh geminiUsageCounters
		zero := fresh.observe([]byte(`{"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":5}}`))
		require.NotNil(t, zero)
		require.Equal(t, 0, zero.InputTokens)
		require.Equal(t, 5, zero.OutputTokens)
	})
}

type groundingDiscountUsageLogRepoStub struct {
	*openAIRecordUsageLogRepoStub
	rate float64
}

func (s *groundingDiscountUsageLogRepoStub) UsageDiscountRate(context.Context, int64, int64, time.Time, float64) (float64, error) {
	return s.rate, nil
}
