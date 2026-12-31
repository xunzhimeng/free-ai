package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type redeemRejectRepo struct {
	code      RedeemCode
	useCalled bool
}

func (r *redeemRejectRepo) Create(ctx context.Context, code *RedeemCode) error {
	panic("unexpected Create call")
}

func (r *redeemRejectRepo) CreateBatch(ctx context.Context, codes []RedeemCode) error {
	panic("unexpected CreateBatch call")
}

func (r *redeemRejectRepo) GetByID(ctx context.Context, id int64) (*RedeemCode, error) {
	if r.code.ID != id {
		return nil, ErrRedeemCodeNotFound
	}
	clone := r.code
	return &clone, nil
}

func (r *redeemRejectRepo) GetByCode(ctx context.Context, code string) (*RedeemCode, error) {
	if r.code.Code != code {
		return nil, ErrRedeemCodeNotFound
	}
	clone := r.code
	return &clone, nil
}

func (r *redeemRejectRepo) Update(ctx context.Context, code *RedeemCode) error {
	panic("unexpected Update call")
}

func (r *redeemRejectRepo) BatchUpdate(ctx context.Context, ids []int64, fields RedeemCodeBatchUpdateFields) (int64, error) {
	panic("unexpected BatchUpdate call")
}

func (r *redeemRejectRepo) Delete(ctx context.Context, id int64) error {
	panic("unexpected Delete call")
}

func (r *redeemRejectRepo) Use(ctx context.Context, id, userID int64) error {
	r.useCalled = true
	r.code.Status = StatusUsed
	r.code.UsedBy = &userID
	return nil
}

func (r *redeemRejectRepo) List(ctx context.Context, params pagination.PaginationParams) ([]RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected List call")
}

func (r *redeemRejectRepo) ListWithFilters(ctx context.Context, params pagination.PaginationParams, codeType, status, search string) ([]RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListWithFilters call")
}

func (r *redeemRejectRepo) ListByUser(ctx context.Context, userID int64, limit int) ([]RedeemCode, error) {
	panic("unexpected ListByUser call")
}

func (r *redeemRejectRepo) ListByUserPaginated(ctx context.Context, userID int64, params pagination.PaginationParams, codeType string) ([]RedeemCode, *pagination.PaginationResult, error) {
	panic("unexpected ListByUserPaginated call")
}

func (r *redeemRejectRepo) SumPositiveBalanceByUser(ctx context.Context, userID int64) (float64, error) {
	panic("unexpected SumPositiveBalanceByUser call")
}

func TestRedeemRejectsInvitationCodeBeforeTransaction(t *testing.T) {
	ctx := context.Background()
	redeemRepo := &redeemRejectRepo{
		code: RedeemCode{
			ID:     1,
			Code:   "INVITE-001",
			Type:   RedeemTypeInvitation,
			Status: StatusUnused,
		},
	}
	redeemService := NewRedeemService(redeemRepo, nil, nil, nil, nil, nil, nil, nil)

	got, err := redeemService.Redeem(ctx, 2, redeemRepo.code.Code)

	require.Nil(t, got)
	require.Error(t, err)
	require.True(t, infraerrors.IsBadRequest(err))
	require.Equal(t, "REDEEM_CODE_UNSUPPORTED_TYPE", infraerrors.Reason(err))
	require.Equal(t, "invitation codes can only be used during registration", infraerrors.Message(err))
	require.False(t, redeemRepo.useCalled)
	require.Equal(t, StatusUnused, redeemRepo.code.Status)
	require.Nil(t, redeemRepo.code.UsedBy)
}

type memUsageRedeemRepo struct {
	nextID      int64
	nextUsageID int64
	codes       map[int64]*RedeemCode
	byCode      map[string]*RedeemCode
	usedScopes  map[string]bool
	usages      []RedeemCodeUsage
}

