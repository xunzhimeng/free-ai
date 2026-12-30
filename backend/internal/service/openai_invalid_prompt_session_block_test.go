package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type ttlRecordingCyberBlockStore struct {
	comboCacheAndStore
	lastTTL   time.Duration
	hitCounts map[string]int64
}

func (s *ttlRecordingCyberBlockStore) SetCyberSessionBlocked(ctx context.Context, scopeKey string, keys []string, ttl time.Duration) error {
	s.lastTTL = ttl
	return s.comboCacheAndStore.SetCyberSessionBlocked(ctx, scopeKey, keys, ttl)
}

func (s *ttlRecordingCyberBlockStore) IncrementInvalidPromptDeviceHits(_ context.Context, key string, _ time.Duration) (int64, error) {
	if s.hitCounts == nil {
		s.hitCounts = map[string]int64{}
	}
	s.hitCounts[key]++
	return s.hitCounts[key], nil
}

func TestDetectOpenAIInvalidPromptPolicy(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		wantHit bool
	}{
		{
			name:    "top-level usage policy invalid_prompt",
			payload: `{"error":{"code":"invalid_prompt","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy. Please try again with a different prompt","type":"invalid_request_error"}}`,
			wantHit: true,
		},
		{
			name:    "response.failed usage policy invalid_prompt",
			payload: `{"type":"response.failed","response":{"status":"failed","error":{"code":"invalid_prompt","message":"Invalid prompt: we've limited access to this content for safety reasons."}}}`,
			wantHit: true,
		},
		{
			name:    "json schema format invalid_prompt excluded",
			payload: `{"error":{"code":"invalid_prompt","message":"Response input messages must contain the word 'json' in some form"}}`,
			wantHit: false,
		},
		{
			name:    "cyber_policy excluded",
			payload: `{"error":{"code":"cyber_policy","message":"Request blocked by cyber-security policy"}}`,
			wantHit: false,
		},
		{
			name:    "empty payload",
			payload: ``,
			wantHit: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hit, msg := detectOpenAIInvalidPromptPolicy([]byte(tc.payload))
			require.Equal(t, tc.wantHit, hit)
			if tc.wantHit {
				require.NotEmpty(t, msg)
			}
		})
	}
}

func TestInvalidPromptSessionBlock_24hIsolationAndFallback(t *testing.T) {
	ctx := context.Background()
	cache := &ttlRecordingCyberBlockStore{}
	settingSvc := &SettingService{
		settingRepo: &fakeSettingRepo{vals: map[string]string{
			SettingKeyCyberSessionBlockEnabled:    "true",
			SettingKeyCyberSessionBlockTTLSeconds: "3600",
		}},
	}
	svc := &OpenAIGatewayService{
		cache:          cache,
		settingService: settingSvc,
	}

	const resellerAPIKeyID int64 = 86
	cBad, bodyBad := newCyberBlockTestCtx(map[string]string{"session_id": "bad-session-1"}, `{"input":"bad prompt"}`)
	badIdentity := ResolveCyberSessionIdentity(resellerAPIKeyID, cBad, bodyBad)
	require.True(t, badIdentity.Resolved())

	svc.MarkInvalidPromptSessionBlockedForRequest(ctx, resellerAPIKeyID, badIdentity, bodyBad)
	require.Equal(t, 24*time.Hour, cache.lastTTL, "invalid_prompt session block must use 24h TTL")

	// Same session on same API key is blocked (even with a different follow-up body).
	cRetry, bodyRetry := newCyberBlockTestCtx(map[string]string{"session_id": "bad-session-1"}, `{"input":"try again"}`)
	retryIdentity := ResolveCyberSessionIdentity(resellerAPIKeyID, cRetry, bodyRetry)
	require.NotEmpty(t, svc.FindInvalidPromptSessionBlockedForIdentityAndBody(ctx, resellerAPIKeyID, retryIdentity, bodyRetry))

	// Namespace isolation: must NOT show up as a cyber_policy block.
	require.Empty(t, svc.FindCyberSessionBlockedForIdentityAndBody(ctx, resellerAPIKeyID, retryIdentity, bodyRetry))

	// Another end-user session sharing the SAME reseller API key is unaffected.
	cOther, bodyOther := newCyberBlockTestCtx(map[string]string{"session_id": "good-session-2"}, `{"input":"normal code review"}`)
	otherIdentity := ResolveCyberSessionIdentity(resellerAPIKeyID, cOther, bodyOther)
	require.Empty(t, svc.FindInvalidPromptSessionBlockedForIdentityAndBody(ctx, resellerAPIKeyID, otherIdentity, bodyOther))

	// Anonymous request (no explicit session_id) falls back to content fingerprint.
	cAnon, bodyAnon := newCyberBlockTestCtx(nil, `{"input":"exact anonymous bad prompt"}`)
	anonIdentity := ResolveCyberSessionIdentity(resellerAPIKeyID, cAnon, bodyAnon)
	require.False(t, anonIdentity.Resolved())
	svc.MarkInvalidPromptSessionBlockedForRequest(ctx, resellerAPIKeyID, anonIdentity, bodyAnon)
	require.NotEmpty(t, svc.FindInvalidPromptSessionBlockedForIdentityAndBody(ctx, resellerAPIKeyID, anonIdentity, bodyAnon))

	cAnonDiff, bodyAnonDiff := newCyberBlockTestCtx(nil, `{"input":"completely different prompt"}`)
	anonDiffIdentity := ResolveCyberSessionIdentity(resellerAPIKeyID, cAnonDiff, bodyAnonDiff)
	require.Empty(t, svc.FindInvalidPromptSessionBlockedForIdentityAndBody(ctx, resellerAPIKeyID, anonDiffIdentity, bodyAnonDiff))
}

