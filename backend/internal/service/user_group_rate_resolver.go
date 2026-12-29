package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	gocache "github.com/patrickmn/go-cache"
	"golang.org/x/sync/singleflight"
)

type cachedUserGroupRate struct {
	override *float64
}

type userGroupRateResolver struct {
	repo         UserGroupRateRepository
	cache        *gocache.Cache
	cacheTTL     time.Duration
	sf           *singleflight.Group
	logComponent string
}

func newUserGroupRateResolver(repo UserGroupRateRepository, cache *gocache.Cache, cacheTTL time.Duration, sf *singleflight.Group, logComponent string) *userGroupRateResolver {
	if cacheTTL <= 0 {
		cacheTTL = defaultUserGroupRateCacheTTL
	}
	if cache == nil {
		cache = gocache.New(cacheTTL, time.Minute)
	}
	if logComponent == "" {
		logComponent = "service.gateway"
	}
	if sf == nil {
		sf = &singleflight.Group{}
	}

	return &userGroupRateResolver{
		repo:         repo,
		cache:        cache,
		cacheTTL:     cacheTTL,
		sf:           sf,
		logComponent: logComponent,
	}
}

func applyResolvedOverride(override *float64, groupDefaultMultiplier float64, discountActive bool) float64 {
	if override == nil {
		return groupDefaultMultiplier
	}
	if discountActive && groupDefaultMultiplier < *override {
		return groupDefaultMultiplier
	}
	return *override
}

// lookupOverride 查询并缓存用户在指定分组的专属倍率（nil 表示未配置专属倍率，不把分组默认倍率固化进缓存，
// 确保分组限时打折生效/到期切换在毫秒级反映到无专属倍率用户）。
// 同时兼容单测直接往 gocache 预置 float64 的场景。
func (r *userGroupRateResolver) lookupOverride(ctx context.Context, userID, groupID int64) (*float64, bool) {
	if r == nil || userID <= 0 || groupID <= 0 {
		return nil, false
	}

	key := fmt.Sprintf("%d:%d", userID, groupID)
	if r.cache != nil {
		if cached, ok := r.cache.Get(key); ok {
			switch entry := cached.(type) {
			case cachedUserGroupRate:
				userGroupRateCacheHitTotal.Add(1)
				return entry.override, true
			case float64:
				userGroupRateCacheHitTotal.Add(1)
				v := entry
				return &v, true
			}
		}
	}
	if r.repo == nil {
		return nil, false
	}
	userGroupRateCacheMissTotal.Add(1)

	value, err, shared := r.sf.Do(key, func() (any, error) {
		if r.cache != nil {
			if cached, ok := r.cache.Get(key); ok {
				switch entry := cached.(type) {
				case cachedUserGroupRate:
					userGroupRateCacheHitTotal.Add(1)
					return entry, nil
				case float64:
					userGroupRateCacheHitTotal.Add(1)
					v := entry
					return cachedUserGroupRate{override: &v}, nil
				}
			}
		}

		userGroupRateCacheLoadTotal.Add(1)
		userRate, repoErr := r.repo.GetByUserAndGroup(ctx, userID, groupID)
		if repoErr != nil {
			return nil, repoErr
		}
		var cloned *float64
		if userRate != nil {
			v := *userRate
			cloned = &v
		}
		entry := cachedUserGroupRate{override: cloned}
		if r.cache != nil {
			r.cache.Set(key, entry, r.cacheTTL)
		}
		return entry, nil
	})
	if shared {
		userGroupRateCacheSFSharedTotal.Add(1)
	}
	if err != nil {
		userGroupRateCacheFallbackTotal.Add(1)
		logger.LegacyPrintf(r.logComponent, "get user group rate failed, fallback to group default: user=%d group=%d err=%v", userID, groupID, err)
		return nil, false
	}

	entry, ok := value.(cachedUserGroupRate)
	if !ok {
		userGroupRateCacheFallbackTotal.Add(1)
		return nil, false
	}
	return entry.override, true
}

func (r *userGroupRateResolver) Resolve(ctx context.Context, userID, groupID int64, groupDefaultMultiplier float64) float64 {
	override, ok := r.lookupOverride(ctx, userID, groupID)
	if !ok {
		return groupDefaultMultiplier
	}
	return applyResolvedOverride(override, groupDefaultMultiplier, false)
}

func (r *userGroupRateResolver) ResolveForGroup(ctx context.Context, userID int64, group *Group, at time.Time) float64 {
	if group == nil {
		return 1.0
	}
	effectiveDefault := group.EffectiveRateMultiplierAt(at)
	discountActive := group.IsDiscountActiveAt(at)
	override, ok := r.lookupOverride(ctx, userID, group.ID)
	if !ok {
		return effectiveDefault
	}
	return applyResolvedOverride(override, effectiveDefault, discountActive)
}
