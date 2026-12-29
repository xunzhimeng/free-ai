package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/singleflight"
)

const (
	defaultDashboardStatsFreshTTL       = 15 * time.Second
	defaultDashboardStatsCacheTTL       = 30 * time.Second
	defaultDashboardQueryCacheTTL       = 20 * time.Second
	defaultDashboardStatsRefreshTimeout = 30 * time.Second
)

// ErrDashboardStatsCacheMiss 标记仪表盘缓存未命中。
var ErrDashboardStatsCacheMiss = errors.New("仪表盘缓存未命中")

// DashboardStatsCache 定义仪表盘统计缓存接口。
type DashboardStatsCache interface {
	GetDashboardStats(ctx context.Context) (string, error)
	SetDashboardStats(ctx context.Context, data string, ttl time.Duration) error
	DeleteDashboardStats(ctx context.Context) error
}

// DashboardQueryCache is an optional extension implemented by Redis-backed
// DashboardStatsCache implementations for caching parameterized analytics queries.
type DashboardQueryCache interface {
	GetJSON(ctx context.Context, key string) (string, error)
	SetJSON(ctx context.Context, key, data string, ttl time.Duration) error
}

type dashboardStatsRangeFetcher interface {
	GetDashboardStatsWithRange(ctx context.Context, start, end time.Time) (*usagestats.DashboardStats, error)
}

type dashboardStatsCacheEntry struct {
	Stats     *usagestats.DashboardStats `json:"stats"`
	UpdatedAt int64                      `json:"updated_at"`
}

// DashboardService 提供管理员仪表盘统计服务。
type DashboardService struct {
	usageRepo      UsageLogRepository
	aggRepo        DashboardAggregationRepository
	cache          DashboardStatsCache
	querySF        singleflight.Group
	cacheFreshTTL  time.Duration
	cacheTTL       time.Duration
	refreshTimeout time.Duration
	refreshing     sync.Map
	aggEnabled     bool
	aggInterval    time.Duration
	aggLookback    time.Duration
	aggUsageDays   int
}

func NewDashboardService(usageRepo UsageLogRepository, aggRepo DashboardAggregationRepository, cache DashboardStatsCache, cfg *config.Config) *DashboardService {
	freshTTL := defaultDashboardStatsFreshTTL
	cacheTTL := defaultDashboardStatsCacheTTL
	refreshTimeout := defaultDashboardStatsRefreshTimeout
	aggEnabled := true
	aggInterval := time.Minute
	aggLookback := 2 * time.Minute
	aggUsageDays := 90
	if cfg != nil {
		if !cfg.Dashboard.Enabled {
			cache = nil
		}
		if cfg.Dashboard.StatsFreshTTLSeconds > 0 {
			freshTTL = time.Duration(cfg.Dashboard.StatsFreshTTLSeconds) * time.Second
		}
		if cfg.Dashboard.StatsTTLSeconds > 0 {
			cacheTTL = time.Duration(cfg.Dashboard.StatsTTLSeconds) * time.Second
		}
		if cfg.Dashboard.StatsRefreshTimeoutSeconds > 0 {
			refreshTimeout = time.Duration(cfg.Dashboard.StatsRefreshTimeoutSeconds) * time.Second
		}
		aggEnabled = cfg.DashboardAgg.Enabled
		if cfg.DashboardAgg.IntervalSeconds > 0 {
			aggInterval = time.Duration(cfg.DashboardAgg.IntervalSeconds) * time.Second
		}
		if cfg.DashboardAgg.LookbackSeconds > 0 {
			aggLookback = time.Duration(cfg.DashboardAgg.LookbackSeconds) * time.Second
		}
		if cfg.DashboardAgg.Retention.UsageLogsDays > 0 {
			aggUsageDays = cfg.DashboardAgg.Retention.UsageLogsDays
		}
	}
	if aggRepo == nil {
		aggEnabled = false
	}
	return &DashboardService{
		usageRepo:      usageRepo,
		aggRepo:        aggRepo,
		cache:          cache,
		cacheFreshTTL:  freshTTL,
		cacheTTL:       cacheTTL,
		refreshTimeout: refreshTimeout,
		aggEnabled:     aggEnabled,
		aggInterval:    aggInterval,
		aggLookback:    aggLookback,
		aggUsageDays:   aggUsageDays,
	}
}

