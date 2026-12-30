package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	opsInvalidPromptPolicyKey             = "ops_invalid_prompt_policy"
	defaultInvalidPromptSessionBlockTTL   = 24 * time.Hour
	defaultInvalidPromptDeviceBlockWindow = time.Hour
	defaultInvalidPromptDeviceBlockTTL    = 24 * time.Hour
	defaultInvalidPromptDeviceThreshold   = int64(3)

	InvalidPromptSessionBlockedErrorCode = "session_blocked_by_invalid_prompt"
	InvalidPromptSessionBlockedClientMsg = "该会话因触发上游提示词安全策略已被屏蔽 24 小时，请开启新会话 / This session is blocked for 24 hours after an invalid_prompt policy rejection, please start a new session"

	InvalidPromptDeviceBlockedErrorCode = "device_blocked_by_invalid_prompt"
	InvalidPromptDeviceBlockedClientMsg = "该终端因多次触发上游提示词安全策略已被临时屏蔽 24 小时 / This device is blocked for 24 hours after repeated invalid_prompt policy rejections"
)

// InvalidPromptDeviceCounterStore tracks per-(api_key, installation_id)
// invalid_prompt policy hits within a rolling window without altering the
// shared GatewayCache interface.
type InvalidPromptDeviceCounterStore interface {
	IncrementInvalidPromptDeviceHits(ctx context.Context, key string, window time.Duration) (int64, error)
}

var openAIInstallationIDHeaders = []string{
	"x-codex-installation-id",
	"installation_id",
	"installation-id",
}

// detectOpenAIInvalidPromptPolicy recognizes OpenAI usage-policy / safety
// rejections that return error.code=="invalid_prompt". Schema/format developer
// errors (e.g. "Response input messages must contain the word 'json'") are
// excluded so only genuine policy rejections trigger session/device blocking.
func detectOpenAIInvalidPromptPolicy(payload []byte) (bool, string) {
	if len(payload) == 0 {
		return false, ""
	}
	code := gjson.GetBytes(payload, "error.code").String()
	if code == "" {
		code = gjson.GetBytes(payload, "response.error.code").String()
	}
	if !strings.EqualFold(strings.TrimSpace(code), "invalid_prompt") {
		return false, ""
	}
	msg := gjson.GetBytes(payload, "error.message").String()
	if msg == "" {
		msg = gjson.GetBytes(payload, "response.error.message").String()
	}
	msg = strings.TrimSpace(msg)
	lowerMsg := strings.ToLower(msg)
	if !strings.Contains(lowerMsg, "usage policy") &&
		!strings.Contains(lowerMsg, "safety") &&
		!strings.Contains(lowerMsg, "violat") &&
		!strings.Contains(lowerMsg, "flagged") {
		return false, ""
	}
	return true, msg
}

// MarkOpsInvalidPromptPolicy records that the current request/turn hit an
// upstream invalid_prompt policy rejection (first write wins per turn).
func MarkOpsInvalidPromptPolicy(c *gin.Context, message string) {
	if c == nil {
		return
	}
	if _, exists := GetOpsInvalidPromptPolicy(c); exists {
		return
	}
	c.Set(opsInvalidPromptPolicyKey, strings.TrimSpace(message))
}

// GetOpsInvalidPromptPolicy reports whether the current request/turn hit an
// upstream invalid_prompt policy rejection.
func GetOpsInvalidPromptPolicy(c *gin.Context) (string, bool) {
	if c == nil {
		return "", false
	}
	v, ok := c.Get(opsInvalidPromptPolicyKey)
	if !ok {
		return "", false
	}
	msg, ok := v.(string)
	if !ok {
		return "", false
	}
	return msg, true
}

// ClearOpsInvalidPromptPolicy clears the per-turn invalid_prompt marker on WS
// multi-turn connections.
func ClearOpsInvalidPromptPolicy(c *gin.Context) {
	if c == nil {
		return
	}
	c.Set(opsInvalidPromptPolicyKey, nil)
}

