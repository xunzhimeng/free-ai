package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrSubsiteForbidden = infraerrors.Forbidden("SITE_ACCESS_DENIED", "This account or resource does not belong to this site")
var ErrSubsiteUnavailable = infraerrors.ServiceUnavailable("SITE_UNAVAILABLE", "This site is unavailable")

type Subsite struct {
	ID                 int64           `json:"id"`
	OwnerUserID        int64           `json:"owner_user_id"`
	Status             string          `json:"status"`
	SiteName           string          `json:"site_name"`
	SiteSubtitle       string          `json:"site_subtitle"`
	LogoURL            string          `json:"logo_url"`
	ContactURL         string          `json:"contact_url"`
	FooterText         string          `json:"footer_text"`
	PaymentEnabled     *bool           `json:"payment_enabled"`
	CustomMenusEnabled *bool           `json:"custom_menus_enabled"`
	CreatedAt          time.Time       `json:"created_at"`
	Domains            []SubsiteDomain `json:"domains,omitempty"`
	GroupCount         int             `json:"group_count,omitempty"`
	CustomerCount      int             `json:"customer_count,omitempty"`
}
type SubsiteTenant = Subsite

func (s *Subsite) IsActive() bool { return s != nil && s.Status == "active" }

// IsPaymentEnabled reports whether online payment/balance top-up (including card shop)
// is enabled for this subsite. Nil defaults to true for backward compatibility.
func (s *Subsite) IsPaymentEnabled() bool {
	return s == nil || s.PaymentEnabled == nil || *s.PaymentEnabled
}

// IsCustomMenusEnabled reports whether main-site custom menus are inherited by this
// subsite. Nil defaults to true for backward compatibility.
func (s *Subsite) IsCustomMenusEnabled() bool {
	return s == nil || s.CustomMenusEnabled == nil || *s.CustomMenusEnabled
}

func cloneSubsite(s *Subsite) *Subsite {
	if s == nil {
		return nil
	}
	cp := *s
	if s.PaymentEnabled != nil {
		v := *s.PaymentEnabled
		cp.PaymentEnabled = &v
	}
	if s.CustomMenusEnabled != nil {
		v := *s.CustomMenusEnabled
		cp.CustomMenusEnabled = &v
	}
	if len(s.Domains) > 0 {
		cp.Domains = append([]SubsiteDomain(nil), s.Domains...)
	}
	return &cp
}

type subsiteContextKey struct{}
type subsiteDiscountSuppressedContextKey struct{}
type mainSiteContextKey struct{}
type subsiteRequestOriginContextKey struct{}
type adminSubsiteScopeContextKey struct{}

const AdminSubsiteScopeHeader = "X-Admin-Subsite-Scope"

type AdminSubsiteScopeKind string

const (
	AdminSubsiteScopeAll     AdminSubsiteScopeKind = "all"
	AdminSubsiteScopeMain    AdminSubsiteScopeKind = "main"
	AdminSubsiteScopeSubsite AdminSubsiteScopeKind = "subsite"
)

// AdminSubsiteScope controls which tenant's data an administrator views in the
// admin console (all sites, main site only, or a specific subsite).
type AdminSubsiteScope struct {
	Kind      AdminSubsiteScopeKind
	SubsiteID int64
}

func (s AdminSubsiteScope) IsScoped() bool {
	return s.Kind == AdminSubsiteScopeMain || (s.Kind == AdminSubsiteScopeSubsite && s.SubsiteID > 0)
}

func (s AdminSubsiteScope) CacheKey() string {
	switch s.Kind {
	case AdminSubsiteScopeMain:
		return "main"
	case AdminSubsiteScopeSubsite:
		if s.SubsiteID > 0 {
			return fmt.Sprintf("subsite:%d", s.SubsiteID)
		}
	}
	return "all"
}

func ParseAdminSubsiteScope(raw string, tenant *Subsite) AdminSubsiteScope {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	switch trimmed {
	case "":
		if tenant != nil && tenant.ID > 0 {
			return AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: tenant.ID}
		}
		return AdminSubsiteScope{Kind: AdminSubsiteScopeAll}
	case string(AdminSubsiteScopeAll):
		return AdminSubsiteScope{Kind: AdminSubsiteScopeAll}
	case string(AdminSubsiteScopeMain):
		return AdminSubsiteScope{Kind: AdminSubsiteScopeMain}
	default:
		if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil && id > 0 {
			return AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: id}
		}
		if tenant != nil && tenant.ID > 0 {
			return AdminSubsiteScope{Kind: AdminSubsiteScopeSubsite, SubsiteID: tenant.ID}
		}
		return AdminSubsiteScope{Kind: AdminSubsiteScopeAll}
	}
}

