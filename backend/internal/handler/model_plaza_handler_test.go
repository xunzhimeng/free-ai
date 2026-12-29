//go:build unit

package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func plazaGroups() []service.PlazaGroup {
	return []service.PlazaGroup{
		{ID: 1, Name: "public-standard", Platform: "anthropic", SubscriptionType: "standard", RateMultiplier: 1},
		{ID: 2, Name: "exclusive-a", Platform: "anthropic", IsExclusive: true, RateMultiplier: 0.5},
		{ID: 3, Name: "public-subscription", Platform: "openai", SubscriptionType: "subscription", RateMultiplier: 1},
		{ID: 4, Name: "exclusive-b", Platform: "openai", IsExclusive: true, RateMultiplier: 0.8},
	}
}

func TestFilterPlazaVisibleGroups_AnonymousSeesOnlyNonExclusive(t *testing.T) {
	// 匿名(allowedExclusive == nil):仅非专属分组;订阅型公开分组照常可见(橱窗语义)。
	visible := filterPlazaVisibleGroups(plazaGroups(), nil, false)
	require.Len(t, visible, 2)
	ids := []int64{visible[0].ID, visible[1].ID}
	require.ElementsMatch(t, []int64{1, 3}, ids)
}

func TestFilterPlazaVisibleGroups_AuthedSeesGrantedExclusive(t *testing.T) {
	// 登录:非专属 + 授权的专属;未授权的专属仍不可见。
	allowed := map[int64]struct{}{2: {}}
	visible := filterPlazaVisibleGroups(plazaGroups(), allowed, false)
	require.Len(t, visible, 3)
	ids := make([]int64, 0, len(visible))
	for _, g := range visible {
		ids = append(ids, g.ID)
	}
	require.ElementsMatch(t, []int64{1, 2, 3}, ids)
}

func TestFilterPlazaVisibleGroups_AuthedEmptySetSeesNoExclusive(t *testing.T) {
	// 登录但无任何专属授权(空集合,非 nil):与匿名同样只见非专属,
	// 但语义区分要保持——空集合不能被当作 nil 匿名分支。
	visible := filterPlazaVisibleGroups(plazaGroups(), map[int64]struct{}{}, false)
	require.Len(t, visible, 2)
}

func TestFilterPlazaVisibleGroups_RestrictedUserSeesOnlyGrantedPublic(t *testing.T) {
	// 开启公开分组限制后，公开分组也必须落在授权集合内，否则用户会在广场
	// 看到自己实际绑定不了的分组。
	allowed := map[int64]struct{}{1: {}, 2: {}}
	visible := filterPlazaVisibleGroups(plazaGroups(), allowed, true)
	ids := make([]int64, 0, len(visible))
	for _, g := range visible {
		ids = append(ids, g.ID)
	}
	// 3 是未授权的公开分组，受限后不可见；4 是未授权的专属分组，一贯不可见。
	require.ElementsMatch(t, []int64{1, 2}, ids)
}

func TestFilterPlazaVisibleGroups_RestrictionDoesNotAffectAnonymous(t *testing.T) {
	// 匿名没有用户记录，限制标志无从谈起，可见性必须与未受限时一致。
	visible := filterPlazaVisibleGroups(plazaGroups(), nil, true)
	ids := make([]int64, 0, len(visible))
	for _, g := range visible {
		ids = append(ids, g.ID)
	}
	require.ElementsMatch(t, []int64{1, 3}, ids)
}

