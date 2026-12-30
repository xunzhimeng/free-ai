package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestInvalidPromptSessionBlock_HandlerIsolationAndAllowlist(t *testing.T) {
	cache := testutil.NewRedisGatewayCache(t)
	h := newCyberIdentityAdmissionTestHandlerWithCache(map[string]string{
		service.SettingKeyCyberSessionBlockEnabled:          "true",
		service.SettingKeyCyberSessionIdentityStrictEnabled: "false",
		service.SettingKeyCyberPolicyUserAllowlist:          "13",
	}, cache)
	// Reseller API key (e.g. user_id=13), even if in cyber_policy allowlist,
	// still gets offending sessions isolated on invalid_prompt without affecting
	// other sessions on the same API key.
	apiKey := &service.APIKey{ID: 86, UserID: 13, User: &service.User{ID: 13}}

	newReq := func(session, body string) (*gin.Context, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		if session != "" {
			c.Request.Header.Set("session_id", session)
		}
		return c, rec
	}

	// First request hits invalid_prompt and is marked by the service layer.
	cHit, _ := newReq("07413dc868a87b7b", `{"input":"violating prompt"}`)
	service.MarkOpsInvalidPromptPolicy(cHit, "Invalid prompt: your prompt was flagged as potentially violating our usage policy.")
	require.True(t, h.recordInvalidPromptPolicyIfMarked(cHit, apiKey, []byte(`{"input":"violating prompt"}`)))
	// Cyber policy mark must remain untouched (never triggers user-level cyber moderation).
	require.Nil(t, service.GetOpsCyberPolicy(cHit))

	// Retry on the SAME session is rejected locally with 403 session_blocked_by_invalid_prompt.
	cBlocked, recBlocked := newReq("07413dc868a87b7b", `{"input":"retry in same session"}`)
	require.True(t, h.rejectIfCyberSessionBlocked(cBlocked, apiKey, []byte(`{"input":"retry in same session"}`), "gpt-5.4", cyberBlockFormatResponses))
	require.Equal(t, http.StatusForbidden, recBlocked.Code)
	require.Equal(t, service.InvalidPromptSessionBlockedErrorCode, gjson.Get(recBlocked.Body.String(), "error.code").String())
	require.Equal(t, "permission_error", gjson.Get(recBlocked.Body.String(), "error.type").String())
	require.Contains(t, recBlocked.Body.String(), "24")

	// Another user's session on the SAME reseller API key passes through untouched.
	cOther, recOther := newReq("other-normal-user-session", `{"input":"normal coding task"}`)
	require.False(t, h.rejectIfCyberSessionBlocked(cOther, apiKey, []byte(`{"input":"normal coding task"}`), "gpt-5.4", cyberBlockFormatResponses))
	require.False(t, cOther.Writer.Written())
	require.Equal(t, http.StatusOK, recOther.Code)
}

func TestInvalidPromptDeviceBlock_EndToEndRedisHandler(t *testing.T) {
	cache := testutil.NewRedisGatewayCache(t)
	h := newCyberIdentityAdmissionTestHandlerWithCache(map[string]string{
		service.SettingKeyCyberSessionBlockEnabled:          "true",
		service.SettingKeyCyberSessionIdentityStrictEnabled: "false",
	}, cache)
	apiKey := &service.APIKey{ID: 86, UserID: 13, User: &service.User{ID: 13}}

	newReq := func(session, installationID, body string) (*gin.Context, *httptest.ResponseRecorder) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		if session != "" {
			c.Request.Header.Set("session_id", session)
		}
		if installationID != "" {
			c.Request.Header.Set("x-codex-installation-id", installationID)
		}
		return c, rec
	}

	const badDevice = "7a2b3c4d-1111-4222-8333-444455556666"
	const innocentDevice = "9f8e7d6c-aaaa-4bbb-8ccc-ddddeeeeffff"

	// 3 separate sessions from the same installation hit invalid_prompt.
	for _, sess := range []string{"s1", "s2", "s3"} {
		c, _ := newReq(sess, badDevice, `{"input":"bad"}`)
		service.MarkOpsInvalidPromptPolicy(c, "Invalid prompt: your prompt was flagged as potentially violating our usage policy.")
		require.True(t, h.recordInvalidPromptPolicyIfMarked(c, apiKey, []byte(`{"input":"bad"}`)))
	}

	// Session s4 (brand-new session!) from the SAME offending installation is now rejected as device-blocked.
	c4, rec4 := newReq("s4-brand-new", badDevice, `{"input":"brand new attempt"}`)
	require.True(t, h.rejectIfCyberSessionBlocked(c4, apiKey, []byte(`{"input":"brand new attempt"}`), "gpt-5.4", cyberBlockFormatResponses))
	require.Equal(t, http.StatusForbidden, rec4.Code)
	require.Equal(t, service.InvalidPromptDeviceBlockedErrorCode, gjson.Get(rec4.Body.String(), "error.code").String())
	require.Equal(t, "permission_error", gjson.Get(rec4.Body.String(), "error.type").String())

	// An innocent user sharing the SAME reseller API key (user_id=13) is completely unaffected.
	cGood, recGood := newReq("good-session", innocentDevice, `{"input":"normal request"}`)
	require.False(t, h.rejectIfCyberSessionBlocked(cGood, apiKey, []byte(`{"input":"normal request"}`), "gpt-5.4", cyberBlockFormatResponses))
	require.False(t, cGood.Writer.Written())
	require.Equal(t, http.StatusOK, recGood.Code)
}