func WithAdminSubsiteScope(ctx context.Context, scope AdminSubsiteScope) context.Context {
	return context.WithValue(ctx, adminSubsiteScopeContextKey{}, scope)
}

func AdminSubsiteScopeInContext(ctx context.Context) (AdminSubsiteScope, bool) {
	if ctx == nil {
		return AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, false
	}
	if s, ok := ctx.Value(adminSubsiteScopeContextKey{}).(AdminSubsiteScope); ok && s.Kind != "" {
		return s, true
	}
	return AdminSubsiteScope{Kind: AdminSubsiteScopeAll}, false
}

func AdminSubsiteScopeFromContext(ctx context.Context) AdminSubsiteScope {
	s, _ := AdminSubsiteScopeInContext(ctx)
	return s
}

func WithSubsiteTenant(ctx context.Context, site *Subsite) context.Context {
	return context.WithValue(ctx, subsiteContextKey{}, site)
}
func WithSubsiteRequestOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, subsiteRequestOriginContextKey{}, strings.TrimRight(strings.TrimSpace(origin), "/"))
}
func SubsiteRequestOriginFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(subsiteRequestOriginContextKey{}).(string)
	return v
}
func WithMainSiteTenant(ctx context.Context) context.Context {
	return context.WithValue(ctx, mainSiteContextKey{}, true)
}
func IsMainSiteRequest(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(mainSiteContextKey{}).(bool)
	return v
}
func SubsiteTenantFromContext(ctx context.Context) (*Subsite, bool) {
	if ctx == nil {
		return nil, false
	}
	s, ok := ctx.Value(subsiteContextKey{}).(*Subsite)
	return s, ok && s != nil
}
func SubsiteIDFromContext(ctx context.Context) *int64 {
	if s, ok := SubsiteTenantFromContext(ctx); ok {
		id := s.ID
		return &id
	}
	return nil
}

func withSubsiteDiscountSuppressed(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, subsiteDiscountSuppressedContextKey{}, true)
}

func isSubsiteTimedDiscountSuppressed(ctx context.Context, user *User, apiKey *APIKey) bool {
	if SubsiteIDFromContext(ctx) != nil {
		return true
	}
	if ctx != nil {
		if suppressed, _ := ctx.Value(subsiteDiscountSuppressedContextKey{}).(bool); suppressed {
			return true
		}
	}
	if user != nil && user.SubsiteID != nil {
		return true
	}
	if apiKey != nil && apiKey.User != nil && apiKey.User.SubsiteID != nil {
		return true
	}
	return false
}
func CheckSubsiteUser(ctx context.Context, u *User) error {
	if u == nil {
		return ErrSubsiteForbidden
	}
	s, ok := SubsiteTenantFromContext(ctx)
	if !ok {
		if IsMainSiteRequest(ctx) && u.SubsiteID != nil {
			return ErrSubsiteForbidden
		}
		return nil
	}
	// Platform super-admins (role=admin, subsite_id=NULL) may sign into any
	// subsite domain to view and manage that site directly.
	if u.IsAdmin() && u.SubsiteID == nil {
		return nil
	}
	if !s.IsActive() || u.SubsiteID == nil || *u.SubsiteID != s.ID {
		return ErrSubsiteForbidden
	}
	return nil
}

type SubsiteDomain struct {
	ID                int64  `json:"id"`
	SubsiteID         int64  `json:"subsite_id"`
	Domain            string `json:"domain"`
	VerificationToken string `json:"verification_token,omitempty"`
	Status            string `json:"status"`
}
type SubsiteGroup struct {
	GroupID            int64   `json:"group_id"`
	GroupName          string  `json:"group_name"`
	Enabled            bool    `json:"enabled"`
	DisplayName        string  `json:"display_name"`
	PurchaseMultiplier float64 `json:"purchase_multiplier"`
	SellMultiplier     float64 `json:"sell_multiplier"`
}
type SubsiteCustomer struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Status    string    `json:"status"`
	Balance   float64   `json:"balance"`
	CreatedAt time.Time `json:"created_at"`
}
type SubsiteRepository interface {
	Resolve(context.Context, string) (*Subsite, bool, error)
	Get(context.Context, int64) (*Subsite, error)
	List(context.Context, int64, bool) ([]Subsite, error)
	Create(context.Context, int64, string) (*Subsite, error)
	UpdateBrand(context.Context, int64, int64, Subsite) error
	SetStatus(context.Context, int64, string) error
	Domains(context.Context, int64) ([]SubsiteDomain, error)
	AddDomain(context.Context, int64, int64, string, string) (*SubsiteDomain, error)
	VerifyDomain(context.Context, int64, int64, int64, string) error
	RevokeDomain(context.Context, int64, int64, int64) error
	Groups(context.Context, int64) ([]SubsiteGroup, error)
	SetGroup(context.Context, int64, int64, bool, SubsiteGroup) error
	Customers(context.Context, int64, int, int) ([]SubsiteCustomer, error)
	SetCustomerStatus(context.Context, int64, int64, int64, string) error
}
type SubsiteAdminRepository interface {
	AdminCreate(context.Context, int64, Subsite) (*Subsite, error)
	AdminUpdateBrand(context.Context, int64, Subsite) error
	AdminAddDomain(context.Context, int64, string, string) (*SubsiteDomain, error)
	AdminDeleteDomain(context.Context, int64, int64) error
	AdminDeleteGroup(context.Context, int64, int64) error
	AdminSummary(context.Context, []int64) (map[int64][]SubsiteDomain, map[int64]int, map[int64]int, error)
}

