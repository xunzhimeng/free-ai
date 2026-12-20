//go:build unit

package admin

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateOpsAlertRulePayload_AllowsTenMinuteWindow(t *testing.T) {
	t.Parallel()

	for _, w := range []int{1, 5, 10, 15, 30, 60} {
		raw := map[string]json.RawMessage{
			"name":              json.RawMessage(`"成功率过低"`),
			"metric_type":       json.RawMessage(`"success_rate"`),
			"operator":          json.RawMessage(`"<"`),
			"threshold":         json.RawMessage(`95`),
			"window_minutes":    json.RawMessage(jsonInt(w)),
			"sustained_minutes": json.RawMessage(`10`),
		}
		got, err := validateOpsAlertRulePayload(raw)
		require.NoError(t, err)
		require.Equal(t, w, got.WindowMinutes)
	}

	rawInvalid := map[string]json.RawMessage{
		"name":           json.RawMessage(`"invalid"`),
		"metric_type":    json.RawMessage(`"error_rate"`),
		"operator":       json.RawMessage(`">"`),
		"threshold":      json.RawMessage(`20`),
		"window_minutes": json.RawMessage(`7`),
	}
	_, err := validateOpsAlertRulePayload(rawInvalid)
	require.Error(t, err)
	require.Contains(t, err.Error(), "10")
}

func jsonInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}