func TestModelPlazaHandler_NilSettingServiceFailsClosed404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &ModelPlazaHandler{} // settingService == nil → fail-closed
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)

	h.Get(c)

	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestToModelPlazaGroupDTO_UserRateAndFieldWhitelist(t *testing.T) {
	g := service.PlazaGroup{
		ID: 2, Name: "vip", Description: "d", Platform: "anthropic",
		SubscriptionType: "standard", RateMultiplier: 1, IsExclusive: true,
		VideoRateIndependent: true, VideoRateMultiplier: 0.7,
		Models: []service.PlazaModel{{
			Name:     "claude-sonnet",
			Platform: "anthropic",
			Pricing: &service.ChannelModelPricing{
				BillingMode: service.BillingModeToken,
				InputPrice:  testPtr(3e-6),
			},
			OfficialPricing: &service.PlazaOfficialPricing{
				InputPrice:     testPtr(3e-6),
				CacheReadPrice: testPtr(3e-7),
			},
		}},
	}

	// 有专属倍率:user_rate_multiplier 序列化输出
	dto := toModelPlazaGroupDTO(&g, map[int64]float64{2: 0.5}, nil)
	raw, err := json.Marshal(dto)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))

	for _, key := range []string{
		"id", "name", "description", "platform", "subscription_type",
		"rate_multiplier", "user_rate_multiplier", "is_exclusive", "models",
		"peak_rate_enabled", "peak_start", "peak_end", "peak_rate_multiplier",
		"image_rate_independent", "image_rate_multiplier", "long_context_pricing_enabled",
		"video_rate_independent", "video_rate_multiplier",
	} {
		_, exists := decoded[key]
		require.Truef(t, exists, "plaza group DTO must expose %q", key)
	}
	require.InDelta(t, 0.5, decoded["user_rate_multiplier"].(float64), 1e-9)
	require.Equal(t, true, decoded["video_rate_independent"])
	require.Equal(t, 0.7, decoded["video_rate_multiplier"])

	// 模型条目:pricing + official_pricing 并存;official 缺失字段输出 null 而非省略
	models := decoded["models"].([]any)
	require.Len(t, models, 1)
	model := models[0].(map[string]any)
	require.Contains(t, model, "pricing")
	require.Contains(t, model, "official_pricing")
	official := model["official_pricing"].(map[string]any)
	require.Contains(t, official, "input_price")
	require.Contains(t, official, "cache_read_price")
	_, has1h := official["cache_write_1h_price"]
	require.False(t, has1h, "1h 缓存写价为 nil 时应 omitempty")
	_, hasOfficialIntervals := official["intervals"]
	require.False(t, hasOfficialIntervals, "官方无阶梯时 intervals 应 omitempty")
	_, hasBasis := model["long_context_basis"]
	require.False(t, hasBasis, "单档模型不输出 long_context_basis")
	_, hasTimePricing := model["time_pricing"]
	require.False(t, hasTimePricing, "无分时时不输出 time_pricing")

	// 无专属倍率:user_rate_multiplier 整个字段省略
	dtoNoRate := toModelPlazaGroupDTO(&g, nil, nil)
	rawNoRate, err := json.Marshal(dtoNoRate)
	require.NoError(t, err)
	var decodedNoRate map[string]any
	require.NoError(t, json.Unmarshal(rawNoRate, &decodedNoRate))
	_, hasRate := decodedNoRate["user_rate_multiplier"]
	require.False(t, hasRate, "无专属倍率时 user_rate_multiplier 应 omitempty")
}

func TestToModelPlazaOfficialPricing_NilPassthrough(t *testing.T) {
	require.Nil(t, toModelPlazaOfficialPricing(nil))
}

func TestToModelPlazaGroupDTO_LongContextTiersAndBasis(t *testing.T) {
	maxTokens := 272000
	g := service.PlazaGroup{
		ID: 3, Name: "ladder", Platform: "openai", SubscriptionType: "standard", RateMultiplier: 1,
		LongContextPricingEnabled: true,
		Models: []service.PlazaModel{{
			Name:     "gpt-5.4",
			Platform: "openai",
			Pricing: &service.ChannelModelPricing{
				BillingMode: service.BillingModeToken,
				InputPrice:  testPtr(2.5e-6),
				Intervals: []service.PricingInterval{
					{MinTokens: 0, MaxTokens: &maxTokens, TierLabel: "≤272K", InputPrice: testPtr(2.5e-6)},
					{MinTokens: 272000, TierLabel: ">272K", InputPrice: testPtr(5e-6)},
				},
			},
			OfficialPricing: &service.PlazaOfficialPricing{
				InputPrice: testPtr(2.5e-6),
				Intervals: []service.PricingInterval{
					{MinTokens: 0, MaxTokens: &maxTokens, TierLabel: "≤272K", InputPrice: testPtr(2.5e-6)},
					{MinTokens: 272000, TierLabel: ">272K", InputPrice: testPtr(5e-6)},
				},
			},
			LongContextBasis: service.ContextPricingBasisWholeRequest,
		}},
	}

	raw, err := json.Marshal(toModelPlazaGroupDTO(&g, nil, nil))
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	require.Equal(t, true, decoded["long_context_pricing_enabled"])

	model := decoded["models"].([]any)[0].(map[string]any)
	require.Equal(t, "whole_request", model["long_context_basis"])

	pricing := model["pricing"].(map[string]any)
	paidTiers := pricing["intervals"].([]any)
	require.Len(t, paidTiers, 2)
	require.Equal(t, ">272K", paidTiers[1].(map[string]any)["tier_label"])

	official := model["official_pricing"].(map[string]any)
	officialTiers := official["intervals"].([]any)
	require.Len(t, officialTiers, 2)
	first := officialTiers[0].(map[string]any)
	require.Equal(t, "≤272K", first["tier_label"])
	require.InDelta(t, 272000, first["max_tokens"].(float64), 0)
	require.Contains(t, first, "cache_write_price", "区间 DTO 字段齐全（nil 输出 null）")
}