func newMemUsageRedeemRepo() *memUsageRedeemRepo {
	return &memUsageRedeemRepo{
		codes:      make(map[int64]*RedeemCode),
		byCode:     make(map[string]*RedeemCode),
		usedScopes: make(map[string]bool),
	}
}

func (r *memUsageRedeemRepo) Create(_ context.Context, code *RedeemCode) error {
	if _, exists := r.byCode[code.Code]; exists {
		return ErrRedeemCodeAlreadyExists
	}
	r.nextID++
	cp := *code
	cp.ID = r.nextID
	if cp.MaxUses == 0 {
		cp.MaxUses = 1
	}
	r.codes[cp.ID] = &cp
	r.byCode[cp.Code] = &cp
	*code = cp
	return nil
}

func (r *memUsageRedeemRepo) CreateBatch(_ context.Context, _ []RedeemCode) error {
	panic("unexpected CreateBatch")
}

func (r *memUsageRedeemRepo) GetByID(_ context.Context, id int64) (*RedeemCode, error) {
	c, ok := r.codes[id]
	if !ok {
		return nil, ErrRedeemCodeNotFound
	}
	cp := *c
	return &cp, nil
}

func (r *memUsageRedeemRepo) GetByCode(_ context.Context, code string) (*RedeemCode, error) {
	c, ok := r.byCode[code]
	if !ok {
		return nil, ErrRedeemCodeNotFound
	}
	cp := *c
	return &cp, nil
}

func (r *memUsageRedeemRepo) Update(_ context.Context, code *RedeemCode) error {
	c, ok := r.codes[code.ID]
	if !ok {
		return ErrRedeemCodeNotFound
	}
	*c = *code
	return nil
}

func (r *memUsageRedeemRepo) BatchUpdate(_ context.Context, _ []int64, _ RedeemCodeBatchUpdateFields) (int64, error) {
	return 0, nil
}

func (r *memUsageRedeemRepo) Delete(_ context.Context, id int64) error {
	c, ok := r.codes[id]
	if !ok {
		return nil
	}
	if c.HasUsages() {
		return ErrRedeemCodeUsed
	}
	delete(r.byCode, c.Code)
	delete(r.codes, id)
	return nil
}

func (r *memUsageRedeemRepo) Use(_ context.Context, id, userID int64) error {
	c, ok := r.codes[id]
	if !ok || c.Status != StatusUnused {
		return ErrRedeemCodeUsed
	}
	now := time.Now()
	c.Status = StatusUsed
	c.UsedBy = &userID
	c.UsedAt = &now
	c.UsedCount++
	return nil
}

func (r *memUsageRedeemRepo) UseCode(_ context.Context, code *RedeemCode, userID int64) (int64, error) {
	c, ok := r.codes[code.ID]
	if !ok || !c.CanUse() {
		return 0, ErrRedeemCodeUsed
	}
	if c.PerUserLimit > 0 {
		scope := fmt.Sprintf("u:%d:code:%d", userID, c.ID)
		if c.BatchKey != "" {
			scope = fmt.Sprintf("u:%d:batch:%s", userID, c.BatchKey)
		}
		if r.usedScopes[scope] {
			if c.BatchKey != "" {
				return 0, ErrRedeemBatchAlreadyUsedByUser
			}
			return 0, ErrRedeemCodeAlreadyUsedByUser
		}
		r.usedScopes[scope] = true
	}
	now := time.Now()
	c.UsedCount++
	c.UsedAt = &now
	if !c.IsMultiUse() {
		c.Status = StatusUsed
		c.UsedBy = &userID
	} else if c.MaxUses > 0 && c.UsedCount >= c.MaxUses {
		c.Status = StatusUsed
	}
	r.nextUsageID++
	r.usages = append(r.usages, RedeemCodeUsage{
		ID:           r.nextUsageID,
		RedeemCodeID: c.ID,
		UserID:       userID,
		BatchKey:     c.BatchKey,
		UsedAt:       now,
	})
	return r.nextUsageID, nil
}