func (s *DashboardService) GetDashboardStats(ctx context.Context) (*usagestats.DashboardStats, error) {
	if s.cache != nil {
		cached, fresh, err := s.getCachedDashboardStats(ctx)
		if err == nil && cached != nil {
			s.refreshAggregationStaleness(cached)
			if !fresh {
				s.refreshDashboardStatsAsync(ctx)
			}
			return cached, nil
		}
		if err != nil && !errors.Is(err, ErrDashboardStatsCacheMiss) {
			logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存读取失败: %v", err)
		}
	}

	stats, err := s.refreshDashboardStats(ctx)
	if err != nil {
		return nil, fmt.Errorf("get dashboard stats: %w", err)
	}
	return stats, nil
}

func dashboardQueryCacheKey(ctx context.Context, namespace string, payload any) string {
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	scopeKey := AdminSubsiteScopeFromContext(ctx).CacheKey()
	if scopeKey == "all" {
		return "dashboard:q:v1:" + namespace + ":" + hex.EncodeToString(sum[:12])
	}
	return "dashboard:q:v1:" + namespace + ":" + scopeKey + ":" + hex.EncodeToString(sum[:12])
}

func getOrLoadDashboardQuery[T any](s *DashboardService, ctx context.Context, namespace string, keyPayload any, loader func(context.Context) (T, error)) (T, error) {
	qCache, ok := s.cache.(DashboardQueryCache)
	if !ok || qCache == nil {
		return loader(ctx)
	}
	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}
	key := dashboardQueryCacheKey(ctx, namespace, keyPayload)
	if raw, err := qCache.GetJSON(ctx, key); err == nil {
		var cached T
		if json.Unmarshal([]byte(raw), &cached) == nil {
			return cached, nil
		}
	}
	v, err, _ := s.querySF.Do(key, func() (any, error) {
		if raw, gErr := qCache.GetJSON(ctx, key); gErr == nil {
			var cached T
			if json.Unmarshal([]byte(raw), &cached) == nil {
				return cached, nil
			}
		}
		timeout := s.refreshTimeout
		if timeout <= 0 {
			timeout = defaultDashboardStatsRefreshTimeout
		}
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
		defer cancel()
		val, lErr := loader(loadCtx)
		if lErr != nil {
			return nil, lErr
		}
		if raw, mErr := json.Marshal(val); mErr == nil {
			cacheCtx, cacheCancel := s.cacheOperationContext(ctx)
			defer cacheCancel()
			_ = qCache.SetJSON(cacheCtx, key, string(raw), defaultDashboardQueryCacheTTL)
		}
		return val, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}

func (s *DashboardService) GetUsageTrendWithFilters(ctx context.Context, startTime, endTime time.Time, granularity string, userID, apiKeyID, accountID, groupID int64, model string, requestType *int16, stream *bool, billingType *int8) ([]usagestats.TrendDataPoint, error) {
	key := struct {
		Start, End  string
		Granularity string
		UserID      int64
		APIKeyID    int64
		AccountID   int64
		GroupID     int64
		Model       string
		RequestType *int16
		Stream      *bool
		BillingType *int8
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), granularity, userID, apiKeyID, accountID, groupID, model, requestType, stream, billingType}
	return getOrLoadDashboardQuery(s, ctx, "trend", key, func(loadCtx context.Context) ([]usagestats.TrendDataPoint, error) {
		trend, err := s.usageRepo.GetUsageTrendWithFilters(loadCtx, startTime, endTime, granularity, userID, apiKeyID, accountID, groupID, model, requestType, stream, billingType)
		if err != nil {
			return nil, fmt.Errorf("get usage trend with filters: %w", err)
		}
		return trend, nil
	})
}

