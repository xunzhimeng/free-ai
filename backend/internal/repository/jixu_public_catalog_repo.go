package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"golang.org/x/sync/singleflight"
)

const (
	jixuProviderJixu       = ""
	jixuProviderMindSpace  = "mindspace"
	jixuProviderXingQiPan  = "xingqipan"
	jixuMindSpaceScale     = int64(10000)
	jixuTextMode           = "text-to-video"
	jixuImageMode          = "image-to-video"
	jixuFrameMode          = "first-last-frame-to-video"
	jixuRefMode            = "reference-to-video"
	jixuH3AutoPublicID     = "minimax-h3-auto"
	jixuCatalogCacheTTL    = 15 * time.Second
	jixuMissingTableTTL    = 60 * time.Second
	jixuCatalogQueryTimeout = 5 * time.Second

	jixuConfigTableExistsSQL = `SELECT to_regclass('public.jixu_video_config') IS NOT NULL`
	// Never select jixu_video_config.secret from the public catalog projection.
	jixuConfigRevisionSQL = `SELECT revision FROM jixu_video_config WHERE singleton`
	jixuConfigSelectSQL   = `SELECT revision, config FROM jixu_video_config WHERE singleton`
	jixuVideoGroupSQL   = `SELECT g.id, g.name, COALESCE(g.description, ''), g.is_exclusive, COALESCE(g.model_allowlist::text, '')
FROM groups g
WHERE g.id = $1
  AND g.deleted_at IS NULL
  AND g.status = 'active'
  AND g.platform = 'openai'
  AND g.subscription_type = 'standard'
  AND g.allow_image_generation
  AND NOT EXISTS (SELECT 1 FROM account_groups ag WHERE ag.group_id = g.id)`
)

var (
	jixuDecimalRe       = regexp.MustCompile(`^(0|[1-9][0-9]{0,5})(\.[0-9]{1,6})?$`)
	jixuValidIDRe       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:/-]{0,159}$`)
	jixuRatioRe         = regexp.MustCompile(`^[1-9][0-9]{0,3}:[1-9][0-9]{0,3}$`)
	jixuQualityRe       = regexp.MustCompile(`^[1-9][0-9]{0,4}[pk]$`)
	jixuDescGuideLineRe = regexp.MustCompile(`(?i)[^。；\n]*(?:https?://|/docs/|using-studio|防踩坑指南|提示词与[^。；\n]*指南|coolhs|极序|jixu|reelbox|瞬映|mindspace|ccwu\.cc|灵境)[^。；\n]*[。；]?`)
	jixuDescURLRe       = regexp.MustCompile(`(?i)(?:https?://|/docs/)\S+`)
	jixuDescTagDropRe   = regexp.MustCompile(`【(?:严肃禁黄|官网直出[^】]*|稳定直出|官方[^】]*|特价[^】]*|限时[^】]*)】`)
	jixuDescSilentRe    = regexp.MustCompile(`（无音轨；[^）]*）`)
	jixuDescVendorRe    = regexp.MustCompile(`(?i)\b(?:mimosa|aurora|acrux|cygnus|lumen|atria|capella|aldebaran|sirius|orion|vega|rigel|lyra|regulus|canopus|fomalhaut|antares|deneb|arcturus|aquila)\b`)
	jixuDescSpaceRe     = regexp.MustCompile(`\s+`)
	jixuDescPunctRe     = regexp.MustCompile(`([，、；。]){2,}`)
)

var jixuVideoIDs = map[string]string{
	"acrux-happywan":                   "happywan-lite-sec",
	"acrux-happywan-item":              "happywan-lite-clip",
	"atria-happywan":                   "happywan-flash-sec",
	"aurora-happywan-sec":              "happywan-standard-sec",
	"aurora-happywan":                  "happywan-standard-clip",
	"antares-happywan":                 "happywan-plus-sec",
	"cygnus-happywan-720p":             "happywan-720p-clip",
	"mimosa-happywan-i2v":              "happywan-720p-storyboard",
	"mimosa-happywan-r2v":              "happywan-720p-direct",
	"aquila-wan-3-video":               "wan-3.0-enhanced-sec",
	"mimosa-wan-3.0-i2v":               "wan-3.0-720p-storyboard",
	"mimosa-wan-3.0-r2v":               "wan-3.0-720p-direct",
	"orion-wan-3-qs":                   "wan-3.0-native-sec",
	"vega-wan-3-1080p":                 "wan-3.0-hd-sec",
	"antares-wan3-nsfw":                "wan-3.0-nsfw",
	"lumen-wan-animate":                "wan-animate",
	"aquila-seedance-2.0-fast":         "seedance-2.0-fast-sec",
	"atria-seedance-2.0-fast":          "seedance-2.0-fast-720p-d",
	"capella-seedance-2.0-fast-720p":   "seedance-2.0-fast-720p-b",
	"cygnus-seedance-2.0-720p":         "seedance-2.0-fast-720p-c",
	"orion-seedance-2.0-fast-720p":     "seedance-2.0-fast-720p-a",
	"sirius-seedance-2.0-fast":         "seedance-2.0-fast-720p-e",
	"aldebaran-seedance-2.5-flash":     "seedance-2.5-flash-720p-b",
	"arcturus-seedance-2.5-flash-720p": "seedance-2.5-flash-720p-d",
	"atria-seedance-2.5-flash":         "seedance-2.5-flash-720p-c",
	"capella-seedance-2.5-value":       "seedance-2.5-flash-720p-a",
	"atria-seedance-2.5-full":          "seedance-2.5-max-b",
	"capella-seedance-2.5-hf":          "seedance-2.5-hd-sec",
	"capella-seedance-2.5-full":        "seedance-2.5-720p-a",
	"aurora-seedance-2.5-full":         "seedance-2.5-720p-b",
	"cygnus-seedance-2.5-max":          "seedance-2.5-max",
	"deneb-seedance-2.5-720p-a":        "seedance-2.5-720p-c",
	"lyra-seedance-2.5-480p":           "seedance-2.5-480p",
	"rigel-seedance-2.5-per-second":    "seedance-2.5-4k-sec",
	"rigel-seedance-2.5-stable":        "seedance-2.5-4k-clip",
	"canopus-minimax-h3-2k":            "minimax-h3-2k-t2v",
	"regulus-minimax-h3-i2v":           "minimax-h3-i2v",
	"regulus-minimax-h3-t2v":           "minimax-h3-t2v",
	"rigel-minimax-h3-official":        "minimax-h3-1440p",
	"fomalhaut-muse-video":             "muse-video-720p",
}

