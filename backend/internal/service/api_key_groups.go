package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"sort"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const maxAPIKeyGroups = 20

// APIKeyGroupAvailability describes a snapshot, not a reservation. The selected
// group's normal admission and account scheduler still own the final checks.
type APIKeyGroupAvailability struct {
	Available bool
	Busy      bool
	Load      float64
}

type APIKeyGroupRouter interface {
	ProbeAPIKeyGroup(context.Context, *Group, string, string) (APIKeyGroupAvailability, error)
}

// SetGroupRouter is called once during gateway route registration.
func (s *APIKeyService) SetGroupRouter(router APIKeyGroupRouter) { s.groupRouter = router }

func (k *APIKey) ConfiguredGroupIDs() []int64 {
	if k == nil {
		return nil
	}
	if len(k.GroupIDs) > 0 {
		return append([]int64(nil), k.GroupIDs...)
	}
	if k.GroupID != nil {
		return []int64{*k.GroupID}
	}
	return []int64{}
}

func normalizeAPIKeyGroupIDs(primary *int64, ids []int64) ([]int64, error) {
	if len(ids) > maxAPIKeyGroups {
		return nil, infraerrors.BadRequest("INVALID_API_KEY_GROUPS", "At most 20 groups may be selected")
	}
	if len(ids) == 0 && primary != nil {
		ids = []int64{*primary}
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			return nil, infraerrors.BadRequest("INVALID_API_KEY_GROUPS", "Group IDs must be positive and unique")
		}
		seen[id] = true
	}
	if primary != nil && len(ids) > 0 && ids[0] != *primary {
		return nil, infraerrors.BadRequest("INVALID_API_KEY_GROUPS", "group_id must match the first group_ids entry")
	}
	return append([]int64(nil), ids...), nil
}

func (s *APIKeyService) validateAPIKeyGroups(ctx context.Context, user *User, ids []int64) error {
	for _, id := range ids {
		group, err := s.groupRepo.GetByID(ctx, id)
		if err != nil {
			return fmt.Errorf("get group: %w", err)
		}
		if (len(ids) > 1 && !group.IsActive()) || !s.canUserBindGroup(ctx, user, group) {
			return ErrGroupNotAllowed
		}
	}
	return nil
}

// PinAPIKeyGroup preserves a request's chosen billing identity across queue/WS
// revalidation. Never reselect underneath a request that already reserved funds.
func (s *APIKeyService) PinAPIKeyGroup(ctx context.Context, key *APIKey, id int64) (*APIKey, error) {
	// Read policy once for this pin operation, before changing GroupID to the
	// selected request group. A second projection could mistake an extra for
	// the primary if the switch changed between these reads.
	enabled := true
	if s.localAuth == nil {
		var err error
		enabled, err = s.multiGroupEnabled(ctx)
		if err != nil {
			return nil, err
		}
	}
	if !enabled {
		var err error
		key, err = primaryGroupOnly(key)
		if err != nil {
			return nil, err
		}
	}
	bound := false
	for _, candidate := range key.ConfiguredGroupIDs() {
		if candidate == id {
			bound = true
			break
		}
	}
	if !bound {
		return nil, infraerrors.ServiceUnavailable("API_KEY_GROUP_CHANGED", "API key groups changed; please retry")
	}
	group, err := s.groupRepo.GetByIDLite(ctx, id)
	if err != nil {
		return nil, err
	}
	if key.User == nil || !group.IsActive() || !s.canUserBindGroup(ctx, key.User, group) {
		return nil, ErrGroupNotAllowed
	}
	selected, err := s.apiKeyWithGroup(ctx, key, group)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return primaryGroupOnly(selected)
	}
	return selected, nil
}