func (s *DashboardService) GetUsageTrendWithUsageFilters(ctx context.Context, startTime, endTime time.Time, granularity string, filters usagestats.UsageLogFilters) ([]usagestats.TrendDataPoint, error) {
	type usageTrendWithFiltersRepo interface {
		GetUsageTrendWithUsageFilters(context.Context, time.Time, time.Time, string, usagestats.UsageLogFilters) ([]usagestats.TrendDataPoint, error)
	}
	if repo, ok := s.usageRepo.(usageTrendWithFiltersRepo); ok {
		key := struct {
			Start, End  string
			Granularity string
			Filters     usagestats.UsageLogFilters
		}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), granularity, filters}
		return getOrLoadDashboardQuery(s, ctx, "trend_filters", key, func(loadCtx context.Context) ([]usagestats.TrendDataPoint, error) {
			trend, err := repo.GetUsageTrendWithUsageFilters(loadCtx, startTime, endTime, granularity, filters)
			if err != nil {
				return nil, fmt.Errorf("get usage trend with usage filters: %w", err)
			}
			return trend, nil
		})
	}
	return s.GetUsageTrendWithFilters(ctx, startTime, endTime, granularity, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.Model, filters.RequestType, filters.Stream, filters.BillingType)
}

func (s *DashboardService) GetModelStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) ([]usagestats.ModelStat, error) {
	key := struct {
		Start, End  string
		UserID      int64
		APIKeyID    int64
		AccountID   int64
		GroupID     int64
		RequestType *int16
		Stream      *bool
		BillingType *int8
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), userID, apiKeyID, accountID, groupID, requestType, stream, billingType}
	return getOrLoadDashboardQuery(s, ctx, "model_stats", key, func(loadCtx context.Context) ([]usagestats.ModelStat, error) {
		stats, err := s.usageRepo.GetModelStatsWithFilters(loadCtx, startTime, endTime, userID, apiKeyID, accountID, groupID, requestType, stream, billingType)
		if err != nil {
			return nil, fmt.Errorf("get model stats with filters: %w", err)
		}
		return stats, nil
	})
}

func (s *DashboardService) GetModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8, modelSource string) ([]usagestats.ModelStat, error) {
	normalizedSource := usagestats.NormalizeModelSource(modelSource)
	if normalizedSource == usagestats.ModelSourceRequested {
		return s.GetModelStatsWithFilters(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, requestType, stream, billingType)
	}

	type modelStatsBySourceRepo interface {
		GetModelStatsWithFiltersBySource(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8, source string) ([]usagestats.ModelStat, error)
	}

	if sourceRepo, ok := s.usageRepo.(modelStatsBySourceRepo); ok {
		key := struct {
			Start, End  string
			UserID      int64
			APIKeyID    int64
			AccountID   int64
			GroupID     int64
			RequestType *int16
			Stream      *bool
			BillingType *int8
			Source      string
		}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), userID, apiKeyID, accountID, groupID, requestType, stream, billingType, normalizedSource}
		return getOrLoadDashboardQuery(s, ctx, "model_stats_source", key, func(loadCtx context.Context) ([]usagestats.ModelStat, error) {
			stats, err := sourceRepo.GetModelStatsWithFiltersBySource(loadCtx, startTime, endTime, userID, apiKeyID, accountID, groupID, requestType, stream, billingType, normalizedSource)
			if err != nil {
				return nil, fmt.Errorf("get model stats with filters by source: %w", err)
			}
			return stats, nil
		})
	}

	return s.GetModelStatsWithFilters(ctx, startTime, endTime, userID, apiKeyID, accountID, groupID, requestType, stream, billingType)
}

func (s *DashboardService) GetModelStatsWithUsageFiltersBySource(ctx context.Context, startTime, endTime time.Time, filters usagestats.UsageLogFilters, modelSource string) ([]usagestats.ModelStat, error) {
	normalizedSource := usagestats.NormalizeModelSource(modelSource)
	type modelStatsWithFiltersRepo interface {
		GetModelStatsWithUsageFiltersBySource(context.Context, time.Time, time.Time, usagestats.UsageLogFilters, string) ([]usagestats.ModelStat, error)
	}
	if repo, ok := s.usageRepo.(modelStatsWithFiltersRepo); ok {
		key := struct {
			Start, End string
			Filters    usagestats.UsageLogFilters
			Source     string
		}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), filters, normalizedSource}
		return getOrLoadDashboardQuery(s, ctx, "model_stats_filters", key, func(loadCtx context.Context) ([]usagestats.ModelStat, error) {
			stats, err := repo.GetModelStatsWithUsageFiltersBySource(loadCtx, startTime, endTime, filters, normalizedSource)
			if err != nil {
				return nil, fmt.Errorf("get model stats with usage filters by source: %w", err)
			}
			return stats, nil
		})
	}
	return s.GetModelStatsWithFiltersBySource(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.RequestType, filters.Stream, filters.BillingType, normalizedSource)
}