var jixuH3Scenes = map[string]string{
	"15s":                 "15 秒横屏",
	"15s-portrait":        "15 秒竖屏",
	"20s-stitch":          "20 秒拼接横屏",
	"20s-stitch-portrait": "20 秒拼接竖屏",
	"30s-stitch":          "30 秒拼接横屏",
	"30s-stitch-portrait": "30 秒拼接竖屏",
	"dialogue-scene":      "对白场景",
	"first-last-frame":    "首尾帧过渡",
	"lipsync":             "口型同步",
	"martial-arts":        "动作场景",
	"mood-film":           "氛围短片",
	"reference":           "参考图",
	"upscale":             "高精重绘",
	"upscale-fast":        "快速增强",
}

var jixuPublicWords = map[string]string{
	"sec":        " ",
	"clip":       " ",
	"i2v":        "图生视频",
	"t2v":        "文生视频",
	"direct":     "直出",
	"storyboard": "首帧引导",
	"standard":   "标准",
	"lite":       "轻量",
	"enhanced":   "增强",
	"native":     "原生",
	"fast":       "Fast",
	"flash":      "Flash",
	"plus":       "Plus",
	"max":        "Max",
}

var jixuH3AutoTargetIDs = []string{
	"lumen-h3-reference",
	"lumen-h3-15s",
	"lumen-h3-15s-portrait",
	"lumen-h3-20s-stitch",
	"lumen-h3-20s-stitch-portrait",
	"lumen-h3-30s-stitch",
	"lumen-h3-30s-stitch-portrait",
	"lumen-h3-first-last-frame",
}

type jixuH3RuleMeta struct {
	Ratios    []string `json:"supportedAspectRatios"`
	Durations []int    `json:"supportedDurationSeconds"`
	Min       int      `json:"minimumDurationSeconds"`
	Max       int      `json:"maximumDurationSeconds"`
	MaxAudios *int     `json:"maximumAudioCount"`
}

func jixuH3PrimaryRule(e jixuEntry) (jixuH3RuleMeta, bool) {
	var rules map[string]jixuH3RuleMeta
	if json.Unmarshal(e.Constraints, &rules) != nil {
		return jixuH3RuleMeta{}, false
	}
	if r, ok := rules[jixuRefMode]; ok {
		return r, true
	}
	if r, ok := rules[jixuTextMode]; ok {
		return r, true
	}
	return jixuH3RuleMeta{}, false
}

func jixuH3LocksAspectRatio(e jixuEntry) bool {
	var params struct {
		Locked []string `json:"lockedSettings"`
	}
	if json.Unmarshal(e.Parameters, &params) == nil && slices.Contains(params.Locked, "aspectRatio") {
		return true
	}
	if r, ok := jixuH3PrimaryRule(e); ok {
		return len(r.Ratios) == 0
	}
	return true
}

func jixuH3SupportedRatios(e jixuEntry) []string {
	if jixuH3LocksAspectRatio(e) {
		return nil
	}
	r, ok := jixuH3PrimaryRule(e)
	if !ok {
		return nil
	}
	return r.Ratios
}

func jixuH3SupportsDuration(e jixuEntry, sec int) bool {
	r, ok := jixuH3PrimaryRule(e)
	if !ok {
		return false
	}
	if len(r.Durations) > 0 {
		return slices.Contains(r.Durations, sec)
	}
	if r.Min > 0 && sec < r.Min {
		return false
	}
	if r.Max > 0 && sec > r.Max {
		return false
	}
	return r.Min > 0 || r.Max > 0
}

func jixuH3MaxAudios(e jixuEntry) int {
	var rules map[string]jixuH3RuleMeta
	if json.Unmarshal(e.Constraints, &rules) != nil {
		return 0
	}
	if r, ok := rules[jixuRefMode]; ok && r.MaxAudios != nil && *r.MaxAudios > 0 {
		return *r.MaxAudios
	}
	return 0
}

var jixuStandardModes = []string{
	jixuTextMode,
	jixuImageMode,
	jixuFrameMode,
	jixuRefMode,
}

type jixuCatalogCacheEntry struct {
	tableExists bool
	revision    int64
	catalog     *service.VideoPlazaCatalog
	expiresAt   time.Time
}

// JixuPublicCatalogRepository provides a read-only, fail-soft, cached retail
// projection of sub2api-jixu video models for Model Plaza.
type JixuPublicCatalogRepository struct {
	db       *sql.DB
	cacheTTL time.Duration
	nowFn    func() time.Time

	mu    sync.RWMutex
	cache *jixuCatalogCacheEntry
	sf    singleflight.Group
}

// NewJixuPublicCatalogRepository constructs the read-only video catalog reader.
func NewJixuPublicCatalogRepository(db *sql.DB) service.VideoCatalogReader {
	return &JixuPublicCatalogRepository{
		db:       db,
		cacheTTL: jixuCatalogCacheTTL,
		nowFn:    time.Now,
	}
}

func (r *JixuPublicCatalogRepository) now() time.Time {
	if r != nil && r.nowFn != nil {
		return r.nowFn()
	}
	return time.Now()
}