func (r *memUsageRedeemRepo) ListUsages(_ context.Context, codeID int64, params pagination.PaginationParams) ([]RedeemCodeUsage, *pagination.PaginationResult, error) {
	out := make([]RedeemCodeUsage, 0)
	for _, u := range r.usages {
		if u.RedeemCodeID == codeID {
			out = append(out, u)
		}
	}
	return out, &pagination.PaginationResult{Total: int64(len(out)), Page: params.Page, PageSize: params.Limit(), Pages: 1}, nil
}

func (r *memUsageRedeemRepo) List(_ context.Context, _ pagination.PaginationParams) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (r *memUsageRedeemRepo) ListWithFilters(_ context.Context, _ pagination.PaginationParams, _, _, _ string) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (r *memUsageRedeemRepo) ListByUser(_ context.Context, _ int64, _ int) ([]RedeemCode, error) {
	return nil, nil
}

func (r *memUsageRedeemRepo) ListByUserPaginated(_ context.Context, _ int64, _ pagination.PaginationParams, _ string) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}

func (r *memUsageRedeemRepo) SumPositiveBalanceByUser(_ context.Context, _ int64) (float64, error) {
	return 0, nil
}

type stubRedeemBalanceUserRepo struct {
	UserRepository
	balances map[int64]float64
}

func (u *stubRedeemBalanceUserRepo) UpdateBalance(_ context.Context, id int64, amount float64) error {
	u.balances[id] += amount
	return nil
}

func TestGenerateRedeemCodes_BatchAndSharedModes(t *testing.T) {
	ctx := context.Background()
	repo := newMemUsageRedeemRepo()
	adminSvc := &adminServiceImpl{redeemCodeRepo: repo}

	// Scenario A: batch of 3 unique codes with per-user limit auto-generates one shared batch_key.
	batchCodes, err := adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:        3,
		Type:         RedeemTypeBalance,
		Value:        10,
		PerUserLimit: 1,
	})
	require.NoError(t, err)
	require.Len(t, batchCodes, 3)
	require.NotEmpty(t, batchCodes[0].BatchKey)
	for _, c := range batchCodes {
		require.Equal(t, 1, c.MaxUses)
		require.Equal(t, 1, c.PerUserLimit)
		require.Equal(t, batchCodes[0].BatchKey, c.BatchKey)
	}

	// Scenario B: shared multi-use custom code with once-per-user.
	sharedCodes, err := adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:        1,
		Type:         RedeemTypeBalance,
		Value:        5,
		CustomCode:   "WELCOME2026",
		MaxUses:      50,
		PerUserLimit: 1,
	})
	require.NoError(t, err)
	require.Len(t, sharedCodes, 1)
	require.Equal(t, "WELCOME2026", sharedCodes[0].Code)
	require.Equal(t, 50, sharedCodes[0].MaxUses)
	require.Equal(t, 1, sharedCodes[0].PerUserLimit)
	require.Equal(t, "", sharedCodes[0].BatchKey)

	// Duplicate custom code returns conflict.
	_, err = adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:      1,
		Type:       RedeemTypeBalance,
		Value:      5,
		CustomCode: "WELCOME2026",
		MaxUses:    RedeemCodeMaxUsesUnlimited,
	})
	require.ErrorIs(t, err, ErrRedeemCodeAlreadyExists)

	// Validation errors.
	_, err = adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:      2,
		Type:       RedeemTypeBalance,
		Value:      5,
		CustomCode: "DUP_COUNT",
	})
	require.Error(t, err)
	require.Equal(t, "REDEEM_CODE_CUSTOM_CODE_COUNT_INVALID", infraerrors.Reason(err))

	_, err = adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:        1,
		Type:         RedeemTypeInvitation,
		MaxUses:      5,
		PerUserLimit: 1,
	})
	require.Error(t, err)
	require.Equal(t, "REDEEM_CODE_INVITATION_SINGLE_USE_ONLY", infraerrors.Reason(err))
}