type subsiteAllGroupIDsReader interface {
	AllGroupIDs(context.Context) ([]int64, error)
}

func (s *SubsiteService) AllSubsiteGroupIDs(ctx context.Context) (map[int64]bool, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	reader, ok := s.repo.(subsiteAllGroupIDsReader)
	if !ok {
		return nil, nil
	}
	ids, err := reader.AllGroupIDs(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

const (
	subsiteCacheTTL          = 15 * time.Second
	subsiteHostCacheMaxItems = 1024
)

type cachedSubsiteResolve struct {
	site      *Subsite
	known     bool
	err       error
	expiresAt time.Time
}

type cachedSubsiteItem struct {
	site      *Subsite
	expiresAt time.Time
}

type cachedSubsiteGroups struct {
	groups    []SubsiteGroup
	expiresAt time.Time
}

type SubsiteService struct {
	repo        SubsiteRepository
	settings    *SettingService
	dnsResolver SubsiteDNSResolver

	cacheMu     sync.RWMutex
	hostCache   map[string]cachedSubsiteResolve
	siteCache   map[int64]cachedSubsiteItem
	groupsCache map[int64]cachedSubsiteGroups
}

func NewSubsiteService(repo SubsiteRepository, settings *SettingService) *SubsiteService {
	return &SubsiteService{
		repo:        repo,
		settings:    settings,
		dnsResolver: NewDefaultSubsiteDNSResolver(),
		hostCache:   make(map[string]cachedSubsiteResolve),
		siteCache:   make(map[int64]cachedSubsiteItem),
		groupsCache: make(map[int64]cachedSubsiteGroups),
	}
}
func (s *SubsiteService) Repository() SubsiteRepository { return s.repo }
func (s *SubsiteService) InvalidateCache() {
	if s == nil {
		return
	}
	s.cacheMu.Lock()
	s.hostCache = make(map[string]cachedSubsiteResolve)
	s.siteCache = make(map[int64]cachedSubsiteItem)
	s.groupsCache = make(map[int64]cachedSubsiteGroups)
	s.cacheMu.Unlock()
}
func (s *SubsiteService) Enabled(ctx context.Context) (bool, error) {
	return s.settings.IsSubsitesEnabled(ctx)
}
func (s *SubsiteService) Resolve(ctx context.Context, host string) (*Subsite, bool, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" {
		return nil, false, nil
	}
	now := time.Now()
	s.cacheMu.RLock()
	entry, ok := s.hostCache[host]
	s.cacheMu.RUnlock()

	var site *Subsite
	var known bool
	var err error
	if ok && now.Before(entry.expiresAt) {
		site, known, err = entry.site, entry.known, entry.err
	} else {
		site, known, err = s.repo.Resolve(ctx, host)
		if err == nil || err == ErrSubsiteUnavailable {
			s.cacheMu.Lock()
			if len(s.hostCache) >= subsiteHostCacheMaxItems {
				s.hostCache = make(map[string]cachedSubsiteResolve)
			}
			copied := cloneSubsite(site)
			s.hostCache[host] = cachedSubsiteResolve{
				site:      copied,
				known:     known,
				err:       err,
				expiresAt: now.Add(subsiteCacheTTL),
			}
			s.cacheMu.Unlock()
		}
	}
	if err != nil || !known {
		return site, known, err
	}
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return nil, true, err
	}
	if !enabled || !site.IsActive() {
		return nil, true, ErrSubsiteUnavailable
	}
	return cloneSubsite(site), true, nil
}
func (s *SubsiteService) GetCached(ctx context.Context, id int64) (*Subsite, error) {
	now := time.Now()
	s.cacheMu.RLock()
	entry, ok := s.siteCache[id]
	s.cacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) && entry.site != nil {
		return cloneSubsite(entry.site), nil
	}
	site, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if site != nil {
		copied := cloneSubsite(site)
		s.cacheMu.Lock()
		s.siteCache[id] = cachedSubsiteItem{site: copied, expiresAt: now.Add(subsiteCacheTTL)}
		s.cacheMu.Unlock()
	}
	return site, nil
}
func (s *SubsiteService) GroupsCached(ctx context.Context, id int64) ([]SubsiteGroup, error) {
	now := time.Now()
	s.cacheMu.RLock()
	entry, ok := s.groupsCache[id]
	s.cacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		out := make([]SubsiteGroup, len(entry.groups))
		copy(out, entry.groups)
		return out, nil
	}
	groups, err := s.repo.Groups(ctx, id)
	if err != nil {
		return nil, err
	}
	cp := make([]SubsiteGroup, len(groups))
	copy(cp, groups)
	s.cacheMu.Lock()
	s.groupsCache[id] = cachedSubsiteGroups{groups: cp, expiresAt: now.Add(subsiteCacheTTL)}
	s.cacheMu.Unlock()
	return groups, nil
}
func (s *SubsiteService) AdminList(ctx context.Context) ([]Subsite, error) {
	sites, err := s.repo.List(ctx, 0, true)
	if err != nil || len(sites) == 0 {
		return sites, err
	}
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return sites, nil
	}
	ids := make([]int64, len(sites))
	for i := range sites {
		ids[i] = sites[i].ID
	}
	domains, groupCounts, customerCounts, err := adminRepo.AdminSummary(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range sites {
		sites[i].Domains = domains[sites[i].ID]
		sites[i].GroupCount = groupCounts[sites[i].ID]
		sites[i].CustomerCount = customerCounts[sites[i].ID]
	}
	return sites, nil
}
func (s *SubsiteService) AdminCreate(ctx context.Context, ownerUserID int64, brand Subsite) (*Subsite, error) {
	if err := ValidateAdminSubsiteBrand(brand); err != nil {
		return nil, err
	}
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	created, err := adminRepo.AdminCreate(ctx, ownerUserID, brand)
	if err != nil {
		return nil, err
	}
	s.InvalidateCache()
	return created, nil
}
func (s *SubsiteService) AdminUpdateBrand(ctx context.Context, id int64, brand Subsite) error {
	if err := ValidateAdminSubsiteBrand(brand); err != nil {
		return err
	}
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	if err := adminRepo.AdminUpdateBrand(ctx, id, brand); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}
func (s *SubsiteService) AdminSetStatus(ctx context.Context, id int64, status string) error {
	if err := s.repo.SetStatus(ctx, id, status); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}
