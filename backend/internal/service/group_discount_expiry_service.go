package service

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	groupDiscountExpiryLeaderLockKey = "group:discount:expiry:leader"
	groupDiscountExpiryLeaderLockTTL = 60 * time.Second
	groupDiscountExpiryTimeout       = 15 * time.Second
)

// GroupDiscountExpiryRepository 定义分组限时打折到期自动回切所需的仓储接口。
type GroupDiscountExpiryRepository interface {
	ExpireEndedDiscounts(ctx context.Context, now time.Time) ([]int64, error)
}

// GroupDiscountExpiryService 定期扫描已过期的分组限时打折，自动置 discount_enabled=false 并刷新多级缓存。
// 运行时计费已由 Group.EffectiveRateMultiplierAt(now) 毫秒级兜底，本服务负责落库状态收敛与跨节点缓存清理。
type GroupDiscountExpiryService struct {
	repo                 GroupDiscountExpiryRepository
	authCacheInvalidator APIKeyAuthCacheInvalidator
	subsiteService       *SubsiteService
	plazaService         *ModelPlazaService

	interval   time.Duration
	stopCh     chan struct{}
	stopOnce   sync.Once
	wg         sync.WaitGroup
	lockCache  LeaderLockCache
	db         *sql.DB
	instanceID string
}

func NewGroupDiscountExpiryService(
	repo GroupDiscountExpiryRepository,
	authCacheInvalidator APIKeyAuthCacheInvalidator,
	subsiteService *SubsiteService,
	plazaService *ModelPlazaService,
	interval time.Duration,
) *GroupDiscountExpiryService {
	return &GroupDiscountExpiryService{
		repo:                 repo,
		authCacheInvalidator: authCacheInvalidator,
		subsiteService:       subsiteService,
		plazaService:         plazaService,
		interval:             interval,
		stopCh:               make(chan struct{}),
		instanceID:           uuid.NewString(),
	}
}

func (s *GroupDiscountExpiryService) SetLeaderLock(lockCache LeaderLockCache, db *sql.DB) {
	if s == nil {
		return
	}
	s.lockCache = lockCache
	s.db = db
}

func (s *GroupDiscountExpiryService) Start() {
	if s == nil || s.repo == nil || s.interval <= 0 {
		return
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()

		s.runOnce()
		for {
			select {
			case <-ticker.C:
				s.runOnce()
			case <-s.stopCh:
				return
			}
		}
	}()
}

func (s *GroupDiscountExpiryService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}

func (s *GroupDiscountExpiryService) runOnce() {
	lockCtx, lockCancel := context.WithTimeout(context.Background(), 2*time.Second)
	release, ok := tryAcquireSingletonLeaderLock(lockCtx, s.lockCache, s.db, groupDiscountExpiryLeaderLockKey, s.instanceID, groupDiscountExpiryLeaderLockTTL)
	lockCancel()
	if !ok {
		return
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), groupDiscountExpiryTimeout)
	defer cancel()

	expiredIDs, err := s.repo.ExpireEndedDiscounts(ctx, time.Now().UTC())
	if err != nil {
		slog.Warn("[GroupDiscountExpiry] failed to expire group timed discounts", "error", err)
		return
	}
	if len(expiredIDs) == 0 {
		return
	}

	for _, gid := range expiredIDs {
		if s.authCacheInvalidator != nil {
			s.authCacheInvalidator.InvalidateAuthCacheByGroupID(ctx, gid)
		}
	}
	if s.subsiteService != nil {
		s.subsiteService.InvalidateCache()
	}
	if s.plazaService != nil {
		s.plazaService.InvalidateCache()
	}
	slog.Info("[GroupDiscountExpiry] auto-reverted expired group discounts", "group_ids", expiredIDs)
}