func markOpenAIInvalidPromptPolicyEvent(c *gin.Context, payload []byte) bool {
	hit, msg := detectOpenAIInvalidPromptPolicy(payload)
	if !hit {
		return false
	}
	MarkOpsInvalidPromptPolicy(c, msg)
	return true
}

func invalidPromptSessionBlockKeyFromCyberKey(cyberBlockKey string) string {
	cyberBlockKey = strings.TrimSpace(cyberBlockKey)
	if cyberBlockKey == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("invalid-prompt-session:v1|cyber_key=" + cyberBlockKey))
	return hex.EncodeToString(sum[:])
}

func invalidPromptFingerprintKey(apiKeyID int64, body []byte) string {
	fp := CyberRequestFingerprintKey(apiKeyID, body)
	if fp == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("invalid-prompt-fingerprint:v1|fp=" + fp))
	return hex.EncodeToString(sum[:])
}

// extractOpenAIInstallationID extracts a high-entropy per-device Codex
// installation identifier from request headers or client_metadata. It never
// falls back to IP or User-Agent so resellers sharing an API key/IP never have
// unrelated end-users affected.
func extractOpenAIInstallationID(c *gin.Context, body []byte) string {
	if c != nil && c.Request != nil {
		for _, header := range openAIInstallationIDHeaders {
			if v := sanitizeSessionID(c.GetHeader(header)); len(v) >= 8 {
				return v
			}
		}
	}
	if len(body) > 0 && bytes.Contains(body, []byte("client_metadata")) {
		for _, path := range []string{
			"client_metadata.x-codex-installation-id",
			"client_metadata.installation_id",
			"response.client_metadata.x-codex-installation-id",
			"response.client_metadata.installation_id",
		} {
			res := gjson.GetBytes(body, path)
			if res.Type == gjson.String {
				if v := sanitizeSessionID(res.String()); len(v) >= 8 {
					return v
				}
			}
		}
	}
	return ""
}

func invalidPromptDeviceBlockKey(apiKeyID int64, installationID string) string {
	if apiKeyID <= 0 || installationID == "" {
		return ""
	}
	raw := "invalid-prompt-device:v1|api_key=" + strconv.FormatInt(apiKeyID, 10) + "|installation=" + installationID
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *OpenAIGatewayService) invalidPromptDeviceCounterStore() InvalidPromptDeviceCounterStore {
	if s == nil || s.cache == nil {
		return nil
	}
	store, ok := s.cache.(InvalidPromptDeviceCounterStore)
	if !ok {
		return nil
	}
	return store
}

// InvalidPromptSessionBlockTTL returns the block duration (24h) for sessions
// that trigger an upstream invalid_prompt policy rejection.
func (s *OpenAIGatewayService) InvalidPromptSessionBlockTTL() time.Duration {
	return defaultInvalidPromptSessionBlockTTL
}

// MarkInvalidPromptSessionBlockedForRequest blocks only the offending
// (api_key_id, explicit session_id/thread_id) — or exact content fingerprint
// fallback when no explicit session ID is supplied — for 24 hours.
func (s *OpenAIGatewayService) MarkInvalidPromptSessionBlockedForRequest(ctx context.Context, apiKeyID int64, identity CyberSessionIdentityResolution, body []byte) {
	s.MarkInvalidPromptBlockedForRequest(ctx, apiKeyID, identity, nil, body)
}

