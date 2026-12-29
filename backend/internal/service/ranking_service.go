package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"golang.org/x/sync/singleflight"
)

const (
	RankingPeriodToday     = "today"
	RankingPeriodYesterday = "yesterday"
	RankingPeriodWeek      = "week"
	RankingPeriodMonth     = "month"
	RankingPeriodDefault   = RankingPeriodMonth

	RankingDefaultLimit = 20
	RankingMaxLimit     = 100

	rankingSnapshotMaxEntries = 64
)

var (
	ErrRankingsDisabled     = infraerrors.Forbidden("RANKINGS_DISABLED", "Site rankings are currently disabled")
	ErrInvalidRankingPeriod = infraerrors.BadRequest("INVALID_RANKING_PERIOD", "period must be one of: today, yesterday, week, month")
)

var availableRankingPeriods = []string{
	RankingPeriodToday,
	RankingPeriodYesterday,
	RankingPeriodWeek,
	RankingPeriodMonth,
}

// SiteRankingSnapshotEntry 是单租户排行快照中的一行聚合记录。
type SiteRankingSnapshotEntry struct {
	UserID     int64
	Username   string
	Email      string
	ActualCost float64
	Requests   int64
	Tokens     int64
}

// SiteRankingRepository 可选仓储扩展（由 *repository.usageLogRepository 实现，不破坏既有 UsageLogRepository mock）。
type SiteRankingRepository interface {
	QueryTenantUserRankingSnapshot(ctx context.Context, subsiteID *int64, startTime, endTime time.Time) ([]SiteRankingSnapshotEntry, error)
}

// SiteRankingGlobalRepository 可选全局排行仓储扩展（仅用于管理员选择「全部站点」时跨主站与子站汇总）。
type SiteRankingGlobalRepository interface {
	QueryGlobalUserRankingSnapshot(ctx context.Context, startTime, endTime time.Time) ([]SiteRankingSnapshotEntry, error)
}

type SiteRankingMe struct {
	Rank       *int     `json:"rank"`
	Value      float64  `json:"value"`
	Requests   int64    `json:"requests"`
	Tokens     int64    `json:"tokens"`
	Percentile *float64 `json:"percentile"`
	GapToPrev  *float64 `json:"gap_to_prev"`
}

type SiteRankingItem struct {
	Rank        int      `json:"rank"`
	UserID      int64    `json:"user_id,omitempty"`
	Username    string   `json:"username,omitempty"`
	Email       string   `json:"email,omitempty"`
	DisplayName string   `json:"display_name"`
	Value       *float64 `json:"value"`
	Requests    int64    `json:"requests"`
	Tokens      int64    `json:"tokens"`
	IsMe        bool     `json:"is_me"`
}

type SiteRankingsResponse struct {
	Period            string            `json:"period"`
	AvailablePeriods  []string          `json:"available_periods"`
	Timezone          string            `json:"timezone"`
	StartDate         string            `json:"start_date"`
	EndDate           string            `json:"end_date"`
	UpdatedAt         time.Time         `json:"updated_at"`
	Metric            string            `json:"metric"`
	ShowAmount        bool              `json:"show_amount"`
	TotalParticipants int               `json:"total_participants"`
	Me                SiteRankingMe     `json:"me"`
	Items             []SiteRankingItem `json:"items"`
}

type rankingPeriodWindow struct {
	period    string
	start     time.Time
	end       time.Time
	startDate string
	endDate   string
	cacheTTL  time.Duration
}

type cachedRankingEntry struct {
	userID      int64
	username    string
	email       string
	displayName string
	actualCost  float64
	requests    int64
	tokens      int64
}

type cachedRankingSnapshot struct {
	entries   []cachedRankingEntry
	indexByID map[int64]int
	updatedAt time.Time
	expiresAt time.Time
}

// RankingService 提供按租户双向隔离、快照缓存加速的全站消费排行与本人名次查询。
type RankingService struct {
	usageRepo      UsageLogRepository
	settingService *SettingService
	nowFn          func() time.Time

	mu        sync.RWMutex
	snapshots map[string]*cachedRankingSnapshot
	sf        singleflight.Group
}

func NewRankingService(usageRepo UsageLogRepository, settingService *SettingService) *RankingService {
	return &RankingService{
		usageRepo:      usageRepo,
		settingService: settingService,
		nowFn:          timezone.Now,
		snapshots:      make(map[string]*cachedRankingSnapshot),
	}
}