func testPtr(v float64) *float64 { return &v }

func TestToModelPlazaGroupDTO_TimePricing(t *testing.T) {
	g := service.PlazaGroup{
		ID: 4, Name: "cn", Platform: "deepseek", SubscriptionType: "standard", RateMultiplier: 1,
		Models: []service.PlazaModel{{
			Name:     "deepseek-chat",
			Platform: "deepseek",
			Pricing:  &service.ChannelModelPricing{BillingMode: service.BillingModeToken, InputPrice: testPtr(0.28e-6)},
			TimePricing: &service.TimePricingSchedule{Timezone: "Asia/Shanghai", Periods: []service.TimePricingPeriod{
				{StartTime: "00:30", EndTime: "08:30", Multiplier: 0.5},
			}},
		}, {
			Name:     "deepseek-reasoner",
			Platform: "deepseek",
			Pricing:  &service.ChannelModelPricing{BillingMode: service.BillingModeToken, InputPrice: testPtr(0.56e-6)},
			TimePricing: &service.TimePricingSchedule{Timezone: "Asia/Shanghai", WeekdaysOnly: true, Periods: []service.TimePricingPeriod{
				{StartTime: "00:30", EndTime: "08:30", Multiplier: 0.5},
			}},
		}},
	}
	raw, err := json.Marshal(toModelPlazaGroupDTO(&g, nil, nil))
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	model := decoded["models"].([]any)[0].(map[string]any)
	tp := model["time_pricing"].(map[string]any)
	require.Equal(t, "Asia/Shanghai", tp["timezone"])
	_, hasWeekdaysOnly := tp["weekdays_only"]
	require.False(t, hasWeekdaysOnly, "未开启仅工作日时字段省略")
	periods := tp["periods"].([]any)
	require.Len(t, periods, 1)
	first := periods[0].(map[string]any)
	require.Equal(t, "00:30", first["start_time"])
	require.Equal(t, "08:30", first["end_time"])
	require.InDelta(t, 0.5, first["multiplier"].(float64), 1e-12)

	weekdaysModel := decoded["models"].([]any)[1].(map[string]any)
	weekdaysTP := weekdaysModel["time_pricing"].(map[string]any)
	require.Equal(t, true, weekdaysTP["weekdays_only"])
}

func TestFilterPlazaVisibleGroups_SubscribedExclusiveGroup(t *testing.T) {
	groups := []service.PlazaGroup{
		{ID: 42, IsExclusive: true, SubscriptionType: "subscription"},
		{ID: 43, IsExclusive: true, SubscriptionType: "subscription"},
		{ID: 44, IsExclusive: true, SubscriptionType: "standard"},
	}
	require.Empty(t, filterPlazaVisibleGroups(groups, nil, false))
	for _, restricted := range []bool{false, true} {
		visible := filterPlazaVisibleGroups(groups, map[int64]struct{}{42: {}}, restricted)
		require.Len(t, visible, 1)
		require.Equal(t, int64(42), visible[0].ID)
	}
}

type plazaVarySettingRepo struct{ service.SettingRepository }

func (plazaVarySettingRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyModelPlazaEnabled: "true", "model_plaza_usd_to_cny_rate": "7.2"}, nil
}

type plazaVaryChannelRepo struct{ service.ChannelRepository }

func (plazaVaryChannelRepo) ListAll(context.Context) ([]service.Channel, error) { return nil, nil }

type plazaVaryGroupRepo struct{ service.GroupRepository }

func (plazaVaryGroupRepo) ListActive(context.Context) ([]service.Group, error) { return nil, nil }

