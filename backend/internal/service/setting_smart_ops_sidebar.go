package service

import "encoding/json"

const SettingKeySmartOpsHiddenMenuItems = "smart_ops_hidden_menu_items"

// New installations keep channel configuration, account quality,
// priority scheduling, and pelican tests visible by default in the smart operations group.
// Keep this list aligned with frontend/src/constants/smartOpsMenu.ts.
func defaultSmartOpsHiddenMenuItems() []string {
	return []string{
		"/admin/lottery",
		"/admin/qqbot/overview",
		"/admin/request-captures",
		"/admin/oauth-apps",
		"/admin/ai-ops",
		"/admin/usage-discount",
		"/admin/load-balancer",
		"/admin/token-guard-v2",
		"/admin/auto-config",
		"/admin/media-generation",
		"/admin/announcements",
		"/admin/redeem",
		"/admin/promo-codes",
	}
}

// Unknown paths are retained for forward compatibility; navigation only consults
// this list for the smart operations group. No runtime feature consumes it.
func normalizeSmartOpsHiddenMenuItems(items []string) []string {
	result := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		switch item {
		case "", "/admin/channel-operations", "/admin/profit-operations", "/admin/account-ops":
			continue
		}
		if !seen[item] {
			result = append(result, item)
			seen[item] = true
		}
	}
	return result
}

func parseSmartOpsHiddenMenuItems(raw string) []string {
	var items []string
	if json.Unmarshal([]byte(raw), &items) != nil || items == nil {
		return defaultSmartOpsHiddenMenuItems()
	}
	return normalizeSmartOpsHiddenMenuItems(items)
}