func (s *DashboardService) GetGroupStatsWithFilters(ctx context.Context, startTime, endTime time.Time, userID, apiKeyID, accountID, groupID int64, requestType *int16, stream *bool, billingType *int8) ([]usagestats.GroupStat, error) {
	key := struct {
		Start, End  string
		UserID      int64
		APIKeyID    int64
		AccountID   int64
		GroupID     int64
		RequestType *int16
		Stream      *bool
		BillingType *int8
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), userID, apiKeyID, accountID, groupID, requestType, stream, billingType}
	return getOrLoadDashboardQuery(s, ctx, "group_stats", key, func(loadCtx context.Context) ([]usagestats.GroupStat, error) {
		stats, err := s.usageRepo.GetGroupStatsWithFilters(loadCtx, startTime, endTime, userID, apiKeyID, accountID, groupID, requestType, stream, billingType)
		if err != nil {
			return nil, fmt.Errorf("get group stats with filters: %w", err)
		}
		return stats, nil
	})
}

func (s *DashboardService) GetGroupStatsWithUsageFilters(ctx context.Context, startTime, endTime time.Time, filters usagestats.UsageLogFilters) ([]usagestats.GroupStat, error) {
	type groupStatsWithFiltersRepo interface {
		GetGroupStatsWithUsageFilters(context.Context, time.Time, time.Time, usagestats.UsageLogFilters) ([]usagestats.GroupStat, error)
	}
	if repo, ok := s.usageRepo.(groupStatsWithFiltersRepo); ok {
		key := struct {
			Start, End string
			Filters    usagestats.UsageLogFilters
		}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), filters}
		return getOrLoadDashboardQuery(s, ctx, "group_stats_filters", key, func(loadCtx context.Context) ([]usagestats.GroupStat, error) {
			stats, err := repo.GetGroupStatsWithUsageFilters(loadCtx, startTime, endTime, filters)
			if err != nil {
				return nil, fmt.Errorf("get group stats with usage filters: %w", err)
			}
			return stats, nil
		})
	}
	return s.GetGroupStatsWithFilters(ctx, startTime, endTime, filters.UserID, filters.APIKeyID, filters.AccountID, filters.GroupID, filters.RequestType, filters.Stream, filters.BillingType)
}

// GetGroupUsageSummary returns today's, yesterday's, and cumulative cost for all groups.
func (s *DashboardService) GetGroupUsageSummary(ctx context.Context, todayStart time.Time) ([]usagestats.GroupUsageSummary, error) {
	results, err := s.usageRepo.GetAllGroupUsageSummary(ctx, todayStart)
	if err != nil {
		return nil, fmt.Errorf("get group usage summary: %w", err)
	}
	return results, nil
}

func (s *DashboardService) getCachedDashboardStats(ctx context.Context) (*usagestats.DashboardStats, bool, error) {
	data, err := s.cache.GetDashboardStats(ctx)
	if err != nil {
		return nil, false, err
	}

	var entry dashboardStatsCacheEntry
	if err := json.Unmarshal([]byte(data), &entry); err != nil {
		s.evictDashboardStatsCache(ctx, err)
		return nil, false, ErrDashboardStatsCacheMiss
	}
	if entry.Stats == nil {
		s.evictDashboardStatsCache(ctx, errors.New("仪表盘缓存缺少统计数据"))
		return nil, false, ErrDashboardStatsCacheMiss
	}

	age := time.Since(time.Unix(entry.UpdatedAt, 0))
	return entry.Stats, age <= s.cacheFreshTTL, nil
}

