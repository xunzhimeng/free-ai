package service

import "context"

// The main site's public groups do not implicitly become a subsite's catalog.
func (s *APIKeyService) subsiteGroupsForUser(ctx context.Context, user *User) (map[int64]SubsiteGroup, error) {
	if user == nil || user.SubsiteID == nil {
		return nil, nil
	}
	if s.subsites == nil {
		return nil, ErrServiceUnavailable
	}
	if err := CheckSubsiteUser(ctx, user); err != nil {
		return nil, err
	}
	return s.GetSubsiteCatalog(ctx, *user.SubsiteID)
}

// GetSubsiteCatalog returns enabled groups bound to an active subsite.
// When called inside an HTTP request already resolved by SubsiteTenant middleware,
// it reuses the tenant in ctx and the service's TTL group cache to avoid DB hits.
func (s *APIKeyService) GetSubsiteCatalog(ctx context.Context, subsiteID int64) (map[int64]SubsiteGroup, error) {
	if s == nil || s.subsites == nil {
		return nil, ErrServiceUnavailable
	}
	enabled, err := s.subsites.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrSubsiteUnavailable
	}
	var site *Subsite
	var groups []SubsiteGroup
	if tenant, ok := SubsiteTenantFromContext(ctx); ok && tenant.ID == subsiteID {
		site = tenant
		if !site.IsActive() {
			return nil, ErrSubsiteUnavailable
		}
		groups, err = s.subsites.GroupsCached(ctx, site.ID)
	} else {
		site, err = s.subsites.repo.Get(ctx, subsiteID)
		if err != nil {
			return nil, err
		}
		if !site.IsActive() {
			return nil, ErrSubsiteUnavailable
		}
		groups, err = s.subsites.repo.Groups(ctx, site.ID)
	}
	if err != nil {
		return nil, err
	}
	out := make(map[int64]SubsiteGroup, len(groups))
	for _, group := range groups {
		if group.Enabled {
			out[group.GroupID] = group
		}
	}
	return out, nil
}

// IsSubsiteGroupAllowed verifies that a subsite user is permitted to use groupID
// under their subsite's active catalog.
func (s *APIKeyService) IsSubsiteGroupAllowed(ctx context.Context, user *User, groupID int64) bool {
	if s == nil || user == nil || user.SubsiteID == nil || groupID <= 0 {
		return false
	}
	groups, err := s.subsiteGroupsForUser(ctx, user)
	if err != nil {
		return false
	}
	_, ok := groups[groupID]
	return ok
}

// GetAllSubsiteGroupIDs returns the set of all group IDs bound to any subsite.
func (s *APIKeyService) GetAllSubsiteGroupIDs(ctx context.Context) (map[int64]bool, error) {
	if s == nil || s.subsites == nil {
		return nil, nil
	}
	return s.subsites.AllSubsiteGroupIDs(ctx)
}
