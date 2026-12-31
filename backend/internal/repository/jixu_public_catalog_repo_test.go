//go:build unit

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestJixuPriceFor_ExactParityAcrossProviders(t *testing.T) {
	// jixu provider: exact ceilCent parity with sub2api-jixu pricing_test.go.
	for credits, want := range map[int64]string{
		0:     "0",
		16:    "0.21",
		17:    "0.23",
		34:    "0.45",
		65:    "0.85",
		715:   "9.3",
		910:   "11.83",
		10000: "130",
	} {
		got, err := jixuPriceFor(jixuProviderJixu, credits, "0.01", "", "1.3")
		require.NoError(t, err, "credits=%d", credits)
		require.Equal(t, want, got, "credits=%d", credits)
	}
	tiny, err := jixuPriceFor(jixuProviderJixu, 1, "0.000001", "", "0.000001")
	require.NoError(t, err)
	require.Equal(t, "0.01", tiny)

	_, err = jixuPriceFor(jixuProviderJixu, 1000000000000, "1", "", "1")
	require.Error(t, err, "overflow must error")

	// mindspace provider with mindspaceScale=10000 and mindspace_rate override.
	ms, err := jixuPriceFor(jixuProviderMindSpace, 15000, "0.01", "0.5", "1.2")
	require.NoError(t, err)
	require.Equal(t, "0.9", ms)

	// xingqipan provider parity with xingqipan_test.go.
	p45, err := jixuPriceFor(jixuProviderXingQiPan, 18500, "", "1", "1.3")
	require.NoError(t, err)
	require.Equal(t, "2.41", p45)

	p32, err := jixuPriceFor(jixuProviderXingQiPan, 12500, "", "1", "1.3")
	require.NoError(t, err)
	require.Equal(t, "1.63", p32)
}

