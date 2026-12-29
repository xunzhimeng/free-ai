package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"golang.org/x/sync/singleflight"
)

const (
	defaultModelPlazaCacheTTL     = 60 * time.Second
	modelPlazaCacheRefreshTimeout = 30 * time.Second
)

// VideoCatalogReader loads the read-only, retail-projected video model catalog
// for Model Plaza. Implementations must never read or expose provider secrets,
// upstream model IDs, cost multipliers, or raw supplier credit tariffs.
type VideoCatalogReader interface {
	GetPublicVideoCatalog(ctx context.Context) (*VideoPlazaCatalog, error)
}

// VideoPlazaPrice is a single retail-rounded video price row.
type VideoPlazaPrice struct {
	Mode       string `json:"mode"`
	Resolution string `json:"resolution"`
	Amount     string `json:"amount"`
	Unit       string `json:"unit"`
}

// VideoPlazaConstraint mirrors the typed public video constraints allowlist.
type VideoPlazaConstraint struct {
	Ratios       []string                        `json:"supportedAspectRatios,omitempty"`
	Durations    []int                           `json:"supportedDurationSeconds,omitempty"`
	Min          *int                            `json:"minimumDurationSeconds,omitempty"`
	Max          *int                            `json:"maximumDurationSeconds,omitempty"`
	MinImages    *int                            `json:"minimumImageCount,omitempty"`
	MaxImages    *int                            `json:"maximumImageCount,omitempty"`
	MinVideos    *int                            `json:"minimumVideoCount,omitempty"`
	MaxVideos    *int                            `json:"maximumVideoCount,omitempty"`
	MinAudios    *int                            `json:"minimumAudioCount,omitempty"`
	MaxAudios    *int                            `json:"maximumAudioCount,omitempty"`
	ByResolution map[string]VideoPlazaConstraint `json:"byResolution,omitempty"`
}

// Clone returns a deep copy of the constraint tree.
func (c VideoPlazaConstraint) Clone() VideoPlazaConstraint {
	out := VideoPlazaConstraint{
		Min:       cloneIntPtr(c.Min),
		Max:       cloneIntPtr(c.Max),
		MinImages: cloneIntPtr(c.MinImages),
		MaxImages: cloneIntPtr(c.MaxImages),
		MinVideos: cloneIntPtr(c.MinVideos),
		MaxVideos: cloneIntPtr(c.MaxVideos),
		MinAudios: cloneIntPtr(c.MinAudios),
		MaxAudios: cloneIntPtr(c.MaxAudios),
	}
	if c.Ratios != nil {
		out.Ratios = append([]string(nil), c.Ratios...)
	}
	if c.Durations != nil {
		out.Durations = append([]int(nil), c.Durations...)
	}
	if len(c.ByResolution) > 0 {
		out.ByResolution = make(map[string]VideoPlazaConstraint, len(c.ByResolution))
		for k, v := range c.ByResolution {
			out.ByResolution[k] = v.Clone()
		}
	}
	return out
}

// VideoPlazaModel is a strict allowlist retail projection of one enabled video model.
type VideoPlazaModel struct {
	ID                      string                          `json:"id"`
	Name                    string                          `json:"name"`
	Family                  string                          `json:"family"`
	Description             string                          `json:"description,omitempty"`
	Capabilities            []string                        `json:"capabilities"`
	BillingUnit             string                          `json:"billing_unit"`
	Resolutions             []string                        `json:"resolutions"`
	PromptMaxLength         int                             `json:"prompt_max_length,omitempty"`
	LockedSettings          []string                        `json:"locked_settings,omitempty"`
	Constraints             map[string]VideoPlazaConstraint `json:"constraints"`
	Prices                  []VideoPlazaPrice               `json:"prices"`
	ChargeReferenceDuration bool                            `json:"charge_reference_duration"`
	StartingPrice           string                          `json:"starting_price,omitempty"`
}

// Clone returns a deep copy of the video model projection.
func (m VideoPlazaModel) Clone() VideoPlazaModel {
	out := m
	if m.Capabilities != nil {
		out.Capabilities = append([]string(nil), m.Capabilities...)
	} else {
		out.Capabilities = []string{}
	}
	if m.Resolutions != nil {
		out.Resolutions = append([]string(nil), m.Resolutions...)
	} else {
		out.Resolutions = []string{}
	}
	if len(m.LockedSettings) > 0 {
		out.LockedSettings = append([]string(nil), m.LockedSettings...)
	} else {
		out.LockedSettings = nil
	}
	out.Constraints = make(map[string]VideoPlazaConstraint, len(m.Constraints))
	for k, v := range m.Constraints {
		out.Constraints[k] = v.Clone()
	}
	if m.Prices != nil {
		out.Prices = append([]VideoPlazaPrice(nil), m.Prices...)
	} else {
		out.Prices = []VideoPlazaPrice{}
	}
	return out
}

