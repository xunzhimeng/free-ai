package service

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// Channel monitor V3 is an admin-curated status page over the same passive
// facts V2 aggregates from real user requests. Components map groups to rows;
// every bar is cut into the same time slots, so columns line up across bars.
// V3 sends no requests of its own, except the opt-in idle probes that fill
// slots without enough real traffic for the groups an admin checks
// (channel_monitor_v3_probe.go).

const (
	ChannelMonitorV3StatusOperational = "operational"
	ChannelMonitorV3StatusDegraded    = "degraded"
	ChannelMonitorV3StatusDown        = "down"
	// Insufficient marks a slot with fewer requests than the configured minimum.
	ChannelMonitorV3StatusInsufficient = "insufficient"
	ChannelMonitorV3StatusUnknown      = "unknown"

	ChannelMonitorV3VisibilityGroup  = "group"
	ChannelMonitorV3VisibilityPublic = "public"

	// ChannelMonitorV3History is how far back bars can page: V2 keeps its
	// one-minute facts for seven days.
	ChannelMonitorV3History = 7 * 24 * time.Hour
	// ChannelMonitorV3IncidentMinDuration is how long slots must stay down to
	// count as an incident. Shorter blips stay red on the bars but are left out
	// of the incident history.
	ChannelMonitorV3IncidentMinDuration = 10 * time.Minute
	// channelMonitorV3IncidentBridge is the longest stretch of quiet slots an
	// incident survives, so a lull in traffic does not split one outage in two.
	channelMonitorV3IncidentBridge = 30 * time.Minute

	channelMonitorV3MaxCategories = 50
	channelMonitorV3MaxComponents = 100
	channelMonitorV3IncidentPage  = 100
)

// ChannelMonitorV3Intervals are the slot lengths a page may use (minutes).
var ChannelMonitorV3Intervals = []int{1, 2, 3, 5, 10, 15, 30, 60}

// ChannelMonitorV3TTFTThresholds are V2's latency histogram bounds, so a
// threshold compares exactly against the P50 bucket.
var ChannelMonitorV3TTFTThresholds = []int{1000, 2000, 3000, 5000, 8000, 10000, 15000, 30000, 60000, 120000}

