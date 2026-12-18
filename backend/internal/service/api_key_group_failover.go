package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	groupFailoverBaseCooldown    = 60 * time.Second
	groupFailoverMaxCooldown     = 5 * time.Minute
	groupFailoverProbeLease      = 15 * time.Second
	groupFailoverEntryIdleExpiry = 15 * time.Minute
	groupFailoverMaxEntries      = 8192
)

type groupFailoverStateKey struct{}

// GroupFailoverState coordinates per-request cross-group failover between the
// outer HTTP failover handler, API key authentication middleware, and
// SelectRequestGroup without mutating shared auth cache snapshots.
type GroupFailoverState struct {
	ExcludedGroupIDs map[int64]struct{}
	Body             []byte
	SelectedGroupID  int64
	SelectedModel    string
	HasMoreGroups    bool
	Armed            bool
	RetryableFailure bool
	usageRecorded    atomic.Bool
}

// WithGroupFailoverState attaches request-scoped cross-group failover state.
func WithGroupFailoverState(ctx context.Context, state *GroupFailoverState) context.Context {
	if ctx == nil || state == nil {
		return ctx
	}
	return context.WithValue(ctx, groupFailoverStateKey{}, state)
}

// GroupFailoverStateFromContext returns the active cross-group failover state, if any.
func GroupFailoverStateFromContext(ctx context.Context) *GroupFailoverState {
	if ctx == nil {
		return nil
	}
	state, _ := ctx.Value(groupFailoverStateKey{}).(*GroupFailoverState)
	return state
}

// MarkGroupFailoverUsageRecorded prevents any further cross-group replay once
// partial or complete usage billing has been initiated for the current attempt.
func MarkGroupFailoverUsageRecorded(ctx context.Context) {
	if state := GroupFailoverStateFromContext(ctx); state != nil {
		state.usageRecorded.Store(true)
	}
}

func (s *GroupFailoverState) UsageRecorded() bool {
	return s != nil && s.usageRecorded.Load()
}

func (s *GroupFailoverState) ShouldBufferError() bool {
	return s != nil && s.Armed && s.HasMoreGroups && !s.usageRecorded.Load()
}

func (s *GroupFailoverState) IsExcluded(groupID int64) bool {
	if s == nil || len(s.ExcludedGroupIDs) == 0 {
		return false
	}
	_, ok := s.ExcludedGroupIDs[groupID]
	return ok
}

func (s *GroupFailoverState) Exclude(groupID int64) {
	if s == nil || groupID <= 0 {
		return
	}
	if s.ExcludedGroupIDs == nil {
		s.ExcludedGroupIDs = make(map[int64]struct{})
	}
	s.ExcludedGroupIDs[groupID] = struct{}{}
}

func (s *GroupFailoverState) ResetAttempt() {
	if s == nil {
		return
	}
	s.SelectedGroupID = 0
	s.SelectedModel = ""
	s.HasMoreGroups = false
	s.Armed = false
	s.RetryableFailure = false
}

func isAPIKeyGroupExcluded(ctx context.Context, groupID int64) bool {
	if state := GroupFailoverStateFromContext(ctx); state != nil && state.IsExcluded(groupID) {
		return true
	}
	return false
}

type groupHealthKey struct {
	groupID int64
	model   string
}

type groupHealthEntry struct {
	consecutiveFailures int
	cooldownUntil       time.Time
	probeLeaseUntil     time.Time
	probeToken          uint64
	updatedAt           time.Time
}

// APIKeyGroupHealth tracks short-window group failures per (group, model) with
// exponential backoff cooldown and single-flight half-open recovery probes.
type APIKeyGroupHealth struct {
	mu           sync.Mutex
	entries      map[groupHealthKey]*groupHealthEntry
	nextToken    uint64
	now          func() time.Time
	baseCooldown time.Duration
	maxCooldown  time.Duration
	probeLease   time.Duration
}

func NewAPIKeyGroupHealth() *APIKeyGroupHealth {
	return &APIKeyGroupHealth{
		entries:      make(map[groupHealthKey]*groupHealthEntry),
		now:          time.Now,
		baseCooldown: groupFailoverBaseCooldown,
		maxCooldown:  groupFailoverMaxCooldown,
		probeLease:   groupFailoverProbeLease,
	}
}

func (h *APIKeyGroupHealth) clock() time.Time {
	if h != nil && h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *APIKeyGroupHealth) key(groupID int64, model string) groupHealthKey {
	return groupHealthKey{groupID: groupID, model: normalizeRouteModel(model)}
}

// TryUse reports whether (groupID, model) is currently in cooldown. When a
// cooldown has expired, exactly one caller claims a short half-open probe lease
// (cooling=false, probeToken>0) while concurrent callers keep routing to backup
// groups until the probe resolves.
func (h *APIKeyGroupHealth) TryUse(groupID int64, model string) (cooling bool, probeToken uint64) {
	if h == nil || groupID <= 0 {
		return false, 0
	}
	now := h.clock()
	k := h.key(groupID, model)

	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.entries[k]
	if !ok || entry == nil || entry.cooldownUntil.IsZero() {
		return false, 0
	}
	if now.Before(entry.cooldownUntil) {
		return true, 0
	}
	if !entry.probeLeaseUntil.IsZero() && now.Before(entry.probeLeaseUntil) {
		return true, 0
	}
	lease := h.probeLease
	if lease <= 0 {
		lease = groupFailoverProbeLease
	}
	h.nextToken++
	token := h.nextToken
	entry.probeLeaseUntil = now.Add(lease)
	entry.probeToken = token
	entry.updatedAt = now
	return false, token
}