// MarkInvalidPromptBlockedForRequest blocks the offending session for 24h
// immediately (Option A) and, when a per-device installation_id is present,
// increments the 1h hit counter for that installation and blocks the device
// for 24h once it reaches 3 hits within 1h (Option B). Reseller accounts and
// other end-users sharing the same API key are never affected.
func (s *OpenAIGatewayService) MarkInvalidPromptBlockedForRequest(ctx context.Context, apiKeyID int64, identity CyberSessionIdentityResolution, c *gin.Context, body []byte) {
	if s == nil || apiKeyID <= 0 {
		return
	}
	enabled, _ := s.CyberSessionBlockRuntime(ctx)
	if !enabled {
		return
	}
	store := s.cyberSessionBlockStore()
	if store == nil {
		return
	}
	keys := make([]string, 0, 1)
	if key := invalidPromptSessionBlockKeyFromCyberKey(identity.BlockKey); key != "" {
		keys = append(keys, key)
	} else if key := invalidPromptFingerprintKey(apiKeyID, body); key != "" {
		keys = append(keys, key)
	}
	if len(keys) > 0 {
		if err := store.SetCyberSessionBlocked(ctx, "", keys, s.InvalidPromptSessionBlockTTL()); err != nil {
			logger.LegacyPrintf("service.openai_gateway", "invalid_prompt session block write failed: err=%v", err)
		}
	}

	installationID := extractOpenAIInstallationID(c, body)
	if installationID == "" {
		return
	}
	counterStore := s.invalidPromptDeviceCounterStore()
	if counterStore == nil {
		return
	}
	deviceKey := invalidPromptDeviceBlockKey(apiKeyID, installationID)
	hits, err := counterStore.IncrementInvalidPromptDeviceHits(ctx, deviceKey, defaultInvalidPromptDeviceBlockWindow)
	if err != nil {
		logger.LegacyPrintf("service.openai_gateway", "invalid_prompt device hit increment failed: api_key_id=%d err=%v", apiKeyID, err)
		return
	}
	if hits >= defaultInvalidPromptDeviceThreshold {
		if err := store.SetCyberSessionBlocked(ctx, "", []string{deviceKey}, defaultInvalidPromptDeviceBlockTTL); err != nil {
			logger.LegacyPrintf("service.openai_gateway", "invalid_prompt device block write failed: api_key_id=%d err=%v", apiKeyID, err)
			return
		}
		logger.LegacyPrintf("service.openai_gateway", "invalid_prompt device blocked for 24h: api_key_id=%d hits=%d", apiKeyID, hits)
	}
}

// FindInvalidPromptSessionBlockedForIdentityAndBody checks whether this
// session (or exact request content fingerprint when no session ID is present)
// is currently blocked after an invalid_prompt policy rejection.
func (s *OpenAIGatewayService) FindInvalidPromptSessionBlockedForIdentityAndBody(ctx context.Context, apiKeyID int64, identity CyberSessionIdentityResolution, body []byte) string {
	matched, _ := s.FindInvalidPromptBlockedForRequest(ctx, apiKeyID, identity, nil, body)
	return matched
}

// FindInvalidPromptBlockedForRequest checks both device-level (Option B) and
// session/fingerprint-level (Option A) invalid_prompt blocks in a single Redis
// MGet round-trip. Returns (matchedKey, isDeviceBlock).
func (s *OpenAIGatewayService) FindInvalidPromptBlockedForRequest(ctx context.Context, apiKeyID int64, identity CyberSessionIdentityResolution, c *gin.Context, body []byte) (string, bool) {
	if s == nil || apiKeyID <= 0 {
		return "", false
	}
	enabled, _ := s.CyberSessionBlockRuntime(ctx)
	if !enabled {
		return "", false
	}
	store := s.cyberSessionBlockStore()
	if store == nil {
		return "", false
	}
	keys := make([]string, 0, 3)
	deviceKey := ""
	if installationID := extractOpenAIInstallationID(c, body); installationID != "" {
		deviceKey = invalidPromptDeviceBlockKey(apiKeyID, installationID)
		if deviceKey != "" {
			keys = append(keys, deviceKey)
		}
	}
	if key := invalidPromptSessionBlockKeyFromCyberKey(identity.BlockKey); key != "" {
		keys = append(keys, key)
	}
	if fingerprintKey := invalidPromptFingerprintKey(apiKeyID, body); fingerprintKey != "" {
		keys = append(keys, fingerprintKey)
	}
	if len(keys) == 0 {
		return "", false
	}
	matched, err := store.FindCyberSessionBlocked(ctx, keys)
	if err != nil {
		logger.LegacyPrintf("service.openai_gateway", "invalid_prompt block read failed: err=%v", err)
		return "", false
	}
	if matched == "" {
		return "", false
	}
	return matched, deviceKey != "" && matched == deviceKey
}