func (s *RankingService) IsEnabled(ctx context.Context) bool {
	if s == nil {
		return false
	}
	if s.settingService == nil {
		return RankingsEnabledDefault
	}
	return s.settingService.IsRankingsEnabled(ctx)
}

func (s *RankingService) showAmount(ctx context.Context) bool {
	if s == nil || s.settingService == nil {
		return RankingsShowAmountDefault
	}
	return s.settingService.IsRankingsShowAmountEnabled(ctx)
}

func resolveRankingPeriodWindow(rawPeriod string, now time.Time) (rankingPeriodWindow, error) {
	period := strings.ToLower(strings.TrimSpace(rawPeriod))
	if period == "" {
		period = RankingPeriodDefault
	}

	loc := now.Location()
	if loc == nil {
		loc = timezone.Location()
	}
	localNow := now.In(loc)
	todayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	tomorrowStart := todayStart.AddDate(0, 0, 1)

	switch period {
	case RankingPeriodToday:
		d := todayStart.Format("2006-01-02")
		return rankingPeriodWindow{
			period:    RankingPeriodToday,
			start:     todayStart,
			end:       tomorrowStart,
			startDate: d,
			endDate:   d,
			cacheTTL:  60 * time.Second,
		}, nil
	case RankingPeriodYesterday:
		yStart := todayStart.AddDate(0, 0, -1)
		d := yStart.Format("2006-01-02")
		return rankingPeriodWindow{
			period:    RankingPeriodYesterday,
			start:     yStart,
			end:       todayStart,
			startDate: d,
			endDate:   d,
			cacheTTL:  10 * time.Minute,
		}, nil
	case RankingPeriodWeek:
		weekday := int(todayStart.Weekday())
		if weekday == 0 {
			weekday = 7 // Sunday = 7, Monday = 1
		}
		wStart := todayStart.AddDate(0, 0, -(weekday - 1))
		return rankingPeriodWindow{
			period:    RankingPeriodWeek,
			start:     wStart,
			end:       tomorrowStart,
			startDate: wStart.Format("2006-01-02"),
			endDate:   todayStart.Format("2006-01-02"),
			cacheTTL:  3 * time.Minute,
		}, nil
	case RankingPeriodMonth:
		mStart := time.Date(todayStart.Year(), todayStart.Month(), 1, 0, 0, 0, 0, loc)
		return rankingPeriodWindow{
			period:    RankingPeriodMonth,
			start:     mStart,
			end:       tomorrowStart,
			startDate: mStart.Format("2006-01-02"),
			endDate:   todayStart.Format("2006-01-02"),
			cacheTTL:  5 * time.Minute,
		}, nil
	default:
		return rankingPeriodWindow{}, ErrInvalidRankingPeriod
	}
}

func normalizeRankingLimit(limit int) int {
	if limit <= 0 {
		return RankingDefaultLimit
	}
	if limit > RankingMaxLimit {
		return RankingMaxLimit
	}
	return limit
}

// MaskRankingDisplayName 对排行榜用户昵称/邮箱做脱敏，绝不暴露其他用户的真实邮箱或完整用户名。
func MaskRankingDisplayName(username, email string) string {
	u := strings.TrimSpace(username)
	if u != "" {
		if strings.Contains(u, "@") {
			return maskEmail(u)
		}
		runes := []rune(u)
		switch len(runes) {
		case 0:
			return "u***"
		case 1, 2:
			return string(runes[0]) + "***"
		default:
			return string(runes[0]) + "***" + string(runes[len(runes)-1])
		}
	}
	e := strings.TrimSpace(email)
	if e != "" {
		return maskEmail(e)
	}
	return "u***"
}

func computeRankingPercentile(rank, total int) *float64 {
	if rank <= 0 || total <= 0 || rank > total {
		return nil
	}
	if rank == 1 {
		v := 100.0
		return &v
	}
	v := roundTo(float64(total-rank)/float64(total)*100, 1)
	return &v
}

func adminRankingDisplayName(username, email string, userID int64) string {
	if u := strings.TrimSpace(username); u != "" {
		return u
	}
	if e := strings.TrimSpace(email); e != "" {
		return e
	}
	if userID > 0 {
		return "#" + strconv.FormatInt(userID, 10)
	}
	return "—"
}

func rankingTenantScope(ctx context.Context) (*int64, string) {
	if subsiteID := SubsiteIDFromContext(ctx); subsiteID != nil && *subsiteID > 0 {
		id := *subsiteID
		return &id, "subsite:" + strconv.FormatInt(id, 10)
	}
	return nil, "main"
}

