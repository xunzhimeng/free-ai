package main

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestProvideServiceBuildInfo(t *testing.T) {
	in := handler.BuildInfo{
		Version:   "v-test",
		BuildType: "release",
	}
	out := provideServiceBuildInfo(in)
	require.Equal(t, in.Version, out.Version)
	require.Equal(t, in.BuildType, out.BuildType)
}

func TestProvideCleanup_WithMinimalDependencies_NoPanic(t *testing.T) {
	cfg := &config.Config{}

	oauthSvc := service.NewOAuthService(nil, nil)
	openAIOAuthSvc := service.NewOpenAIOAuthService(nil, nil)
	geminiOAuthSvc := service.NewGeminiOAuthService(nil, nil, nil, nil, cfg)
	antigravityOAuthSvc := service.NewAntigravityOAuthService(nil)

	tokenRefreshSvc := service.NewTokenRefreshService(
		nil,
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil,
		nil,
		cfg,
		nil,
	)
	accountExpirySvc := service.NewAccountExpiryService(nil, time.Second)
	codexVersionSyncSvc := service.NewOpenAICodexVersionSyncService(nil, nil, nil, time.Second)
	claudeCodeVersionSyncSvc := service.NewClaudeCodeVersionSyncService(nil, nil, nil, time.Second)
	proxyExpirySvc := service.NewProxyExpiryService(nil, time.Second)
	subscriptionExpirySvc := service.NewSubscriptionExpiryService(nil, time.Second)
	pricingSvc := service.NewPricingService(cfg, nil)
	emailQueueSvc := service.NewEmailQueueService(nil, 1)
	billingCacheSvc := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	idempotencyCleanupSvc := service.NewIdempotencyCleanupService(nil, cfg)
	schedulerSnapshotSvc := service.NewSchedulerSnapshotService(nil, nil, nil, nil, cfg)
	opsSystemLogSinkSvc := service.NewOpsSystemLogSink(nil)
	accountPerformanceSvc := service.NewAccountPerformanceService(nil)

	cleanup := provideCleanup(
		nil, // provider refresh worker
		nil, // QQ community worker
		nil, // auto credit email worker
		nil, // default/full runtime configuration
		nil, // request capture manager
		nil, // entClient
		nil, // redis
		&service.OpsMetricsCollector{},
		&service.OpsAggregationService{},
		&service.OpsAlertEvaluatorService{},
		&service.OpsCleanupService{},
		&service.OpsScheduledReportService{},
		opsSystemLogSinkSvc,
		nil, // opsService
		nil, // opsIngressRejectAggregator
		nil, // apiKeyService
		nil, // concurrencyService
		nil, // authCacheInvalidationWorker
		schedulerSnapshotSvc,
		tokenRefreshSvc,
		accountExpirySvc,
		nil, // cnProviderBalanceCheck
		codexVersionSyncSvc,
		claudeCodeVersionSyncSvc,
		proxyExpirySvc,
		subscriptionExpirySvc,
		nil, // groupDiscountExpiry
		nil, // affiliateRebateExpiry
		&service.UsageCleanupService{},
		idempotencyCleanupSvc,
		service.NewGeminiCachedContentService(nil, nil, cfg),
		&service.BatchImageCleanupService{},
		nil, // batchImageWorker
		pricingSvc,
		emailQueueSvc,
		billingCacheSvc,
		&service.UsageRecordWorkerPool{},
		nil, // usageBillingLanes
		&service.SubscriptionService{},
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil, // grokOAuth
		nil, // openAIGateway
		nil, // scheduledTestRunner
		nil, // controlledExperiment
		nil, // accountOps
		accountPerformanceSvc,
		nil, // openAIRelogin
		nil, // accountTokenGuardV2
		nil, // backupSvc
		nil, // paymentOrderExpiry
		nil, // channelMonitorRunner
		nil, // channelMonitorV2Aggregator
		nil, // channelMonitorV3Prober
		nil, // quotaFlusher
		nil, // upstreamBillingProbe
		nil, // ollamaCloudUsage
		nil, // opencodeGoUsage
		nil, // auditLog
		nil, // openAIAutoReset
		nil, // promptAudit
		nil, // pluginManager
		nil, // cyberModeration
	)

	require.NotPanics(t, func() {
		cleanup()
	})
}