func (s *DashboardService) refreshDashboardStats(ctx context.Context) (*usagestats.DashboardStats, error) {
	stats, err := s.fetchDashboardStats(ctx)
	if err != nil {
		return nil, err
	}
	s.applyAggregationStatus(ctx, stats)
	cacheCtx, cancel := s.cacheOperationContext(ctx)
	defer cancel()
	s.saveDashboardStatsCache(cacheCtx, stats)
	return stats, nil
}

func (s *DashboardService) refreshDashboardStatsAsync(ctx context.Context) {
	if s.cache == nil {
		return
	}
	scope, hasScope := AdminSubsiteScopeInContext(ctx)
	scopeKey := scope.CacheKey()
	if _, loaded := s.refreshing.LoadOrStore(scopeKey, struct{}{}); loaded {
		return
	}

	go func() {
		defer s.refreshing.Delete(scopeKey)

		bgBase := context.Background()
		if hasScope {
			bgBase = WithAdminSubsiteScope(bgBase, scope)
		}
		refreshCtx, cancel := context.WithTimeout(bgBase, s.refreshTimeout)
		defer cancel()

		stats, err := s.fetchDashboardStats(refreshCtx)
		if err != nil {
			logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存异步刷新失败: %v", err)
			return
		}
		s.applyAggregationStatus(refreshCtx, stats)
		cacheCtx, cacheCancel := s.cacheOperationContext(refreshCtx)
		defer cacheCancel()
		s.saveDashboardStatsCache(cacheCtx, stats)
	}()
}

func (s *DashboardService) fetchDashboardStats(ctx context.Context) (*usagestats.DashboardStats, error) {
	if !s.aggEnabled {
		if fetcher, ok := s.usageRepo.(dashboardStatsRangeFetcher); ok {
			now := time.Now().UTC()
			start := truncateToDayUTC(now.AddDate(0, 0, -s.aggUsageDays))
			return fetcher.GetDashboardStatsWithRange(ctx, start, now)
		}
	}
	return s.usageRepo.GetDashboardStats(ctx)
}

func (s *DashboardService) saveDashboardStatsCache(ctx context.Context, stats *usagestats.DashboardStats) {
	if s.cache == nil || stats == nil {
		return
	}

	entry := dashboardStatsCacheEntry{
		Stats:     stats,
		UpdatedAt: time.Now().Unix(),
	}
	data, err := json.Marshal(entry)
	if err != nil {
		logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存序列化失败: %v", err)
		return
	}

	if err := s.cache.SetDashboardStats(ctx, string(data), s.cacheTTL); err != nil {
		logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存写入失败: %v", err)
	}
}

func (s *DashboardService) evictDashboardStatsCache(ctx context.Context, reason error) {
	if s.cache == nil {
		return
	}
	cacheCtx, cancel := s.cacheOperationContext(ctx)
	defer cancel()

	if err := s.cache.DeleteDashboardStats(cacheCtx); err != nil {
		logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存清理失败: %v", err)
	}
	if reason != nil {
		logger.LegacyPrintf("service.dashboard", "[Dashboard] 仪表盘缓存异常，已清理: %v", reason)
	}
}

func (s *DashboardService) cacheOperationContext(ctx context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if scope, ok := AdminSubsiteScopeInContext(ctx); ok {
		base = WithAdminSubsiteScope(base, scope)
	}
	return context.WithTimeout(base, s.refreshTimeout)
}

func (s *DashboardService) applyAggregationStatus(ctx context.Context, stats *usagestats.DashboardStats) {
	if stats == nil {
		return
	}
	updatedAt := s.fetchAggregationUpdatedAt(ctx)
	stats.StatsUpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	stats.StatsStale = s.isAggregationStale(updatedAt, time.Now().UTC())
}

func (s *DashboardService) refreshAggregationStaleness(stats *usagestats.DashboardStats) {
	if stats == nil {
		return
	}
	updatedAt := parseStatsUpdatedAt(stats.StatsUpdatedAt)
	stats.StatsStale = s.isAggregationStale(updatedAt, time.Now().UTC())
}

func (s *DashboardService) fetchAggregationUpdatedAt(ctx context.Context) time.Time {
	if s.aggRepo == nil {
		return time.Unix(0, 0).UTC()
	}
	updatedAt, err := s.aggRepo.GetAggregationWatermark(ctx)
	if err != nil {
		logger.LegacyPrintf("service.dashboard", "[Dashboard] 读取聚合水位失败: %v", err)
		return time.Unix(0, 0).UTC()
	}
	if updatedAt.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return updatedAt.UTC()
}