// GetPublicVideoCatalog reads the live retail video catalog from jixu_video_config
// with a short 15s TTL and singleton revision check so online model updates appear
// immediately while avoiding repeated JSON parsing when unchanged. Returns (nil, nil)
// on non-jixu installations or when the video catalog / dedicated group is disabled.
func (r *JixuPublicCatalogRepository) GetPublicVideoCatalog(ctx context.Context) (*service.VideoPlazaCatalog, error) {
	if r == nil || r.db == nil {
		return nil, nil
	}
	r.mu.RLock()
	ttl := r.cacheTTL
	entry := r.cache
	r.mu.RUnlock()

	if ttl <= 0 {
		loaded, _, _, err := r.load(ctx)
		return loaded, err
	}

	now := r.now()
	if entry != nil && now.Before(entry.expiresAt) {
		if !entry.tableExists {
			return nil, nil
		}
		rev, err := r.currentRevision(ctx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				r.mu.Lock()
				if r.cacheTTL == ttl {
					r.cache = &jixuCatalogCacheEntry{
						tableExists: true,
						revision:    -1,
						catalog:     nil,
						expiresAt:   r.now().Add(ttl),
					}
				}
				r.mu.Unlock()
				return nil, nil
			}
			return nil, err
		}
		if rev == entry.revision {
			return entry.catalog.Clone(), nil
		}
	}

	val, err, _ := r.sf.Do("catalog", func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), jixuCatalogQueryTimeout)
		defer cancel()

		loaded, exists, rev, loadErr := r.load(loadCtx)
		if loadErr != nil {
			return nil, loadErr
		}
		r.mu.Lock()
		if r.cacheTTL == ttl {
			entryTTL := ttl
			if !exists {
				entryTTL = jixuMissingTableTTL
			}
			r.cache = &jixuCatalogCacheEntry{
				tableExists: exists,
				revision:    rev,
				catalog:     loaded,
				expiresAt:   r.now().Add(entryTTL),
			}
		}
		r.mu.Unlock()
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	catalog, _ := val.(*service.VideoPlazaCatalog)
	return catalog.Clone(), nil
}

func (r *JixuPublicCatalogRepository) currentRevision(ctx context.Context) (int64, error) {
	queryCtx, cancel := context.WithTimeout(ctx, jixuCatalogQueryTimeout)
	defer cancel()
	var rev int64
	if err := r.db.QueryRowContext(queryCtx, jixuConfigRevisionSQL).Scan(&rev); err != nil {
		return 0, err
	}
	return rev, nil
}

func (r *JixuPublicCatalogRepository) load(ctx context.Context) (*service.VideoPlazaCatalog, bool, int64, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, jixuConfigTableExistsSQL).Scan(&exists); err != nil {
		return nil, false, 0, fmt.Errorf("check jixu_video_config table: %w", err)
	}
	if !exists {
		return nil, false, 0, nil
	}

	var (
		rev       int64
		rawConfig []byte
	)
	if err := r.db.QueryRowContext(ctx, jixuConfigSelectSQL).Scan(&rev, &rawConfig); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, -1, nil
		}
		return nil, true, 0, fmt.Errorf("query jixu_video_config: %w", err)
	}

	var cfg jixuSettings
	if err := json.Unmarshal(rawConfig, &cfg); err != nil {
		return nil, true, 0, fmt.Errorf("decode jixu_video_config: %w", err)
	}
	if !cfg.Enabled || !cfg.Configured || cfg.Group <= 0 {
		return nil, true, rev, nil
	}

	var (
		groupID          int64
		groupName        string
		groupDescription string
		isExclusive      bool
		allowlistRaw     string
	)
	if err := r.db.QueryRowContext(ctx, jixuVideoGroupSQL, cfg.Group).Scan(
		&groupID,
		&groupName,
		&groupDescription,
		&isExclusive,
		&allowlistRaw,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, true, rev, nil
		}
		return nil, true, 0, fmt.Errorf("query dedicated video group: %w", err)
	}

	var allowlist service.GroupModelAllowlist
	if trimmed := strings.TrimSpace(allowlistRaw); trimmed != "" && trimmed != "null" {
		if err := json.Unmarshal([]byte(trimmed), &allowlist); err != nil {
			return nil, true, 0, fmt.Errorf("decode dedicated video group allowlist: %w", err)
		}
	}

	models := cfg.retailModels(allowlist.Allows)
	if len(models) == 0 {
		return nil, true, rev, nil
	}
	return &service.VideoPlazaCatalog{
		GroupID:          groupID,
		GroupName:        groupName,
		GroupDescription: groupDescription,
		IsExclusive:      isExclusive,
		Models:           models,
	}, true, rev, nil
}

// jixuModel intentionally omits upstream_id and key_index so internal routing
// metadata is never decoded or forwarded.
type jixuModel struct {
	ID           string          `json:"id"`
	Provider     string          `json:"provider,omitempty"`
	Name         string          `json:"name"`
	Family       string          `json:"family"`
	Description  string          `json:"description,omitempty"`
	Capabilities []string        `json:"capabilities"`
	Pricing      json.RawMessage `json:"pricing"`
	Constraints  json.RawMessage `json:"constraints"`
	Parameters   json.RawMessage `json:"parameters"`
}

type jixuEntry struct {
	jixuModel
	Available  bool   `json:"available"`
	Enabled    bool   `json:"enabled"`
	Alias      string `json:"alias"`
	Multiplier string `json:"multiplier"`
}

func (e jixuEntry) publicID() string {
	if e.Alias != "" {
		return e.Alias
	}
	return e.autoID()
}