// VideoPlazaCatalog is the optional read-only video catalog section of Model Plaza.
type VideoPlazaCatalog struct {
	GroupID          int64             `json:"group_id"`
	GroupName        string            `json:"group_name"`
	GroupDescription string            `json:"group_description"`
	IsExclusive      bool              `json:"is_exclusive"`
	Models           []VideoPlazaModel `json:"models"`
}

// Clone returns a deep copy of the video catalog projection.
func (c *VideoPlazaCatalog) Clone() *VideoPlazaCatalog {
	if c == nil {
		return nil
	}
	out := &VideoPlazaCatalog{
		GroupID:          c.GroupID,
		GroupName:        c.GroupName,
		GroupDescription: c.GroupDescription,
		IsExclusive:      c.IsExclusive,
		Models:           make([]VideoPlazaModel, len(c.Models)),
	}
	for i := range c.Models {
		out.Models[i] = c.Models[i].Clone()
	}
	return out
}

func cloneIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneFloat64Ptr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func clonePricingIntervals(src []PricingInterval) []PricingInterval {
	if src == nil {
		return nil
	}
	out := make([]PricingInterval, len(src))
	for i := range src {
		it := src[i]
		it.MaxTokens = cloneIntPtr(it.MaxTokens)
		it.InputPrice = cloneFloat64Ptr(it.InputPrice)
		it.OutputPrice = cloneFloat64Ptr(it.OutputPrice)
		it.CacheWritePrice = cloneFloat64Ptr(it.CacheWritePrice)
		it.CacheWrite1hPrice = cloneFloat64Ptr(it.CacheWrite1hPrice)
		it.CacheWrite12hPrice = cloneFloat64Ptr(it.CacheWrite12hPrice)
		it.CacheReadPrice = cloneFloat64Ptr(it.CacheReadPrice)
		it.InputMultiplier = cloneFloat64Ptr(it.InputMultiplier)
		it.OutputMultiplier = cloneFloat64Ptr(it.OutputMultiplier)
		it.CacheWriteMultiplier = cloneFloat64Ptr(it.CacheWriteMultiplier)
		it.CacheReadMultiplier = cloneFloat64Ptr(it.CacheReadMultiplier)
		it.PerRequestPrice = cloneFloat64Ptr(it.PerRequestPrice)
		out[i] = it
	}
	return out
}

func cloneChannelModelPricing(p *ChannelModelPricing) *ChannelModelPricing {
	if p == nil {
		return nil
	}
	out := *p
	out.ImageMinimumCharge = cloneFloat64Ptr(p.ImageMinimumCharge)
	out.InputPrice = cloneFloat64Ptr(p.InputPrice)
	out.OutputPrice = cloneFloat64Ptr(p.OutputPrice)
	out.CacheWritePrice = cloneFloat64Ptr(p.CacheWritePrice)
	out.CacheWrite1hPrice = cloneFloat64Ptr(p.CacheWrite1hPrice)
	out.CacheWrite12hPrice = cloneFloat64Ptr(p.CacheWrite12hPrice)
	out.CacheReadPrice = cloneFloat64Ptr(p.CacheReadPrice)
	out.FastMultiplier = cloneFloat64Ptr(p.FastMultiplier)
	out.FlexMultiplier = cloneFloat64Ptr(p.FlexMultiplier)
	out.UltrafastMultiplier = cloneFloat64Ptr(p.UltrafastMultiplier)
	out.ImageInputPrice = cloneFloat64Ptr(p.ImageInputPrice)
	out.ImageOutputPrice = cloneFloat64Ptr(p.ImageOutputPrice)
	out.PerRequestPrice = cloneFloat64Ptr(p.PerRequestPrice)
	if p.Models != nil {
		out.Models = append([]string(nil), p.Models...)
	}
	if len(p.ReasoningEffortMultipliers) > 0 {
		out.ReasoningEffortMultipliers = make(map[string]float64, len(p.ReasoningEffortMultipliers))
		for k, v := range p.ReasoningEffortMultipliers {
			out.ReasoningEffortMultipliers[k] = v
		}
	} else if p.ReasoningEffortMultipliers != nil {
		out.ReasoningEffortMultipliers = map[string]float64{}
	}
	out.Intervals = clonePricingIntervals(p.Intervals)
	if p.TimePricing != nil {
		tp := *p.TimePricing
		if p.TimePricing.Periods != nil {
			tp.Periods = append([]ChannelTimePricingPeriod(nil), p.TimePricing.Periods...)
		}
		out.TimePricing = &tp
	}
	return &out
}

func cloneOfficialPricing(p *PlazaOfficialPricing) *PlazaOfficialPricing {
	if p == nil {
		return nil
	}
	return &PlazaOfficialPricing{
		InputPrice:         cloneFloat64Ptr(p.InputPrice),
		OutputPrice:        cloneFloat64Ptr(p.OutputPrice),
		CacheWritePrice:    cloneFloat64Ptr(p.CacheWritePrice),
		CacheWrite1hPrice:  cloneFloat64Ptr(p.CacheWrite1hPrice),
		CacheWrite12hPrice: cloneFloat64Ptr(p.CacheWrite12hPrice),
		CacheReadPrice:     cloneFloat64Ptr(p.CacheReadPrice),
		Intervals:          clonePricingIntervals(p.Intervals),
	}
}

