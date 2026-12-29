package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

const maxGeminiGroundingQueries = maxNativeSearchKeys

// Gemini 3 and newer meter Google Search grounding per query.
// See https://ai.google.dev/gemini-api/docs/google-search#pricing.
func geminiPerQueryGrounding(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndexByte(model, '/'); i >= 0 {
		model = model[i+1:]
	}
	if model == "gemini-helium" || strings.HasPrefix(model, "gemini-helium-") {
		return true
	}
	version, ok := strings.CutPrefix(model, "gemini-")
	if !ok {
		return false
	}
	end := strings.IndexAny(version, ".-")
	if end < 0 {
		return false
	}
	major, err := strconv.Atoi(version[:end])
	return err == nil && major >= 3
}

func configuredGeminiGroundingPrice(ctx context.Context, apiKey *APIKey, account *Account) *float64 {
	group := apiKeyGroup(apiKey)
	if group == nil {
		return nil
	}
	if group.Platform != PlatformGemini {
		if group.Platform != PlatformComposite {
			return nil
		}
		routedPlatform := ""
		if account != nil {
			routedPlatform = strings.TrimSpace(account.Platform)
		}
		if routedPlatform == "" {
			routedPlatform, _ = ResolvedTargetPlatformFromContext(ctx)
		}
		if routedPlatform != PlatformGemini {
			return nil
		}
	}
	price := group.GetSearchPricePer1k()
	if price == nil || *price <= 0 {
		return nil
	}
	return price
}

// The set is scoped to one response, across all candidates and stream frames.
type geminiGroundingQueries map[string]struct{}

func (queries *geminiGroundingQueries) observe(data []byte) {
	if len(*queries) >= maxGeminiGroundingQueries {
		return
	}
	candidates := gjson.GetBytes(data, "candidates")
	if !candidates.IsArray() {
		return
	}
	candidates.ForEach(func(_, candidate gjson.Result) bool {
		if len(*queries) >= maxGeminiGroundingQueries {
			return false
		}
		returned := candidate.Get("groundingMetadata.webSearchQueries")
		if !returned.IsArray() {
			return true
		}
		returned.ForEach(func(_, query gjson.Result) bool {
			if len(*queries) >= maxGeminiGroundingQueries {
				return false
			}
			if text := strings.TrimSpace(query.Str); query.Type == gjson.String && text != "" {
				if *queries == nil {
					*queries = make(geminiGroundingQueries)
				}
				if _, exists := (*queries)[text]; !exists {
					if len(*queries) >= maxGeminiGroundingQueries {
						return false
					}
					(*queries)[text] = struct{}{}
				}
			}
			return true
		})
		return true
	})
}