func (s *APIKeyService) apiKeyWithGroup(ctx context.Context, key *APIKey, group *Group) (*APIKey, error) {
	copyKey := *key
	copyKey.ModelMapping = maps.Clone(key.ModelMapping)
	copyKey.DeniedModels = append([]string(nil), key.DeniedModels...)
	copyUser := *key.User
	copyKey.User = &copyUser
	id := group.ID
	copyKey.GroupID, copyKey.Group = &id, group
	copyUser.UserGroupRPMOverride = nil
	copyUser.UserGroupDeniedModels = nil
	if s.userGroupRateRepo != nil {
		var err error
		copyUser.UserGroupRPMOverride, err = s.userGroupRateRepo.GetRPMOverrideByUserAndGroup(ctx, key.UserID, id)
		if err != nil {
			return nil, err
		}
		if err := s.loadUserGroupDeniedModels(ctx, &copyKey); err != nil {
			return nil, err
		}
	}
	return &copyKey, nil
}

// BillingGroups exposes only groups bound to this key and still permitted for
// its owner. Inactive groups remain visible with their status in the declaration.
func (s *APIKeyService) BillingGroups(ctx context.Context, key *APIKey) ([]*APIKey, error) {
	var policyErr error
	key, policyErr = s.applyGroupPolicy(ctx, key)
	if policyErr != nil {
		return nil, policyErr
	}
	var out []*APIKey
	for _, id := range key.ConfiguredGroupIDs() {
		group, err := s.groupRepo.GetByIDLite(ctx, id)
		if errors.Is(err, ErrGroupNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !s.canUserBindGroup(ctx, key.User, group) {
			continue
		}
		copyKey := *key
		copyKey.ModelMapping = maps.Clone(key.ModelMapping)
		copyKey.GroupID, copyKey.Group = &group.ID, group
		out = append(out, &copyKey)
	}
	return out, nil
}

type apiKeyGroupCandidate struct {
	key          *APIKey
	rate         float64
	availability APIKeyGroupAvailability
}

// ModelListingGroups checks only read entitlements. It never selects a billing
// group, probes capacity, loads prices, or recovers credit. Each candidate owns
// its User snapshot so per-group restrictions cannot contaminate auth caches.
func (s *APIKeyService) ModelListingGroups(ctx context.Context, key *APIKey, accepts func(*APIKey) bool) ([]*APIKey, error) {
	var policyErr error
	key, policyErr = s.applyGroupPolicy(ctx, key)
	if policyErr != nil {
		return nil, policyErr
	}
	if key == nil || key.User == nil || s.groupRepo == nil || s.userGroupRateRepo == nil || s.localAuth != nil {
		return nil, infraerrors.ServiceUnavailable("MODEL_LISTING_UNAVAILABLE", "Model listing authorization is unavailable")
	}
	var out []*APIKey
	for _, id := range key.ConfiguredGroupIDs() {
		group, err := s.groupRepo.GetByIDLite(ctx, id)
		if errors.Is(err, ErrGroupNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if group == nil || !group.IsActive() {
			continue
		}
		if group.IsSubscriptionType() {
			if s.userSubRepo == nil {
				return nil, infraerrors.ServiceUnavailable("MODEL_LISTING_UNAVAILABLE", "Subscription authorization is unavailable")
			}
			sub, err := s.userSubRepo.GetActiveByUserIDAndGroupID(ctx, key.UserID, id)
			if errors.Is(err, ErrSubscriptionNotFound) || errors.Is(err, ErrSubscriptionExpired) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if sub == nil || !sub.IsActive() {
				continue
			}
		} else if key.User.SubsiteID != nil {
			if !s.IsSubsiteGroupAllowed(ctx, key.User, id) {
				continue
			}
		} else if !key.User.CanBindGroup(id, group.IsExclusive) {
			continue
		}
		candidate, err := s.apiKeyWithGroup(ctx, key, group)
		if err != nil {
			return nil, err
		}
		if accepts == nil || accepts(candidate) {
			out = append(out, candidate)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group.ID < out[j].Group.ID })
	if len(out) == 0 {
		return nil, infraerrors.Forbidden("NO_ELIGIBLE_API_KEY_GROUP", "No selected group permits model listing")
	}
	return out, nil
}

// SelectRequestGroup selects an eligible group strictly in the API key's
// configured order (primary -> additional groups), skipping groups that are
// excluded for the current request, unavailable, busy (when a later healthy
// group is idle), or currently in failure cooldown. If all eligible groups are
// in cooldown, it falls back to trying them in configured order rather than
// failing closed.
func (s *APIKeyService) SelectRequestGroup(ctx context.Context, key *APIKey, models []string, kind string, subscriptions *SubscriptionService, accepts func(*APIKey) bool, checkBilling bool) (*APIKey, error) {
	var policyErr error
	key, policyErr = s.applyGroupPolicy(ctx, key)
	if policyErr != nil {
		return nil, policyErr
	}
	if key == nil || len(key.ConfiguredGroupIDs()) < 2 {
		return key, nil
	}
	if s.groupRouter == nil || s.localAuth != nil {
		return nil, infraerrors.ServiceUnavailable("MULTI_GROUP_ROUTING_UNAVAILABLE", "Multi-group routing is unavailable on this gateway")
	}
	// Capacity probes run before admission installs the request constraints.
	ctx = WithAPIKeyGroupConstraint(ctx, key)
	var candidates []apiKeyGroupCandidate
	now := time.Now()
	var lastErr error
	for _, id := range key.ConfiguredGroupIDs() {
		if isAPIKeyGroupExcluded(ctx, id) {
			continue
		}
		group, err := s.groupRepo.GetByIDLite(ctx, id)
		if err != nil {
			if !errors.Is(err, ErrGroupNotFound) {
				return nil, err
			}
			continue
		}
		if !group.IsActive() {
			continue
		}
		if group.IsSubscriptionType() {
			if s.userSubRepo == nil {
				continue
			}
			sub, subErr := s.userSubRepo.GetActiveByUserIDAndGroupID(ctx, key.UserID, id)
			if subErr != nil {
				if !errors.Is(subErr, ErrSubscriptionNotFound) && !errors.Is(subErr, ErrSubscriptionExpired) {
					return nil, subErr
				}
				continue
			}
			if checkBilling && subscriptions != nil {
				// Validation adjusts expired windows in memory; normal auth performs
				// authoritative maintenance after the group is selected.
				copySub := *sub
				if _, subErr := subscriptions.ValidateAndCheckLimits(&copySub, group); subErr != nil {
					lastErr = subErr
					continue
				}
			}
		} else if key.User.SubsiteID != nil {
			if !s.IsSubsiteGroupAllowed(ctx, key.User, id) {
				continue
			}
		} else {
			if !key.User.CanBindGroup(id, group.IsExclusive) {
				continue
			}
		}
		candidate, err := s.apiKeyWithGroup(ctx, key, group)
		if err != nil {
			return nil, err
		}
		permitted := true
		for _, model := range models {
			if group.ModelAllowlistEnabled() && !group.ModelAllowlist.Allows(model) {
				permitted = false
				break
			}
		}
		if !permitted || FirstUserGroupDeniedModel(candidate.DeniedModelsInGroup(), models) != "" || (accepts != nil && !accepts(candidate)) {
			continue
		}
		var userRate *float64
		if s.userGroupRateRepo != nil {
			var err error
			userRate, err = s.userGroupRateRepo.GetByUserAndGroup(ctx, key.UserID, id)
			if err != nil {
				return nil, err
			}
		}
		agentTerms, termsErr := s.CaptureAgentBillingTerms(ctx, key.UserID, id)
		if termsErr != nil {
			return nil, termsErr
		}
		var rate float64
		if agentTerms != nil {
			// 子站/代理计费分组统一屏蔽主站限时打折，按实际冻结口径（含 sell_multiplier）参与选组排序。
			rate = agentTerms.CustomerRateMultiplier * agentTerms.SellMultiplier
		} else if (key.User != nil && key.User.SubsiteID != nil) || SubsiteIDFromContext(ctx) != nil {
			groupNoDiscount := group.WithoutTimedDiscount()
			rate = groupNoDiscount.ResolveCustomerRateMultiplier(userRate, now)
		} else {
			rate = group.ResolveCustomerRateMultiplier(userRate, now)
		}
		switch kind {
		case DeepseekToolsGroupKind:
			// Standalone tools settle against the base multiplier, without a peak factor.
		case "image":
			rate = resolveImageRateMultiplier(candidate, rate)
		case "video":
			rate = resolveVideoRateMultiplier(candidate, rate)
		default:
			rate *= group.PeakMultiplierAt(now)
		}
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
			continue
		}
		candidates = append(candidates, apiKeyGroupCandidate{key: candidate, rate: rate})
	}
	if len(candidates) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, infraerrors.Forbidden("NO_ELIGIBLE_API_KEY_GROUP", "No selected group permits this request or has usable billing entitlement")
	}
	if state := GroupFailoverStateFromContext(ctx); state != nil {
		state.HasMoreGroups = len(candidates) > 1
	}
	if selected, handled, err := s.qualityRouteGroup(ctx, key, candidates, models, kind); handled {
		if selected != nil || err != nil {
			return selected, err
		}
		return nil, infraerrors.ServiceUnavailable("NO_AVAILABLE_API_KEY_GROUP", "No selected group currently has accounts available for this model")
	}
	model := ""
	if len(models) > 0 {
		model = models[0]
	}
	health := s.groupHealthTracker()
	type probeClaim struct {
		groupID int64
		token   uint64
	}
	var probeClaims []probeClaim
	releaseUnusedProbes := func(chosenID int64) {
		for _, claim := range probeClaims {
			if claim.groupID != chosenID {
				health.ReleaseProbe(claim.groupID, model, claim.token)
			}
		}
	}
	var bestHealthyBusy *apiKeyGroupCandidate
	var coolingCandidates []apiKeyGroupCandidate
	for i := range candidates {
		candidate := candidates[i]
		groupID := candidate.key.Group.ID
		cooling, probeToken := health.TryUse(groupID, model)
		if cooling {
			coolingCandidates = append(coolingCandidates, candidate)
			continue
		}
		if probeToken > 0 {
			probeClaims = append(probeClaims, probeClaim{groupID: groupID, token: probeToken})
		}
		availability, err := s.groupRouter.ProbeAPIKeyGroup(ctx, candidate.key.Group, model, kind)
		if err != nil {
			lastErr = err
			if probeToken > 0 {
				if ctx.Err() != nil {
					health.ReleaseProbe(groupID, model, probeToken)
				} else {
					health.RecordFailure(groupID, model)
				}
			}
			continue
		}
		if !availability.Available {
			if probeToken > 0 {
				health.RecordFailure(groupID, model)
			}
			continue
		}
		candidate.availability = availability
		if !availability.Busy {
			releaseUnusedProbes(groupID)
			return candidate.key, nil
		}
		if bestHealthyBusy == nil {
			cCopy := candidate
			bestHealthyBusy = &cCopy
		}
	}
	if bestHealthyBusy != nil {
		releaseUnusedProbes(bestHealthyBusy.key.Group.ID)
		return bestHealthyBusy.key, nil
	}
	// All non-cooling groups were unavailable: fall back to cooling groups in
	// configured order so we never fail closed when every group recently errored.
	var bestCoolingBusy *apiKeyGroupCandidate
	for i := range coolingCandidates {
		candidate := coolingCandidates[i]
		availability, err := s.groupRouter.ProbeAPIKeyGroup(ctx, candidate.key.Group, model, kind)
		if err != nil {
			lastErr = err
			continue
		}
		if !availability.Available {
			continue
		}
		candidate.availability = availability
		if !availability.Busy {
			releaseUnusedProbes(0)
			return candidate.key, nil
		}
		if bestCoolingBusy == nil {
			cCopy := candidate
			bestCoolingBusy = &cCopy
		}
	}
	if bestCoolingBusy != nil {
		releaseUnusedProbes(0)
		return bestCoolingBusy.key, nil
	}
	releaseUnusedProbes(0)
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, infraerrors.ServiceUnavailable("NO_AVAILABLE_API_KEY_GROUP", "No selected group currently has accounts available for this model")
}