func TestJixuRetailModels_StrictProjectionZeroLeaks(t *testing.T) {
	cfg := jixuSettings{
		Enabled:              true,
		Configured:           true,
		Group:                30,
		Unit:                 "0.01",
		Multiplier:           "1.3",
		MindSpaceRate:        "1",
		MindSpaceMultiplier:  "1.2",
		XingQiPanRate:        "1",
		XingQiPanMultiplier:  "1.3",
		Models: []jixuEntry{
			{
				jixuModel: jixuModel{
					ID:           "aurora-happywan-sec",
					Provider:     jixuProviderJixu,
					Name:         "vendor-name",
					Family:       "HappyWan",
					Description:  "官转按秒生成。详见 https://coolhs.example/docs/guide。生成失败自动退回积分。",
					Capabilities: []string{jixuTextMode, jixuRefMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"second","modePrices":{"text-to-video":{"720p":34},"test-vendor":{"720p":9999}},"referenceVideoSecondPrices":{"720p":17}}}`),
					Constraints:  json.RawMessage(`{"text-to-video":{"supportedAspectRatios":["16:9","bad-ratio"],"supportedDurationSeconds":[5,10],"minimumDurationSeconds":5,"maximumDurationSeconds":10}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p","bad"],"promptMaxLength":2000,"lockedSettings":["resolution","evil"]}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "ms-seedance-2.5-pro-sec",
					Provider:     jixuProviderMindSpace,
					Name:         "vendor-ms-name",
					Family:       "Seedance 2.5",
					Capabilities: []string{jixuTextMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"second","modePrices":{"text-to-video":{"720p":10000}}}}`),
					Constraints:  json.RawMessage(`{"text-to-video":{"supportedAspectRatios":["16:9"]}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "happywan-480p-45s",
					Provider:     jixuProviderXingQiPan,
					Name:         "vendor-xqp-name",
					Family:       "HappyWan",
					Capabilities: []string{jixuImageMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"image-to-video":{"480p":18500}}}}`),
					Constraints:  json.RawMessage(`{"image-to-video":{"supportedAspectRatios":["9:16"]}}`),
					Parameters:   json.RawMessage(`{"resolutions":["480p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "lumen-h3-15s",
					Provider:     jixuProviderJixu,
					Name:         "vendor-h3-15s",
					Family:       "MiniMax H3",
					Capabilities: []string{jixuTextMode, jixuRefMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"text-to-video":{"720p":110},"reference-to-video":{"720p":110}}}}`),
					Constraints:  json.RawMessage(`{"text-to-video":{"supportedAspectRatios":["16:9"]}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "lumen-h3-first-last-frame",
					Provider:     jixuProviderJixu,
					Name:         "vendor-h3-flf",
					Family:       "MiniMax H3",
					Capabilities: []string{jixuFrameMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"first-last-frame-to-video":{"720p":90}}}}`),
					Constraints:  json.RawMessage(`{"first-last-frame-to-video":{"supportedAspectRatios":["16:9"]}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
		},
	}

	models := cfg.retailModels(func(string) bool { return true })
	// h3-auto + 5 explicit models = 6
	require.Len(t, models, 6)

	require.Equal(t, jixuH3AutoPublicID, models[0].ID)
	require.Equal(t, "1.17", models[0].StartingPrice) // min(1.3, 1.17)
	require.Equal(t, []string{jixuTextMode, jixuRefMode, jixuFrameMode}, models[0].Capabilities)

	happy := models[1]
	require.Equal(t, "happywan-standard-sec", happy.ID)
	require.Equal(t, "0.45", happy.StartingPrice)
	require.Equal(t, []string{"720p"}, happy.Resolutions)
	require.Equal(t, []string{"resolution"}, happy.LockedSettings)
	require.Equal(t, []string{"16:9"}, happy.Constraints[jixuTextMode].Ratios)
	require.Len(t, happy.Prices, 2)
	require.Equal(t, "0.45", happy.Prices[0].Amount)
	require.Equal(t, "0.23", happy.Prices[1].Amount)
	require.NotContains(t, happy.Description, "https://")
	require.NotContains(t, happy.Description, "coolhs")
	require.NotContains(t, happy.Description, "积分")
	require.NotContains(t, happy.Description, "官转")

	require.Equal(t, "ms-seedance-2.5-pro-sec", models[2].ID)
	require.Equal(t, "1.2", models[2].StartingPrice)

	require.Equal(t, "happywan-480p-45s", models[3].ID)
	require.Equal(t, "2.41", models[3].StartingPrice)

	raw, err := json.Marshal(models)
	require.NoError(t, err)
	text := string(raw)
	for _, forbidden := range []string{
		"upstream_id",
		"key_index",
		"multiplier",
		"unit_price",
		"credits",
		"cost",
		"modePrices",
		"test-vendor",
		"vendor-name",
		"vendor-ms-name",
		"vendor-xqp-name",
		"aurora",
		"9999",
		"\"1.3\"",
		"\"evil\"",
		"bad-ratio",
	} {
		require.NotContains(t, text, forbidden, "must not leak %q", forbidden)
	}

	// Unit overrides and per-model override parity.
	cfg.MultiplierSecond = "1.5"
	cfg.MultiplierGeneration = "1.1"
	gotSec := cfg.retailModels(func(id string) bool { return id == "happywan-standard-sec" })
	require.Len(t, gotSec, 1)
	require.Equal(t, "0.51", gotSec[0].Prices[0].Amount)

	cfg.Models[0].Multiplier = "2"
	gotOverride := cfg.retailModels(func(id string) bool { return id == "happywan-standard-sec" })
	require.Equal(t, "0.68", gotOverride[0].Prices[0].Amount)

	// Family filter parity.
	cfg.Families = []string{"restricted"}
	require.Empty(t, cfg.retailModels(func(string) bool { return true }))
}

