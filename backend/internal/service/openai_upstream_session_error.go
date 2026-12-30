package service

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

// ErrOpenAIUpstreamSessionBlocked marks terminal upstream session/sub-account
// isolation errors (cyber-policy freeze, upstream sub-account 401/refreshing)
// so retry loops, WS->HTTP fallbacks, and account health/scheduler scoring do
// not retry, switch channels, or penalize the relay account.
var ErrOpenAIUpstreamSessionBlocked = errors.New("upstream session blocked")

var errOpenAIUpstreamSessionBlocked = ErrOpenAIUpstreamSessionBlocked

// IsOpenAIUpstreamSessionBlockedError reports whether err represents a terminal
// upstream session/sub-account isolation error that must not be retried,
// failed over, or penalized against the relay account.
func IsOpenAIUpstreamSessionBlockedError(err error) bool {
	return errors.Is(err, errOpenAIUpstreamSessionBlocked)
}

type openAIWSSessionBlockedError struct {
	payload []byte
	message string
}

func (e *openAIWSSessionBlockedError) Error() string {
	if e == nil || strings.TrimSpace(e.message) == "" {
		return errOpenAIUpstreamSessionBlocked.Error()
	}
	return fmt.Sprintf("%s: %s", errOpenAIUpstreamSessionBlocked.Error(), strings.TrimSpace(e.message))
}

func (e *openAIWSSessionBlockedError) Unwrap() error {
	return errOpenAIUpstreamSessionBlocked
}

// An upstream relay may freeze or reject an individual conversation because of
// a cyber-policy block or an upstream sub-account auth failure/refresh window.
// None of these say anything about the relay credential's own health. Keep them
// distinct from credential errors and new cyber_policy hits so accounts are not
// penalized, retried, or failed over across channels.
func isOpenAIUpstreamSessionBlockedCode(code string) bool {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "session_blocked_by_cyber_policy",
		"session_blocked_by_invalid_prompt",
		"device_blocked_by_invalid_prompt",
		"session_account_auth_failed",
		"upstream_account_auth_failed",
		"session_account_auth_refreshing":
		return true
	default:
		return false
	}
}

func isOpenAIUpstreamSessionBlocked(body []byte) bool {
	if isOpenAIUpstreamSessionBlockedCode(gjson.GetBytes(body, "error.code").String()) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "type").String()), "response.failed") {
		return isOpenAIUpstreamSessionBlockedCode(gjson.GetBytes(body, "response.error.code").String())
	}
	return false
}

func openAIUpstreamSessionBlockedCode(body []byte) string {
	if code := strings.TrimSpace(gjson.GetBytes(body, "error.code").String()); isOpenAIUpstreamSessionBlockedCode(code) {
		return code
	}
	if strings.EqualFold(strings.TrimSpace(gjson.GetBytes(body, "type").String()), "response.failed") {
		if code := strings.TrimSpace(gjson.GetBytes(body, "response.error.code").String()); isOpenAIUpstreamSessionBlockedCode(code) {
			return code
		}
	}
	return ""
}

func openAIUpstreamSessionBlockedStatus(body []byte, fallback int) int {
	for _, path := range []string{
		"error.status_code",
		"error.status",
		"status",
		"response.error.status_code",
		"response.error.status",
	} {
		if status := int(gjson.GetBytes(body, path).Int()); status >= 400 && status <= 599 {
			return status
		}
	}
	if fallback >= 400 && fallback <= 599 {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(openAIUpstreamSessionBlockedCode(body))) {
	case "session_account_auth_refreshing":
		return http.StatusServiceUnavailable
	case "session_account_auth_failed":
		return http.StatusBadRequest
	case "session_blocked_by_cyber_policy", "session_blocked_by_invalid_prompt", "device_blocked_by_invalid_prompt":
		return http.StatusForbidden
	default:
		return http.StatusBadGateway
	}
}

func (s *OpenAIGatewayService) writeOpenAIUpstreamSessionBlockedHTTPResponse(
	c *gin.Context,
	statusCode int,
	headers http.Header,
	body []byte,
) (string, error) {
	statusCode = openAIUpstreamSessionBlockedStatus(body, statusCode)
	clientBody := body
	if !gjson.GetBytes(body, "error").IsObject() {
		if respErr := gjson.GetBytes(body, "response.error"); respErr.IsObject() {
			clientBody = []byte(`{"error":` + respErr.Raw + `}`)
		}
	}
	rawMsg := extractUpstreamErrorMessage(clientBody)
	if strings.TrimSpace(rawMsg) == "" {
		rawMsg = extractOpenAISSEErrorMessage(body)
	}
	message := sanitizeUpstreamErrorMessage(rawMsg)
	if c != nil {
		setOpsUpstreamError(c, statusCode, message, truncateString(string(body), 2048))
		if c.Writer != nil && headers != nil {
			var filter *responseheaders.CompiledHeaderFilter
			if s != nil {
				filter = s.responseHeaderFilter
			}
			writeOpenAIPassthroughResponseHeaders(c.Writer.Header(), headers, filter)
			if rawRetryAfter := strings.TrimSpace(headers.Get("Retry-After")); validOpenAIPassthroughRetryAfter(rawRetryAfter, time.Now()) {
				c.Writer.Header().Set("Retry-After", rawRetryAfter)
			}
		}
		MarkResponseCommitted(c)
		writeOpenAIUpstreamClientError(c, statusCode, clientBody, message)
	}
	return message, fmt.Errorf("%w: %s", errOpenAIUpstreamSessionBlocked, message)
}