func TestModelPlazaHandler_VaryKeepsCORSOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewModelPlazaHandler(
		service.NewModelPlazaService(plazaVaryChannelRepo{}, plazaVaryGroupRepo{}, nil, nil, nil, nil),
		nil,
		service.NewSettingService(plazaVarySettingRepo{}, &config.Config{}),
	)
	r := gin.New()
	r.Use(middleware.CORS(config.CORSConfig{AllowedOrigins: []string{"https://a.example", "https://b.example"}}))
	r.GET("/api/v1/model-plaza", h.Get)

	for _, origin := range []string{"https://a.example", "https://b.example"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Accept-Language", "en")
		w := httptest.NewRecorder()

		r.ServeHTTP(w, req)

		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, origin, w.Header().Get("Access-Control-Allow-Origin"))
		// 共享缓存需同时按来源与语言区分，否则 A 来源的响应可能被复用给 B。
		require.Equal(t, []string{"Origin", "Accept-Language"}, w.Header().Values("Vary"))
		require.Contains(t, w.Body.String(), `"usd_to_cny_rate":7.2`)
		require.Contains(t, w.Body.String(), `"wallet_currency":"USD"`)
	}
}

type plazaStubVideoCatalogReader struct {
	catalog *service.VideoPlazaCatalog
	err     error
}

func (r plazaStubVideoCatalogReader) GetPublicVideoCatalog(context.Context) (*service.VideoPlazaCatalog, error) {
	return r.catalog, r.err
}

func TestFilterPlazaVideoCatalog_VisibilityAndDeniedModels(t *testing.T) {
	cat := &service.VideoPlazaCatalog{
		GroupID:     30,
		GroupName:   "自由视频",
		IsExclusive: false,
		Models: []service.VideoPlazaModel{
			{ID: "happywan-standard-sec", Name: "HappyWan · 标准 · 按秒", Family: "HappyWan", BillingUnit: "second", StartingPrice: "0.45"},
			{ID: "minimax-h3-auto", Name: "MiniMax H3 · 自动模式 · 按条", Family: "MiniMax H3", BillingUnit: "generation", StartingPrice: "1.2"},
		},
	}

	// Anonymous sees public video catalog.
	anon := filterPlazaVideoCatalog(cat, nil, false, nil)
	require.NotNil(t, anon)
	require.Len(t, anon.Models, 2)

	// Exclusive catalog is hidden from anonymous and ungranted authed users.
	exclusive := cat.Clone()
	exclusive.IsExclusive = true
	require.Nil(t, filterPlazaVideoCatalog(exclusive, nil, false, nil))
	require.Nil(t, filterPlazaVideoCatalog(exclusive, map[int64]struct{}{1: {}}, false, nil))
	require.NotNil(t, filterPlazaVideoCatalog(exclusive, map[int64]struct{}{30: {}}, false, nil))

	// Restricted authed user only sees video catalog when group 30 is allowed.
	require.Nil(t, filterPlazaVideoCatalog(cat, map[int64]struct{}{1: {}}, true, nil))
	require.NotNil(t, filterPlazaVideoCatalog(cat, map[int64]struct{}{30: {}}, true, nil))

	// Denied model matched by public ID or display name is removed; all denied omits catalog.
	byID := filterPlazaVideoCatalog(cat, map[int64]struct{}{30: {}}, false, map[int64][]string{30: {"minimax-h3-auto"}})
	require.NotNil(t, byID)
	require.Len(t, byID.Models, 1)
	require.Equal(t, "happywan-standard-sec", byID.Models[0].ID)

	byName := filterPlazaVideoCatalog(cat, map[int64]struct{}{30: {}}, false, map[int64][]string{30: {"HappyWan · 标准 · 按秒"}})
	require.NotNil(t, byName)
	require.Len(t, byName.Models, 1)
	require.Equal(t, "minimax-h3-auto", byName.Models[0].ID)

	require.Nil(t, filterPlazaVideoCatalog(cat, map[int64]struct{}{30: {}}, false, map[int64][]string{30: {"*"}}))
}