func TestJixuPublicCatalogRepository_NeverQueriesSecretAndCaches(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	cfgJSON := `{
		"enabled": true,
		"configured": true,
		"group_id": 30,
		"unit_price": "0.01",
		"multiplier": "1.3",
		"models": [{
			"id": "aurora-happywan-sec",
			"upstream_id": "secret-upstream-id",
			"key_index": 2,
			"name": "vendor-name",
			"family": "HappyWan",
			"capabilities": ["text-to-video"],
			"available": true,
			"enabled": true,
			"pricing": {"video":{"billingUnit":"second","modePrices":{"text-to-video":{"720p":34}}}},
			"constraints": {"text-to-video":{"supportedAspectRatios":["16:9"]}},
			"parameters": {"resolutions":["720p"]}
		}]
	}`

	mock.ExpectQuery(`SELECT to_regclass\('public\.jixu_video_config'\) IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`^SELECT revision, config FROM jixu_video_config WHERE singleton$`).
		WillReturnRows(sqlmock.NewRows([]string{"revision", "config"}).AddRow(int64(10), []byte(cfgJSON)))
	mock.ExpectQuery(`FROM groups g`).
		WithArgs(int64(30)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "is_exclusive", "model_allowlist"}).
			AddRow(int64(30), "自由视频", "Video group", false, `{"enabled":true,"models":["happywan-*","nova-*"]}`))

	repo := NewJixuPublicCatalogRepository(db).(*JixuPublicCatalogRepository)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	repo.nowFn = func() time.Time { return now }

	first, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, int64(30), first.GroupID)
	require.Len(t, first.Models, 1)
	require.Equal(t, "happywan-standard-sec", first.Models[0].ID)
	require.Equal(t, "0.45", first.Models[0].StartingPrice)

	// Unchanged revision within TTL serves cloned cached projection without re-reading config JSON.
	first.Models[0].Name = "mutated"
	mock.ExpectQuery(`^SELECT revision FROM jixu_video_config WHERE singleton$`).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(10)))
	second, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Equal(t, "HappyWan · 标准 · 按秒", second.Models[0].Name)

	// Bumping revision immediately reloads newly synced live models and dynamic families.
	updatedJSON := `{
		"enabled": true,
		"configured": true,
		"group_id": 30,
		"unit_price": "0.01",
		"multiplier": "1.3",
		"models": [{
			"id": "nova-video-v2",
			"provider": "xingqipan",
			"name": "vendor-nova",
			"family": "Nova Video",
			"capabilities": ["text-to-video"],
			"available": true,
			"enabled": true,
			"pricing": {"video":{"billingUnit":"generation","modePrices":{"text-to-video":{"1080p":20000}}}},
			"constraints": {"text-to-video":{"supportedAspectRatios":["16:9"]}},
			"parameters": {"resolutions":["1080p"]}
		}]
	}`
	mock.ExpectQuery(`^SELECT revision FROM jixu_video_config WHERE singleton$`).
		WillReturnRows(sqlmock.NewRows([]string{"revision"}).AddRow(int64(11)))
	mock.ExpectQuery(`SELECT to_regclass\('public\.jixu_video_config'\) IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`^SELECT revision, config FROM jixu_video_config WHERE singleton$`).
		WillReturnRows(sqlmock.NewRows([]string{"revision", "config"}).AddRow(int64(11), []byte(updatedJSON)))
	mock.ExpectQuery(`FROM groups g`).
		WithArgs(int64(30)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "is_exclusive", "model_allowlist"}).
			AddRow(int64(30), "自由视频", "Video group", false, `{"enabled":true,"models":["happywan-*","nova-*"]}`))

	third, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.NotNil(t, third)
	require.Len(t, third.Models, 1)
	require.Equal(t, "nova-video-v2", third.Models[0].ID)
	require.Equal(t, "Nova Video", third.Models[0].Family)
	require.Equal(t, "2.6", third.Models[0].StartingPrice)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestJixuPublicCatalogRepository_FailSoftAndNegativeCache(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	// Table missing -> returns nil, nil and caches negative result for 60s.
	mock.ExpectQuery(`SELECT to_regclass\('public\.jixu_video_config'\) IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))

	repo := NewJixuPublicCatalogRepository(db).(*JixuPublicCatalogRepository)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	repo.nowFn = func() time.Time { return now }

	cat, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Nil(t, cat)
	cat2, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Nil(t, cat2)
	require.NoError(t, mock.ExpectationsWereMet())

	// After missing-table TTL expires, transient DB error is returned and NOT cached.
	now = now.Add(61 * time.Second)
	mock.ExpectQuery(`SELECT to_regclass\('public\.jixu_video_config'\) IS NOT NULL`).
		WillReturnError(errors.New("connection refused"))
	_, err = repo.GetPublicVideoCatalog(context.Background())
	require.Error(t, err)

	// Next call retries and handles sql.ErrNoRows cleanly.
	mock.ExpectQuery(`SELECT to_regclass\('public\.jixu_video_config'\) IS NOT NULL`).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(`^SELECT revision, config FROM jixu_video_config WHERE singleton$`).
		WillReturnError(sql.ErrNoRows)
	cat3, err := repo.GetPublicVideoCatalog(context.Background())
	require.NoError(t, err)
	require.Nil(t, cat3)
	require.NoError(t, mock.ExpectationsWereMet())

	// Ensure SQL constants never reference secret column.
	require.False(t, strings.Contains(strings.ToLower(jixuConfigRevisionSQL), "secret"))
	require.False(t, strings.Contains(strings.ToLower(jixuConfigSelectSQL), "secret"))
}

func TestJixuSanitizeDescription_PreservesFullModalText(t *testing.T) {
	medium := strings.Repeat("音", 600)
	gotMedium := jixuSanitizeDescription(medium)
	require.Equal(t, medium, gotMedium, "descriptions up to 1200 runes must not be truncated")

	over := strings.Repeat("画", 1250)
	gotOver := jixuSanitizeDescription(over)
	require.True(t, strings.HasSuffix(gotOver, "…"))
	require.Len(t, []rune(gotOver), 1201)
}

func TestJixuRetailModels_UnifiedH3AutoAndDisabledProviders(t *testing.T) {
	cfg := jixuSettings{
		Enabled:    true,
		Configured: true,
		Group:      30,
		Unit:       "0.01",
		Multiplier: "1.3",
		Models: []jixuEntry{
			{
				jixuModel: jixuModel{
					ID:           "lumen-h3-reference",
					Provider:     jixuProviderJixu,
					Name:         "Lumen · H3 · 贴合参考图",
					Family:       "Minimax H3 瞬映(ReelBox)",
					Capabilities: []string{jixuTextMode, jixuRefMode, "audio-input"},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"text-to-video":{"720p":20},"reference-to-video":{"720p":20}}}}`),
					Constraints:  json.RawMessage(`{"text-to-video":{"supportedAspectRatios":["16:9","9:16","1:1","4:3","3:4"],"supportedDurationSeconds":[2,3,4,5,6,7,8,9,10,11,12,13,14,15],"minimumDurationSeconds":2,"maximumDurationSeconds":15},"reference-to-video":{"supportedAspectRatios":["16:9","9:16","1:1","4:3","3:4"],"supportedDurationSeconds":[2,3,4,5,6,7,8,9,10,11,12,13,14,15],"minimumDurationSeconds":2,"maximumDurationSeconds":15,"maximumAudioCount":3}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"],"lockedSettings":["resolution"],"promptMaxLength":20000}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "lumen-h3-30s-stitch",
					Provider:     jixuProviderJixu,
					Name:         "Lumen · H3 · 30 秒长片",
					Family:       "Minimax H3 瞬映(ReelBox)",
					Capabilities: []string{jixuTextMode, jixuRefMode, "audio-input"},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"text-to-video":{"720p":20},"reference-to-video":{"720p":20}}}}`),
					Constraints:  json.RawMessage(`{"text-to-video":{"supportedAspectRatios":["16:9","9:16","1:1","4:3","3:4"],"supportedDurationSeconds":[16,17,18,19,20,21,22,23,24,25,26,27,28,29,30],"minimumDurationSeconds":16,"maximumDurationSeconds":30},"reference-to-video":{"supportedAspectRatios":["16:9","9:16","1:1","4:3","3:4"],"supportedDurationSeconds":[16,17,18,19,20,21,22,23,24,25,26,27,28,29,30],"minimumDurationSeconds":16,"maximumDurationSeconds":30,"maximumAudioCount":3}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"],"lockedSettings":["resolution"],"promptMaxLength":20000}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "lumen-h3-first-last-frame",
					Provider:     jixuProviderJixu,
					Name:         "Lumen · H3 · 首尾过渡",
					Family:       "Minimax H3 瞬映(ReelBox)",
					Capabilities: []string{jixuFrameMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"first-last-frame-to-video":{"720p":20}}}}`),
					Constraints:  json.RawMessage(`{"first-last-frame-to-video":{"supportedAspectRatios":["16:9","9:16","1:1","4:3","3:4"],"supportedDurationSeconds":[2,3,4,5,6,7,8],"minimumDurationSeconds":2,"maximumDurationSeconds":8}}`),
					Parameters:   json.RawMessage(`{"resolutions":["720p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
			{
				jixuModel: jixuModel{
					ID:           "happywan-480p-45s",
					Provider:     jixuProviderXingQiPan,
					Name:         "HappyWan-480p-45s",
					Family:       "HappyWan",
					Capabilities: []string{jixuImageMode},
					Pricing:      json.RawMessage(`{"video":{"billingUnit":"generation","modePrices":{"image-to-video":{"480p":18500}}}}`),
					Constraints:  json.RawMessage(`{"image-to-video":{"supportedAspectRatios":["9:16"]}}`),
					Parameters:   json.RawMessage(`{"resolutions":["480p"]}`),
				},
				Available: true,
				Enabled:   true,
			},
		},
	}
	all := func(string) bool { return true }
	models := cfg.retailModels(all)
	require.Equal(t, jixuH3AutoPublicID, models[0].ID)
	ref := models[0].Constraints[jixuRefMode]
	require.Equal(t, []string{"16:9", "9:16", "1:1", "4:3", "3:4"}, ref.Ratios)
	require.Len(t, ref.Durations, 29)
	require.Equal(t, 2, *ref.Min)
	require.Equal(t, 30, *ref.Max)
	require.NotNil(t, ref.MaxAudios)
	require.Equal(t, 3, *ref.MaxAudios)

	// Disabling xingqipan removes only xingqipan models, keeping jixu & minimax-h3-auto.
	cfg.DisabledProviders = []string{"xingqipan"}
	noXQP := cfg.retailModels(all)
	require.Len(t, noXQP, 4)
	for _, m := range noXQP {
		require.NotEqual(t, "happywan-480p-45s", m.ID)
	}

	// Disabling jixu removes jixu models and minimax-h3-auto, leaving only xingqipan.
	cfg.DisabledProviders = []string{"jixu"}
	noJixu := cfg.retailModels(all)
	require.Len(t, noJixu, 1)
	require.Equal(t, "happywan-480p-45s", noJixu[0].ID)

	// Non-ASCII upstream family (e.g. "娱乐") produces an ASCII video-* ID, and Seedance 2.6 tail strips cleanly.
	nonASCII := jixuModel{ID: "sargas-wan-3.0", Family: "娱乐"}
	require.True(t, strings.HasPrefix(nonASCII.autoID(), "video-"))
	require.True(t, jixuValidIDRe.MatchString(nonASCII.autoID()))
	require.Equal(t, "720P 满参", jixuMindSpacePublicTail("ms-seedance-2.6-720p-pro-sec"))
	require.Equal(t, "720P", jixuMindSpacePublicTail("ms-seedance-2.6-flash-720p-sec"))
}
