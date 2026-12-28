package service

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	siwcNotEligibleCode           = "subscription_sharing_user_not_eligible"
	siwcUnsupportedCapabilityCode = "subscription_sharing_unsupported_capability"
	siwcUsageLimitExceededCode    = "subscription_sharing_usage_limit_exceeded"
	siwcNotEligibleMessage        = "ChatGPT plan usage is unavailable for the selected user, workspace, or policy. Review SIWC eligibility before trying again."

	// OpenAISIWCUnsupportedCapabilityReason marks a request-scoped SIWC
	// capability rejection (unsupported input items or content modalities).
	// Failover switches to another account without penalizing the relay.
	OpenAISIWCUnsupportedCapabilityReason GatewayFailureReason = "openai_siwc_unsupported_capability"
	// OpenAISIWCUsageLimitExceededReason marks a ChatGPT Subscription Sharing
	// usage limit rejection (which OpenAI emits as HTTP 400 / invalid_request_error
	// or a pre-output SSE failure). Failover switches away from the exhausted SIWC
	// route without permanently disabling a mixed API-key relay account.
	OpenAISIWCUsageLimitExceededReason GatewayFailureReason = "openai_siwc_usage_limit_exceeded"
)

func extractSIWCErrorFields(body []byte) (code, errType, message string, ok bool) {
	if len(body) == 0 || !gjson.ValidBytes(body) {
		return "", "", "", false
	}
	root := gjson.ParseBytes(body)
	if !root.IsObject() {
		return "", "", "", false
	}
	candidates := []gjson.Result{
		root.Get("error"),
		root.Get("response.error"),
		root.Get("error.upstream_error"),
		root.Get("response.error.upstream_error"),
	}
	for _, obj := range candidates {
		if !obj.IsObject() {
			continue
		}
		if code == "" && obj.Get("code").Type == gjson.String {
			code = strings.ToLower(strings.TrimSpace(obj.Get("code").String()))
		}
		if errType == "" && obj.Get("type").Type == gjson.String {
			errType = strings.ToLower(strings.TrimSpace(obj.Get("type").String()))
		}
		if message == "" && obj.Get("message").Type == gjson.String {
			message = strings.TrimSpace(obj.Get("message").String())
		}
	}
	return code, errType, message, code != "" || errType != "" || message != ""
}

func isSIWCUnsupportedCapabilityMessage(lowerMsg string) bool {
	if lowerMsg == "" {
		return false
	}
	return strings.HasPrefix(lowerMsg, "user subscription sharing supports text, image, and file input") ||
		strings.HasPrefix(lowerMsg, "user subscription sharing currently supports only text, image, and file")
}

func isSIWCUnsupportedCapabilityBody(body []byte) bool {
	code, errType, message, ok := extractSIWCErrorFields(body)
	if !ok {
		return false
	}
	if code == siwcUnsupportedCapabilityCode || errType == siwcUnsupportedCapabilityCode {
		return true
	}
	if (code == "" || code == "invalid_request_error") && (errType == "" || errType == "invalid_request_error") {
		return isSIWCUnsupportedCapabilityMessage(strings.ToLower(message))
	}
	return false
}

func isSIWCUnsupportedCapabilityResponse(status int, body []byte) bool {
	return status == http.StatusBadRequest && isSIWCUnsupportedCapabilityBody(body)
}

func isSIWCUsageLimitExceededBody(body []byte) bool {
	code, errType, message, ok := extractSIWCErrorFields(body)
	if !ok {
		return false
	}
	if code == siwcUsageLimitExceededCode || errType == siwcUsageLimitExceededCode {
		return true
	}
	if (code == "" || code == "invalid_request_error") && (errType == "" || errType == "invalid_request_error") {
		return strings.Contains(strings.ToLower(message), "reached their subscription sharing usage limit")
	}
	return false
}

func isSIWCUsageLimitExceededResponse(status int, body []byte) bool {
	return (status == http.StatusBadRequest || status == http.StatusTooManyRequests) && isSIWCUsageLimitExceededBody(body)
}

func isSIWCFailoverBody(body []byte) bool {
	return isSIWCUnsupportedCapabilityBody(body) || isSIWCUsageLimitExceededBody(body)
}

func isSIWCFailoverResponse(status int, body []byte) bool {
	return isSIWCUnsupportedCapabilityResponse(status, body) || isSIWCUsageLimitExceededResponse(status, body)
}