func TestModelPlazaHandler_VideoCatalogAnonymousAndFailSoft(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc := service.NewModelPlazaService(plazaVaryChannelRepo{}, plazaVaryGroupRepo{}, nil, nil, nil, nil)
	svc.SetVideoCatalogReader(plazaStubVideoCatalogReader{
		catalog: &service.VideoPlazaCatalog{
			GroupID:          30,
			GroupName:        "自由视频",
			GroupDescription: "Video models",
			Models: []service.VideoPlazaModel{{
				ID:            "happywan-standard-sec",
				Name:          "HappyWan · 标准 · 按秒",
				Family:        "HappyWan",
				Capabilities:  []string{"text-to-video"},
				BillingUnit:   "second",
				Resolutions:   []string{"720p"},
				Constraints:   map[string]service.VideoPlazaConstraint{},
				Prices:        []service.VideoPlazaPrice{{Mode: "text-to-video", Resolution: "720p", Amount: "0.45", Unit: "second"}},
				StartingPrice: "0.45",
			}},
		},
	})
	h := NewModelPlazaHandler(svc, nil, service.NewSettingService(plazaVarySettingRepo{}, &config.Config{}))
	r := gin.New()
	r.GET("/api/v1/model-plaza", h.Get)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"video_catalog"`)
	require.Contains(t, w.Body.String(), `"happywan-standard-sec"`)
	require.Contains(t, w.Body.String(), `"starting_price":"0.45"`)

	// Video catalog read failure degrades gracefully without failing LLM Model Plaza.
	svcErr := service.NewModelPlazaService(plazaVaryChannelRepo{}, plazaVaryGroupRepo{}, nil, nil, nil, nil)
	svcErr.SetVideoCatalogReader(plazaStubVideoCatalogReader{err: errors.New("video db timeout")})
	hErr := NewModelPlazaHandler(svcErr, nil, service.NewSettingService(plazaVarySettingRepo{}, &config.Config{}))
	rErr := gin.New()
	rErr.GET("/api/v1/model-plaza", hErr.Get)

	wErr := httptest.NewRecorder()
	rErr.ServeHTTP(wErr, httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil))

	require.Equal(t, http.StatusOK, wErr.Code, wErr.Body.String())
	require.NotContains(t, wErr.Body.String(), `"video_catalog"`)
}

type plazaDiscountSettingRepoStub struct{ service.SettingRepository }

func (plazaDiscountSettingRepoStub) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{service.SettingKeyModelPlazaEnabled: "true"}, nil
}

func (plazaDiscountSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	if key == "subsites_enabled" {
		return "true", nil
	}
	return "", service.ErrSettingNotFound
}

type plazaDiscountGroupRepoStub struct {
	service.GroupRepository
	groups []service.Group
}

func (s plazaDiscountGroupRepoStub) ListActive(context.Context) ([]service.Group, error) {
	return s.groups, nil
}

func (s plazaDiscountGroupRepoStub) GetByID(_ context.Context, id int64) (*service.Group, error) {
	for i := range s.groups {
		if s.groups[i].ID == id {
			cp := s.groups[i]
			return &cp, nil
		}
	}
	return nil, service.ErrGroupNotFound
}

type plazaDiscountRateRepoStub struct {
	service.UserGroupRateRepository
	agentRates map[int64]float64
}

func (s plazaDiscountRateRepoStub) GetByUserID(context.Context, int64) (map[int64]float64, error) {
	return nil, nil
}

func (s plazaDiscountRateRepoStub) GetDeniedModelsByUserID(context.Context, int64) (map[int64][]string, error) {
	return nil, nil
}

func (s plazaDiscountRateRepoStub) GetAgentSellingMultipliers(context.Context, int64) (map[int64]float64, error) {
	return s.agentRates, nil
}

func (s plazaDiscountRateRepoStub) GetAgentBillingTerms(context.Context, int64, int64) (*service.AgentBillingSnapshot, error) {
	return nil, nil
}

type plazaDiscountSubsiteRepoStub struct {
	service.SubsiteRepository
	groups      []service.SubsiteGroup
	allGroupIDs []int64
}

func (s plazaDiscountSubsiteRepoStub) Get(_ context.Context, id int64) (*service.Subsite, error) {
	return &service.Subsite{ID: id, Status: service.StatusActive, SiteName: "Subsite"}, nil
}

func (s plazaDiscountSubsiteRepoStub) Groups(context.Context, int64) ([]service.SubsiteGroup, error) {
	return s.groups, nil
}

func (s plazaDiscountSubsiteRepoStub) AllGroupIDs(context.Context) ([]int64, error) {
	return s.allGroupIDs, nil
}

func TestPlazaHandler_SubsiteAndAgentSuppressTimedDiscount(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now().UTC()
	starts := now.Add(-time.Hour)
	expires := now.Add(time.Hour)
	discRate := 0.5
	groups := []service.Group{
		{
			ID: 1, Name: "group-1", Platform: service.PlatformAnthropic, Status: service.StatusActive,
			RateMultiplier: 1.0, DiscountEnabled: true, DiscountRateMultiplier: &discRate,
			DiscountStartsAt: &starts, DiscountExpiresAt: &expires,
		},
		{
			ID: 2, Name: "group-2", Platform: service.PlatformAnthropic, Status: service.StatusActive,
			RateMultiplier: 1.0, DiscountEnabled: true, DiscountRateMultiplier: &discRate,
			DiscountStartsAt: &starts, DiscountExpiresAt: &expires,
		},
	}
	channels := []service.Channel{
		{
			ID: 10, Name: "ch", Status: service.StatusActive, GroupIDs: []int64{1, 2},
			ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformAnthropic, Models: []string{"claude-sonnet-4-6"}}},
		},
	}

	settingSvc := service.NewSettingService(plazaDiscountSettingRepoStub{}, &config.Config{})
	plazaSvc := service.NewModelPlazaService(availChanChannelRepoStub{channels: channels}, plazaDiscountGroupRepoStub{groups: groups}, nil, nil, nil, nil)
	apiKeySvc := service.NewAPIKeyService(
		nil,
		availChanUserRepoStub{user: &service.User{ID: 7}},
		plazaDiscountGroupRepoStub{groups: groups},
		availChanSubRepoStub{},
		plazaDiscountRateRepoStub{agentRates: map[int64]float64{1: 1.5}},
		nil,
		&config.Config{},
	)
	subsiteSvc := service.NewSubsiteService(plazaDiscountSubsiteRepoStub{
		groups: []service.SubsiteGroup{{GroupID: 1, Enabled: true, DisplayName: "Subsite-G1", SellMultiplier: 1.2}},
	}, settingSvc)
	apiKeySvc.SetCollaboration(nil, subsiteSvc)

	h := NewModelPlazaHandler(plazaSvc, apiKeySvc, settingSvc)

	// 1. Authenticated main-site user with agent billing on Group 1: Group 1 suppresses timed discount (1.0*1.5=1.5),
	//    while non-agent Group 2 keeps active timed discount (0.5).
	wAgent := httptest.NewRecorder()
	cAgent, _ := gin.CreateTestContext(wAgent)
	cAgent.Request = httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)
	cAgent.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	h.Get(cAgent)
	require.Equal(t, http.StatusOK, wAgent.Code, wAgent.Body.String())

	var agentResp struct {
		Data modelPlazaResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wAgent.Body.Bytes(), &agentResp))
	byID := map[int64]modelPlazaGroup{}
	for _, g := range agentResp.Data.Groups {
		byID[g.ID] = g
	}
	require.Len(t, byID, 2)
	require.False(t, byID[1].DiscountEnabled)
	require.False(t, byID[1].DiscountActive)
	require.Nil(t, byID[1].DiscountRateMultiplier)
	require.InDelta(t, 1.5, byID[1].EffectiveRateMultiplier, 1e-9)

	require.True(t, byID[2].DiscountEnabled)
	require.True(t, byID[2].DiscountActive)
	require.NotNil(t, byID[2].DiscountRateMultiplier)
	require.InDelta(t, 0.5, byID[2].EffectiveRateMultiplier, 1e-9)

	// 2. Subsite request suppresses main-site timed discount for subsite catalog groups.
	wSub := httptest.NewRecorder()
	cSub, _ := gin.CreateTestContext(wSub)
	reqSub := httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)
	reqSub = reqSub.WithContext(service.WithSubsiteTenant(reqSub.Context(), &service.Subsite{ID: 77, Status: service.StatusActive}))
	cSub.Request = reqSub
	h.Get(cSub)
	require.Equal(t, http.StatusOK, wSub.Code, wSub.Body.String())

	var subResp struct {
		Data modelPlazaResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(wSub.Body.Bytes(), &subResp))
	require.Len(t, subResp.Data.Groups, 1)
	gSub := subResp.Data.Groups[0]
	require.Equal(t, int64(1), gSub.ID)
	require.Equal(t, "Subsite-G1", gSub.Name)
	require.False(t, gSub.DiscountEnabled)
	require.False(t, gSub.DiscountActive)
	require.Nil(t, gSub.DiscountRateMultiplier)
	require.InDelta(t, 1.2, gSub.EffectiveRateMultiplier, 1e-9)
}

func TestPlazaHandler_AdminSubsiteScopeSwitching(t *testing.T) {
	gin.SetMode(gin.TestMode)

	now := time.Now().UTC()
	starts := now.Add(-time.Hour)
	expires := now.Add(time.Hour)
	discRate := 0.5
	groups := []service.Group{
		{
			ID: 1, Name: "subsite-group", Platform: service.PlatformAnthropic, Status: service.StatusActive,
			RateMultiplier: 1.0, DiscountEnabled: true, DiscountRateMultiplier: &discRate,
			DiscountStartsAt: &starts, DiscountExpiresAt: &expires,
		},
		{
			ID: 2, Name: "main-group", Platform: service.PlatformAnthropic, Status: service.StatusActive,
			RateMultiplier: 1.0, DiscountEnabled: true, DiscountRateMultiplier: &discRate,
			DiscountStartsAt: &starts, DiscountExpiresAt: &expires,
		},
	}
	channels := []service.Channel{
		{
			ID: 10, Name: "ch", Status: service.StatusActive, GroupIDs: []int64{1, 2},
			ModelPricing: []service.ChannelModelPricing{{Platform: service.PlatformAnthropic, Models: []string{"claude-sonnet-4-6"}}},
		},
	}

	settingSvc := service.NewSettingService(plazaDiscountSettingRepoStub{}, &config.Config{})
	plazaSvc := service.NewModelPlazaService(availChanChannelRepoStub{channels: channels}, plazaDiscountGroupRepoStub{groups: groups}, nil, nil, nil, nil)
	apiKeySvc := service.NewAPIKeyService(
		nil,
		availChanUserRepoStub{user: &service.User{ID: 1, Role: service.RoleAdmin}},
		plazaDiscountGroupRepoStub{groups: groups},
		availChanSubRepoStub{},
		plazaDiscountRateRepoStub{},
		nil,
		&config.Config{},
	)
	subsiteSvc := service.NewSubsiteService(plazaDiscountSubsiteRepoStub{
		groups:      []service.SubsiteGroup{{GroupID: 1, Enabled: true, DisplayName: "Tenant-G1", SellMultiplier: 1.3}},
		allGroupIDs: []int64{1},
	}, settingSvc)
	apiKeySvc.SetCollaboration(nil, subsiteSvc)

	h := NewModelPlazaHandler(plazaSvc, apiKeySvc, settingSvc)
	tenant := &service.Subsite{ID: 77, Status: service.StatusActive, SiteName: "Tenant"}

	callAsAdmin := func(scope service.AdminSubsiteScope) []modelPlazaGroup {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/model-plaza", nil)
		ctx := service.WithSubsiteTenant(req.Context(), tenant)
		ctx = service.WithAdminSubsiteScope(ctx, scope)
		c.Request = req.WithContext(ctx)
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 1})
		c.Set(string(middleware.ContextKeyUserRole), service.RoleAdmin)
		h.Get(c)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var resp struct {
			Data modelPlazaResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Data.Groups
	}

	// Explicit "all" scope on a subsite domain must NOT be trapped in subsite catalog.
	allGroups := callAsAdmin(service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeAll})
	require.Len(t, allGroups, 2)

	// "main" scope excludes subsite-bound group 1 and shows main group 2 with its timed discount.
	mainGroups := callAsAdmin(service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeMain})
	require.Len(t, mainGroups, 1)
	require.Equal(t, int64(2), mainGroups[0].ID)
	require.True(t, mainGroups[0].DiscountEnabled)

	// "subsite" scope shows ONLY subsite group 1 with subsite display name & suppressed main-site discount.
	subGroups := callAsAdmin(service.AdminSubsiteScope{Kind: service.AdminSubsiteScopeSubsite, SubsiteID: 77})
	require.Len(t, subGroups, 1)
	require.Equal(t, int64(1), subGroups[0].ID)
	require.Equal(t, "Tenant-G1", subGroups[0].Name)
	require.False(t, subGroups[0].DiscountEnabled)
	require.InDelta(t, 1.3, subGroups[0].EffectiveRateMultiplier, 1e-9)
}
