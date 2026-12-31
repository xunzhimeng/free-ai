package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRedeemCodeExpiry(t *testing.T) {
	now := time.Now().UTC()
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	tests := []struct {
		name        string
		code        RedeemCode
		wantExpired bool
		wantCanUse  bool
	}{
		{
			name:        "unused without expiry can be used",
			code:        RedeemCode{Status: StatusUnused},
			wantExpired: false,
			wantCanUse:  true,
		},
		{
			name:        "unused before expiry can be used",
			code:        RedeemCode{Status: StatusUnused, ExpiresAt: &future},
			wantExpired: false,
			wantCanUse:  true,
		},
		{
			name:        "unused after expiry cannot be used",
			code:        RedeemCode{Status: StatusUnused, ExpiresAt: &past},
			wantExpired: true,
			wantCanUse:  false,
		},
		{
			name:        "explicit expired status is expired",
			code:        RedeemCode{Status: StatusExpired},
			wantExpired: true,
			wantCanUse:  false,
		},
		{
			name:        "used code remains used even after expiry time",
			code:        RedeemCode{Status: StatusUsed, ExpiresAt: &past},
			wantExpired: false,
			wantCanUse:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.wantExpired, tt.code.IsExpiredAt(now))
			require.Equal(t, tt.wantCanUse, tt.code.CanUse())
		})
	}
}

func TestRedeemCodeUsageLimitHelpers(t *testing.T) {
	legacyUnused := RedeemCode{Status: StatusUnused}
	require.Equal(t, 1, legacyUnused.EffectiveMaxUses())
	require.False(t, legacyUnused.IsMultiUse())
	require.False(t, legacyUnused.IsUnlimitedUses())
	require.Equal(t, 0, legacyUnused.EffectiveUsedCount())
	require.False(t, legacyUnused.HasUsages())
	require.True(t, legacyUnused.CanUse())

	legacyUsed := RedeemCode{Status: StatusUsed}
	require.Equal(t, 1, legacyUsed.EffectiveUsedCount())
	require.True(t, legacyUsed.HasUsages())
	require.False(t, legacyUsed.CanUse())

	sharedLimited := RedeemCode{Status: StatusUnused, MaxUses: 5, UsedCount: 2, PerUserLimit: 1}
	require.Equal(t, 5, sharedLimited.EffectiveMaxUses())
	require.True(t, sharedLimited.IsMultiUse())
	require.False(t, sharedLimited.IsUnlimitedUses())
	require.True(t, sharedLimited.HasUsages())
	require.True(t, sharedLimited.CanUse())

	sharedExhausted := RedeemCode{Status: StatusUnused, MaxUses: 5, UsedCount: 5}
	require.False(t, sharedExhausted.CanUse())

	sharedUnlimited := RedeemCode{Status: StatusUnused, MaxUses: RedeemCodeMaxUsesUnlimited, UsedCount: 999}
	require.True(t, sharedUnlimited.IsMultiUse())
	require.True(t, sharedUnlimited.IsUnlimitedUses())
	require.True(t, sharedUnlimited.CanUse())

	require.True(t, ValidCustomRedeemCode("WELCOME_2026-VIP"))
	require.False(t, ValidCustomRedeemCode("ab"))
	require.False(t, ValidCustomRedeemCode("bad code!"))

	require.True(t, ValidRedeemBatchKey("B-20261231-A1B2C3D4"))
	require.True(t, ValidRedeemBatchKey("campaign:spring_2026.v1"))
	require.False(t, ValidRedeemBatchKey("bad key with space"))

	key, err := GenerateRedeemBatchKey()
	require.NoError(t, err)
	require.True(t, ValidRedeemBatchKey(key))
}