type jixuSettings struct {
	Configured                    bool        `json:"configured"`
	Enabled                       bool        `json:"enabled"`
	Group                         int64       `json:"group_id"`
	Unit                          string      `json:"unit_price"`
	MindSpaceRate                 string      `json:"mindspace_rate,omitempty"`
	XingQiPanRate                 string      `json:"xingqipan_rate,omitempty"`
	Multiplier                    string      `json:"multiplier"`
	MultiplierSecond              string      `json:"multiplier_second,omitempty"`
	MultiplierGeneration          string      `json:"multiplier_generation,omitempty"`
	MindSpaceMultiplier           string      `json:"mindspace_multiplier,omitempty"`
	MindSpaceMultiplierSecond     string      `json:"mindspace_multiplier_second,omitempty"`
	MindSpaceMultiplierGeneration string      `json:"mindspace_multiplier_generation,omitempty"`
	XingQiPanMultiplier           string      `json:"xingqipan_multiplier,omitempty"`
	XingQiPanMultiplierSecond     string      `json:"xingqipan_multiplier_second,omitempty"`
	XingQiPanMultiplierGeneration string      `json:"xingqipan_multiplier_generation,omitempty"`
	Families                      []string    `json:"families"`
	DisabledProviders             []string    `json:"disabled_providers,omitempty"`
	Models                        []jixuEntry `json:"models"`
}

type jixuVideoTariff struct {
	Video struct {
		Unit      string                      `json:"billingUnit"`
		Modes     map[string]map[string]int64 `json:"modePrices"`
		Reference map[string]int64            `json:"referenceVideoSecondPrices"`
		Charge    bool                        `json:"chargeReferenceVideoDuration"`
		Tier      any                         `json:"tierPrices"`
		Extra     any                         `json:"surcharges"`
	} `json:"video"`
}

func (s jixuSettings) mindspaceRate() string {
	if jixuPositive(s.MindSpaceRate) {
		return s.MindSpaceRate
	}
	return "1"
}

func (s jixuSettings) xingqipanRate() string {
	if jixuPositive(s.XingQiPanRate) {
		return s.XingQiPanRate
	}
	return "1"
}

func (s jixuSettings) hasRateFor(m jixuModel) bool {
	if m.Provider == jixuProviderMindSpace {
		return jixuPositive(s.mindspaceRate())
	}
	if m.Provider == jixuProviderXingQiPan {
		return jixuPositive(s.xingqipanRate())
	}
	return jixuPositive(s.Unit)
}

func (s jixuSettings) familyAllowed(m jixuModel) bool {
	if len(s.Families) == 0 {
		return true
	}
	raw := strings.TrimSpace(m.Family)
	norm := m.familyLabel()
	for _, f := range s.Families {
		if f == raw || f == norm || strings.EqualFold(f, raw) || strings.EqualFold(f, norm) {
			return true
		}
	}
	return false
}

func jixuProviderKey(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", "jixu":
		return "jixu"
	case jixuProviderMindSpace:
		return jixuProviderMindSpace
	case jixuProviderXingQiPan:
		return jixuProviderXingQiPan
	default:
		return strings.ToLower(strings.TrimSpace(provider))
	}
}

func (s jixuSettings) providerDisabled(provider string) bool {
	return slices.Contains(s.DisabledProviders, jixuProviderKey(provider))
}

func (s jixuSettings) visible(m jixuEntry) bool {
	return m.Enabled && m.Available && !s.providerDisabled(m.Provider) && s.familyAllowed(m.jixuModel)
}

func (s jixuSettings) effectiveMultiplier(m jixuEntry) string {
	if m.Multiplier != "" {
		return m.Multiplier
	}
	if m.Provider == jixuProviderMindSpace {
		switch jixuBillingUnit(m.jixuModel) {
		case "second":
			if s.MindSpaceMultiplierSecond != "" {
				return s.MindSpaceMultiplierSecond
			}
		case "generation":
			if s.MindSpaceMultiplierGeneration != "" {
				return s.MindSpaceMultiplierGeneration
			}
		}
		if s.MindSpaceMultiplier != "" {
			return s.MindSpaceMultiplier
		}
	}
	if m.Provider == jixuProviderXingQiPan {
		switch jixuBillingUnit(m.jixuModel) {
		case "second":
			if s.XingQiPanMultiplierSecond != "" {
				return s.XingQiPanMultiplierSecond
			}
		case "generation":
			if s.XingQiPanMultiplierGeneration != "" {
				return s.XingQiPanMultiplierGeneration
			}
		}
		if s.XingQiPanMultiplier != "" {
			return s.XingQiPanMultiplier
		}
	}
	switch jixuBillingUnit(m.jixuModel) {
	case "second":
		if s.MultiplierSecond != "" {
			return s.MultiplierSecond
		}
	case "generation":
		if s.MultiplierGeneration != "" {
			return s.MultiplierGeneration
		}
	}
	return s.Multiplier
}

func (s jixuSettings) retailModels(allowed func(string) bool) []service.VideoPlazaModel {
	out := make([]service.VideoPlazaModel, 0, len(s.Models)+1)
	if !s.Enabled || !s.Configured {
		return out
	}
	if allowed == nil {
		allowed = func(string) bool { return true }
	}
	if auto := s.h3AutoRetailModel(allowed); auto != nil {
		out = append(out, *auto)
	}
	for _, m := range s.Models {
		if !s.visible(m) || !allowed(m.publicID()) {
			continue
		}
		public := m.publicModel()
		if public == nil {
			continue
		}
		rate := s.effectiveMultiplier(m)
		if !jixuPositive(rate) || !s.hasRateFor(m.jixuModel) {
			continue
		}
		cnyRate := s.mindspaceRate()
		if m.Provider == jixuProviderXingQiPan {
			cnyRate = s.xingqipanRate()
		}
		public.Prices, public.ChargeReferenceDuration = jixuRetailTable(m, s.Unit, cnyRate, rate)
		public.StartingPrice = jixuStartingPrice(public)
		out = append(out, *public)
	}
	return out
}