func cloneTimePricingSchedule(p *TimePricingSchedule) *TimePricingSchedule {
	if p == nil {
		return nil
	}
	out := *p
	if p.Periods != nil {
		out.Periods = append([]TimePricingPeriod(nil), p.Periods...)
	}
	return &out
}

func clonePlazaGroups(src []PlazaGroup) []PlazaGroup {
	if src == nil {
		return nil
	}
	out := make([]PlazaGroup, len(src))
	for i := range src {
		g := src[i]
		g.DiscountRateMultiplier = cloneFloat64Ptr(g.DiscountRateMultiplier)
		g.DiscountStartsAt = cloneTimePtr(g.DiscountStartsAt)
		g.DiscountExpiresAt = cloneTimePtr(g.DiscountExpiresAt)
		if len(g.I18n) > 0 {
			i18nCopy := make(GroupI18n, len(g.I18n))
			for k, v := range g.I18n {
				i18nCopy[k] = v
			}
			g.I18n = i18nCopy
		}
		if g.Models != nil {
			models := make([]PlazaModel, len(g.Models))
			for j := range g.Models {
				m := g.Models[j]
				m.Pricing = cloneChannelModelPricing(m.Pricing)
				m.OfficialPricing = cloneOfficialPricing(m.OfficialPricing)
				m.TimePricing = cloneTimePricingSchedule(m.TimePricing)
				models[j] = m
			}
			g.Models = models
		}
		out[i] = g
	}
	return out
}

type modelPlazaCacheEntry struct {
	groups    []PlazaGroup
	expiresAt time.Time
}

// PlazaOfficialPricing 模型广场展示用的官方参考价（USD per token），与计费同源：
// LiteLLM → 内置兜底价卡 → 模型策略。字段为 nil 表示该项缺失（0 视为未配置）。
type PlazaOfficialPricing struct {
	InputPrice         *float64
	OutputPrice        *float64
	CacheWritePrice    *float64 // 5m 缓存写入（= LiteLLM cache_creation）
	CacheWrite1hPrice  *float64 // 1h 缓存写入，仅计费会区分 5m/1h 时给出
	CacheWrite12hPrice *float64 // OpenAI 12h cache-write price
	CacheReadPrice     *float64
	// Intervals 官方长上下文阶梯（多档时给出），不受分组开关影响。
	Intervals []PricingInterval
}

// PlazaModel 模型广场中单个模型条目：按实收口径合成的展示定价 + 官方参考价。
type PlazaModel struct {
	Name            string
	Platform        string
	Pricing         *ChannelModelPricing
	OfficialPricing *PlazaOfficialPricing
	// LongContextBasis 多档时的计价基准（整单 / 仅超出部分），单档为空。
	LongContextBasis ContextPricingBasis
	// TimePricing 计费会生效的分时倍率时段；无分时为 nil。
	TimePricing *TimePricingSchedule
}

// PlazaGroup 模型广场中以分组为顶层的条目。
//
// 与 AvailableGroupRef 相比多了 Description 与 Models；Models 合并该分组的
// 网关账号目录与关联渠道模型，普通分组按平台隔离，Composite 分组保留具体平台。
type PlazaGroup struct {
	ID                 int64
	Name               string
	Description        string
	I18n               GroupI18n
	Platform           string
	SubscriptionType   string
	RateMultiplier         float64
	DiscountEnabled        bool
	DiscountRateMultiplier *float64
	DiscountStartsAt       *time.Time
	DiscountExpiresAt      *time.Time
	PeakRateEnabled        bool
	PeakStart          string
	PeakEnd            string
	PeakRateMultiplier float64
	IsExclusive        bool
	// 图片按次实付倍率：ImageRateIndependent 为 true 时，图片计费模型的实付
	// = 档位价 × ImageRateMultiplier，不乘分组/用户专属倍率（与计费口径一致）。
	ImageRateIndependent bool
	ImageRateMultiplier  float64
	// 视频独立倍率与图片独立倍率分别配置，开启时覆盖分组/用户专属倍率。
	VideoRateIndependent bool
	VideoRateMultiplier  float64
	// LongContextPricingEnabled 分组是否按上下文长度应用阶梯价；关闭时模型展示的是最低档。
	LongContextPricingEnabled bool
	Models                    []PlazaModel
}

// ModelPlazaService 聚合模型广场数据。
//
// 模型枚举来自网关账号目录及渠道配置；token 模型的展示单价与阶梯由 BillingService 的阶梯表
// 查询给出（与扣费走同一条解析链与计费函数），图片/按次模型沿用渠道/分组档位价。
type ModelPlazaService struct {
	channelRepo        ChannelRepository
	groupRepo          GroupRepository
	pricingService     *PricingService
	billingService     *BillingService
	resolver           *ModelPricingResolver
	gatewayService     *GatewayService
	videoCatalogReader VideoCatalogReader

	cacheMu     sync.RWMutex
	cacheTTL    time.Duration
	cache       *modelPlazaCacheEntry
	listGroupSF singleflight.Group
	nowFn       func() time.Time
}