// ReleaseProbe clears an unused half-open probe lease only when the caller
// still owns the matching lease token, preventing a slow timed-out probe from
// clearing a successor's active lease.
func (h *APIKeyGroupHealth) ReleaseProbe(groupID int64, model string, token uint64) {
	if h == nil || groupID <= 0 || token == 0 {
		return
	}
	k := h.key(groupID, model)
	h.mu.Lock()
	if entry, ok := h.entries[k]; ok && entry != nil && entry.probeToken == token {
		entry.probeLeaseUntil = time.Time{}
		entry.probeToken = 0
	}
	h.mu.Unlock()
}

// RecordFailure records an exhausted group failure and places (groupID, model)
// into exponential cooldown (60s -> 120s -> 240s -> capped at 5m).
func (h *APIKeyGroupHealth) RecordFailure(groupID int64, model string) {
	if h == nil || groupID <= 0 {
		return
	}
	now := h.clock()
	k := h.key(groupID, model)
	base := h.baseCooldown
	if base <= 0 {
		base = groupFailoverBaseCooldown
	}
	maxCD := h.maxCooldown
	if maxCD <= 0 {
		maxCD = groupFailoverMaxCooldown
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.entries == nil {
		h.entries = make(map[groupHealthKey]*groupHealthEntry)
	}
	entry, ok := h.entries[k]
	if !ok || entry == nil {
		if len(h.entries) >= groupFailoverMaxEntries {
			h.pruneLocked(now)
		}
		entry = &groupHealthEntry{}
		h.entries[k] = entry
	}
	entry.consecutiveFailures++
	cooldown := base
	for i := 1; i < entry.consecutiveFailures && cooldown < maxCD; i++ {
		cooldown *= 2
		if cooldown > maxCD {
			cooldown = maxCD
			break
		}
	}
	entry.cooldownUntil = now.Add(cooldown)
	entry.probeLeaseUntil = time.Time{}
	entry.probeToken = 0
	entry.updatedAt = now
}

// RecordSuccess clears cooldown and failure state so subsequent requests
// immediately resume sending traffic to this group in configured order.
func (h *APIKeyGroupHealth) RecordSuccess(groupID int64, model string) {
	if h == nil || groupID <= 0 {
		return
	}
	k := h.key(groupID, model)
	h.mu.Lock()
	delete(h.entries, k)
	h.mu.Unlock()
}

// IsCooling reports whether (groupID, model) is currently inside its cooldown
// or has an active probe in flight without modifying state.
func (h *APIKeyGroupHealth) IsCooling(groupID int64, model string) bool {
	if h == nil || groupID <= 0 {
		return false
	}
	now := h.clock()
	k := h.key(groupID, model)
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.entries[k]
	if !ok || entry == nil || entry.cooldownUntil.IsZero() {
		return false
	}
	if now.Before(entry.cooldownUntil) {
		return true
	}
	return !entry.probeLeaseUntil.IsZero() && now.Before(entry.probeLeaseUntil)
}

func (h *APIKeyGroupHealth) pruneLocked(now time.Time) {
	for k, e := range h.entries {
		if e == nil || (now.After(e.cooldownUntil) && now.Sub(e.updatedAt) > groupFailoverEntryIdleExpiry) {
			delete(h.entries, k)
		}
	}
	if len(h.entries) < groupFailoverMaxEntries {
		return
	}
	var oldestKey groupHealthKey
	var oldestTime time.Time
	first := true
	for k, e := range h.entries {
		if first || e.updatedAt.Before(oldestTime) {
			oldestKey = k
			oldestTime = e.updatedAt
			first = false
		}
	}
	if !first {
		delete(h.entries, oldestKey)
	}
}

func (s *APIKeyService) groupHealthTracker() *APIKeyGroupHealth {
	if s == nil {
		return nil
	}
	s.groupHealthOnce.Do(func() {
		if s.groupHealth == nil {
			s.groupHealth = NewAPIKeyGroupHealth()
		}
	})
	return s.groupHealth
}

// RecordAPIKeyGroupFailure records a group-level failure so subsequent requests
// skip the unhealthy group in favor of the next configured group until cooldown
// expires and auto-recovery probes succeed.
func (s *APIKeyService) RecordAPIKeyGroupFailure(groupID int64, model string) {
	if h := s.groupHealthTracker(); h != nil {
		h.RecordFailure(groupID, model)
	}
}

// RecordAPIKeyGroupSuccess clears any active cooldown for (groupID, model).
func (s *APIKeyService) RecordAPIKeyGroupSuccess(groupID int64, model string) {
	if h := s.groupHealthTracker(); h != nil {
		h.RecordSuccess(groupID, model)
	}
}