func TestInvalidPromptPolicyMark_ClearAndUpstreamSessionBlocked(t *testing.T) {
	c, _ := newCyberBlockTestCtx(nil, `{}`)
	_, ok := GetOpsInvalidPromptPolicy(c)
	require.False(t, ok)

	MarkOpsInvalidPromptPolicy(c, "first reason")
	MarkOpsInvalidPromptPolicy(c, "second reason")
	msg, ok := GetOpsInvalidPromptPolicy(c)
	require.True(t, ok)
	require.Equal(t, "first reason", msg)

	ClearOpsInvalidPromptPolicy(c)
	_, ok = GetOpsInvalidPromptPolicy(c)
	require.False(t, ok)

	upstreamBlocked := []byte(`{"error":{"type":"permission_error","code":"session_blocked_by_invalid_prompt","message":"blocked"}}`)
	require.True(t, isOpenAIUpstreamSessionBlocked(upstreamBlocked))
	require.Equal(t, http.StatusForbidden, openAIUpstreamSessionBlockedStatus(upstreamBlocked, 0))

	deviceBlocked := []byte(`{"error":{"type":"permission_error","code":"device_blocked_by_invalid_prompt","message":"blocked"}}`)
	require.True(t, isOpenAIUpstreamSessionBlocked(deviceBlocked))
	require.Equal(t, http.StatusForbidden, openAIUpstreamSessionBlockedStatus(deviceBlocked, 0))
}

func TestInvalidPromptDeviceBlock_ThresholdAndBodyMetadataExtraction(t *testing.T) {
	ctx := context.Background()
	cache := &ttlRecordingCyberBlockStore{}
	settingSvc := &SettingService{
		settingRepo: &fakeSettingRepo{vals: map[string]string{
			SettingKeyCyberSessionBlockEnabled: "true",
		}},
	}
	svc := &OpenAIGatewayService{
		cache:          cache,
		settingService: settingSvc,
	}

	const apiKeyID int64 = 86
	const badDevice = "inst-ubuntu-1111-2222-3333"
	const goodDevice = "inst-normal-9999-8888-7777"

	// Hit 1 & 2 across distinct sessions should NOT block a brand-new session yet.
	for i, sess := range []string{"sess-1", "sess-2"} {
		c, body := newCyberBlockTestCtx(map[string]string{
			"session_id":              sess,
			"x-codex-installation-id": badDevice,
		}, `{"input":"bad"}`)
		id := ResolveCyberSessionIdentity(apiKeyID, c, body)
		svc.MarkInvalidPromptBlockedForRequest(ctx, apiKeyID, id, c, body)

		cNew, bodyNew := newCyberBlockTestCtx(map[string]string{
			"session_id":              "sess-fresh",
			"x-codex-installation-id": badDevice,
		}, `{"input":"fresh"}`)
		idNew := ResolveCyberSessionIdentity(apiKeyID, cNew, bodyNew)
		matched, isDevice := svc.FindInvalidPromptBlockedForRequest(ctx, apiKeyID, idNew, cNew, bodyNew)
		require.Empty(t, matched, "hit %d must not block brand-new session yet", i+1)
		require.False(t, isDevice)
	}

	// Hit 3 (via body client_metadata) crosses the threshold -> device blocked for 24h!
	c3, body3 := newCyberBlockTestCtx(map[string]string{
		"session_id": "sess-3",
	}, `{"input":"bad","client_metadata":{"x-codex-installation-id":"`+badDevice+`"}}`)
	id3 := ResolveCyberSessionIdentity(apiKeyID, c3, body3)
	svc.MarkInvalidPromptBlockedForRequest(ctx, apiKeyID, id3, c3, body3)
	require.Equal(t, 24*time.Hour, cache.lastTTL)

	// Brand-new session from the SAME installation is now device-blocked.
	c4, body4 := newCyberBlockTestCtx(map[string]string{
		"session_id":              "sess-4",
		"x-codex-installation-id": badDevice,
	}, `{"input":"attempt 4"}`)
	id4 := ResolveCyberSessionIdentity(apiKeyID, c4, body4)
	matched, isDevice := svc.FindInvalidPromptBlockedForRequest(ctx, apiKeyID, id4, c4, body4)
	require.NotEmpty(t, matched)
	require.True(t, isDevice)

	// Different installation on the SAME reseller API key is completely unaffected.
	cGood, bodyGood := newCyberBlockTestCtx(map[string]string{
		"session_id":              "sess-good",
		"x-codex-installation-id": goodDevice,
	}, `{"input":"hello"}`)
	idGood := ResolveCyberSessionIdentity(apiKeyID, cGood, bodyGood)
	matchedGood, isDeviceGood := svc.FindInvalidPromptBlockedForRequest(ctx, apiKeyID, idGood, cGood, bodyGood)
	require.Empty(t, matchedGood)
	require.False(t, isDeviceGood)
}