// NewModelPlazaService 创建模型广场服务。
func NewModelPlazaService(
	channelRepo ChannelRepository,
	groupRepo GroupRepository,
	pricingService *PricingService,
	billingService *BillingService,
	resolver *ModelPricingResolver,
	gatewayService *GatewayService,
) *ModelPlazaService {
	return &ModelPlazaService{
		channelRepo:    channelRepo,
		groupRepo:      groupRepo,
		pricingService: pricingService,
		billingService: billingService,
		resolver:       resolver,
		gatewayService: gatewayService,
	}
}

// SetCacheTTL enables (ttl > 0) or disables (ttl <= 0) the in-memory base-catalog cache
// and clears any previously cached snapshot.
func (s *ModelPlazaService) SetCacheTTL(ttl time.Duration) {
	if s == nil {
		return
	}
	s.cacheMu.Lock()
	s.cacheTTL = ttl
	s.cache = nil
	s.cacheMu.Unlock()
}

// InvalidateCache drops the cached base Model Plaza catalog snapshot.
func (s *ModelPlazaService) InvalidateCache() {
	if s == nil {
		return
	}
	s.cacheMu.Lock()
	s.cache = nil
	s.cacheMu.Unlock()
}

// SetVideoCatalogReader attaches the optional read-only video catalog reader.
func (s *ModelPlazaService) SetVideoCatalogReader(reader VideoCatalogReader) {
	if s == nil {
		return
	}
	s.videoCatalogReader = reader
}

// GetVideoCatalog returns the optional read-only retail video catalog projection.
// It returns (nil, nil) when no video catalog reader is configured or available.
func (s *ModelPlazaService) GetVideoCatalog(ctx context.Context) (*VideoPlazaCatalog, error) {
	if s == nil || s.videoCatalogReader == nil {
		return nil, nil
	}
	return s.videoCatalogReader.GetPublicVideoCatalog(ctx)
}

func (s *ModelPlazaService) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// ListGroups 返回模型广场数据：每个活跃分组附带其可用模型与定价。
//
// 合并网关模型目录与 Active 渠道专用模型，按分组平台和模型白名单隔离：
//   - 渠道按 lower(name) 排序后遍历，保证同名模型去重结果确定；
//   - 同分组同名模型「先见者胜」，仅当已存条目无定价而新条目有定价时升级替换；
//   - token 模型的单价与阶梯按实收口径合成（见 ResolveContextPricingSchedule），
//     图片计费模型的档位价按实收口径合成（见 plazaImageDisplayPricing）；
//   - 每个模型附带官方参考价（查不到为 nil）；
//   - 只返回 Models 非空的分组；分组按 RateMultiplier 升序（同倍率按名称），
//     组内模型按名称排序。
//
// 可见性过滤（专属分组）不在此层做，由 handler 按登录态裁剪。
func (s *ModelPlazaService) ListGroups(ctx context.Context) ([]PlazaGroup, error) {
	s.cacheMu.RLock()
	ttl := s.cacheTTL
	if ttl > 0 && s.cache != nil && s.now().Before(s.cache.expiresAt) {
		cached := s.cache.groups
		s.cacheMu.RUnlock()
		return clonePlazaGroups(cached), nil
	}
	s.cacheMu.RUnlock()

	if ttl <= 0 {
		return s.loadGroups(ctx)
	}

	val, err, _ := s.listGroupSF.Do("groups", func() (any, error) {
		s.cacheMu.RLock()
		currentTTL := s.cacheTTL
		if currentTTL > 0 && s.cache != nil && s.now().Before(s.cache.expiresAt) {
			cached := s.cache.groups
			s.cacheMu.RUnlock()
			return cached, nil
		}
		s.cacheMu.RUnlock()

		loadCtx, cancel := context.WithTimeout(WithoutObserverScope(context.WithoutCancel(ctx)), modelPlazaCacheRefreshTimeout)
		defer cancel()

		loaded, loadErr := s.loadGroups(loadCtx)
		if loadErr != nil {
			return nil, loadErr
		}
		if currentTTL > 0 {
			s.cacheMu.Lock()
			if s.cacheTTL == currentTTL {
				s.cache = &modelPlazaCacheEntry{
					groups:    loaded,
					expiresAt: s.now().Add(currentTTL),
				}
			}
			s.cacheMu.Unlock()
		}
		return loaded, nil
	})
	if err != nil {
		return nil, err
	}
	groups, _ := val.([]PlazaGroup)
	return clonePlazaGroups(groups), nil
}