func (s *SubsiteService) AdminAddDomain(ctx context.Context, id int64, raw string) (*SubsiteDomain, error) {
	d, err := NormalizeSubsiteDomain(raw)
	if err != nil {
		return nil, err
	}
	settings, err := s.settings.GetPublicSettings(ctx)
	if err != nil {
		return nil, err
	}
	if u, e := url.Parse(settings.APIBaseURL); e == nil && strings.EqualFold(u.Hostname(), d) {
		return nil, teamInvalidInput("main site domain is reserved")
	}
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return nil, ErrServiceUnavailable
	}
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return nil, err
	}
	dom, err := adminRepo.AdminAddDomain(ctx, id, d, hex.EncodeToString(b))
	if err != nil {
		return nil, err
	}
	s.InvalidateCache()
	return dom, nil
}
func (s *SubsiteService) AdminDeleteDomain(ctx context.Context, id, domainID int64) error {
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	if err := adminRepo.AdminDeleteDomain(ctx, id, domainID); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}
func (s *SubsiteService) AdminSetGroup(ctx context.Context, id int64, g SubsiteGroup) error {
	if g.PurchaseMultiplier <= 0 || g.PurchaseMultiplier > g.SellMultiplier {
		g.PurchaseMultiplier = g.SellMultiplier
	}
	if err := s.repo.SetGroup(ctx, id, 0, true, g); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}
func (s *SubsiteService) AdminDeleteGroup(ctx context.Context, id, groupID int64) error {
	adminRepo, ok := s.repo.(SubsiteAdminRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	if err := adminRepo.AdminDeleteGroup(ctx, id, groupID); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}
func (s *SubsiteService) Authorize(ctx context.Context, id, user int64, admin bool) (*Subsite, error) {
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrSubsiteUnavailable
	}
	site, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !admin && site.OwnerUserID != user {
		return nil, ErrSubsiteForbidden
	}
	return site, nil
}