func applySIWCFailoverErrorFields(failoverErr *UpstreamFailoverError, body []byte, upstreamMsg string) bool {
	if failoverErr == nil {
		return false
	}
	switch {
	case isSIWCUnsupportedCapabilityBody(body):
		_, _, extractedMsg, _ := extractSIWCErrorFields(body)
		msg := sanitizeUpstreamErrorMessage(strings.TrimSpace(firstNonEmpty(extractedMsg, upstreamMsg)))
		if msg == "" {
			msg = "User subscription sharing does not support this request capability."
		}
		failoverErr.Stage = GatewayFailureStageRequestCompatibility
		failoverErr.Reason = OpenAISIWCUnsupportedCapabilityReason
		failoverErr.Scope = GatewayFailureScopeRequest
		failoverErr.NextAccountAction = NextAccountRetry
		failoverErr.RetryableOnSameAccount = false
		failoverErr.RequestScopedTransient = false
		failoverErr.ClientStatusCode = http.StatusBadRequest
		failoverErr.ClientMessage = msg
		return true
	case isSIWCUsageLimitExceededBody(body):
		_, _, extractedMsg, _ := extractSIWCErrorFields(body)
		msg := sanitizeUpstreamErrorMessage(strings.TrimSpace(firstNonEmpty(extractedMsg, upstreamMsg)))
		if msg == "" {
			msg = "Subscription sharing usage limit exceeded, please retry later."
		}
		failoverErr.Stage = GatewayFailureStageRequestCompatibility
		failoverErr.Reason = OpenAISIWCUsageLimitExceededReason
		failoverErr.Scope = GatewayFailureScopeRequest
		failoverErr.NextAccountAction = NextAccountRetry
		failoverErr.RetryableOnSameAccount = false
		failoverErr.RequestScopedTransient = false
		failoverErr.ClientStatusCode = http.StatusTooManyRequests
		failoverErr.ClientMessage = msg
		return true
	default:
		return false
	}
}

// Only inspect known error objects, never arbitrary nested strings or echoed
// request data. A 502 wrapper must retain structured evidence of the rejection.
func isSIWCEligibilityRejection(account *Account, status int, body []byte) bool {
	if !account.IsSIWCEnabled() || (status != http.StatusForbidden && status != http.StatusBadGateway) {
		return false
	}
	var payload struct {
		Error struct {
			Code          string `json:"code"`
			Type          string `json:"type"`
			Message       string `json:"message"`
			UpstreamError struct {
				Code string `json:"code"`
				Type string `json:"type"`
			} `json:"upstream_error"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return false
	}
	e := payload.Error
	if e.Code == siwcNotEligibleCode || e.Type == siwcNotEligibleCode || e.UpstreamError.Code == siwcNotEligibleCode || e.UpstreamError.Type == siwcNotEligibleCode {
		return true
	}
	// Legacy text is accepted only as a complete, unambiguous diagnostic in the
	// error message of a direct 403; it is never treated as evidence of risk flags.
	return status == http.StatusForbidden && strings.EqualFold(strings.TrimSpace(e.Message), "User is not eligible for subscription sharing.")
}

func writeSIWCEligibilityRejection(c *gin.Context, account *Account, resp *http.Response) error {
	MarkResponseCommitted(c)
	setOpsUpstreamError(c, resp.StatusCode, siwcNotEligibleCode, "")
	// Clear a previous attempt's optional detail, even when body logging is on.
	c.Set(OpsUpstreamErrorDetailKey, "")
	appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
		ProxyID: opsUpstreamProxyID(account), ProxyName: opsUpstreamProxyName(account),
		Platform: account.Platform, AccountID: account.ID, AccountName: account.Name,
		UpstreamStatusCode: resp.StatusCode, UpstreamRequestID: resp.Header.Get("x-request-id"),
		Passthrough: true, Kind: "siwc_eligibility", Message: siwcNotEligibleCode,
	})
	body, _ := json.Marshal(gin.H{"error": gin.H{"type": "upstream_error", "code": siwcNotEligibleCode, "message": siwcNotEligibleMessage}})
	if !writeOpenAICompactSSEBridge(c, http.StatusBadGateway, body) {
		writeOpenAIPassthroughErrorHeaders(c.Writer.Header(), nil)
		c.Data(http.StatusBadGateway, "application/json; charset=utf-8", body)
	}
	return errors.New("SIWC eligibility rejected: " + siwcNotEligibleCode)
}