func rankingAdminScope(ctx context.Context) (allSites bool, subsiteID *int64, tenantKey string) {
	if scope, ok := AdminSubsiteScopeInContext(ctx); ok {
		switch scope.Kind {
		case AdminSubsiteScopeSubsite:
			if scope.SubsiteID > 0 {
				id := scope.SubsiteID
				return false, &id, "subsite:" + strconv.FormatInt(id, 10)
			}
		case AdminSubsiteScopeMain:
			return false, nil, "main"
		case AdminSubsiteScopeAll:
			return true, nil, "all"
		}
	}
	subID, key := rankingTenantScope(ctx)
	return false, subID, key
}

func (s *RankingService) loadOrGetSnapshot(ctx context.Context, allSites bool, subsiteID *int64, tenantKey string, win rankingPeriodWindow) (*cachedRankingSnapshot, error) {
	if s == nil || s.usageRepo == nil {
		return nil, infraerrors.ServiceUnavailable("SERVICE_UNAVAILABLE", "ranking service unavailable")
	}
	rankingRepo, ok := s.usageRepo.(SiteRankingRepository)
	if !ok {
		return &cachedRankingSnapshot{
			entries:   []cachedRankingEntry{},
			indexByID: map[int64]int{},
			updatedAt: s.nowFn().UTC(),
		}, nil
	}

	cacheKey := fmt.Sprintf("%s|%s|%s", tenantKey, win.period, win.startDate)
	nowUTC := s.nowFn().UTC()

	s.mu.RLock()
	cached, hit := s.snapshots[cacheKey]
	s.mu.RUnlock()
	if hit && cached != nil && nowUTC.Before(cached.expiresAt) {
		return cached, nil
	}

	val, err, _ := s.sf.Do(cacheKey, func() (any, error) {
		checkUTC := s.nowFn().UTC()
		s.mu.RLock()
		existing, ok := s.snapshots[cacheKey]
		s.mu.RUnlock()
		if ok && existing != nil && checkUTC.Before(existing.expiresAt) {
			return existing, nil
		}

		queryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()

		var rawEntries []SiteRankingSnapshotEntry
		var err error
		if allSites {
			if globalRepo, ok := s.usageRepo.(SiteRankingGlobalRepository); ok {
				rawEntries, err = globalRepo.QueryGlobalUserRankingSnapshot(queryCtx, win.start, win.end)
			} else {
				rawEntries, err = rankingRepo.QueryTenantUserRankingSnapshot(queryCtx, nil, win.start, win.end)
			}
		} else {
			rawEntries, err = rankingRepo.QueryTenantUserRankingSnapshot(queryCtx, subsiteID, win.start, win.end)
		}
		if err != nil {
			return nil, err
		}

		entries := make([]cachedRankingEntry, 0, len(rawEntries))
		indexByID := make(map[int64]int, len(rawEntries))
		for _, r := range rawEntries {
			roundedCost := roundTo(r.ActualCost, 6)
			if roundedCost <= 0 {
				continue
			}
			indexByID[r.UserID] = len(entries)
			entries = append(entries, cachedRankingEntry{
				userID:      r.UserID,
				username:    strings.TrimSpace(r.Username),
				email:       strings.TrimSpace(r.Email),
				displayName: adminRankingDisplayName(r.Username, r.Email, r.UserID),
				actualCost:  roundedCost,
				requests:    r.Requests,
				tokens:      r.Tokens,
			})
		}

		loadedAt := s.nowFn().UTC()
		snap := &cachedRankingSnapshot{
			entries:   entries,
			indexByID: indexByID,
			updatedAt: loadedAt,
			expiresAt: loadedAt.Add(win.cacheTTL),
		}

		s.mu.Lock()
		// 先清理过期快照，若仍达容量上限则按最旧 updatedAt 淘汰，确保内存有硬上限。
		if len(s.snapshots) >= rankingSnapshotMaxEntries {
			for k, v := range s.snapshots {
				if v == nil || !loadedAt.Before(v.expiresAt) {
					delete(s.snapshots, k)
				}
			}
			for len(s.snapshots) >= rankingSnapshotMaxEntries {
				var oldestKey string
				var oldestAt time.Time
				first := true
				for k, v := range s.snapshots {
					if v == nil {
						oldestKey = k
						break
					}
					if first || v.updatedAt.Before(oldestAt) {
						first = false
						oldestKey = k
						oldestAt = v.updatedAt
					}
				}
				if oldestKey == "" {
					break
				}
				delete(s.snapshots, oldestKey)
			}
		}
		s.snapshots[cacheKey] = snap
		s.mu.Unlock()

		return snap, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(*cachedRankingSnapshot), nil
}

// GetRankings 返回指定周期的全站总体排行榜（仅管理员接口调用）。
func (s *RankingService) GetRankings(ctx context.Context, viewerUserID int64, rawPeriod string, limit int) (*SiteRankingsResponse, error) {
	if !s.IsEnabled(ctx) {
		return nil, ErrRankingsDisabled
	}

	now := s.nowFn()
	win, err := resolveRankingPeriodWindow(rawPeriod, now)
	if err != nil {
		return nil, err
	}
	limit = normalizeRankingLimit(limit)

	allSites, subsiteID, tenantKey := rankingAdminScope(ctx)
	snap, err := s.loadOrGetSnapshot(ctx, allSites, subsiteID, tenantKey, win)
	if err != nil {
		return nil, fmt.Errorf("query site rankings: %w", err)
	}

	showAmount := s.showAmount(ctx)
	total := len(snap.entries)

	var me SiteRankingMe
	if idx, ok := snap.indexByID[viewerUserID]; ok && idx >= 0 && idx < total {
		myEntry := snap.entries[idx]
		myRank := idx + 1
		me = SiteRankingMe{
			Rank:       &myRank,
			Value:      myEntry.actualCost,
			Requests:   myEntry.requests,
			Tokens:     myEntry.tokens,
			Percentile: computeRankingPercentile(myRank, total),
		}
		if showAmount && idx > 0 {
			prevCost := snap.entries[idx-1].actualCost
			gap := roundTo(math.Max(0, prevCost-myEntry.actualCost), 6)
			me.GapToPrev = &gap
		}
	}

	itemCount := total
	if itemCount > limit {
		itemCount = limit
	}
	items := make([]SiteRankingItem, itemCount)
	for i := 0; i < itemCount; i++ {
		entry := snap.entries[i]
		isMe := entry.userID == viewerUserID
		var valPtr *float64
		if showAmount || isMe {
			v := entry.actualCost
			valPtr = &v
		}
		items[i] = SiteRankingItem{
			Rank:        i + 1,
			UserID:      entry.userID,
			Username:    entry.username,
			Email:       entry.email,
			DisplayName: entry.displayName,
			Value:       valPtr,
			Requests:    entry.requests,
			Tokens:      entry.tokens,
			IsMe:        isMe,
		}
	}

	periodsCopy := make([]string, len(availableRankingPeriods))
	copy(periodsCopy, availableRankingPeriods)

	tzName := timezone.Name()
	if tzName == "" || tzName == "Local" {
		if loc := now.Location(); loc != nil && loc.String() != "" {
			tzName = loc.String()
		}
	}

	return &SiteRankingsResponse{
		Period:            win.period,
		AvailablePeriods:  periodsCopy,
		Timezone:          tzName,
		StartDate:         win.startDate,
		EndDate:           win.endDate,
		UpdatedAt:         snap.updatedAt,
		Metric:            "actual_cost",
		ShowAmount:        showAmount,
		TotalParticipants: total,
		Me:                me,
		Items:             items,
	}, nil
}

// GetSiteRankSummary 返回仪表盘与使用记录页使用的月榜本人名次摘要（rankings_enabled=false 时返回 nil）。
func (s *RankingService) GetSiteRankSummary(ctx context.Context, viewerUserID int64) *usagestats.SiteRankSummary {
	if s == nil || !s.IsEnabled(ctx) || viewerUserID <= 0 {
		return nil
	}
	win, err := resolveRankingPeriodWindow(RankingPeriodMonth, s.nowFn())
	if err != nil {
		return nil
	}
	subsiteID, tenantKey := rankingTenantScope(ctx)
	snap, err := s.loadOrGetSnapshot(ctx, false, subsiteID, tenantKey, win)
	if err != nil || snap == nil {
		return nil
	}
	total := len(snap.entries)
	summary := &usagestats.SiteRankSummary{
		Period:            RankingPeriodMonth,
		TotalParticipants: total,
	}
	if idx, ok := snap.indexByID[viewerUserID]; ok && idx >= 0 && idx < total {
		myRank := idx + 1
		summary.Rank = &myRank
		summary.Percentile = computeRankingPercentile(myRank, total)
	}
	return summary
}