var channelMonitorV3Ranges = map[string]time.Duration{"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}

var (
	ErrChannelMonitorV3Invalid  = infraerrors.BadRequest("CHANNEL_MONITOR_V3_INVALID", "invalid channel monitor v3 settings")
	ErrChannelMonitorV3Conflict = infraerrors.Conflict("CHANNEL_MONITOR_V3_CONFLICT", "channel monitor v3 settings were changed elsewhere; reload and try again")
	ErrChannelMonitorV3NotFound = infraerrors.NotFound("CHANNEL_MONITOR_V3_NOT_FOUND", "channel monitor v3 item not found")
)

func channelMonitorV3Invalid(format string, args ...any) error {
	return infraerrors.Newf(http.StatusBadRequest, "CHANNEL_MONITOR_V3_INVALID", format, args...)
}

type ChannelMonitorV3Config struct {
	Version           int    `json:"version"`
	IntervalMinutes   int    `json:"interval_minutes"`
	Cells             int    `json:"cells"`
	AvailabilityRange string `json:"availability_range"`
	// A slot is down at DownErrorRate, degraded at DegradedErrorRate or when
	// its first-token P50 is above DegradedTTFTMs.
	DownErrorRate     float64 `json:"down_error_rate"`
	DegradedErrorRate float64 `json:"degraded_error_rate"`
	DegradedTTFTMs    int     `json:"degraded_ttft_ms"`
	// MinRequests below which a slot is shown as too quiet to judge.
	MinRequests int `json:"min_requests"`
	// IgnoredErrorCategories are errors users cause; they never count against a channel.
	IgnoredErrorCategories []string  `json:"ignored_error_categories"`
	FeaturedComponentID    *int64    `json:"featured_component_id"`
	FooterNote             string    `json:"footer_note"`
	UpdatedAt              time.Time `json:"updated_at"`
	UpdatedBy              *int64    `json:"updated_by,omitempty"`
	// IdleProbe is read with the config but saved on its own (UpdateIdleProbe),
	// so the page settings form never carries or overwrites it.
	IdleProbe ChannelMonitorV3IdleProbe `json:"-"`
}

type ChannelMonitorV3Category struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ChannelMonitorV3CategoryInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type ChannelMonitorV3Component struct {
	ID          int64  `json:"id"`
	CategoryID  *int64 `json:"category_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	GroupID     int64  `json:"group_id"`
	// Model is the first selected model for legacy clients and idle probes.
	Model          string   `json:"model"`
	Models         []string `json:"models,omitempty"`
	DegradedTTFTMs int      `json:"degraded_ttft_ms"`
	ShowMultiplier bool     `json:"show_multiplier"`
	Visibility     string   `json:"visibility"`
	Enabled        bool     `json:"enabled"`
	SortOrder      int      `json:"sort_order"`
	// Joined from groups for display.
	GroupName           string    `json:"group_name"`
	GroupPlatform       string    `json:"group_platform"`
	GroupStatus         string    `json:"group_status"`
	GroupRateMultiplier float64   `json:"group_rate_multiplier"`
	GroupDeleted        bool      `json:"group_deleted"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

func (c *ChannelMonitorV3Component) includesModel(model string) bool {
	if len(c.Models) != 0 {
		return slices.Contains(c.Models, model)
	}
	return c.Model == "" || model == c.Model
}

type ChannelMonitorV3ComponentInput struct {
	CategoryID     *int64   `json:"category_id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	GroupID        int64    `json:"group_id"`
	Model          string   `json:"model"`
	Models         []string `json:"models"`
	DegradedTTFTMs int      `json:"degraded_ttft_ms"`
	ShowMultiplier bool     `json:"show_multiplier"`
	Visibility     string   `json:"visibility"`
	Enabled        bool     `json:"enabled"`
}

// ChannelMonitorV3Settings is everything the admin editor needs in one read.
type ChannelMonitorV3Settings struct {
	Config          ChannelMonitorV3Config      `json:"config"`
	Categories      []ChannelMonitorV3Category  `json:"categories"`
	Components      []ChannelMonitorV3Component `json:"components"`
	ErrorCategories []string                    `json:"error_categories"`
	DataThrough     *time.Time                  `json:"data_through"`
	IdleProbe       ChannelMonitorV3IdleProbe   `json:"idle_probe"`
	// IdleProbeStats covers every group probed in the last day, checked or not.
	IdleProbeStats []ChannelMonitorV3IdleProbeStat `json:"idle_probe_stats"`
}

// Passive facts read from the V2 aggregates. Slot is zero for range totals.
type ChannelMonitorV3Fact struct {
	GroupID             int64
	Model               string
	Slot                time.Time
	Success             int64
	Errors              int64
	InputTokens         int64
	OutputTokens        int64
	CacheCreationTokens int64
	CacheReadTokens     int64
	TTFTSumMs           int64
	TTFTCount           int64
	DurationSumMs       int64
	DurationCount       int64
}

// ChannelMonitorV3RecentSample is one recent real request from usage_logs,
// used to render the latest TTFT, recent 30 TTFT bars, observed output speed,
// and 30-minute gateway cache rate fallback.
type ChannelMonitorV3RecentSample struct {
	GroupID             int64
	Model               string
	CreatedAt           time.Time
	FirstTokenMs        int64
	DurationMs          *int64
	OutputTokens        int64
	InputTokens         int64
	CacheCreationTokens int64
	CacheReadTokens     int64
}

type ChannelMonitorV3RecentTTFT struct {
	TTFTMs    int64     `json:"ttft_ms"`
	CreatedAt time.Time `json:"created_at"`
	Status    string    `json:"status"`
}

type ChannelMonitorV3CacheWindow struct {
	HitRate     *float64 `json:"hit_rate,omitempty"`
	SampleCount int64    `json:"sample_count,omitempty"`
}

// ChannelMonitorV3CacheFact holds 1-minute aggregated token & cache-bearing
// success totals per group/model for each supported cache window (30m..24h).
type ChannelMonitorV3CacheFact struct {
	GroupID int64
	Model   string
	Windows [5]ChannelMonitorV3CacheWindowRaw
}

type ChannelMonitorV3CacheWindowRaw struct {
	InputTokens         int64
	CacheCreationTokens int64
	CacheReadTokens     int64
	CacheSamples        int64
}

type ChannelMonitorV3ErrorFact struct {
	GroupID  int64
	Model    string
	Slot     time.Time
	Category string
	Errors   int64
}

type ChannelMonitorV3LatencyFact struct {
	GroupID    int64
	Model      string
	Slot       time.Time
	UpperBound int64
	Count      int64
}

type ChannelMonitorV3Facts struct {
	Metrics []ChannelMonitorV3Fact
	Errors  []ChannelMonitorV3ErrorFact
	Latency []ChannelMonitorV3LatencyFact
	// Probes are the idle probes of the checked groups; empty while probing is off.
	Probes []ChannelMonitorV3ProbeFact
}

type ChannelMonitorV3Cell struct {
	Start       time.Time `json:"start"`
	Status      string    `json:"status"`
	SuccessRate float64   `json:"success_rate"`
	TTFTP50Ms   *int64    `json:"ttft_p50_ms,omitempty"`
	TopError    string    `json:"top_error,omitempty"`
	// Probed marks a slot judged by idle probes because real traffic was too
	// thin; SuccessRate, TopError and ProbeLatencyMs then describe the probes.
	Probed         bool   `json:"probed,omitempty"`
	ProbeLatencyMs *int64 `json:"probe_latency_ms,omitempty"`
	// Volumes are admin-only so the page cannot be used to size the fleet.
	Requests      int64 `json:"requests,omitempty"`
	Errors        int64 `json:"errors,omitempty"`
	IgnoredErrors int64 `json:"ignored_errors,omitempty"`
	Probes        int64 `json:"probes,omitempty"`
	ProbeErrors   int64 `json:"probe_errors,omitempty"`
}

type ChannelMonitorV3ComponentStatus struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Platform    string   `json:"platform,omitempty"`
	GroupName   string   `json:"group_name,omitempty"`
	Model       string   `json:"model,omitempty"`
	Models      []string `json:"models,omitempty"`
	Multiplier  *float64 `json:"multiplier,omitempty"`
	// Status is the latest sufficiently sampled slot, while it is still fresh.
	Status string `json:"status"`
	// Availability is the 0–100 share of answered requests (and counted idle
	// probes) over the configured range; nil without either.
	Availability *float64 `json:"availability"`
	Requests     int64    `json:"requests,omitempty"`
	// Probes is the admin-only number of counted idle probes over the range.
	Probes     int64                   `json:"probes,omitempty"`
	LastDataAt *time.Time              `json:"last_data_at"`
	Cells      []*ChannelMonitorV3Cell `json:"cells"`
	GroupID    int64                   `json:"group_id,omitempty"`

	// Live card telemetry derived from recent real traffic and 1-minute aggregates.
	DegradedTTFTMs    int                                    `json:"degraded_ttft_ms,omitempty"`
	LatestTTFTMs      *int64                                 `json:"latest_ttft_ms,omitempty"`
	ObservedTPS       *float64                               `json:"observed_tps,omitempty"`
	CacheHitRate      *float64                               `json:"cache_hit_rate,omitempty"`
	CacheSampleCount  int64                                  `json:"cache_sample_count,omitempty"`
	CacheWindows      map[string]ChannelMonitorV3CacheWindow `json:"cache_windows,omitempty"`
	RecentTTFTSamples []ChannelMonitorV3RecentTTFT           `json:"recent_ttft_samples,omitempty"`
}

type ChannelMonitorV3CategoryStatus struct {
	ID           int64                             `json:"id"`
	Name         string                            `json:"name"`
	Description  string                            `json:"description,omitempty"`
	Availability *float64                          `json:"availability"`
	Components   []ChannelMonitorV3ComponentStatus `json:"components"`
}

type ChannelMonitorV3Window struct {
	// Start is the first slot; End is the exclusive end of the last slot.
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Latest   bool      `json:"latest"`
	HasOlder bool      `json:"has_older"`
}

type ChannelMonitorV3Status struct {
	GeneratedAt       time.Time                        `json:"generated_at"`
	IntervalMinutes   int                              `json:"interval_minutes"`
	Cells             int                              `json:"cells"`
	AvailabilityRange string                           `json:"availability_range"`
	AvailabilitySince time.Time                        `json:"availability_since"`
	DownErrorRate     float64                          `json:"down_error_rate"`
	DegradedErrorRate float64                          `json:"degraded_error_rate"`
	DegradedTTFTMs    int                              `json:"degraded_ttft_ms"`
	MinRequests       int                              `json:"min_requests"`
	DataThrough       *time.Time                       `json:"data_through"`
	FooterNote        string                           `json:"footer_note"`
	Window            ChannelMonitorV3Window           `json:"window"`
	Featured          *ChannelMonitorV3ComponentStatus `json:"featured"`
	Categories        []ChannelMonitorV3CategoryStatus `json:"categories"`
	OpenIncidents     int                              `json:"open_incidents"`
	// IdleProbe tells the page that quiet slots of some shown components are
	// filled in by idle probes.
	IdleProbe bool `json:"idle_probe"`
}

// ChannelMonitorV3Incident is a run of consecutive down slots of one component.
type ChannelMonitorV3Incident struct {
	ComponentID   int64      `json:"component_id"`
	ComponentName string     `json:"component_name"`
	StartedAt     time.Time  `json:"started_at"`
	EndedAt       *time.Time `json:"ended_at"`
	DownSlots     int        `json:"down_slots"`
	TopError      string     `json:"top_error,omitempty"`
	Requests      int64      `json:"requests,omitempty"`
	Errors        int64      `json:"errors,omitempty"`
	// Probes counts the idle probes behind down slots that real traffic was too thin to judge.
	Probes int64 `json:"probes,omitempty"`
}

type ChannelMonitorV3IncidentPage struct {
	Items    []ChannelMonitorV3Incident `json:"items"`
	Total    int                        `json:"total"`
	Page     int                        `json:"page"`
	PageSize int                        `json:"page_size"`
	Since    time.Time                  `json:"since"`
}

// ChannelMonitorV3Viewer is the server-derived scope of one request.
type ChannelMonitorV3Viewer struct {
	Admin bool
	// StrictGroups restricts visibility strictly to AllowedGroups, ignoring
	// public main-site components (used for multi-tenant subsites and users
	// with RestrictPublicGroups enabled).
	StrictGroups bool
	// AllowedGroups are the groups the user may bind keys to.
	AllowedGroups map[int64]bool
	// ExcludedGroups hides specific groups even for admin views (e.g. main-site admin scope).
	ExcludedGroups map[int64]bool
	// GroupRates are the user's own multipliers, shown instead of the group's.
	GroupRates map[int64]float64
	// GroupDisplayNames overrides GroupName per group (e.g. subsite display names).
	GroupDisplayNames map[int64]string
}

// canSee hides components of deleted or disabled groups from users; admins
// still see them, flagged as unavailable on the settings page.
func (v ChannelMonitorV3Viewer) canSee(c ChannelMonitorV3Component) bool {
	if v.Admin {
		if v.StrictGroups {
			return v.AllowedGroups[c.GroupID]
		}
		if len(v.ExcludedGroups) > 0 && v.ExcludedGroups[c.GroupID] {
			return false
		}
		return true
	}
	if c.GroupDeleted || (c.GroupStatus != "" && c.GroupStatus != StatusActive) {
		return false
	}
	if v.StrictGroups {
		return v.AllowedGroups[c.GroupID]
	}
	return c.Visibility == ChannelMonitorV3VisibilityPublic || v.AllowedGroups[c.GroupID]
}

type ChannelMonitorV3Repository interface {
	GetConfig(ctx context.Context) (*ChannelMonitorV3Config, error)
	// UpdateConfig returns nil when expectedVersion no longer matches.
	UpdateConfig(ctx context.Context, cfg ChannelMonitorV3Config, expectedVersion int, updatedBy int64) (*ChannelMonitorV3Config, error)

	ListCategories(ctx context.Context) ([]ChannelMonitorV3Category, error)
	CreateCategory(ctx context.Context, input ChannelMonitorV3CategoryInput) (*ChannelMonitorV3Category, error)
	// UpdateCategory and the other mutators return nil/false when the row is gone.
	UpdateCategory(ctx context.Context, id int64, input ChannelMonitorV3CategoryInput) (*ChannelMonitorV3Category, error)
	DeleteCategory(ctx context.Context, id int64) (bool, error)

	ListComponents(ctx context.Context) ([]ChannelMonitorV3Component, error)
	GetComponent(ctx context.Context, id int64) (*ChannelMonitorV3Component, error)
	CreateComponent(ctx context.Context, input ChannelMonitorV3ComponentInput) (*ChannelMonitorV3Component, error)
	UpdateComponent(ctx context.Context, id int64, input ChannelMonitorV3ComponentInput) (*ChannelMonitorV3Component, error)
	DeleteComponent(ctx context.Context, id int64) (bool, error)
	// Reorder assigns sort_order by position; unknown IDs are ignored.
	Reorder(ctx context.Context, categoryIDs, componentIDs []int64) error

	// SlotFacts sums V2's one-minute facts of the groups into interval slots of
	// [from, to); latency histograms are read only when asked for.
	SlotFacts(ctx context.Context, groupIDs []int64, from, to time.Time, interval time.Duration, withLatency bool) (*ChannelMonitorV3Facts, error)
	// RangeFacts sums V2's hourly rollups of the groups over [from, to), without slots or latency.
	RangeFacts(ctx context.Context, groupIDs []int64, from, to time.Time) (*ChannelMonitorV3Facts, error)
	// DataThrough is how far the passive aggregation has processed; nil before its first run.
	DataThrough(ctx context.Context) (*time.Time, error)

	// UpdateIdleProbe saves the idle probe settings without touching the
	// versioned page config.
	UpdateIdleProbe(ctx context.Context, probe ChannelMonitorV3IdleProbe) error
	// SuccessCounts counts the successful real requests of the groups in
	// [from, to) per group and model, the way V2 counts successes.
	SuccessCounts(ctx context.Context, groupIDs []int64, from, to time.Time) ([]ChannelMonitorV3Fact, error)
	// ClaimProbe reserves the probe of a group and model for one slot; it
	// returns 0 when the slot is already taken.
	ClaimProbe(ctx context.Context, groupID int64, model string, slot time.Time, slotMinutes int) (int64, error)
	FinishProbe(ctx context.Context, result ChannelMonitorV3ProbeResult) error
	// ProbeFacts sums the finished probes of the groups taken in [from, to),
	// binned into interval slots by when they were taken; interval 0 folds
	// them into one total per group and model.
	ProbeFacts(ctx context.Context, groupIDs []int64, from, to time.Time, interval time.Duration) ([]ChannelMonitorV3ProbeFact, error)
	// ProbeStats summarises each group's finished probes started since then.
	ProbeStats(ctx context.Context, since time.Time) ([]ChannelMonitorV3IdleProbeStat, error)
	PruneProbes(ctx context.Context, before time.Time) error
}

type channelMonitorV3RecentSampleReader interface {
	RecentRealSamples(ctx context.Context, groupIDs []int64, from, to time.Time, perGroupLimit int) ([]ChannelMonitorV3RecentSample, error)
}

type channelMonitorV3CacheWindowReader interface {
	CacheWindowFacts(ctx context.Context, groupIDs []int64, end time.Time) ([]ChannelMonitorV3CacheFact, error)
}

type channelMonitorV3Groups interface {
	GetByID(ctx context.Context, id int64) (*Group, error)
}

type ChannelMonitorV3Service struct {
	repo   ChannelMonitorV3Repository
	groups channelMonitorV3Groups
	now    func() time.Time
}

func NewChannelMonitorV3Service(repo ChannelMonitorV3Repository, groups channelMonitorV3Groups) *ChannelMonitorV3Service {
	return &ChannelMonitorV3Service{repo: repo, groups: groups, now: time.Now}
}

func (s *ChannelMonitorV3Service) Settings(ctx context.Context) (*ChannelMonitorV3Settings, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	components, err := s.repo.ListComponents(ctx)
	if err != nil {
		return nil, err
	}
	through, err := s.repo.DataThrough(ctx)
	if err != nil {
		return nil, err
	}
	stats, err := s.repo.ProbeStats(ctx, s.now().UTC().Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	if stats == nil {
		stats = []ChannelMonitorV3IdleProbeStat{}
	}
	return &ChannelMonitorV3Settings{Config: *cfg, Categories: categories, Components: components,
		ErrorCategories: ChannelMonitorV2ErrorCategories, DataThrough: through,
		IdleProbe: cfg.IdleProbe, IdleProbeStats: stats}, nil
}

func (s *ChannelMonitorV3Service) UpdateConfig(ctx context.Context, input ChannelMonitorV3Config, updatedBy int64) (*ChannelMonitorV3Config, error) {
	if err := normalizeChannelMonitorV3Config(&input); err != nil {
		return nil, err
	}
	if input.FeaturedComponentID != nil {
		component, err := s.repo.GetComponent(ctx, *input.FeaturedComponentID)
		if err != nil {
			return nil, err
		}
		if component == nil {
			return nil, channelMonitorV3Invalid("featured component %d does not exist", *input.FeaturedComponentID)
		}
	}
	updated, err := s.repo.UpdateConfig(ctx, input, input.Version, updatedBy)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrChannelMonitorV3Conflict
	}
	return updated, nil
}

func normalizeChannelMonitorV3Config(cfg *ChannelMonitorV3Config) error {
	if !slices.Contains(ChannelMonitorV3Intervals, cfg.IntervalMinutes) {
		return channelMonitorV3Invalid("interval must be one of 1, 2, 3, 5, 10, 15, 30 or 60 minutes")
	}
	if cfg.Cells < 30 || cfg.Cells > 120 {
		return channelMonitorV3Invalid("cells must be 30-120")
	}
	if _, ok := channelMonitorV3Ranges[cfg.AvailabilityRange]; !ok {
		return channelMonitorV3Invalid("availability range must be 24h, 7d or 30d")
	}
	if cfg.DownErrorRate <= 0 || cfg.DownErrorRate > 1 || cfg.DegradedErrorRate <= 0 || cfg.DegradedErrorRate > cfg.DownErrorRate {
		return channelMonitorV3Invalid("error rates must satisfy 0 < degraded <= down <= 1")
	}
	if !slices.Contains(ChannelMonitorV3TTFTThresholds, cfg.DegradedTTFTMs) {
		return channelMonitorV3Invalid("first-token threshold must be one of the latency buckets")
	}
	if cfg.MinRequests < 1 || cfg.MinRequests > 1000 {
		return channelMonitorV3Invalid("minimum requests must be 1-1000")
	}
	ignored := make([]string, 0, len(cfg.IgnoredErrorCategories))
	for _, category := range cfg.IgnoredErrorCategories {
		if !slices.Contains(ChannelMonitorV2ErrorCategories, category) {
			return channelMonitorV3Invalid("unknown error category %q", category)
		}
		if !slices.Contains(ignored, category) {
			ignored = append(ignored, category)
		}
	}
	cfg.IgnoredErrorCategories = ignored
	cfg.FooterNote = strings.TrimSpace(cfg.FooterNote)
	if utf8.RuneCountInString(cfg.FooterNote) > 500 {
		return channelMonitorV3Invalid("footer note must be at most 500 characters")
	}
	if cfg.FeaturedComponentID != nil && *cfg.FeaturedComponentID <= 0 {
		cfg.FeaturedComponentID = nil
	}
	return nil
}

func (s *ChannelMonitorV3Service) CreateCategory(ctx context.Context, input ChannelMonitorV3CategoryInput) (*ChannelMonitorV3Category, error) {
	if err := normalizeChannelMonitorV3Category(&input); err != nil {
		return nil, err
	}
	existing, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	if len(existing) >= channelMonitorV3MaxCategories {
		return nil, channelMonitorV3Invalid("at most %d categories", channelMonitorV3MaxCategories)
	}
	return s.repo.CreateCategory(ctx, input)
}

func (s *ChannelMonitorV3Service) UpdateCategory(ctx context.Context, id int64, input ChannelMonitorV3CategoryInput) (*ChannelMonitorV3Category, error) {
	if err := normalizeChannelMonitorV3Category(&input); err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateCategory(ctx, id, input)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrChannelMonitorV3NotFound
	}
	return updated, nil
}

// DeleteCategory keeps its components; they leave the list until moved to
// another category (or stay as the featured card).
func (s *ChannelMonitorV3Service) DeleteCategory(ctx context.Context, id int64) error {
	ok, err := s.repo.DeleteCategory(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrChannelMonitorV3NotFound
	}
	return nil
}

func normalizeChannelMonitorV3Category(input *ChannelMonitorV3CategoryInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 64 {
		return channelMonitorV3Invalid("category name is required (at most 64 characters)")
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		return channelMonitorV3Invalid("category description must be at most 500 characters")
	}
	return nil
}

func (s *ChannelMonitorV3Service) CreateComponent(ctx context.Context, input ChannelMonitorV3ComponentInput) (*ChannelMonitorV3Component, error) {
	if err := s.validateComponent(ctx, &input); err != nil {
		return nil, err
	}
	existing, err := s.repo.ListComponents(ctx)
	if err != nil {
		return nil, err
	}
	if len(existing) >= channelMonitorV3MaxComponents {
		return nil, channelMonitorV3Invalid("at most %d components", channelMonitorV3MaxComponents)
	}
	return s.repo.CreateComponent(ctx, input)
}

func (s *ChannelMonitorV3Service) UpdateComponent(ctx context.Context, id int64, input ChannelMonitorV3ComponentInput) (*ChannelMonitorV3Component, error) {
	if err := s.validateComponent(ctx, &input); err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateComponent(ctx, id, input)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrChannelMonitorV3NotFound
	}
	return updated, nil
}

func (s *ChannelMonitorV3Service) DeleteComponent(ctx context.Context, id int64) error {
	ok, err := s.repo.DeleteComponent(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrChannelMonitorV3NotFound
	}
	return nil
}

func (s *ChannelMonitorV3Service) Reorder(ctx context.Context, categoryIDs, componentIDs []int64) error {
	if len(categoryIDs) > channelMonitorV3MaxCategories || len(componentIDs) > channelMonitorV3MaxComponents {
		return channelMonitorV3Invalid("too many items to reorder")
	}
	return s.repo.Reorder(ctx, categoryIDs, componentIDs)
}

func (s *ChannelMonitorV3Service) validateComponent(ctx context.Context, input *ChannelMonitorV3ComponentInput) error {
	if err := normalizeChannelMonitorV3Component(input); err != nil {
		return err
	}
	if input.CategoryID != nil {
		categories, err := s.repo.ListCategories(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(categories, func(c ChannelMonitorV3Category) bool { return c.ID == *input.CategoryID }) {
			return channelMonitorV3Invalid("category %d does not exist", *input.CategoryID)
		}
	}
	if s.groups != nil {
		if group, err := s.groups.GetByID(ctx, input.GroupID); err != nil || group == nil {
			return channelMonitorV3Invalid("group %d does not exist", input.GroupID)
		}
	}
	return nil
}

func normalizeChannelMonitorV3Component(input *ChannelMonitorV3ComponentInput) error {
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Model = strings.TrimSpace(input.Model)
	if input.Models != nil {
		models := make([]string, 0, len(input.Models))
		for _, model := range input.Models {
			model = strings.TrimSpace(model)
			if model == "" || utf8.RuneCountInString(model) > 100 {
				return channelMonitorV3Invalid("each selected model must contain 1 to 100 characters")
			}
			if !slices.Contains(models, model) {
				models = append(models, model)
			}
		}
		input.Models = models
		input.Model = ""
		if len(models) > 0 {
			input.Model = models[0]
		}
	}
	if input.Name == "" || utf8.RuneCountInString(input.Name) > 100 {
		return channelMonitorV3Invalid("component name is required (at most 100 characters)")
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		return channelMonitorV3Invalid("component description must be at most 500 characters")
	}
	if input.GroupID <= 0 {
		return channelMonitorV3Invalid("component group is required")
	}
	if utf8.RuneCountInString(input.Model) > 100 {
		return channelMonitorV3Invalid("model must be at most 100 characters")
	}
	if input.CategoryID != nil && *input.CategoryID <= 0 {
		input.CategoryID = nil
	}
	if input.DegradedTTFTMs != 0 && !slices.Contains(ChannelMonitorV3TTFTThresholds, input.DegradedTTFTMs) {
		return channelMonitorV3Invalid("first-token threshold must be 0 (inherit) or one of the latency buckets")
	}
	switch input.Visibility {
	case "":
		input.Visibility = ChannelMonitorV3VisibilityGroup
	case ChannelMonitorV3VisibilityGroup, ChannelMonitorV3VisibilityPublic:
	default:
		return channelMonitorV3Invalid("visibility must be group or public")
	}
	return nil
}

// visibleComponents returns the enabled components the viewer may see and their groups.
func (s *ChannelMonitorV3Service) visibleComponents(ctx context.Context, viewer ChannelMonitorV3Viewer) ([]ChannelMonitorV3Component, []int64, error) {
	components, err := s.repo.ListComponents(ctx)
	if err != nil {
		return nil, nil, err
	}
	visible := make([]ChannelMonitorV3Component, 0, len(components))
	groups := []int64{}
	for _, component := range components {
		if component.Enabled && viewer.canSee(component) {
			visible = append(visible, component)
			if !slices.Contains(groups, component.GroupID) {
				groups = append(groups, component.GroupID)
			}
		}
	}
	return visible, groups, nil
}

// Status builds the page for one viewer. end selects an older window by its
// last slot; nil or a future time means the latest window.
func (s *ChannelMonitorV3Service) Status(ctx context.Context, viewer ChannelMonitorV3Viewer, end *time.Time) (*ChannelMonitorV3Status, error) {
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	categories, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	visible, groupIDs, err := s.visibleComponents(ctx, viewer)
	if err != nil {
		return nil, err
	}
	through, err := s.repo.DataThrough(ctx)
	if err != nil {
		return nil, err
	}

	now := s.now().UTC()
	interval := time.Duration(cfg.IntervalMinutes) * time.Minute
	current := now.Truncate(interval)
	oldest := now.Add(-ChannelMonitorV3History).Truncate(interval).Add(interval)
	last := current
	if end != nil {
		if requested := end.UTC().Truncate(interval); requested.Before(current) {
			last = requested
		}
	}
	// Never page past the facts V2 still keeps.
	if minLast := oldest.Add(time.Duration(cfg.Cells-1) * interval); last.Before(minLast) {
		last = minLast
	}
	first := last.Add(-time.Duration(cfg.Cells-1) * interval)
	window := ChannelMonitorV3Window{Start: first, End: last.Add(interval), Latest: !last.Before(current), HasOlder: first.After(oldest)}

	rangeFrom := now.Add(-channelMonitorV3Ranges[cfg.AvailabilityRange]).Truncate(time.Hour)
	status := &ChannelMonitorV3Status{
		GeneratedAt: now, IntervalMinutes: cfg.IntervalMinutes, Cells: cfg.Cells,
		AvailabilityRange: cfg.AvailabilityRange, AvailabilitySince: rangeFrom,
		DownErrorRate: cfg.DownErrorRate, DegradedErrorRate: cfg.DegradedErrorRate, DegradedTTFTMs: cfg.DegradedTTFTMs,
		MinRequests: cfg.MinRequests, DataThrough: through, FooterNote: cfg.FooterNote, Window: window,
		Categories: []ChannelMonitorV3CategoryStatus{},
	}
	if len(visible) == 0 {
		return status, nil
	}

	facts, err := s.repo.SlotFacts(ctx, groupIDs, first, window.End, interval, true)
	if err != nil {
		return nil, err
	}
	totals, err := s.repo.RangeFacts(ctx, groupIDs, rangeFrom, now)
	if err != nil {
		return nil, err
	}
	probed, err := s.resolveProbedGroups(ctx, cfg.IdleProbe, groupIDs)
	if err != nil {
		return nil, err
	}
	status.IdleProbe = len(probed) > 0
	if err := s.attachProbes(ctx, facts, probed, first, window.End, interval); err != nil {
		return nil, err
	}
	if err := s.attachProbes(ctx, totals, probed, rangeFrom, now, 0); err != nil {
		return nil, err
	}
	var cacheFacts []ChannelMonitorV3CacheFact
	if reader, ok := s.repo.(channelMonitorV3CacheWindowReader); ok {
		cacheEnd := window.End
		if now.Before(cacheEnd) {
			cacheEnd = now
		}
		if cacheFacts, err = reader.CacheWindowFacts(ctx, groupIDs, cacheEnd); err != nil {
			return nil, err
		}
	}
	var recentSamples []ChannelMonitorV3RecentSample
	if reader, ok := s.repo.(channelMonitorV3RecentSampleReader); ok {
		sampleFrom := window.End.Add(-24 * time.Hour)
		if first.Before(sampleFrom) {
			sampleFrom = first
		}
		if recentSamples, err = reader.RecentRealSamples(ctx, groupIDs, sampleFrom, window.End, 60); err != nil {
			return nil, err
		}
	}
	var latestFacts *ChannelMonitorV3Facts
	var latestCacheFacts []ChannelMonitorV3CacheFact
	var latestSamples []ChannelMonitorV3RecentSample
	latestFirst := current.Add(-time.Duration(cfg.Cells-1) * interval)

	byCategory := map[int64][]ChannelMonitorV3ComponentStatus{}
	for _, component := range visible {
		item := s.componentStatus(*cfg, component, facts, totals, cacheFacts, recentSamples, first, interval, viewer)
		if cfg.FeaturedComponentID != nil && *cfg.FeaturedComponentID == component.ID {
			featured := item
			if !window.Latest {
				// The featured card always shows the current window.
				if latestFacts == nil {
					latestEnd := current.Add(interval)
					if latestFacts, err = s.repo.SlotFacts(ctx, []int64{component.GroupID}, latestFirst, latestEnd, interval, true); err != nil {
						return nil, err
					}
					featuredProbed, err := s.resolveProbedGroups(ctx, cfg.IdleProbe, []int64{component.GroupID})
					if err != nil {
						return nil, err
					}
					if err := s.attachProbes(ctx, latestFacts, featuredProbed, latestFirst, latestEnd, interval); err != nil {
						return nil, err
					}
					if reader, ok := s.repo.(channelMonitorV3CacheWindowReader); ok {
						latestCacheEnd := latestEnd
						if now.Before(latestCacheEnd) {
							latestCacheEnd = now
						}
						if latestCacheFacts, err = reader.CacheWindowFacts(ctx, []int64{component.GroupID}, latestCacheEnd); err != nil {
							return nil, err
						}
					}
					if reader, ok := s.repo.(channelMonitorV3RecentSampleReader); ok {
						latestFrom := latestEnd.Add(-24 * time.Hour)
						if latestFirst.Before(latestFrom) {
							latestFrom = latestFirst
						}
						if latestSamples, err = reader.RecentRealSamples(ctx, []int64{component.GroupID}, latestFrom, latestEnd, 60); err != nil {
							return nil, err
						}
					}
				}
				featured = s.componentStatus(*cfg, component, latestFacts, totals, latestCacheFacts, latestSamples, latestFirst, interval, viewer)
			}
			status.Featured = &featured
		}
		if component.CategoryID != nil {
			byCategory[*component.CategoryID] = append(byCategory[*component.CategoryID], item)
		}
		if window.Latest {
			if runs := channelMonitorV3RunsFromCells(component, item.Cells, interval, now, false); len(runs) > 0 && runs[len(runs)-1].EndedAt == nil {
				status.OpenIncidents++
			}
		}
	}
	for _, category := range categories {
		items := byCategory[category.ID]
		if len(items) == 0 {
			continue
		}
		status.Categories = append(status.Categories, ChannelMonitorV3CategoryStatus{
			ID: category.ID, Name: category.Name, Description: category.Description,
			Availability: channelMonitorV3MeanAvailability(items), Components: items,
		})
	}
	return status, nil
}

func (s *ChannelMonitorV3Service) componentStatus(cfg ChannelMonitorV3Config, component ChannelMonitorV3Component, facts, totals *ChannelMonitorV3Facts, cacheFacts []ChannelMonitorV3CacheFact, recentSamples []ChannelMonitorV3RecentSample, first time.Time, interval time.Duration, viewer ChannelMonitorV3Viewer) ChannelMonitorV3ComponentStatus {
	threshold := component.DegradedTTFTMs
	if threshold <= 0 {
		threshold = cfg.DegradedTTFTMs
	}
	groupName := component.GroupName
	if displayName, ok := viewer.GroupDisplayNames[component.GroupID]; ok && displayName != "" {
		groupName = displayName
	}
	item := ChannelMonitorV3ComponentStatus{
		ID: component.ID, Name: component.Name, Description: component.Description,
		Platform: component.GroupPlatform, GroupName: groupName,
		Model: component.Model, Models: component.Models,
		Status:         ChannelMonitorV3StatusUnknown,
		Cells:          channelMonitorV3Cells(cfg, component, facts, first, cfg.Cells, interval, viewer.Admin),
		DegradedTTFTMs: threshold,
	}
	windowEnd := first.Add(time.Duration(cfg.Cells) * interval)
	if now := s.now().UTC(); now.Before(windowEnd) {
		windowEnd = now
	}
	for i := len(item.Cells) - 1; i >= 0; i-- {
		cell := item.Cells[i]
		if cell == nil {
			continue
		}
		if item.LastDataAt == nil {
			at := cell.Start
			item.LastDataAt = &at
		}
		if cell.Status != ChannelMonitorV3StatusInsufficient {
			// Quiet traffic is unknown, not evidence that an old outage persists.
			// Use the viewed window so historical pages have the same semantics.
			freshness := 15 * time.Minute
			if interval > freshness {
				freshness = interval
			}
			if !cell.Start.Add(interval).Before(windowEnd.Add(-freshness)) {
				item.Status = cell.Status
			}
			break
		}
	}
	channelMonitorV3AttachTelemetry(&item, component, facts, cacheFacts, recentSamples, windowEnd, threshold)
	total := channelMonitorV3Accumulate(cfg, component, totals, time.Time{}, 0)[0]
	if counted, probes := total.counted(), total.probeCounted(); counted+probes > 0 {
		availability := float64(total.success+total.probeOK) * 100 / float64(counted+probes)
		item.Availability = &availability
		if viewer.Admin {
			item.Requests, item.Probes = counted, probes
		}
	}
	if component.ShowMultiplier {
		rate := component.GroupRateMultiplier
		if custom, ok := viewer.GroupRates[component.GroupID]; ok {
			rate = custom
		}
		item.Multiplier = &rate
	}
	if viewer.Admin {
		item.GroupID = component.GroupID
	}
	return item
}

const (
	channelMonitorV3RecentTTFTLimit = 30
	channelMonitorV3TelemetryWindow = 30 * time.Minute
)

// Keep order in lockstep with ChannelMonitorV3CacheFact.Windows [0..4] and repo SQL.
var channelMonitorV3CacheWindowDefs = [5]struct {
	key      string
	duration time.Duration
}{
	{key: "30m", duration: 30 * time.Minute},
	{key: "1h", duration: time.Hour},
	{key: "2h", duration: 2 * time.Hour},
	{key: "6h", duration: 6 * time.Hour},
	{key: "24h", duration: 24 * time.Hour},
}

func channelMonitorV3TTFTStatus(ttftMs int64, thresholdMs int) string {
	if thresholdMs <= 0 {
		return ChannelMonitorV3StatusOperational
	}
	if ttftMs > int64(thresholdMs)*2 {
		return ChannelMonitorV3StatusDown
	}
	if ttftMs > int64(thresholdMs) {
		return ChannelMonitorV3StatusDegraded
	}
	return ChannelMonitorV3StatusOperational
}

// channelMonitorV3AttachTelemetry computes latest TTFT, recent 30 TTFT samples,
// observed output speed (tok/s), and 30-minute gateway cache rate for one card.
func channelMonitorV3AttachTelemetry(
	item *ChannelMonitorV3ComponentStatus,
	component ChannelMonitorV3Component,
	facts *ChannelMonitorV3Facts,
	cacheFacts []ChannelMonitorV3CacheFact,
	recentSamples []ChannelMonitorV3RecentSample,
	windowEnd time.Time,
	thresholdMs int,
) {
	cutoff30m := windowEnd.Add(-channelMonitorV3TelemetryWindow)

	// 1. Real per-request samples (newest first from repo; filter to this component).
	matched := make([]ChannelMonitorV3RecentSample, 0, channelMonitorV3RecentTTFTLimit)
	for _, sample := range recentSamples {
		if sample.GroupID != component.GroupID || !component.includesModel(sample.Model) {
			continue
		}
		if sample.FirstTokenMs <= 0 {
			continue
		}
		matched = append(matched, sample)
		if len(matched) >= channelMonitorV3RecentTTFTLimit {
			break
		}
	}
	if len(matched) > 0 {
		latest := matched[0].FirstTokenMs
		item.LatestTTFTMs = &latest
		series := make([]ChannelMonitorV3RecentTTFT, len(matched))
		for i := range matched {
			s := matched[len(matched)-1-i]
			series[i] = ChannelMonitorV3RecentTTFT{
				TTFTMs:    s.FirstTokenMs,
				CreatedAt: s.CreatedAt,
				Status:    channelMonitorV3TTFTStatus(s.FirstTokenMs, thresholdMs),
			}
		}
		item.RecentTTFTSamples = series

		// Observed output speed from recent real requests (prefer last 30m, fall back to matched window).
		computeSampleTPS := func(only30m bool) *float64 {
			var totalOut, totalGenMs int64
			for _, s := range matched {
				if only30m && s.CreatedAt.Before(cutoff30m) {
					continue
				}
				if s.OutputTokens < 10 || s.DurationMs == nil || *s.DurationMs <= 0 {
					continue
				}
				genMs := *s.DurationMs - s.FirstTokenMs
				if genMs < 100 {
					genMs = *s.DurationMs
				}
				totalOut += s.OutputTokens
				totalGenMs += genMs
			}
			if totalOut > 0 && totalGenMs >= 200 {
				tps := float64(totalOut) / (float64(totalGenMs) / 1000.0)
				return &tps
			}
			return nil
		}
		if tps := computeSampleTPS(true); tps != nil {
			item.ObservedTPS = tps
		} else if tps := computeSampleTPS(false); tps != nil {
			item.ObservedTPS = tps
		}
	}

	// 2. Aggregate metrics from dedicated 24h cache facts (preferred) or 1m slot facts.
	var cacheAccs [5]ChannelMonitorV3CacheWindowRaw
	var cacheCutoffs [5]time.Time
	for i, def := range channelMonitorV3CacheWindowDefs {
		cacheCutoffs[i] = windowEnd.Add(-def.duration)
	}
	hasDedicatedCacheFacts := len(cacheFacts) > 0
	for _, cf := range cacheFacts {
		if cf.GroupID != component.GroupID || !component.includesModel(cf.Model) {
			continue
		}
		for i := range cacheAccs {
			cacheAccs[i].InputTokens += cf.Windows[i].InputTokens
			cacheAccs[i].CacheCreationTokens += cf.Windows[i].CacheCreationTokens
			cacheAccs[i].CacheReadTokens += cf.Windows[i].CacheReadTokens
			cacheAccs[i].CacheSamples += cf.Windows[i].CacheSamples
		}
	}

	var (
		tpsOut30m, tpsDur30m, tpsDurCnt30m, tpsTTFT30m, tpsTTFTCnt30m int64
		tpsOutAll, tpsDurAll, tpsDurCntAll, tpsTTFTAll, tpsTTFTCntAll int64
		latestSlotAt                                                  time.Time
		latestSlotTTFT                                                *int64
	)
	type slotTTFT struct {
		slot time.Time
		sum  int64
		cnt  int64
	}
	slotTTFTByTime := map[time.Time]*slotTTFT{}
	if facts != nil {
		for _, f := range facts.Metrics {
			if f.GroupID != component.GroupID || !component.includesModel(f.Model) {
				continue
			}
			tpsOutAll += f.OutputTokens
			tpsDurAll += f.DurationSumMs
			tpsDurCntAll += f.DurationCount
			tpsTTFTAll += f.TTFTSumMs
			tpsTTFTCntAll += f.TTFTCount

			if !hasDedicatedCacheFacts {
				for i, cutoff := range cacheCutoffs {
					if !f.Slot.Before(cutoff) {
						cacheAccs[i].InputTokens += f.InputTokens
						cacheAccs[i].CacheCreationTokens += f.CacheCreationTokens
						cacheAccs[i].CacheReadTokens += f.CacheReadTokens
						if f.CacheReadTokens > 0 || f.CacheCreationTokens > 0 {
							cacheAccs[i].CacheSamples += f.Success
						}
					}
				}
			}

			if !f.Slot.Before(cutoff30m) {
				tpsOut30m += f.OutputTokens
				tpsDur30m += f.DurationSumMs
				tpsDurCnt30m += f.DurationCount
				tpsTTFT30m += f.TTFTSumMs
				tpsTTFTCnt30m += f.TTFTCount
			}
			if f.TTFTCount > 0 {
				entry := slotTTFTByTime[f.Slot]
				if entry == nil {
					entry = &slotTTFT{slot: f.Slot}
					slotTTFTByTime[f.Slot] = entry
				}
				entry.sum += f.TTFTSumMs
				entry.cnt += f.TTFTCount
			}
		}
	}

	// Cache hit rate per window (30m / 1h / 2h / 6h / 24h): prefer 1m aggregate, fallback to recent real samples.
	windows := make(map[string]ChannelMonitorV3CacheWindow, len(channelMonitorV3CacheWindowDefs))
	hasAnyCacheWindow := false
	for i, def := range channelMonitorV3CacheWindowDefs {
		acc := cacheAccs[i]
		var w ChannelMonitorV3CacheWindow
		if acc.CacheReadTokens+acc.CacheCreationTokens > 0 {
			if denom := acc.InputTokens + acc.CacheCreationTokens + acc.CacheReadTokens; denom > 0 {
				rate := float64(acc.CacheReadTokens) * 100.0 / float64(denom)
				w.HitRate = &rate
				w.SampleCount = acc.CacheSamples
			}
		} else if len(matched) > 0 {
			var sIn, sCreate, sRead, sCnt int64
			cutoff := cacheCutoffs[i]
			for _, s := range matched {
				if s.CreatedAt.Before(cutoff) {
					continue
				}
				sIn += s.InputTokens
				sCreate += s.CacheCreationTokens
				sRead += s.CacheReadTokens
				if s.CacheReadTokens > 0 || s.CacheCreationTokens > 0 {
					sCnt++
				}
			}
			if sCnt > 0 {
				if denom := sIn + sCreate + sRead; denom > 0 {
					rate := float64(sRead) * 100.0 / float64(denom)
					w.HitRate = &rate
					w.SampleCount = sCnt
				}
			}
		}
		if w.HitRate != nil {
			hasAnyCacheWindow = true
		}
		windows[def.key] = w
	}
	if hasAnyCacheWindow {
		item.CacheWindows = windows
		for _, fallbackKey := range []string{"1h", "2h", "6h", "24h", "30m"} {
			if w := windows[fallbackKey]; w.HitRate != nil {
				item.CacheHitRate = w.HitRate
				item.CacheSampleCount = w.SampleCount
				break
			}
		}
	}

	// Observed TPS fallback from 1m facts when per-request samples didn't produce a value.
	if item.ObservedTPS == nil {
		computeAggTPS := func(out, durSum, durCnt, ttftSum, ttftCnt int64) *float64 {
			if out <= 0 || durSum < 200 {
				return nil
			}
			genMs := durSum
			if ttftCnt > 0 && durCnt > 0 && ttftSum > 0 {
				estTTFT := int64(float64(ttftSum) * float64(durCnt) / float64(ttftCnt))
				if durSum > estTTFT && durSum-estTTFT >= 200 {
					genMs = durSum - estTTFT
				}
			}
			tps := float64(out) / (float64(genMs) / 1000.0)
			return &tps
		}
		if tps := computeAggTPS(tpsOut30m, tpsDur30m, tpsDurCnt30m, tpsTTFT30m, tpsTTFTCnt30m); tps != nil {
			item.ObservedTPS = tps
		} else if tps := computeAggTPS(tpsOutAll, tpsDurAll, tpsDurCntAll, tpsTTFTAll, tpsTTFTCntAll); tps != nil {
			item.ObservedTPS = tps
		}
	}

	// TTFT fallback when per-request samples are absent (e.g. older windows or test fixtures).
	if len(item.RecentTTFTSamples) == 0 && len(slotTTFTByTime) > 0 {
		slots := make([]*slotTTFT, 0, len(slotTTFTByTime))
		for _, entry := range slotTTFTByTime {
			slots = append(slots, entry)
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i].slot.Before(slots[j].slot) })
		if len(slots) > channelMonitorV3RecentTTFTLimit {
			slots = slots[len(slots)-channelMonitorV3RecentTTFTLimit:]
		}
		series := make([]ChannelMonitorV3RecentTTFT, 0, len(slots))
		for _, entry := range slots {
			avg := entry.sum / entry.cnt
			if avg <= 0 {
				continue
			}
			series = append(series, ChannelMonitorV3RecentTTFT{
				TTFTMs:    avg,
				CreatedAt: entry.slot,
				Status:    channelMonitorV3TTFTStatus(avg, thresholdMs),
			})
			if !entry.slot.Before(latestSlotAt) {
				latestSlotAt = entry.slot
				v := avg
				latestSlotTTFT = &v
			}
		}
		if len(series) > 0 {
			item.RecentTTFTSamples = series
		}
		if item.LatestTTFTMs == nil && latestSlotTTFT != nil {
			item.LatestTTFTMs = latestSlotTTFT
		}
	}
	if item.LatestTTFTMs == nil {
		for i := len(item.Cells) - 1; i >= 0; i-- {
			cell := item.Cells[i]
			if cell != nil && !cell.Probed && cell.TTFTP50Ms != nil && *cell.TTFTP50Ms > 0 {
				v := *cell.TTFTP50Ms
				item.LatestTTFTMs = &v
				break
			}
		}
	}
	if len(item.RecentTTFTSamples) == 0 {
		series := make([]ChannelMonitorV3RecentTTFT, 0, channelMonitorV3RecentTTFTLimit)
		for _, cell := range item.Cells {
			if cell == nil || cell.Probed || cell.TTFTP50Ms == nil || *cell.TTFTP50Ms <= 0 {
				continue
			}
			series = append(series, ChannelMonitorV3RecentTTFT{
				TTFTMs:    *cell.TTFTP50Ms,
				CreatedAt: cell.Start,
				Status:    channelMonitorV3TTFTStatus(*cell.TTFTP50Ms, thresholdMs),
			})
		}
		if len(series) > channelMonitorV3RecentTTFTLimit {
			series = series[len(series)-channelMonitorV3RecentTTFTLimit:]
		}
		if len(series) > 0 {
			item.RecentTTFTSamples = series
		}
	}
}

type channelMonitorV3Acc struct {
	success    int64
	errors     int64
	ignored    int64
	categories map[string]int64
	ttft       map[int64]int64

	probeOK         int64
	probeErrors     int64
	probeCategories map[string]int64
	// probeLatency maps a median probe latency to the number of probes behind it.
	probeLatency map[int64]int64
}

func (a *channelMonitorV3Acc) counted() int64      { return a.success + a.errors }
func (a *channelMonitorV3Acc) probeCounted() int64 { return a.probeOK + a.probeErrors }

// channelMonitorV3Accumulate folds the facts of one component into count
// slots starting at first; count 0 folds everything into a single total.
// Ignored error categories are taken out of the counted errors.
func channelMonitorV3Accumulate(cfg ChannelMonitorV3Config, component ChannelMonitorV3Component, facts *ChannelMonitorV3Facts, first time.Time, count int, interval ...time.Duration) []channelMonitorV3Acc {
	size := count
	if size < 1 {
		size = 1
	}
	accs := make([]channelMonitorV3Acc, size)
	if facts == nil {
		return accs
	}
	index := func(groupID int64, model string, slot time.Time) int {
		if groupID != component.GroupID || !component.includesModel(model) {
			return -1
		}
		if count == 0 {
			return 0
		}
		i := int(slot.Sub(first) / interval[0])
		if i < 0 || i >= count {
			return -1
		}
		return i
	}
	for _, f := range facts.Metrics {
		if i := index(f.GroupID, f.Model, f.Slot); i >= 0 {
			accs[i].success += f.Success
			accs[i].errors += f.Errors
		}
	}
	for _, f := range facts.Errors {
		i := index(f.GroupID, f.Model, f.Slot)
		if i < 0 {
			continue
		}
		if slices.Contains(cfg.IgnoredErrorCategories, f.Category) {
			accs[i].ignored += f.Errors
			continue
		}
		if accs[i].categories == nil {
			accs[i].categories = map[string]int64{}
		}
		accs[i].categories[f.Category] += f.Errors
	}
	for _, f := range facts.Latency {
		if i := index(f.GroupID, f.Model, f.Slot); i >= 0 {
			if accs[i].ttft == nil {
				accs[i].ttft = map[int64]int64{}
			}
			accs[i].ttft[f.UpperBound] += f.Count
		}
	}
	for i := range accs {
		accs[i].errors -= min(accs[i].ignored, accs[i].errors)
	}
	for _, f := range facts.Probes {
		i := index(f.GroupID, f.Model, f.Slot)
		switch {
		case i < 0 || channelMonitorV3ProbeIgnored(f.Category):
		case f.Category == "":
			accs[i].probeOK += f.Count
			if accs[i].probeLatency == nil {
				accs[i].probeLatency = map[int64]int64{}
			}
			accs[i].probeLatency[f.LatencyP50Ms] += f.Count
		default:
			accs[i].probeErrors += f.Count
			if accs[i].probeCategories == nil {
				accs[i].probeCategories = map[string]int64{}
			}
			accs[i].probeCategories[f.Category] += f.Count
		}
	}
	return accs
}

func channelMonitorV3Cells(cfg ChannelMonitorV3Config, component ChannelMonitorV3Component, facts *ChannelMonitorV3Facts, first time.Time, count int, interval time.Duration, admin bool) []*ChannelMonitorV3Cell {
	accs := channelMonitorV3Accumulate(cfg, component, facts, first, count, interval)
	threshold := component.DegradedTTFTMs
	if threshold <= 0 {
		threshold = cfg.DegradedTTFTMs
	}
	cells := make([]*ChannelMonitorV3Cell, count)
	for i, acc := range accs {
		counted, probes := acc.counted(), acc.probeCounted()
		if counted == 0 && probes == 0 {
			continue
		}
		cell := &ChannelMonitorV3Cell{Start: first.Add(time.Duration(i) * interval)}
		if counted < int64(cfg.MinRequests) && probes > 0 {
			// Real traffic is too thin to judge, so the slot's idle probes speak for it.
			cell.Probed = true
			cell.SuccessRate = float64(acc.probeOK) / float64(probes)
			cell.ProbeLatencyMs = channelMonitorV3P50(acc.probeLatency)
			cell.TopError = channelMonitorV3TopError(acc.probeCategories)
			cell.Status = channelMonitorV3Judge(cfg, float64(acc.probeErrors)/float64(probes), cell.ProbeLatencyMs, threshold)
		} else {
			cell.SuccessRate = float64(acc.success) / float64(counted)
			cell.TTFTP50Ms = channelMonitorV3P50(acc.ttft)
			cell.TopError = channelMonitorV3TopError(acc.categories)
			cell.Status = ChannelMonitorV3StatusInsufficient
			if counted >= int64(cfg.MinRequests) {
				cell.Status = channelMonitorV3Judge(cfg, float64(acc.errors)/float64(counted), cell.TTFTP50Ms, threshold)
			}
		}
		if admin {
			cell.Requests, cell.Errors, cell.IgnoredErrors = counted, acc.errors, acc.ignored
			cell.Probes, cell.ProbeErrors = probes, acc.probeErrors
		}
		cells[i] = cell
	}
	return cells
}

// channelMonitorV3Judge colours a slot from its error rate and median latency.
func channelMonitorV3Judge(cfg ChannelMonitorV3Config, errorRate float64, latencyMs *int64, thresholdMs int) string {
	switch {
	case errorRate >= cfg.DownErrorRate:
		return ChannelMonitorV3StatusDown
	case errorRate >= cfg.DegradedErrorRate || (latencyMs != nil && *latencyMs > int64(thresholdMs)):
		return ChannelMonitorV3StatusDegraded
	default:
		return ChannelMonitorV3StatusOperational
	}
}

// channelMonitorV3P50 returns the histogram bucket holding the median, the
// same bucket V2 reports as first-token P50.
func channelMonitorV3P50(hist map[int64]int64) *int64 {
	var total int64
	bounds := make([]int64, 0, len(hist))
	for bound, count := range hist {
		bounds = append(bounds, bound)
		total += count
	}
	if total == 0 {
		return nil
	}
	sort.Slice(bounds, func(i, j int) bool { return bounds[i] < bounds[j] })
	var cumulative int64
	for _, bound := range bounds {
		cumulative += hist[bound]
		if cumulative*2 >= total {
			value := bound
			return &value
		}
	}
	value := bounds[len(bounds)-1]
	return &value
}

func channelMonitorV3TopError(categories map[string]int64) string {
	top, best := "", int64(0)
	for category, count := range categories {
		if count > best || (count == best && category < top) {
			top, best = category, count
		}
	}
	return top
}

// channelMonitorV3MeanAvailability averages the components that have data,
// so a busy component does not outweigh a quiet one in its category.
func channelMonitorV3MeanAvailability(items []ChannelMonitorV3ComponentStatus) *float64 {
	sum, n := 0.0, 0
	for _, item := range items {
		if item.Availability != nil {
			sum += *item.Availability
			n++
		}
	}
	if n == 0 {
		return nil
	}
	mean := sum / float64(n)
	return &mean
}

// Incidents lists outages over the history V2 keeps, ongoing ones first; see
// channelMonitorV3RunsFromCells for how down slots become incidents.
// An optional componentID narrows the result to a single visible component.
func (s *ChannelMonitorV3Service) Incidents(ctx context.Context, viewer ChannelMonitorV3Viewer, page, pageSize int, componentID ...int64) (*ChannelMonitorV3IncidentPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > channelMonitorV3IncidentPage {
		pageSize = 20
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	visible, groupIDs, err := s.visibleComponents(ctx, viewer)
	if err != nil {
		return nil, err
	}
	if len(componentID) > 0 && componentID[0] > 0 {
		target := componentID[0]
		filtered := make([]ChannelMonitorV3Component, 0, 1)
		filteredGroups := make([]int64, 0, 1)
		for _, c := range visible {
			if c.ID == target {
				filtered = append(filtered, c)
				filteredGroups = append(filteredGroups, c.GroupID)
				break
			}
		}
		visible = filtered
		groupIDs = filteredGroups
	}
	now := s.now().UTC()
	interval := time.Duration(cfg.IntervalMinutes) * time.Minute
	first := now.Add(-ChannelMonitorV3History).Truncate(interval).Add(interval)
	count := int(now.Truncate(interval).Sub(first)/interval) + 1
	result := &ChannelMonitorV3IncidentPage{Items: []ChannelMonitorV3Incident{}, Page: page, PageSize: pageSize, Since: first}
	if len(visible) == 0 {
		return result, nil
	}
	// Down depends on error rates only, so the history skips latency histograms.
	end := first.Add(time.Duration(count) * interval)
	facts, err := s.repo.SlotFacts(ctx, groupIDs, first, end, interval, false)
	if err != nil {
		return nil, err
	}
	probed, err := s.resolveProbedGroups(ctx, cfg.IdleProbe, groupIDs)
	if err != nil {
		return nil, err
	}
	if err := s.attachProbes(ctx, facts, probed, first, end, interval); err != nil {
		return nil, err
	}
	all := []ChannelMonitorV3Incident{}
	for _, component := range visible {
		all = append(all, channelMonitorV3Runs(*cfg, component, facts, first, count, interval, now, viewer.Admin)...)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if (all[i].EndedAt == nil) != (all[j].EndedAt == nil) {
			return all[i].EndedAt == nil
		}
		return all[i].StartedAt.After(all[j].StartedAt)
	})
	result.Total = len(all)
	from := min((page-1)*pageSize, len(all))
	result.Items = all[from:min(from+pageSize, len(all))]
	return result, nil
}

func channelMonitorV3Runs(cfg ChannelMonitorV3Config, component ChannelMonitorV3Component, facts *ChannelMonitorV3Facts, first time.Time, count int, interval time.Duration, now time.Time, admin bool) []ChannelMonitorV3Incident {
	return channelMonitorV3RunsFromCells(component, channelMonitorV3Cells(cfg, component, facts, first, count, interval, true), interval, now, admin)
}

// channelMonitorV3RunsFromCells turns down slots into incidents. Quiet slots
// (too little traffic) prove nothing either way, so down slots separated by at
// most channelMonitorV3IncidentBridge of quiet belong to one incident; a
// healthy slot or a longer silence ends it at the end of its last down slot.
// A run red for less than ChannelMonitorV3IncidentMinDuration is a blip, not
// an incident. A run whose last down slot is that recent is still ongoing.
func channelMonitorV3RunsFromCells(component ChannelMonitorV3Component, cells []*ChannelMonitorV3Cell, interval time.Duration, now time.Time, admin bool) []ChannelMonitorV3Incident {
	runs := []ChannelMonitorV3Incident{}
	var run *ChannelMonitorV3Incident
	var redUntil time.Time // end of the run's last down slot
	categories := map[string]int{}
	closeRun := func(ongoing bool) {
		if run == nil {
			return
		}
		// The newest down slot only counts up to now while it is still filling up.
		redEnd := redUntil
		if redEnd.After(now) {
			redEnd = now
		}
		if redEnd.Sub(run.StartedAt) >= ChannelMonitorV3IncidentMinDuration {
			if !ongoing {
				ended := redUntil
				run.EndedAt = &ended
			}
			run.TopError = channelMonitorV3TopError(channelMonitorV3Counts(categories))
			if !admin {
				run.Requests, run.Errors, run.Probes = 0, 0, 0
			}
			runs = append(runs, *run)
		}
		run = nil
		categories = map[string]int{}
	}
	for _, cell := range cells {
		if cell == nil || cell.Status == ChannelMonitorV3StatusInsufficient {
			continue
		}
		if run != nil && (cell.Status != ChannelMonitorV3StatusDown || cell.Start.Sub(redUntil) > channelMonitorV3IncidentBridge) {
			closeRun(false)
		}
		if cell.Status != ChannelMonitorV3StatusDown {
			continue
		}
		if run == nil {
			run = &ChannelMonitorV3Incident{ComponentID: component.ID, ComponentName: component.Name, StartedAt: cell.Start}
		}
		run.DownSlots++
		redUntil = cell.Start.Add(interval)
		run.Requests += cell.Requests
		run.Errors += cell.Errors
		if cell.Probed {
			run.Probes += cell.Probes
		}
		if cell.TopError != "" {
			categories[cell.TopError]++
		}
	}
	closeRun(now.Sub(redUntil) <= channelMonitorV3IncidentBridge)
	return runs
}

func channelMonitorV3Counts(in map[string]int) map[string]int64 {
	out := make(map[string]int64, len(in))
	for key, value := range in {
		out[key] = int64(value)
	}
	return out
}