func (s *SubsiteService) AddDomain(ctx context.Context, id, user int64, raw string) (*SubsiteDomain, error) {
	if _, err := s.Authorize(ctx, id, user, false); err != nil {
		return nil, err
	}
	d, err := NormalizeSubsiteDomain(raw)
	if err != nil {
		return nil, err
	}
	settings, err := s.settings.GetPublicSettings(ctx)
	if err != nil {
		return nil, err
	}
	if u, e := url.Parse(settings.APIBaseURL); e == nil && strings.EqualFold(u.Hostname(), d) {
		return nil, teamInvalidInput("main site domain is reserved")
	}
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return nil, err
	}
	return s.repo.AddDomain(ctx, id, user, d, hex.EncodeToString(b))
}
func (s *SubsiteService) VerifyDomain(ctx context.Context, id, user, domainID int64) error {
	if _, err := s.Authorize(ctx, id, user, false); err != nil {
		return err
	}
	domains, err := s.repo.Domains(ctx, id)
	if err != nil {
		return err
	}
	for _, d := range domains {
		if d.ID != domainID {
			continue
		}
		_, verified, e := VerifySubsiteDomainDNS(ctx, s.dnsResolver, d.Domain, d.VerificationToken, "")
		if e != nil {
			return teamInvalidInput("DNS verification record was not found")
		}
		if verified {
			return s.repo.VerifyDomain(ctx, id, user, domainID, d.VerificationToken)
		}
	}
	return teamInvalidInput("DNS verification did not match")
}
func ValidateSubsiteBrand(s Subsite) error {
	if strings.TrimSpace(s.SiteName) == "" || len([]rune(s.SiteName)) > 100 || len([]rune(s.SiteSubtitle)) > 200 || len([]rune(s.FooterText)) > 500 {
		return teamInvalidInput("invalid branding text length")
	}
	for _, raw := range []string{s.LogoURL, s.ContactURL} {
		if raw == "" {
			continue
		}
		_, err := SanitizeSubsiteBrandURL(raw, raw == s.LogoURL)
		if err != nil {
			return teamInvalidInput("branding links must be HTTPS URLs without credentials")
		}
	}
	return nil
}

func ValidateAdminSubsiteBrand(s Subsite) error {
	if strings.TrimSpace(s.SiteName) == "" || len([]rune(s.SiteName)) > 100 || len([]rune(s.SiteSubtitle)) > 200 || len([]rune(s.FooterText)) > 500 || len([]rune(s.ContactURL)) > 200 {
		return teamInvalidInput("invalid branding text length")
	}
	if strings.TrimSpace(s.LogoURL) != "" {
		if _, err := SanitizeAdminSubsiteLogo(s.LogoURL); err != nil {
			return teamInvalidInput("logo must be an HTTPS image URL or uploaded PNG/JPEG/WebP/GIF/ICO image")
		}
	}
	if hasUnsafeSubsiteChars(s.ContactURL) {
		return teamInvalidInput("invalid contact info")
	}
	return nil
}

type CollaborationSettings struct {
	TeamsEnabled    bool `json:"teams_enabled"`
	SubsitesEnabled bool `json:"subsites_enabled"`
}

func (s *SubsiteService) CollaborationSettings(ctx context.Context) (CollaborationSettings, error) {
	var v CollaborationSettings
	var err error
	v.TeamsEnabled, err = s.settings.IsTeamsEnabled(ctx)
	if err != nil {
		return v, err
	}
	v.SubsitesEnabled, err = s.settings.IsSubsitesEnabled(ctx)
	return v, err
}
func (s *SubsiteService) SaveCollaborationSettings(ctx context.Context, v CollaborationSettings) error {
	if err := s.settings.settingRepo.SetMultiple(ctx, map[string]string{"teams_enabled": fmt.Sprint(v.TeamsEnabled), "subsites_enabled": fmt.Sprint(v.SubsitesEnabled)}); err != nil {
		return err
	}
	s.InvalidateCache()
	return nil
}

type SubsiteLedger struct {
	Totals  AgentLedgerTotals      `json:"totals"`
	Entries []AgentUsageSettlement `json:"entries"`
}
type SubsiteLedgerReader interface {
	Ledger(context.Context, int64) (*SubsiteLedger, error)
	Settle(context.Context, int64, int64, string, time.Time, time.Time) (*AgentSettlementBatch, error)
}