func (s jixuSettings) h3AutoTargets(allowed func(string) bool) map[string]jixuEntry {
	if !s.Enabled || !s.Configured || (allowed != nil && !allowed(jixuH3AutoPublicID)) {
		return nil
	}
	found := make(map[string]jixuEntry, len(jixuH3AutoTargetIDs))
	for _, e := range s.Models {
		if e.Provider != jixuProviderJixu || !s.visible(e) {
			continue
		}
		if !slices.Contains(jixuH3AutoTargetIDs, e.ID) {
			continue
		}
		if allowed != nil && !allowed(e.publicID()) {
			continue
		}
		found[e.ID] = e
	}
	hasRoute := false
	for _, id := range []string{
		"lumen-h3-reference",
		"lumen-h3-15s", "lumen-h3-15s-portrait",
		"lumen-h3-20s-stitch", "lumen-h3-20s-stitch-portrait",
		"lumen-h3-30s-stitch", "lumen-h3-30s-stitch-portrait",
	} {
		if _, ok := found[id]; ok {
			hasRoute = true
			break
		}
	}
	if !hasRoute {
		return nil
	}
	return found
}

func (s jixuSettings) h3AutoRetailModel(allowed func(string) bool) *service.VideoPlazaModel {
	targets := s.h3AutoTargets(allowed)
	if len(targets) == 0 || !jixuPositive(s.Unit) {
		return nil
	}
	baseEntry, ok := jixuFirstTarget(
		targets,
		"lumen-h3-reference",
		"lumen-h3-15s", "lumen-h3-15s-portrait",
		"lumen-h3-20s-stitch", "lumen-h3-20s-stitch-portrait",
		"lumen-h3-30s-stitch", "lumen-h3-30s-stitch-portrait",
	)
	if !ok {
		return nil
	}
	rate := s.effectiveMultiplier(baseEntry)
	if !jixuPositive(rate) {
		return nil
	}

	routeIDs := []string{
		"lumen-h3-reference",
		"lumen-h3-15s", "lumen-h3-15s-portrait",
		"lumen-h3-20s-stitch", "lumen-h3-20s-stitch-portrait",
		"lumen-h3-30s-stitch", "lumen-h3-30s-stitch-portrait",
	}
	ratioSet := map[string]bool{}
	maxAudios := 0
	for _, id := range routeIDs {
		e, ok := targets[id]
		if !ok {
			continue
		}
		maxAudios = max(maxAudios, jixuH3MaxAudios(e))
		if supported := jixuH3SupportedRatios(e); len(supported) > 0 {
			for _, r := range supported {
				ratioSet[r] = true
			}
			continue
		}
		if strings.HasSuffix(id, "-portrait") {
			ratioSet["9:16"] = true
		} else {
			ratioSet["16:9"] = true
		}
	}
	ratios := make([]string, 0, 5)
	for _, r := range []string{"16:9", "9:16", "1:1", "4:3", "3:4"} {
		if ratioSet[r] {
			ratios = append(ratios, r)
		}
	}
	stitch30, hasStitch30 := targets["lumen-h3-30s-stitch"]
	has15 := jixuHasAnyKey(targets, "lumen-h3-reference", "lumen-h3-15s", "lumen-h3-15s-portrait")
	has20 := jixuHasAnyKey(targets, "lumen-h3-20s-stitch", "lumen-h3-20s-stitch-portrait") || (hasStitch30 && jixuH3SupportsDuration(stitch30, 16))
	has30 := jixuHasAnyKey(targets, "lumen-h3-30s-stitch", "lumen-h3-30s-stitch-portrait")
	minDur, maxDur := 30, 0
	var durs []int
	if has15 {
		minDur = min(minDur, 2)
		maxDur = max(maxDur, 15)
		for i := 2; i <= 15; i++ {
			durs = append(durs, i)
		}
	}
	if has20 {
		minDur = min(minDur, 16)
		maxDur = max(maxDur, 20)
		for i := 16; i <= 20; i++ {
			durs = append(durs, i)
		}
	}
	if has30 {
		minDur = min(minDur, 21)
		maxDur = max(maxDur, 30)
		for i := 21; i <= 30; i++ {
			durs = append(durs, i)
		}
	}

	caps := []string{jixuTextMode, jixuRefMode}
	refConstraint := service.VideoPlazaConstraint{
		Ratios:    append([]string(nil), ratios...),
		Durations: append([]int(nil), durs...),
		Min:       jixuIntPtr(minDur),
		Max:       jixuIntPtr(maxDur),
		MinImages: jixuIntPtr(0),
		MaxImages: jixuIntPtr(9),
		MinVideos: jixuIntPtr(0),
		MaxVideos: jixuIntPtr(3),
	}
	if maxAudios > 0 {
		refConstraint.MinAudios = jixuIntPtr(0)
		refConstraint.MaxAudios = jixuIntPtr(maxAudios)
	}
	constraints := map[string]service.VideoPlazaConstraint{
		jixuTextMode: {
			Ratios:    append([]string(nil), ratios...),
			Durations: append([]int(nil), durs...),
			Min:       jixuIntPtr(minDur),
			Max:       jixuIntPtr(maxDur),
			MinImages: jixuIntPtr(0),
			MaxImages: jixuIntPtr(0),
			MinVideos: jixuIntPtr(0),
			MaxVideos: jixuIntPtr(0),
		},
		jixuRefMode: refConstraint,
	}

	rows, chargeRef := jixuRetailTable(baseEntry, s.Unit, s.mindspaceRate(), rate)
	if flf, hasFLF := targets["lumen-h3-first-last-frame"]; hasFLF {
		caps = append(caps, jixuFrameMode)
		constraints[jixuFrameMode] = service.VideoPlazaConstraint{
			Ratios:    []string{"16:9", "9:16", "1:1", "4:3", "3:4"},
			Durations: []int{2, 3, 4, 5, 6, 7, 8},
			Min:       jixuIntPtr(2),
			Max:       jixuIntPtr(8),
			MinImages: jixuIntPtr(2),
			MaxImages: jixuIntPtr(2),
			MinVideos: jixuIntPtr(0),
			MaxVideos: jixuIntPtr(0),
		}
		flfRate := s.effectiveMultiplier(flf)
		if jixuPositive(flfRate) {
			flfRows, _ := jixuRetailTable(flf, s.Unit, s.mindspaceRate(), flfRate)
			rows = append(rows, flfRows...)
		}
	}

	model := &service.VideoPlazaModel{
		ID:                      jixuH3AutoPublicID,
		Name:                    "MiniMax H3 · 自动模式 · 按条",
		Family:                  "MiniMax H3",
		Description:             "智能自动路由：支持横/竖/方全画幅与参考图/视频/音频，按时长自动选择 2–15 秒单段直出或 16–30 秒两段拼接（自动补全两段分隔与素材引用）；传入首尾帧自动切换首尾帧过渡。按条固定计费，生成失败自动退费。",
		Capabilities:            caps,
		BillingUnit:             "generation",
		Resolutions:             []string{"720p"},
		PromptMaxLength:         20000,
		Constraints:             constraints,
		Prices:                  rows,
		ChargeReferenceDuration: chargeRef,
	}
	model.StartingPrice = jixuStartingPrice(model)
	return model
}