func (s *DashboardService) isAggregationStale(updatedAt, now time.Time) bool {
	if !s.aggEnabled {
		return true
	}
	epoch := time.Unix(0, 0).UTC()
	if !updatedAt.After(epoch) {
		return true
	}
	threshold := s.aggInterval + s.aggLookback
	return now.Sub(updatedAt) > threshold
}

func parseStatsUpdatedAt(raw string) time.Time {
	if raw == "" {
		return time.Unix(0, 0).UTC()
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Unix(0, 0).UTC()
	}
	return parsed.UTC()
}

func (s *DashboardService) GetAPIKeyUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int) ([]usagestats.APIKeyUsageTrendPoint, error) {
	key := struct {
		Start, End  string
		Granularity string
		Limit       int
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), granularity, limit}
	return getOrLoadDashboardQuery(s, ctx, "apikey_trend", key, func(loadCtx context.Context) ([]usagestats.APIKeyUsageTrendPoint, error) {
		trend, err := s.usageRepo.GetAPIKeyUsageTrend(loadCtx, startTime, endTime, granularity, limit)
		if err != nil {
			return nil, fmt.Errorf("get api key usage trend: %w", err)
		}
		return trend, nil
	})
}

func (s *DashboardService) GetUserUsageTrend(ctx context.Context, startTime, endTime time.Time, granularity string, limit int, metric string) ([]usagestats.UserUsageTrendPoint, error) {
	key := struct {
		Start, End  string
		Granularity string
		Limit       int
		Metric      string
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), granularity, limit, metric}
	return getOrLoadDashboardQuery(s, ctx, "user_trend", key, func(loadCtx context.Context) ([]usagestats.UserUsageTrendPoint, error) {
		trend, err := s.usageRepo.GetUserUsageTrend(loadCtx, startTime, endTime, granularity, limit, metric)
		if err != nil {
			return nil, fmt.Errorf("get user usage trend: %w", err)
		}
		return trend, nil
	})
}

func (s *DashboardService) GetUserSpendingRanking(ctx context.Context, startTime, endTime time.Time, limit int) (*usagestats.UserSpendingRankingResponse, error) {
	key := struct {
		Start, End string
		Limit      int
	}{startTime.UTC().Format(time.RFC3339Nano), endTime.UTC().Format(time.RFC3339Nano), limit}
	return getOrLoadDashboardQuery(s, ctx, "user_spending_ranking", key, func(loadCtx context.Context) (*usagestats.UserSpendingRankingResponse, error) {
		ranking, err := s.usageRepo.GetUserSpendingRanking(loadCtx, startTime, endTime, limit)
		if err != nil {
			return nil, fmt.Errorf("get user spending ranking: %w", err)
		}
		return ranking, nil
	})
}

func (s *DashboardService) GetUserBreakdownStats(ctx context.Context, startTime, endTime time.Time, dim usagestats.UserBreakdownDimension, limit int) ([]usagestats.UserBreakdownItem, error) {
	stats, err := s.usageRepo.GetUserBreakdownStats(ctx, startTime, endTime, dim, limit)
	if err != nil {
		return nil, fmt.Errorf("get user breakdown stats: %w", err)
	}
	return stats, nil
}

func (s *DashboardService) GetBatchUserUsageStats(ctx context.Context, userIDs []int64, startTime, endTime time.Time) (map[int64]*usagestats.BatchUserUsageStats, error) {
	stats, err := s.usageRepo.GetBatchUserUsageStats(ctx, userIDs, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get batch user usage stats: %w", err)
	}
	return stats, nil
}

func (s *DashboardService) GetBatchAPIKeyUsageStats(ctx context.Context, apiKeyIDs []int64, startTime, endTime time.Time) (map[int64]*usagestats.BatchAPIKeyUsageStats, error) {
	stats, err := s.usageRepo.GetBatchAPIKeyUsageStats(ctx, apiKeyIDs, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get batch api key usage stats: %w", err)
	}
	return stats, nil
}