func TestProvideCleanup_ReleasesOwnedConcurrencySlotsBeforeRedisClose(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	cfg := &config.Config{}
	cfg.Gateway.ConcurrencySlotTTLMinutes = 30
	concurrencyCache, err := repository.ProvideConcurrencyCache(rdb, cfg, nil)
	require.NoError(t, err)
	concurrencySvc := service.NewConcurrencyService(concurrencyCache)

	ctx := context.Background()
	acct, err := concurrencySvc.AcquireAccountSlot(ctx, 101, 1)
	require.NoError(t, err)
	require.True(t, acct.Acquired)
	user, err := concurrencySvc.AcquireUserSlot(ctx, 202, 1)
	require.NoError(t, err)
	require.True(t, user.Acquired)
	keyReqID, _, _ := concurrencySvc.TrackAPIKeySlotOwned(ctx, 303)
	require.NotEmpty(t, keyReqID)

	// Seed a peer slot on the same account that cleanup must never remove.
	require.NoError(t, rdb.ZAdd(ctx, "concurrency:account:101", redis.Z{Score: float64(time.Now().Unix()), Member: "peer-slot"}).Err())

	oauthSvc := service.NewOAuthService(nil, nil)
	openAIOAuthSvc := service.NewOpenAIOAuthService(nil, nil)
	geminiOAuthSvc := service.NewGeminiOAuthService(nil, nil, nil, nil, cfg)
	antigravityOAuthSvc := service.NewAntigravityOAuthService(nil)
	tokenRefreshSvc := service.NewTokenRefreshService(nil, oauthSvc, openAIOAuthSvc, geminiOAuthSvc, antigravityOAuthSvc, nil, nil, cfg, nil)

	cleanup := provideCleanup(
		nil,
		nil,
		nil,
		cfg,
		nil,
		nil,
		rdb,
		&service.OpsMetricsCollector{},
		&service.OpsAggregationService{},
		&service.OpsAlertEvaluatorService{},
		&service.OpsCleanupService{},
		&service.OpsScheduledReportService{},
		service.NewOpsSystemLogSink(nil),
		nil,
		nil,
		nil,
		concurrencySvc,
		nil,
		service.NewSchedulerSnapshotService(nil, nil, nil, nil, cfg),
		tokenRefreshSvc,
		service.NewAccountExpiryService(nil, time.Second),
		nil,
		service.NewOpenAICodexVersionSyncService(nil, nil, nil, time.Second),
		service.NewClaudeCodeVersionSyncService(nil, nil, nil, time.Second),
		service.NewProxyExpiryService(nil, time.Second),
		service.NewSubscriptionExpiryService(nil, time.Second),
		nil,
		nil,
		&service.UsageCleanupService{},
		service.NewIdempotencyCleanupService(nil, cfg),
		service.NewGeminiCachedContentService(nil, nil, cfg),
		&service.BatchImageCleanupService{},
		nil,
		service.NewPricingService(cfg, nil),
		service.NewEmailQueueService(nil, 1),
		service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil),
		&service.UsageRecordWorkerPool{},
		nil,
		&service.SubscriptionService{},
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil,
		nil,
		nil,
		nil,
		nil,
		service.NewAccountPerformanceService(nil),
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	cleanup()

	// Verify with a fresh client because cleanup closed rdb after releasing slots.
	verifyRDB := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer func() { _ = verifyRDB.Close() }()

	acctMembers, err := verifyRDB.ZRange(ctx, "concurrency:account:101", 0, -1).Result()
	require.NoError(t, err)
	require.Equal(t, []string{"peer-slot"}, acctMembers)

	userMembers, err := verifyRDB.ZRange(ctx, "concurrency:user:202", 0, -1).Result()
	require.NoError(t, err)
	require.Empty(t, userMembers)

	keyMembers, err := verifyRDB.ZRange(ctx, "concurrency:api_key:303", 0, -1).Result()
	require.NoError(t, err)
	require.Empty(t, keyMembers)
}