func TestApplyRedeemTx_BatchAndSharedPerUserLimits(t *testing.T) {
	ctx := context.Background()
	repo := newMemUsageRedeemRepo()
	userRepo := &stubRedeemBalanceUserRepo{balances: map[int64]float64{}}
	adminSvc := &adminServiceImpl{redeemCodeRepo: repo}
	redeemSvc := NewRedeemService(repo, userRepo, nil, nil, nil, nil, nil, nil)

	// Scenario A: 2 distinct codes in same once-per-user batch.
	batchCodes, err := adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:        2,
		Type:         RedeemTypeBalance,
		Value:        15,
		PerUserLimit: 1,
		BatchKey:     "spring-2026",
	})
	require.NoError(t, err)

	// User 10 redeems first code in batch -> succeeds.
	require.NoError(t, redeemSvc.applyRedeemTx(ctx, 10, &batchCodes[0]))
	require.Equal(t, 15.0, userRepo.balances[10])

	// User 10 tries second code in same batch -> rejected, balance unchanged, second code still unused.
	err = redeemSvc.applyRedeemTx(ctx, 10, &batchCodes[1])
	require.ErrorIs(t, err, ErrRedeemBatchAlreadyUsedByUser)
	require.Equal(t, 15.0, userRepo.balances[10])
	secondCode, err := repo.GetByID(ctx, batchCodes[1].ID)
	require.NoError(t, err)
	require.Equal(t, StatusUnused, secondCode.Status)

	// User 20 redeems second code -> succeeds.
	require.NoError(t, redeemSvc.applyRedeemTx(ctx, 20, secondCode))
	require.Equal(t, 15.0, userRepo.balances[20])

	// Scenario B: shared multi-use code (max 2 total, 1 per user).
	sharedCodes, err := adminSvc.GenerateRedeemCodes(ctx, &GenerateRedeemCodesInput{
		Count:        1,
		Type:         RedeemTypeBalance,
		Value:        8,
		CustomCode:   "SHARED_VIP",
		MaxUses:      2,
		PerUserLimit: 1,
	})
	require.NoError(t, err)
	shared := &sharedCodes[0]

	// User 10 redeems shared code -> succeeds; partially-used code cannot be deleted.
	require.NoError(t, redeemSvc.applyRedeemTx(ctx, 10, shared))
	require.Equal(t, 23.0, userRepo.balances[10])
	require.Error(t, adminSvc.DeleteRedeemCode(ctx, shared.ID))

	// User 10 tries same shared code again -> rejected with ErrRedeemCodeAlreadyUsedByUser.
	err = redeemSvc.applyRedeemTx(ctx, 10, shared)
	require.ErrorIs(t, err, ErrRedeemCodeAlreadyUsedByUser)
	require.Equal(t, 23.0, userRepo.balances[10])

	// User 20 redeems shared code -> succeeds and exhausts cap (2/2).
	require.NoError(t, redeemSvc.applyRedeemTx(ctx, 20, shared))
	require.Equal(t, 23.0, userRepo.balances[20])
	afterExhausted, err := repo.GetByID(ctx, shared.ID)
	require.NoError(t, err)
	require.Equal(t, StatusUsed, afterExhausted.Status)
	require.Equal(t, 2, afterExhausted.UsedCount)

	// User 30 tries exhausted shared code -> rejected with ErrRedeemCodeUsed.
	err = redeemSvc.applyRedeemTx(ctx, 30, afterExhausted)
	require.ErrorIs(t, err, ErrRedeemCodeUsed)

	// Admin usage listing returns both redemptions.
	usages, pageRes, err := redeemSvc.ListCodeUsages(ctx, shared.ID, pagination.PaginationParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(2), pageRes.Total)
	require.Len(t, usages, 2)
}
