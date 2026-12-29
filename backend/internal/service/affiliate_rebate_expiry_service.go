package service

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/google/uuid"
)

const (
	affiliateRebateExpiryRunTimeout    = 20 * time.Second
	affiliateRebateExpiryLeaderLockKey = "affiliate:rebate:expiry:leader"
	affiliateRebateExpiryLeaderLockTTL = 90 * time.Second
	affiliateRebateExpiryBatchLimit    = 200
)

// AffiliateRebateExpiryService 后台定时清理已到期的邀请返现批次并失效对应用户的计费缓存。
type AffiliateRebateExpiryService struct {
	affiliateRepo       AffiliateRepository
	billingCacheService *BillingCacheService
	interval            time.Duration
	lockCache           LeaderLockCache
	db                  *sql.DB
	instanceID          string

	stopCh    chan struct{}
	wg        sync.WaitGroup
	startOnce sync.Once
	stopOnce  sync.Once
}

func NewAffiliateRebateExpiryService(
	affiliateRepo AffiliateRepository,
	billingCacheService *BillingCacheService,
	interval time.Duration,
) *AffiliateRebateExpiryService {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	return &AffiliateRebateExpiryService{
		affiliateRepo:       affiliateRepo,
		billingCacheService: billingCacheService,
		interval:            interval,
		instanceID:          uuid.NewString(),
		stopCh:              make(chan struct{}),
	}
}

func (s *AffiliateRebateExpiryService) SetLeaderLock(lockCache LeaderLockCache, db *sql.DB) {
	if s == nil {
		return
	}
	s.lockCache = lockCache
	s.db = db
}

func (s *AffiliateRebateExpiryService) Start() {
	if s == nil || s.interval <= 0 {
		return
	}
	s.startOnce.Do(func() {
		s.wg.Add(1)
		go s.loop()
		logger.LegacyPrintf("service.affiliate_rebate_expiry", "AffiliateRebateExpiryService started (interval=%v)", s.interval)
	})
}

func (s *AffiliateRebateExpiryService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	s.wg.Wait()
}

func (s *AffiliateRebateExpiryService) loop() {
	defer s.wg.Done()
	s.runOnce()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.runOnce()
		}
	}
}

func (s *AffiliateRebateExpiryService) runOnce() {
	if s == nil || s.affiliateRepo == nil {
		return
	}
	grantRepo, ok := s.affiliateRepo.(AffiliateGrantRepository)
	if !ok {
		return
	}

	lockCtx, lockCancel := context.WithTimeout(context.Background(), 2*time.Second)
	release, acquired := tryAcquireSingletonLeaderLock(lockCtx, s.lockCache, s.db, affiliateRebateExpiryLeaderLockKey, s.instanceID, affiliateRebateExpiryLeaderLockTTL)
	lockCancel()
	if !acquired {
		return
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), affiliateRebateExpiryRunTimeout)
	defer cancel()

	affectedUsers, expiredCount, err := grantRepo.ExpireDueRebateGrants(ctx, time.Now().UTC(), affiliateRebateExpiryBatchLimit)
	if err != nil {
		logger.LegacyPrintf("service.affiliate_rebate_expiry", "expire due affiliate rebate grants failed: %v", err)
		return
	}
	if expiredCount == 0 {
		return
	}

	if s.billingCacheService != nil {
		for _, uid := range affectedUsers {
			if err := s.billingCacheService.InvalidateUserBalance(ctx, uid); err != nil {
				logger.LegacyPrintf("service.affiliate_rebate_expiry", "invalidate billing cache after rebate expiry failed for user %d: %v", uid, err)
			}
		}
	}
	logger.LegacyPrintf("service.affiliate_rebate_expiry", "expired %d affiliate rebate grants across %d users", expiredCount, len(affectedUsers))
}
