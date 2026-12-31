package service

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
)

var (
	redeemCustomCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)
	redeemBatchKeyPattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)
)

const (
	RedeemCodeMaxUsesUnlimited = -1
	RedeemCodeMaxUsesLimit     = 1000000
)

type RedeemCode struct {
	ID           int64
	Code         string
	Type         string
	Value        float64
	Status       string
	UsedBy       *int64
	UsedAt       *time.Time
	Notes        string
	CreatedAt    time.Time
	ExpiresAt    *time.Time
	MaxUses      int
	UsedCount    int
	PerUserLimit int
	BatchKey     string

	// AutoCredit is populated only for the admin balance-history projection.
	AutoCredit *AutoCreditBalanceHistory

	GroupID      *int64
	ValidityDays int

	User  *User
	Group *Group
}

// RedeemCodeUsage represents a recorded redemption event for a redeem code.
type RedeemCodeUsage struct {
	ID           int64
	RedeemCodeID int64
	UserID       int64
	BatchKey     string
	UsedAt       time.Time
	User         *User
}

func (r *RedeemCode) EffectiveMaxUses() int {
	if r == nil || r.MaxUses == 0 {
		return 1
	}
	return r.MaxUses
}

func (r *RedeemCode) IsUnlimitedUses() bool {
	return r != nil && r.MaxUses < 0
}

func (r *RedeemCode) IsMultiUse() bool {
	return r != nil && (r.MaxUses < 0 || r.MaxUses > 1)
}

func (r *RedeemCode) EffectiveUsedCount() int {
	if r == nil {
		return 0
	}
	if r.UsedCount > 0 {
		return r.UsedCount
	}
	if r.Status == StatusUsed && !r.IsMultiUse() {
		return 1
	}
	return 0
}

func (r *RedeemCode) HasUsages() bool {
	return r != nil && (r.Status == StatusUsed || r.UsedCount > 0)
}

func (r *RedeemCode) IsUsed() bool {
	return r.Status == StatusUsed
}

func (r *RedeemCode) IsExpired() bool {
	return r.IsExpiredAt(time.Now())
}

func (r *RedeemCode) IsExpiredAt(now time.Time) bool {
	if r == nil {
		return false
	}
	if r.Status == StatusExpired {
		return true
	}
	return r.Status == StatusUnused && r.ExpiresAt != nil && !r.ExpiresAt.After(now)
}

func (r *RedeemCode) CanUse() bool {
	if r == nil || r.Status != StatusUnused || r.IsExpired() {
		return false
	}
	if r.IsUnlimitedUses() {
		return true
	}
	return r.UsedCount < r.EffectiveMaxUses()
}

func GenerateRedeemCode() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func GenerateRedeemBatchKey() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "B-" + time.Now().UTC().Format("20060102") + "-" + strings.ToUpper(hex.EncodeToString(b)), nil
}

func ValidCustomRedeemCode(raw string) bool {
	return redeemCustomCodePattern.MatchString(raw)
}

func ValidRedeemBatchKey(raw string) bool {
	return redeemBatchKeyPattern.MatchString(raw)
}