func (s *ModelPlazaService) loadGroups(ctx context.Context) ([]PlazaGroup, error) {
	// Strip caller observer scope so the shared Model Plaza catalog is never
	// populated with an observer-restricted subset of accounts or groups.
	ctx = WithoutObserverScope(ctx)

	channels, err := s.channelRepo.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	groups, err := s.groupRepo.ListActive(ctx)
	if err != nil {
		return nil, fmt.Errorf("list active groups: %w", err)
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return strings.ToLower(channels[i].Name) < strings.ToLower(channels[j].Name)
	})

	byGroup := make(map[int64]*PlazaGroup, len(groups))
	groupEnt := make(map[int64]*Group, len(groups))
	order := make([]int64, 0, len(groups))
	for i := range groups {
		g := &groups[i]
		byGroup[g.ID] = &PlazaGroup{
			ID:                        g.ID,
			Name:                      g.Name,
			Description:               g.Description,
			I18n:                      g.I18n,
			Platform:                  g.Platform,
			SubscriptionType:          g.SubscriptionType,
			RateMultiplier:            g.RateMultiplier,
			DiscountEnabled:           g.DiscountEnabled,
			DiscountRateMultiplier:    g.DiscountRateMultiplier,
			DiscountStartsAt:          g.DiscountStartsAt,
			DiscountExpiresAt:         g.DiscountExpiresAt,
			PeakRateEnabled:           g.PeakRateEnabled,
			PeakStart:                 g.PeakStart,
			PeakEnd:                   g.PeakEnd,
			PeakRateMultiplier:        g.PeakRateMultiplier,
			IsExclusive:               g.IsExclusive,
			ImageRateIndependent:      g.ImageRateIndependent,
			ImageRateMultiplier:       g.ImageRateMultiplier,
			VideoRateIndependent:      g.VideoRateIndependent,
			VideoRateMultiplier:       g.VideoRateMultiplier,
			LongContextPricingEnabled: g.LongContextPricingEnabled,
		}
		groupEnt[g.ID] = g
		order = append(order, g.ID)
	}

	type modelKey struct {
		platform string
		name     string
	}
	// modelIdx[groupID][platform+modelName] = index into byGroup[groupID].Models
	modelIdx := make(map[int64]map[modelKey]int, len(groups))
	// One fresh account snapshot also filters priced channel entries. Do not
	// reinterpret a failed read or a closed empty account set as an open catalog.
	accountPolicies := make(map[int64][]Account)
	if s.gatewayService != nil && s.gatewayService.accountRepo != nil {
		reader, ok := s.gatewayService.accountRepo.(interface {
			ListSchedulableModelCatalogByGroupIDs(context.Context, []int64) (map[int64][]Account, error)
		})
		if !ok {
			return nil, fmt.Errorf("batched account model catalog is unavailable")
		}
		var err error
		accountPolicies, err = reader.ListSchedulableModelCatalogByGroupIDs(ctx, order)
		if err != nil {
			return nil, fmt.Errorf("list account model catalog: %w", err)
		}
	}

	// Preload gateway accounts across all active groups in one batched read-only
	// snapshot when backed by DB (avoiding N+1 REPEATABLE READ transactions per group×platform).
	var batchedGatewayAccounts map[int64][]Account
	hasBatchedGatewayAccounts := false
	if s.gatewayService != nil && s.gatewayService.accountRepo != nil &&
		(s.gatewayService.schedulerSnapshot == nil || s.gatewayService.schedulerSnapshot.localSnapshotReader == nil) {
		if batchReader, ok := s.gatewayService.accountRepo.(interface {
			ListGatewayModelCatalogByGroupIDs(context.Context, []int64) (map[int64][]Account, error)
		}); ok {
			var gwErr error
			batchedGatewayAccounts, gwErr = batchReader.ListGatewayModelCatalogByGroupIDs(ctx, order)
			if gwErr != nil {
				return nil, fmt.Errorf("list gateway model catalog: %w", gwErr)
			}
			hasBatchedGatewayAccounts = true
		}
	}

	// Cache per-(groupID, platform) gateway model catalogs within this loadGroups
	// pass so channel validation and account catalog discovery share one snapshot.
	type gatewayCatalogKey struct {
		groupID  int64
		platform string
	}
	gatewayCatalogs := make(map[gatewayCatalogKey]gatewayModelCatalog)
	getGatewayCatalog := func(groupID int64, target string) (gatewayModelCatalog, error) {
		if s.gatewayService == nil {
			return gatewayModelCatalog{}, nil
		}
		key := gatewayCatalogKey{groupID: groupID, platform: target}
		if cached, ok := gatewayCatalogs[key]; ok {
			return cached, nil
		}
		if hasBatchedGatewayAccounts {
			spec, concrete := domain.LookupPlatform(target)
			g := groupEnt[groupID]
			candidates := batchedGatewayAccounts[groupID]
			if !concrete || g == nil || !g.IsActive() || (g.Platform != target && g.Platform != PlatformComposite) || g.RequireOAuthOnly || len(candidates) == 0 {
				gatewayCatalogs[key] = gatewayModelCatalog{}
				return gatewayModelCatalog{}, nil
			}
			family := spec.Gateway
			if target == PlatformAntigravity {
				family = domain.PlatformGatewayAnthropic
			}
			catCtx := context.WithValue(ctx, ctxkey.Group, g)
			catCtx = WithResolvedTargetPlatform(catCtx, target)
			catalog := gatewayModelCatalog{
				ctx:      catCtx,
				family:   family,
				group:    g,
				accounts: filterAPIKeyGroupAccounts(catCtx, candidates),
			}
			gatewayCatalogs[key] = catalog
			return catalog, nil
		}
		gid := groupID
		catalog, err := s.gatewayService.readGatewayModelCatalog(ctx, &gid, target)
		if err != nil {
			return gatewayModelCatalog{}, err
		}
		gatewayCatalogs[key] = catalog
		return catalog, nil
	}

	for i := range channels {
		ch := &channels[i]
		if ch.Status != StatusActive {
			continue
		}
		ch.normalizeBillingModelSource()
		supported := ch.SupportedModels()
		fillGlobalPricingFallback(s.pricingService, supported)

		for _, gid := range ch.GroupIDs {
			pg, ok := byGroup[gid]
			if !ok {
				continue
			}
			idx := modelIdx[gid]
			if idx == nil {
				idx = make(map[modelKey]int, len(supported))
				modelIdx[gid] = idx
			}
			for j := range supported {
				m := supported[j]
				if pg.Platform == PlatformComposite {
					if !isConcreteRequestPlatform(m.Platform) {
						continue
					}
				} else if m.Platform != pg.Platform {
					continue
				}
				if accounts, checked := accountPolicies[gid]; checked && !plazaChannelModelAllowed(accounts, groupEnt[gid], ch, m) {
					target := channelMappedTargetForPlaza(ch, m.Platform, m.Name)
					if target == "" {
						target = m.Name
					}
					catalog, catErr := getGatewayCatalog(gid, m.Platform)
					if catErr != nil {
						return nil, fmt.Errorf("read gateway model catalog: %w", catErr)
					}
					if !catalog.allows(m.Name, target) {
						continue
					}
				}
				key := modelKey{platform: m.Platform, name: m.Name}
				if at, seen := idx[key]; seen {
					// 先见者胜；仅当已存条目无定价而新条目有定价时升级。
					if pg.Models[at].Pricing == nil && m.Pricing != nil {
						pg.Models[at].Pricing = m.Pricing
					}
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, PlazaModel{
					Name:     m.Name,
					Platform: m.Platform,
					Pricing:  m.Pricing,
				})
			}
		}
	}

	officialMemo := make(map[string]*PlazaOfficialPricing)
	out := make([]PlazaGroup, 0, len(order))
	for _, gid := range order {
		pg := byGroup[gid]
		g := groupEnt[gid]
		// 渠道提供专用模型与定价；账号模型目录补齐未配置渠道的普通分组。
		idx := modelIdx[gid]
		if idx == nil {
			idx = make(map[modelKey]int)
		}
		accountModels := plazaAccountModels(g, accountPolicies[gid])
		for _, m := range accountModels {
			key := modelKey{platform: m.Platform, name: m.Name}
			if _, seen := idx[key]; seen {
				continue
			}
			idx[key] = len(pg.Models)
			pg.Models = append(pg.Models, PlazaModel{Name: m.Name, Platform: m.Platform})
		}
		// 跨平台 gateway 账号使用独立协议准入目录发现（与 /v1/models 同源，同样遵守
		// active + schedulable + 协议凭据/性能暂停等门禁），不在常规单平台 plazaAccountModels 中枚举。
		gatewayTargets := []string{g.Platform}
		if g.Platform == PlatformComposite {
			gatewayTargets = domain.CompositePrecedencePlatformIDs()
		}
		for _, target := range gatewayTargets {
			catalog, catErr := getGatewayCatalog(gid, target)
			if catErr != nil {
				return nil, fmt.Errorf("read gateway model catalog: %w", catErr)
			}
			for _, id := range catalog.directModels(target) {
				key := modelKey{platform: target, name: id}
				if _, seen := idx[key]; seen {
					continue
				}
				idx[key] = len(pg.Models)
				pg.Models = append(pg.Models, PlazaModel{Name: id, Platform: target})
			}
		}
		// 渠道模型同样遵守分组准入限制；通配模式不能作为可调用模型卡片展示。
		models := make([]PlazaModel, 0, len(pg.Models))
		for _, m := range pg.Models {
			if strings.TrimSpace(m.Name) != "" && !strings.Contains(m.Name, "*") && g.ModelAllowlist.Allows(m.Name) {
				models = append(models, m)
			}
		}
		pg.Models = models
		if len(pg.Models) == 0 {
			continue
		}
		sort.SliceStable(pg.Models, func(i, j int) bool {
			if pg.Models[i].Name != pg.Models[j].Name {
				return pg.Models[i].Name < pg.Models[j].Name
			}
			return pg.Models[i].Platform < pg.Models[j].Platform
		})
		for j := range pg.Models {
			s.fillDisplayPricing(ctx, &pg.Models[j], g)
			pg.Models[j].OfficialPricing = s.lookupOfficialPricing(ctx, pg.Models[j].Name, officialMemo)
		}
		out = append(out, *pg)
	}

	nowUTC := s.now().UTC()
	effectiveRate := func(pg PlazaGroup) float64 {
		ref := Group{
			RateMultiplier:         pg.RateMultiplier,
			DiscountEnabled:        pg.DiscountEnabled,
			DiscountRateMultiplier: pg.DiscountRateMultiplier,
			DiscountStartsAt:       pg.DiscountStartsAt,
			DiscountExpiresAt:      pg.DiscountExpiresAt,
		}
		return ref.EffectiveRateMultiplierAt(nowUTC)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := effectiveRate(out[i]), effectiveRate(out[j])
		if ri != rj {
			return ri < rj
		}
		if out[i].RateMultiplier != out[j].RateMultiplier {
			return out[i].RateMultiplier < out[j].RateMultiplier
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// accountModels 使用网关的账号枚举和平台目录，不向上游发起模型发现请求。
// 无可调度账号的平台不生成目录；现有渠道条目仍独立展示。
func plazaAccountModels(g *Group, accounts []Account) []SupportedModel {
	platforms := make(map[string]struct{})
	for i := range accounts {
		if accounts[i].IsGateway() || accounts[i].Platform == PlatformGateway {
			continue
		}
		platform := accounts[i].Platform
		if g.Platform != PlatformComposite {
			if platform != g.Platform && !mixedListingAccountAllowed(g.Platform, &accounts[i]) {
				continue
			}
			platform = g.Platform
		}
		platforms[platform] = struct{}{}
	}
	var out []SupportedModel
	for platform := range platforms {
		ids := availableModelsFromAccounts(accounts, &g.ID, platform)
		// 复用 /v1/models 对未映射账号的平台目录；CN 供应商仅枚举账号映射。
		if ids == nil && !IsMultiProtocolAPIKeyProvider(platform) {
			ids = DefaultModelIDsForPlatform(platform)
		}
		if g.ModelAllowlistEnabled() {
			source := ids
			if !IsMultiProtocolAPIKeyProvider(platform) {
				source = ModelListingSource(platform, ids, DefaultModelIDsForPlatform(platform))
			}
			ids = g.ModelAllowlist.FilterForListing(source)
		}
		for _, id := range ids {
			// 默认目录及白名单展开仍须有账号能够在本分组服务该模型，
			// 不能把空枚举或平台默认值当成账号分组限制的豁免。
			for i := range accounts {
				account := &accounts[i]
				if account.Platform != platform && (!mixedListingAccountAllowed(platform, account) || !mixedListingModelAllowed(platform, id)) {
					continue
				}
				if account.IsModelSupportedInGroup(&g.ID, id) {
					out = append(out, SupportedModel{Name: id, Platform: platform})
					break
				}
			}
		}
	}
	return out
}

// fillDisplayPricing 把模型的展示定价换成实收口径：
// token 模型取计费阶梯表（单价与档位均由真实计费函数得出），
// 图片/按次模型（或阶梯表不可用时）沿用渠道定价与分组图片档位价。
func (s *ModelPlazaService) fillDisplayPricing(ctx context.Context, m *PlazaModel, g *Group) {
	if groupPricing := matchGroupModelPricing(g, m.Name); groupPricing != nil {
		m.Pricing = groupPricing
		// 分组模型级固定价就是实收价，不能再被分组图片兜底档位覆盖。
		// 否则模型广场会显示 image_price_1k/2k/4k，而实际按 model_pricing 扣费。
		if groupPricing.BillingMode == BillingModeImage || groupPricing.BillingMode == BillingModePerRequest {
			return
		}
	}
	if s.billingService != nil && s.resolver != nil {
		sched, err := s.billingService.ResolveContextPricingSchedule(ctx, s.resolver, ContextPricingScheduleInput{
			Model:    m.Name,
			Group:    g,
			Platform: m.Platform,
		})
		if err == nil && sched != nil && len(sched.Tiers) > 0 {
			m.Pricing = plazaPricingFromSchedule(m.Pricing, sched)
			if len(sched.Tiers) > 1 {
				m.LongContextBasis = sched.Basis
			}
			m.TimePricing = sched.TimePricing
			return
		}
	}
	m.Pricing = plazaImageDisplayPricing(m.Pricing, g)
}

// plazaPricingFromSchedule 把阶梯表压成展示用的 ChannelModelPricing：
// 平价取首档单价，多档时 Intervals 逐档给出绝对单价；图片/按次字段沿用原始定价。
func plazaPricingFromSchedule(raw *ChannelModelPricing, sched *ContextPricingSchedule) *ChannelModelPricing {
	out := &ChannelModelPricing{BillingMode: BillingModeToken}
	if raw != nil {
		out.ImageMinimumCharge = raw.ImageMinimumCharge
		out.ImageInputPrice = raw.ImageInputPrice
		out.ImageOutputPrice = raw.ImageOutputPrice
		out.PerRequestPrice = raw.PerRequestPrice
		out.ReasoningEffortMultipliers = reasoningEffortMultipliersFromPricing(raw)
	}
	first := sched.Tiers[0]
	out.InputPrice = first.Input
	out.OutputPrice = first.Output
	out.CacheWritePrice = first.CacheWrite
	out.CacheWrite1hPrice = first.CacheWrite1h
	out.CacheWrite12hPrice = first.CacheWrite12h
	out.CacheReadPrice = first.CacheRead
	if len(sched.Tiers) > 1 {
		out.Intervals = plazaIntervalsFromTiers(sched.Tiers)
	}
	return out
}

func plazaIntervalsFromTiers(tiers []ContextPricingTier) []PricingInterval {
	intervals := make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		intervals = append(intervals, PricingInterval{
			MinTokens:          t.MinTokens,
			MaxTokens:          t.MaxTokens,
			TierLabel:          t.Label,
			InputPrice:         t.Input,
			OutputPrice:        t.Output,
			CacheWritePrice:    t.CacheWrite,
			CacheWrite1hPrice:  t.CacheWrite1h,
			CacheWrite12hPrice: t.CacheWrite12h,
			CacheReadPrice:     t.CacheRead,
			SortOrder:          i,
		})
	}
	return intervals
}

// plazaImageDisplayPricing 为图片计费模型合成展示定价，使档位价与实收口径一致：
// 每档（1K/2K/4K）单价 = 分组图片价 > 渠道同档位价 > 渠道默认按次价，无价的档不展示。
// 分组未配任何图片价、或定价非图片模式时原样返回。返回克隆，不修改入参
// （渠道定价指针指向缓存共享数据）。
func plazaImageDisplayPricing(p *ChannelModelPricing, g *Group) *ChannelModelPricing {
	if p == nil || g == nil || p.BillingMode != BillingModeImage {
		return p
	}
	if g.ImagePrice1K == nil && g.ImagePrice2K == nil && g.ImagePrice4K == nil {
		return p
	}
	channelTierPrice := func(label string) *float64 {
		for i := range p.Intervals {
			if p.Intervals[i].TierLabel == label && p.Intervals[i].PerRequestPrice != nil {
				return p.Intervals[i].PerRequestPrice
			}
		}
		return p.PerRequestPrice
	}
	tiers := []struct {
		label      string
		groupPrice *float64
	}{
		{"1K", g.ImagePrice1K},
		{"2K", g.ImagePrice2K},
		{"4K", g.ImagePrice4K},
	}
	clone := *p
	clone.Intervals = make([]PricingInterval, 0, len(tiers))
	for i, t := range tiers {
		price := t.groupPrice
		if price == nil {
			price = channelTierPrice(t.label)
		}
		if price == nil {
			continue
		}
		v := *price
		clone.Intervals = append(clone.Intervals, PricingInterval{
			TierLabel:       t.label,
			PerRequestPrice: &v,
			SortOrder:       i,
		})
	}
	return &clone
}

// lookupOfficialPricing 查询模型的官方参考价（与计费同源：LiteLLM → 内置兜底 → 模型策略），
// 带 memo 避免同名模型重复解析。官方阶梯按无分组、无渠道的口径查阶梯表。
// billingService 为 nil（测试场景）或查不到时返回 nil。
func (s *ModelPlazaService) lookupOfficialPricing(ctx context.Context, modelName string, memo map[string]*PlazaOfficialPricing) *PlazaOfficialPricing {
	if s.billingService == nil {
		return nil
	}
	if cached, ok := memo[modelName]; ok {
		return cached
	}
	// 广场兼容别名使用对应官方模型的参考价；客户价仍由原模型的分组/渠道配置决定。
	officialModel := modelName
	if strings.EqualFold(strings.TrimSpace(modelName), "deepseek-pro") {
		officialModel = "deepseek-v4-pro"
	}
	var result *PlazaOfficialPricing
	if mp, err := s.billingService.GetModelPricing(officialModel); err == nil && mp != nil {
		result = &PlazaOfficialPricing{
			InputPrice:      nonZeroPtr(mp.InputPricePerToken),
			OutputPrice:     nonZeroPtr(mp.OutputPricePerToken),
			CacheWritePrice: nonZeroPtr(mp.CacheCreationPricePerToken),
			CacheReadPrice:  nonZeroPtr(mp.CacheReadPricePerToken),
		}
		// 计费只在支持 5m/1h 分档时使用 1h 价，其余情况 1h 价对用户无意义。
		if mp.SupportsCacheBreakdown {
			result.CacheWrite1hPrice = nonZeroPtr(mp.CacheCreation1hPrice)
		}
		result.CacheWrite12hPrice = mp.CacheCreation12hPricePerToken
		if s.resolver != nil {
			sched, schedErr := s.billingService.ResolveContextPricingSchedule(ctx, s.resolver, ContextPricingScheduleInput{Model: officialModel})
			if schedErr == nil && sched != nil && len(sched.Tiers) > 1 {
				result.Intervals = plazaIntervalsFromTiers(sched.Tiers)
			}
		}
		if result.InputPrice == nil && result.OutputPrice == nil && result.CacheWritePrice == nil &&
			result.CacheWrite1hPrice == nil && result.CacheWrite12hPrice == nil && result.CacheReadPrice == nil && len(result.Intervals) == 0 {
			result = nil
		}
	}
	memo[modelName] = result
	return result
}