func (e jixuEntry) publicModel() *service.VideoPlazaModel {
	var p struct {
		Resolutions []string `json:"resolutions"`
		Max         int      `json:"promptMaxLength,omitempty"`
		Locked      []string `json:"lockedSettings,omitempty"`
	}
	var rules map[string]service.VideoPlazaConstraint
	if json.Unmarshal(e.Parameters, &p) != nil || json.Unmarshal(e.Constraints, &rules) != nil {
		return nil
	}
	resolutions := make([]string, 0, len(p.Resolutions))
	for _, v := range p.Resolutions {
		if jixuQualityRe.MatchString(v) {
			resolutions = append(resolutions, v)
		}
	}
	var locked []string
	for _, v := range p.Locked {
		switch v {
		case "resolution", "aspectRatio", "duration":
			locked = append(locked, v)
		}
	}
	caps := make([]string, 0, len(e.Capabilities))
	filtered := make(map[string]service.VideoPlazaConstraint)
	for _, v := range e.Capabilities {
		switch v {
		case jixuTextMode, jixuImageMode, jixuFrameMode, jixuRefMode:
			caps = append(caps, v)
			if r, ok := rules[v]; ok {
				filtered[v] = jixuCleanConstraint(r)
			}
		}
	}
	if len(caps) == 0 || len(resolutions) == 0 {
		return nil
	}
	model := &service.VideoPlazaModel{
		ID:              e.publicID(),
		Name:            e.publicName(),
		Family:          e.familyLabel(),
		Description:     jixuSanitizeDescription(e.Description),
		Capabilities:    caps,
		BillingUnit:     jixuBillingUnit(e.jixuModel),
		Resolutions:     resolutions,
		LockedSettings:  locked,
		Constraints:     filtered,
		Prices:          []service.VideoPlazaPrice{},
	}
	if p.Max > 0 {
		model.PromptMaxLength = p.Max
	}
	if model.BillingUnit != "generation" && model.BillingUnit != "second" {
		model.BillingUnit = ""
	}
	return model
}

func jixuCleanConstraint(in service.VideoPlazaConstraint) service.VideoPlazaConstraint {
	out := in.Clone()
	if in.Ratios != nil {
		ratios := make([]string, 0, len(in.Ratios))
		for _, v := range in.Ratios {
			if jixuRatioRe.MatchString(v) || v == "adaptive" || v == "auto" {
				ratios = append(ratios, v)
			}
		}
		out.Ratios = ratios
	}
	if len(in.ByResolution) > 0 {
		byRes := make(map[string]service.VideoPlazaConstraint, len(in.ByResolution))
		for k, v := range in.ByResolution {
			if !jixuQualityRe.MatchString(k) {
				continue
			}
			v.ByResolution = nil
			byRes[k] = jixuCleanConstraint(v)
		}
		if len(byRes) > 0 {
			out.ByResolution = byRes
		} else {
			out.ByResolution = nil
		}
	} else {
		out.ByResolution = nil
	}
	return out
}

func (m jixuModel) familyLabel() string {
	trimmed := strings.TrimSpace(m.Family)
	lower := strings.ToLower(trimmed)
	switch lower {
	case "happywan":
		return "HappyWan"
	case "wan", "wan 3", "wan 3.0", "wan3":
		return "Wan 3.0"
	case "seedance 2.0":
		return "Seedance 2.0"
	case "seedance 2.5":
		return "Seedance 2.5"
	case "seedance 2.5 flash":
		return "Seedance 2.5 Flash"
	case "seedance 2.6":
		return "Seedance 2.6"
	case "seedance 2.6 flash":
		return "Seedance 2.6 Flash"
	case "minimax h3", "minimax h3 瞬映(reelbox)", "minimax h3(其他)":
		return "MiniMax H3"
	case "muse", "muse video":
		return "Muse Video"
	case "kling v4", "kling":
		return "Kling V4"
	}
	if strings.HasPrefix(lower, "minimax h3") || strings.HasPrefix(lower, "minimax ") || lower == "minimax" {
		return "MiniMax H3"
	}
	if strings.HasPrefix(lower, "kling") {
		return "Kling V4"
	}
	if strings.HasPrefix(lower, "wan 3") || strings.HasPrefix(lower, "wan3") || strings.HasPrefix(lower, "wan-3") {
		return "Wan 3.0"
	}
	if strings.HasPrefix(lower, "seedance ") || strings.HasPrefix(lower, "wan ") || strings.HasPrefix(lower, "happywan") {
		return trimmed
	}
	if m.ID == "fomalhaut-muse-video" {
		return "Muse Video"
	}
	if trimmed != "" && !strings.ContainsAny(trimmed, "<>\"'`") {
		return trimmed
	}
	return "Video"
}

func jixuASCIIFamilySlug(label string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(label) {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlnum || r == '.' {
			b.WriteRune(r)
			prevDash = false
		} else if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-.")
	if slug == "" {
		return "video"
	}
	return slug
}

func (m jixuModel) autoID() string {
	if (m.Provider == jixuProviderMindSpace || m.Provider == jixuProviderXingQiPan) && jixuValidIDRe.MatchString(m.ID) {
		return m.ID
	}
	if id := jixuVideoIDs[m.ID]; id != "" {
		return id
	}
	if scene, ok := strings.CutPrefix(m.ID, "lumen-h3-"); ok && jixuH3Scenes[scene] != "" {
		return "minimax-h3-" + scene
	}
	sum := sha256.Sum256([]byte(m.ID))
	return fmt.Sprintf("%s-%x", jixuASCIIFamilySlug(m.familyLabel()), sum[:5])
}

func (e jixuEntry) publicName() string {
	if e.Alias != "" {
		return e.Alias
	}
	title := e.familyLabel()
	var label string
	switch e.Provider {
	case jixuProviderMindSpace:
		label = jixuMindSpacePublicTail(e.publicID())
	case jixuProviderXingQiPan:
		label = jixuXQPPublicTail(e.publicID())
	default:
		tail := strings.TrimPrefix(e.publicID(), strings.ReplaceAll(strings.ToLower(title), " ", "-")+"-")
		label = jixuH3Scenes[tail]
		if label == "" {
			parts := strings.Split(tail, "-")
			for i, s := range parts {
				if v := jixuPublicWords[s]; v != "" {
					parts[i] = v
				} else {
					parts[i] = strings.ToUpper(s)
				}
			}
			label = strings.Join(parts, " ")
		}
	}
	label = strings.TrimSpace(label)
	switch jixuBillingUnit(e.jixuModel) {
	case "second":
		if label != "" {
			label += " · 按秒"
		} else {
			label = "按秒"
		}
	case "generation":
		if label != "" {
			label += " · 按条"
		} else {
			label = "按条"
		}
	}
	if label == "" {
		return title
	}
	return title + " · " + strings.TrimSpace(label)
}

func jixuMindSpacePublicTail(id string) string {
	s := strings.TrimPrefix(id, "ms-")
	for _, suf := range []string{"-sec", "-clip"} {
		s = strings.TrimSuffix(s, suf)
	}
	for _, pref := range []string{
		"seedance-2.6-flash-",
		"seedance-2.6-",
		"seedance-2.5-flash-",
		"seedance-2.5-",
		"seedance-2.0-",
		"happywan-",
		"wan-3.0-",
		"minimax-h3-",
		"kling-v4-",
		"muse-",
	} {
		if strings.HasPrefix(s, pref) {
			s = strings.TrimPrefix(s, pref)
			break
		}
	}
	if s == "muse" || s == "" {
		return ""
	}
	words := map[string]string{
		"pro":   "满参",
		"eco":   "经济版",
		"fast":  "Fast",
		"mini":  "Mini",
		"flash": "Flash",
		"480p":  "480P",
		"720p":  "720P",
		"768p":  "768P",
		"1080p": "1080P",
		"2k":    "2K",
		"4k":    "4K",
	}
	parts := strings.Split(s, "-")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		if w, ok := words[p]; ok {
			out = append(out, w)
		} else {
			out = append(out, strings.ToUpper(p))
		}
	}
	return strings.Join(out, " ")
}

func jixuXQPPublicTail(id string) string {
	s := strings.TrimPrefix(strings.ToLower(id), "happywan-")
	s = strings.TrimPrefix(s, "seedance-2.6-flash-")
	s = strings.TrimPrefix(s, "seedance-2.6-")
	s = strings.TrimPrefix(s, "seedance-2.5-flash-")
	s = strings.TrimPrefix(s, "seedance-2.5-")
	s = strings.TrimPrefix(s, "seedance-2.0-")
	s = strings.TrimPrefix(s, "wan-3.0-")
	s = strings.TrimPrefix(s, "minimax-h3-")
	s = strings.TrimPrefix(s, "kling-")
	parts := strings.Split(s, "-")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "xqp" || p == "clip" || p == "sec" {
			continue
		}
		switch {
		case p == "480p" || p == "720p" || p == "768p" || p == "1080p" || p == "2k" || p == "4k":
			out = append(out, strings.ToUpper(p))
		case strings.HasSuffix(p, "s") && len(p) <= 3:
			if n, err := strconv.Atoi(strings.TrimSuffix(p, "s")); err == nil && n > 0 {
				out = append(out, fmt.Sprintf("%d秒", n))
				continue
			}
			out = append(out, strings.ToUpper(p))
		default:
			if v := jixuPublicWords[p]; v != "" && strings.TrimSpace(v) != "" {
				out = append(out, v)
			} else {
				out = append(out, strings.ToUpper(p))
			}
		}
	}
	return strings.Join(out, " ")
}

func jixuBillingUnit(m jixuModel) string {
	var p struct {
		Video struct {
			Unit string `json:"billingUnit"`
		} `json:"video"`
	}
	if json.Unmarshal(m.Pricing, &p) != nil {
		return ""
	}
	return p.Video.Unit
}

func jixuPositive(text string) bool {
	if !jixuDecimalRe.MatchString(text) {
		return false
	}
	v, ok := new(big.Rat).SetString(text)
	return ok && v.Sign() > 0
}

func jixuCompactAmount(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

func jixuTariff(unit, rate string) (*big.Rat, error) {
	if !jixuPositive(unit) || !jixuPositive(rate) {
		return nil, errors.New("invalid tariff")
	}
	a, _ := new(big.Rat).SetString(unit)
	b, _ := new(big.Rat).SetString(rate)
	return a.Mul(a, b), nil
}

func jixuTariffFor(provider, unit, msRate, rate string) (*big.Rat, error) {
	if provider == jixuProviderMindSpace || provider == jixuProviderXingQiPan {
		if msRate == "" {
			msRate = "1"
		}
		f, err := jixuTariff(msRate, rate)
		if err != nil {
			return nil, err
		}
		return f.Mul(f, big.NewRat(1, jixuMindSpaceScale)), nil
	}
	return jixuTariff(unit, rate)
}

func jixuCeilCent(v *big.Rat) *big.Rat {
	n := new(big.Int).Mul(v.Num(), big.NewInt(100))
	q, rem := new(big.Int).QuoRem(n, v.Denom(), new(big.Int))
	if rem.Sign() != 0 {
		q.Add(q, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(q, big.NewInt(100))
}

func jixuSaleLine(factor *big.Rat, credits, count int64) *big.Rat {
	each := new(big.Rat).Mul(factor, big.NewRat(credits, count))
	return new(big.Rat).Mul(jixuCeilCent(each), big.NewRat(count, 1))
}

func jixuSaleAmount(v *big.Rat) (string, error) {
	text := v.FloatString(2)
	if v.Sign() < 0 || len(text) > 15 {
		return "", errors.New("amount out of range")
	}
	return jixuCompactAmount(text), nil
}

func jixuPriceFor(provider string, credits int64, unit, msRate, rate string) (string, error) {
	factor, err := jixuTariffFor(provider, unit, msRate, rate)
	if err != nil || credits < 0 {
		return "", errors.New("invalid tariff")
	}
	return jixuSaleAmount(jixuSaleLine(factor, credits, 1))
}

func jixuRetailTable(m jixuEntry, unit, msRate, rate string) ([]service.VideoPlazaPrice, bool) {
	rows := []service.VideoPlazaPrice{}
	var pricing jixuVideoTariff
	var params struct {
		Resolutions []string `json:"resolutions"`
	}
	kind := jixuBillingUnit(m.jixuModel)
	if (kind != "generation" && kind != "second") ||
		json.Unmarshal(m.Pricing, &pricing) != nil ||
		json.Unmarshal(m.Parameters, &params) != nil ||
		pricing.Video.Tier != nil ||
		pricing.Video.Extra != nil {
		return rows, false
	}
	add := func(mode, resolution string, credits int64, billing string) {
		if credits <= 0 || !jixuQualityRe.MatchString(resolution) {
			return
		}
		amount, err := jixuPriceFor(m.Provider, credits, unit, msRate, rate)
		if err != nil {
			return
		}
		rows = append(rows, service.VideoPlazaPrice{
			Mode:       mode,
			Resolution: resolution,
			Amount:     amount,
			Unit:       billing,
		})
	}
	for _, mode := range jixuStandardModes {
		if !slices.Contains(m.Capabilities, mode) {
			continue
		}
		for _, res := range params.Resolutions {
			add(mode, res, pricing.Video.Modes[mode][res], kind)
		}
	}
	for _, res := range params.Resolutions {
		add("reference-surcharge", res, pricing.Video.Reference[res], "second")
	}
	return rows, pricing.Video.Charge
}

func jixuStartingPrice(m *service.VideoPlazaModel) string {
	if m == nil || (m.BillingUnit != "generation" && m.BillingUnit != "second") {
		return ""
	}
	var best *big.Rat
	bestStr := ""
	for _, p := range m.Prices {
		if p.Unit != m.BillingUnit ||
			!slices.Contains(jixuStandardModes, p.Mode) ||
			!slices.Contains(m.Capabilities, p.Mode) ||
			!slices.Contains(m.Resolutions, p.Resolution) {
			continue
		}
		amount, ok := new(big.Rat).SetString(p.Amount)
		if !ok || amount.Sign() <= 0 {
			continue
		}
		if best == nil || amount.Cmp(best) < 0 {
			best = amount
			bestStr = p.Amount
		}
	}
	return bestStr
}

func jixuSanitizeDescription(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = jixuDescGuideLineRe.ReplaceAllString(s, "")
	s = jixuDescURLRe.ReplaceAllString(s, "")
	s = jixuDescTagDropRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "【视频参考不加价】", "参考视频不额外加价，")
	s = jixuDescSilentRe.ReplaceAllString(s, "（无音轨输出）")
	s = jixuDescVendorRe.ReplaceAllString(s, "")

	replacer := strings.NewReplacer(
		"生成失败自动退回积分", "生成失败自动退费",
		"自动退回积分", "自动退费",
		"退回积分", "退费",
		"站内先自动绘制首帧", "先自动绘制首帧",
		"官方折扣按秒", "按秒",
		"官方折扣", "",
		"官转按秒 ", "按秒 ",
		"官转按秒", "按秒",
		"官转视频生成", "视频生成",
		"官转", "",
		"对接阿里云", "",
		"外接兜底", "",
		"稳定兜底", "",
		"兜底", "",
		"直连 ", "",
		"极速特价通道", "快速通道",
		"供给充足、出片稳定，", "",
		"高稳定 ", "",
		"即梦API直连·反官链·", "",
		"即梦API直连·", "",
		"反官链·", "",
		"返官链(直传)·", "",
		"·返扣子官链·", "·",
		"返扣子官链·", "",
		"返扣子官链", "",
		"方舟Seedance", "Seedance",
		"方舟 ", "",
		"方舟", "",
		"官网 MiniMax", "MiniMax",
		"官网 ", "",
		"按次计费", "按条计费",
	)
	s = replacer.Replace(s)
	s = jixuDescSpaceRe.ReplaceAllString(s, " ")
	s = jixuDescPunctRe.ReplaceAllString(s, "$1")
	s = strings.TrimSpace(strings.Trim(s, "，、；;"))
	if s == "" {
		return ""
	}
	s = strings.NewReplacer("，。", "。", "；。", "。", "、。", "。", "（ ", "（", " ）", "）").Replace(s)
	if runes := []rune(s); len(runes) > 1200 {
		s = strings.TrimRight(string(runes[:1200]), "，、； ") + "…"
	}
	return strings.TrimSpace(s)
}

func jixuIntPtr(v int) *int {
	return &v
}

func jixuHasAnyKey(m map[string]jixuEntry, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}

func jixuFirstTarget(m map[string]jixuEntry, keys ...string) (jixuEntry, bool) {
	for _, k := range keys {
		if e, ok := m[k]; ok {
			return e, true
		}
	}
	return jixuEntry{}, false
}
