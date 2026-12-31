package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/ent/redeemcode"
	"github.com/Wei-Shaw/sub2api/ent/user"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"

	entsql "entgo.io/ent/dialect/sql"
)

type redeemCodeRepository struct {
	client *dbent.Client
}

func NewRedeemCodeRepository(client *dbent.Client) service.RedeemCodeRepository {
	return &redeemCodeRepository{client: client}
}

func isRedeemUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	if dbent.IsConstraintError(err) || isUniqueViolation(err) {
		return true
	}
	var sqlState interface{ SQLState() string }
	return errors.As(err, &sqlState) && sqlState.SQLState() == "23505"
}

func (r *redeemCodeRepository) Create(ctx context.Context, code *service.RedeemCode) error {
	maxUses := code.EffectiveMaxUses()
	usedCount := code.UsedCount
	if usedCount == 0 && code.Status == service.StatusUsed && !code.IsMultiUse() {
		usedCount = 1
	}
	created, err := clientFromContext(ctx, r.client).RedeemCode.Create().
		SetCode(code.Code).
		SetType(code.Type).
		SetValue(code.Value).
		SetStatus(code.Status).
		SetNotes(code.Notes).
		SetValidityDays(code.ValidityDays).
		SetMaxUses(maxUses).
		SetUsedCount(usedCount).
		SetPerUserLimit(code.PerUserLimit).
		SetBatchKey(strings.TrimSpace(code.BatchKey)).
		SetNillableExpiresAt(code.ExpiresAt).
		SetNillableUsedBy(code.UsedBy).
		SetNillableUsedAt(code.UsedAt).
		SetNillableGroupID(code.GroupID).
		Save(ctx)
	if err != nil {
		if isRedeemUniqueViolation(err) {
			return service.ErrRedeemCodeAlreadyExists
		}
		return err
	}
	code.ID = created.ID
	code.CreatedAt = created.CreatedAt
	code.MaxUses = created.MaxUses
	code.UsedCount = created.UsedCount
	code.PerUserLimit = created.PerUserLimit
	code.BatchKey = created.BatchKey
	return nil
}

func (r *redeemCodeRepository) CreateBatch(ctx context.Context, codes []service.RedeemCode) error {
	if len(codes) == 0 {
		return nil
	}

	builders := make([]*dbent.RedeemCodeCreate, 0, len(codes))
	for i := range codes {
		c := &codes[i]
		maxUses := c.EffectiveMaxUses()
		usedCount := c.UsedCount
		if usedCount == 0 && c.Status == service.StatusUsed && !c.IsMultiUse() {
			usedCount = 1
		}
		b := r.client.RedeemCode.Create().
			SetCode(c.Code).
			SetType(c.Type).
			SetValue(c.Value).
			SetStatus(c.Status).
			SetNotes(c.Notes).
			SetValidityDays(c.ValidityDays).
			SetMaxUses(maxUses).
			SetUsedCount(usedCount).
			SetPerUserLimit(c.PerUserLimit).
			SetBatchKey(strings.TrimSpace(c.BatchKey)).
			SetNillableExpiresAt(c.ExpiresAt).
			SetNillableUsedBy(c.UsedBy).
			SetNillableUsedAt(c.UsedAt).
			SetNillableGroupID(c.GroupID)
		builders = append(builders, b)
	}

	err := r.client.RedeemCode.CreateBulk(builders...).Exec(ctx)
	if isRedeemUniqueViolation(err) {
		return service.ErrRedeemCodeAlreadyExists
	}
	return err
}

func (r *redeemCodeRepository) GetByID(ctx context.Context, id int64) (*service.RedeemCode, error) {
	m, err := r.client.RedeemCode.Query().
		Where(redeemcode.IDEQ(id)).
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrRedeemCodeNotFound
		}
		return nil, err
	}
	return redeemCodeEntityToService(m), nil
}

func (r *redeemCodeRepository) GetByCode(ctx context.Context, code string) (*service.RedeemCode, error) {
	m, err := clientFromContext(ctx, r.client).RedeemCode.Query().
		Where(redeemcode.CodeEQ(code)).
		Only(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, service.ErrRedeemCodeNotFound
		}
		return nil, err
	}
	return redeemCodeEntityToService(m), nil
}

func (r *redeemCodeRepository) Delete(ctx context.Context, id int64) error {
	client := clientFromContext(ctx, r.client)
	// The predicate is evaluated under the DELETE row lock, after any
	// concurrent redemption commits. A service-side pre-read cannot protect it.
	affected, err := client.RedeemCode.Delete().Where(
		redeemcode.IDEQ(id),
		redeemcode.StatusNEQ(service.StatusUsed),
		redeemcode.UsedCountEQ(0),
	).Exec(ctx)
	if err != nil || affected != 0 {
		return err
	}
	used, err := client.RedeemCode.Query().Where(
		redeemcode.IDEQ(id),
		redeemcode.Or(
			redeemcode.StatusEQ(service.StatusUsed),
			redeemcode.UsedCountGT(0),
		),
	).Exist(ctx)
	if err != nil {
		return err
	}
	if used {
		return service.ErrRedeemCodeUsed
	}
	// Preserve Delete's existing no-op success for an absent ID.
	return nil
}

func (r *redeemCodeRepository) List(ctx context.Context, params pagination.PaginationParams) ([]service.RedeemCode, *pagination.PaginationResult, error) {
	return r.ListWithFilters(ctx, params, "", "", "")
}

func (r *redeemCodeRepository) ListWithFilters(ctx context.Context, params pagination.PaginationParams, codeType, status, search string) ([]service.RedeemCode, *pagination.PaginationResult, error) {
	q := r.client.RedeemCode.Query()

	if codeType != "" {
		q = q.Where(redeemcode.TypeEQ(codeType))
	}
	if status != "" {
		now := time.Now()
		switch status {
		case service.StatusExpired:
			q = q.Where(redeemcode.Or(
				redeemcode.StatusEQ(service.StatusExpired),
				redeemcode.And(
					redeemcode.StatusEQ(service.StatusUnused),
					redeemcode.ExpiresAtNotNil(),
					redeemcode.ExpiresAtLTE(now),
				),
			))
		case service.StatusUnused:
			q = q.Where(
				redeemcode.StatusEQ(service.StatusUnused),
				redeemcode.Or(
					redeemcode.ExpiresAtIsNil(),
					redeemcode.ExpiresAtGT(now),
				),
			)
		default:
			q = q.Where(redeemcode.StatusEQ(status))
		}
	}
	if search != "" {
		q = q.Where(
			redeemcode.Or(
				redeemcode.CodeContainsFold(search),
				redeemcode.BatchKeyContainsFold(search),
				redeemcode.HasUserWith(user.EmailContainsFold(search)),
			),
		)
	}

	total, err := q.Count(ctx)
	if err != nil {
		return nil, nil, err
	}

	codesQuery := q.
		WithUser().
		WithGroup().
		Offset(params.Offset()).
		Limit(params.Limit())
	for _, order := range redeemCodeListOrder(params) {
		codesQuery = codesQuery.Order(order)
	}

	codes, err := codesQuery.All(ctx)
	if err != nil {
		return nil, nil, err
	}

	outCodes := redeemCodeEntitiesToService(codes)

	return outCodes, paginationResultFromTotal(int64(total), params), nil
}

func redeemCodeListOrder(params pagination.PaginationParams) []func(*entsql.Selector) {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := params.NormalizedSortOrder(pagination.SortOrderDesc)

	var field string
	switch sortBy {
	case "type":
		field = redeemcode.FieldType
	case "value":
		field = redeemcode.FieldValue
	case "status":
		field = redeemcode.FieldStatus
	case "used_at":
		field = redeemcode.FieldUsedAt
	case "created_at":
		field = redeemcode.FieldCreatedAt
	case "expires_at":
		field = redeemcode.FieldExpiresAt
	case "code":
		field = redeemcode.FieldCode
	default:
		field = redeemcode.FieldID
	}

	if sortOrder == pagination.SortOrderAsc {
		return []func(*entsql.Selector){dbent.Asc(field), dbent.Asc(redeemcode.FieldID)}
	}
	return []func(*entsql.Selector){dbent.Desc(field), dbent.Desc(redeemcode.FieldID)}
}

func (r *redeemCodeRepository) Update(ctx context.Context, code *service.RedeemCode) error {
	client := clientFromContext(ctx, r.client)
	// Full DTO updates can clear redemption history. Once used, only the
	// dedicated invitation rollback below may release its exact own claim.
	up := client.RedeemCode.UpdateOneID(code.ID).Where(redeemcode.StatusNEQ(service.StatusUsed)).
		SetCode(code.Code).
		SetType(code.Type).
		SetValue(code.Value).
		SetStatus(code.Status).
		SetNotes(code.Notes).
		SetValidityDays(code.ValidityDays)

	if code.UsedBy != nil {
		up.SetUsedBy(*code.UsedBy)
	} else {
		up.ClearUsedBy()
	}
	if code.UsedAt != nil {
		up.SetUsedAt(*code.UsedAt)
	} else {
		up.ClearUsedAt()
	}
	if code.GroupID != nil {
		up.SetGroupID(*code.GroupID)
	} else {
		up.ClearGroupID()
	}
	if code.ExpiresAt != nil {
		up.SetExpiresAt(*code.ExpiresAt)
	} else {
		up.ClearExpiresAt()
	}

	updated, err := up.Save(ctx)
	if err != nil {
		if dbent.IsNotFound(err) {
			used, queryErr := client.RedeemCode.Query().Where(redeemcode.IDEQ(code.ID), redeemcode.StatusEQ(service.StatusUsed)).Exist(ctx)
			if queryErr != nil {
				return queryErr
			}
			if used {
				return service.ErrRedeemCodeUsed
			}
			return service.ErrRedeemCodeNotFound
		}
		return err
	}
	code.CreatedAt = updated.CreatedAt
	return nil
}

// RestoreInvitation releases only the registration attempt's own consumption;
// it is deliberately separate from unrestricted full-code Update semantics.
func (r *redeemCodeRepository) RestoreInvitation(ctx context.Context, id, userID int64, usedAt *time.Time) error {
	up := clientFromContext(ctx, r.client).RedeemCode.Update().Where(
		redeemcode.IDEQ(id), redeemcode.TypeEQ(service.RedeemTypeInvitation),
		redeemcode.StatusEQ(service.StatusUsed), redeemcode.UsedByEQ(userID),
	)
	if usedAt == nil {
		up.Where(redeemcode.UsedAtIsNil())
	} else {
		up.Where(redeemcode.UsedAtEQ(*usedAt))
	}
	affected, err := up.SetStatus(service.StatusUnused).SetUsedCount(0).ClearUsedBy().ClearUsedAt().Save(ctx)
	if err != nil {
		return err
	}
	if affected != 1 {
		return service.ErrRedeemCodeUsed
	}
	return nil
}

func (r *redeemCodeRepository) BatchUpdate(ctx context.Context, ids []int64, fields service.RedeemCodeBatchUpdateFields) (int64, error) {
	uniqueIDs := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniqueIDs = append(uniqueIDs, id)
	}
	if len(uniqueIDs) == 0 {
		return 0, nil
	}

	if tx := dbent.TxFromContext(ctx); tx != nil {
		return r.batchUpdate(ctx, tx.Client(), uniqueIDs, fields)
	}

	tx, err := r.client.Tx(ctx)
	if err != nil {
		return 0, err
	}
	txCtx := dbent.NewTxContext(ctx, tx)
	defer func() { _ = tx.Rollback() }()

	updated, err := r.batchUpdate(txCtx, tx.Client(), uniqueIDs, fields)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return updated, nil
}

func (r *redeemCodeRepository) batchUpdate(ctx context.Context, client *dbent.Client, ids []int64, fields service.RedeemCodeBatchUpdateFields) (int64, error) {
	existing, err := client.RedeemCode.Query().
		Where(redeemcode.IDIn(ids...)).
		All(ctx)
	if err != nil {
		return 0, err
	}
	if len(existing) != len(ids) {
		return 0, service.ErrRedeemCodeNotFound
	}
	if fields.TouchesUsedSensitiveFields() {
		for _, code := range existing {
			if code.Status == service.StatusUsed {
				return 0, service.ErrRedeemCodeUsed
			}
			if code.UsedCount > 0 && fields.GroupID.Set {
				return 0, service.ErrRedeemCodeUsed
			}
		}
	}

	up := client.RedeemCode.Update().Where(redeemcode.IDIn(ids...))
	if fields.TouchesUsedSensitiveFields() {
		up.Where(redeemcode.StatusNEQ(service.StatusUsed))
	}
	if fields.GroupID.Set {
		up.Where(redeemcode.UsedCountEQ(0))
	}
	if fields.Status != nil {
		up.SetStatus(*fields.Status)
	}
	if fields.Notes != nil {
		up.SetNotes(*fields.Notes)
	}
	if fields.ExpiresAt.Set {
		if fields.ExpiresAt.Value != nil {
			up.SetExpiresAt(*fields.ExpiresAt.Value)
		} else {
			up.ClearExpiresAt()
		}
	}
	if fields.GroupID.Set {
		if fields.GroupID.Value != nil {
			up.SetGroupID(*fields.GroupID.Value)
		} else {
			up.ClearGroupID()
		}
	}

	affected, err := up.Save(ctx)
	if err != nil {
		return 0, err
	}
	if affected != len(ids) {
		if fields.TouchesUsedSensitiveFields() {
			return 0, service.ErrRedeemCodeUsed
		}
		return 0, service.ErrRedeemCodeNotFound
	}
	return int64(affected), nil
}

func (r *redeemCodeRepository) Use(ctx context.Context, id, userID int64) error {
	now := time.Now()
	client := clientFromContext(ctx, r.client)
	affected, err := client.RedeemCode.Update().
		Where(
			redeemcode.IDEQ(id),
			redeemcode.StatusEQ(service.StatusUnused),
			redeemcode.Or(
				redeemcode.ExpiresAtIsNil(),
				redeemcode.ExpiresAtGT(now),
			),
		).
		SetStatus(service.StatusUsed).
		SetUsedBy(userID).
		SetUsedAt(now).
		AddUsedCount(1).
		Save(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		return service.ErrRedeemCodeUsed
	}
	return nil
}

// UseCode atomically claims one redemption of either a single-use code (optionally
// enforcing per-batch once-per-user) or a shared multi-use code (optionally enforcing
// once-per-user per code or per batch). Must be called inside a DB transaction so any
// unique-constraint violation on redeem_code_usages rolls back the redeem_codes update.
func (r *redeemCodeRepository) UseCode(ctx context.Context, code *service.RedeemCode, userID int64) (int64, error) {
	if code == nil {
		return 0, service.ErrRedeemCodeNotFound
	}
	now := time.Now()
	client := clientFromContext(ctx, r.client)
	multiUse := code.IsMultiUse()
	enforcePerUser := code.PerUserLimit > 0
	batchKey := strings.TrimSpace(code.BatchKey)

	// Fast-path legacy single-use code without per-user batch limit.
	if !multiUse && !enforcePerUser {
		return 0, r.Use(ctx, code.ID, userID)
	}

	var res sql.Result
	var err error
	if !multiUse {
		res, err = client.ExecContext(ctx, `
			UPDATE redeem_codes
			SET status = $4,
				used_by = $2,
				used_at = $3,
				used_count = used_count + 1
			WHERE id = $1
			  AND status = $5
			  AND (expires_at IS NULL OR expires_at > $3)
			  AND max_uses = 1
		`, code.ID, userID, now, service.StatusUsed, service.StatusUnused)
	} else {
		res, err = client.ExecContext(ctx, `
			UPDATE redeem_codes
			SET used_count = used_count + 1,
				used_at = $2,
				status = CASE WHEN max_uses > 0 AND used_count + 1 >= max_uses THEN $3 ELSE status END
			WHERE id = $1
			  AND status = $4
			  AND (expires_at IS NULL OR expires_at > $2)
			  AND (max_uses < 0 OR used_count < max_uses)
		`, code.ID, now, service.StatusUsed, service.StatusUnused)
	}
	if err != nil {
		return 0, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if affected == 0 {
		return 0, service.ErrRedeemCodeUsed
	}

	var scope sql.NullString
	if enforcePerUser {
		if batchKey != "" {
			scope = sql.NullString{String: "batch:" + batchKey, Valid: true}
		} else {
			scope = sql.NullString{String: fmt.Sprintf("code:%d", code.ID), Valid: true}
		}
	}

	rows, err := client.QueryContext(ctx, `
		INSERT INTO redeem_code_usages (redeem_code_id, user_id, batch_key, once_per_user_scope, used_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, code.ID, userID, batchKey, scope, now)
	if err != nil {
		if isRedeemUniqueViolation(err) {
			if batchKey != "" {
				return 0, service.ErrRedeemBatchAlreadyUsedByUser
			}
			return 0, service.ErrRedeemCodeAlreadyUsedByUser
		}
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	var usageID int64
	if rows.Next() {
		if err := rows.Scan(&usageID); err != nil {
			return 0, err
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	return usageID, nil
}

func (r *redeemCodeRepository) ListUsages(ctx context.Context, codeID int64, params pagination.PaginationParams) ([]service.RedeemCodeUsage, *pagination.PaginationResult, error) {
	client := clientFromContext(ctx, r.client)

	var total int64
	countRows, err := client.QueryContext(ctx, `SELECT COUNT(*) FROM redeem_code_usages WHERE redeem_code_id = $1`, codeID)
	if err != nil {
		return nil, nil, err
	}
	if countRows.Next() {
		if err := countRows.Scan(&total); err != nil {
			_ = countRows.Close()
			return nil, nil, err
		}
	}
	if err := countRows.Close(); err != nil {
		return nil, nil, err
	}

	// Fallback for legacy single-use codes redeemed before redeem_code_usages existed.
	if total == 0 {
		m, getErr := client.RedeemCode.Query().Where(redeemcode.IDEQ(codeID)).WithUser().Only(ctx)
		if getErr == nil && m.UsedBy != nil {
			usedAt := m.CreatedAt
			if m.UsedAt != nil {
				usedAt = *m.UsedAt
			}
			item := service.RedeemCodeUsage{
				ID:           m.ID,
				RedeemCodeID: m.ID,
				UserID:       *m.UsedBy,
				BatchKey:     m.BatchKey,
				UsedAt:       usedAt,
			}
			if m.Edges.User != nil {
				item.User = userEntityToService(m.Edges.User)
			}
			return []service.RedeemCodeUsage{item}, paginationResultFromTotal(1, params), nil
		}
		return []service.RedeemCodeUsage{}, paginationResultFromTotal(0, params), nil
	}

	rows, err := client.QueryContext(ctx, `
		SELECT u.id, u.redeem_code_id, u.user_id, u.batch_key, u.used_at,
		       COALESCE(usr.email, ''), COALESCE(usr.username, '')
		FROM redeem_code_usages u
		LEFT JOIN users usr ON usr.id = u.user_id
		WHERE u.redeem_code_id = $1
		ORDER BY u.used_at DESC, u.id DESC
		LIMIT $2 OFFSET $3
	`, codeID, params.Limit(), params.Offset())
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.RedeemCodeUsage, 0)
	for rows.Next() {
		var item service.RedeemCodeUsage
		var email, username string
		if err := rows.Scan(&item.ID, &item.RedeemCodeID, &item.UserID, &item.BatchKey, &item.UsedAt, &email, &username); err != nil {
			return nil, nil, err
		}
		if email != "" || username != "" {
			item.User = &service.User{ID: item.UserID, Email: email, Username: username}
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return out, paginationResultFromTotal(total, params), nil
}

func (r *redeemCodeRepository) hydrateGroupsForCodes(ctx context.Context, codes []service.RedeemCode) error {
	if len(codes) == 0 {
		return nil
	}
	seen := make(map[int64]struct{})
	ids := make([]int64, 0)
	for i := range codes {
		if codes[i].GroupID != nil {
			gid := *codes[i].GroupID
			if _, ok := seen[gid]; !ok {
				seen[gid] = struct{}{}
				ids = append(ids, gid)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	groups, err := r.client.Group.Query().Where(group.IDIn(ids...)).All(ctx)
	if err != nil {
		return err
	}
	groupMap := make(map[int64]*service.Group, len(groups))
	for _, g := range groups {
		groupMap[g.ID] = groupEntityToService(g)
	}
	for i := range codes {
		if codes[i].GroupID != nil {
			if g, ok := groupMap[*codes[i].GroupID]; ok {
				codes[i].Group = g
			}
		}
	}
	return nil
}

func scanUserRedeemHistoryRows(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]service.RedeemCode, error) {
	out := make([]service.RedeemCode, 0)
	for rows.Next() {
		var rc service.RedeemCode
		var usedBy sql.NullInt64
		var usedAt sql.NullTime
		var notes sql.NullString
		var expiresAt sql.NullTime
		var groupID sql.NullInt64
		if err := rows.Scan(
			&rc.ID, &rc.Code, &rc.Type, &rc.Value, &rc.Status,
			&usedBy, &usedAt, &notes, &rc.CreatedAt, &expiresAt,
			&groupID, &rc.ValidityDays, &rc.MaxUses, &rc.UsedCount, &rc.PerUserLimit, &rc.BatchKey,
		); err != nil {
			return nil, err
		}
		if usedBy.Valid {
			v := usedBy.Int64
			rc.UsedBy = &v
		}
		if usedAt.Valid {
			t := usedAt.Time
			rc.UsedAt = &t
		}
		if notes.Valid {
			rc.Notes = notes.String
		}
		if expiresAt.Valid {
			t := expiresAt.Time
			rc.ExpiresAt = &t
		}
		if groupID.Valid {
			v := groupID.Int64
			rc.GroupID = &v
		}
		out = append(out, rc)
	}
	return out, rows.Err()
}

func (r *redeemCodeRepository) ListByUser(ctx context.Context, userID int64, limit int) ([]service.RedeemCode, error) {
	if limit <= 0 {
		limit = 10
	}

	rows, err := r.client.QueryContext(ctx, `
		SELECT id, code, type, value, status, used_by, used_at, notes, created_at, expires_at, group_id, validity_days, max_uses, used_count, per_user_limit, batch_key
		FROM (
			SELECT r.id, r.code, r.type, r.value, r.status, r.used_by, r.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, r.id AS sort_id
			FROM redeem_codes r
			WHERE r.used_by = $1
			UNION ALL
			SELECT r.id, r.code, r.type, r.value, $3 AS status, u.user_id AS used_by, u.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, u.id AS sort_id
			FROM redeem_code_usages u
			JOIN redeem_codes r ON r.id = u.redeem_code_id
			WHERE u.user_id = $1 AND r.max_uses <> 1
		) combined
		ORDER BY used_at DESC NULLS LAST, sort_id DESC
		LIMIT $2
	`, userID, limit, service.StatusUsed)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out, err := scanUserRedeemHistoryRows(rows)
	if err != nil {
		return nil, err
	}
	if err := r.hydrateGroupsForCodes(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListByUserPaginated returns paginated balance/concurrency history for a user.
// Supports optional type filter (e.g. "balance", "admin_balance", "concurrency", "admin_concurrency", "subscription").
func (r *redeemCodeRepository) ListByUserPaginated(ctx context.Context, userID int64, params pagination.PaginationParams, codeType string) ([]service.RedeemCode, *pagination.PaginationResult, error) {
	var total int64
	var countQuery string
	var countArgs []any
	if codeType != "" {
		countQuery = `
			SELECT
				(SELECT COUNT(*) FROM redeem_codes r WHERE r.used_by = $1 AND r.type = $2)
				+ (SELECT COUNT(*) FROM redeem_code_usages u JOIN redeem_codes r ON r.id = u.redeem_code_id WHERE u.user_id = $1 AND r.max_uses <> 1 AND r.type = $2)
		`
		countArgs = []any{userID, codeType}
	} else {
		countQuery = `
			SELECT
				(SELECT COUNT(*) FROM redeem_codes r WHERE r.used_by = $1)
				+ (SELECT COUNT(*) FROM redeem_code_usages u JOIN redeem_codes r ON r.id = u.redeem_code_id WHERE u.user_id = $1 AND r.max_uses <> 1)
		`
		countArgs = []any{userID}
	}
	countRows, err := r.client.QueryContext(ctx, countQuery, countArgs...)
	if err != nil {
		return nil, nil, err
	}
	if countRows.Next() {
		if err := countRows.Scan(&total); err != nil {
			_ = countRows.Close()
			return nil, nil, err
		}
	}
	if err := countRows.Close(); err != nil {
		return nil, nil, err
	}

	var listQuery string
	var listArgs []any
	if codeType != "" {
		listQuery = `
			SELECT id, code, type, value, status, used_by, used_at, notes, created_at, expires_at, group_id, validity_days, max_uses, used_count, per_user_limit, batch_key
			FROM (
				SELECT r.id, r.code, r.type, r.value, r.status, r.used_by, r.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, r.id AS sort_id
				FROM redeem_codes r
				WHERE r.used_by = $1 AND r.type = $2
				UNION ALL
				SELECT r.id, r.code, r.type, r.value, $5 AS status, u.user_id AS used_by, u.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, u.id AS sort_id
				FROM redeem_code_usages u
				JOIN redeem_codes r ON r.id = u.redeem_code_id
				WHERE u.user_id = $1 AND r.max_uses <> 1 AND r.type = $2
			) combined
			ORDER BY used_at DESC NULLS LAST, sort_id DESC
			LIMIT $3 OFFSET $4
		`
		listArgs = []any{userID, codeType, params.Limit(), params.Offset(), service.StatusUsed}
	} else {
		listQuery = `
			SELECT id, code, type, value, status, used_by, used_at, notes, created_at, expires_at, group_id, validity_days, max_uses, used_count, per_user_limit, batch_key
			FROM (
				SELECT r.id, r.code, r.type, r.value, r.status, r.used_by, r.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, r.id AS sort_id
				FROM redeem_codes r
				WHERE r.used_by = $1
				UNION ALL
				SELECT r.id, r.code, r.type, r.value, $4 AS status, u.user_id AS used_by, u.used_at, r.notes, r.created_at, r.expires_at, r.group_id, r.validity_days, r.max_uses, r.used_count, r.per_user_limit, r.batch_key, u.id AS sort_id
				FROM redeem_code_usages u
				JOIN redeem_codes r ON r.id = u.redeem_code_id
				WHERE u.user_id = $1 AND r.max_uses <> 1
			) combined
			ORDER BY used_at DESC NULLS LAST, sort_id DESC
			LIMIT $2 OFFSET $3
		`
		listArgs = []any{userID, params.Limit(), params.Offset(), service.StatusUsed}
	}

	rows, err := r.client.QueryContext(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = rows.Close() }()

	out, err := scanUserRedeemHistoryRows(rows)
	if err != nil {
		return nil, nil, err
	}
	if err := r.hydrateGroupsForCodes(ctx, out); err != nil {
		return nil, nil, err
	}
	return out, paginationResultFromTotal(total, params), nil
}

// SumPositiveBalanceByUser returns total recharged amount (sum of value > 0 where type is balance/admin_balance).
func (r *redeemCodeRepository) SumPositiveBalanceByUser(ctx context.Context, userID int64) (float64, error) {
	rows, err := r.client.QueryContext(ctx, `
		SELECT COALESCE(SUM(val), 0)
		FROM (
			SELECT r.value AS val
			FROM redeem_codes r
			WHERE r.used_by = $1 AND r.value > 0 AND r.type IN ('balance', 'admin_balance')
			UNION ALL
			SELECT r.value AS val
			FROM redeem_code_usages u
			JOIN redeem_codes r ON r.id = u.redeem_code_id
			WHERE u.user_id = $1 AND r.max_uses <> 1 AND r.value > 0 AND r.type IN ('balance', 'admin_balance')
		) s
	`, userID)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var sum float64
	if rows.Next() {
		if err := rows.Scan(&sum); err != nil {
			return 0, err
		}
	}
	return sum, rows.Err()
}

func redeemCodeEntityToService(m *dbent.RedeemCode) *service.RedeemCode {
	if m == nil {
		return nil
	}
	out := &service.RedeemCode{
		ID:           m.ID,
		Code:         m.Code,
		Type:         m.Type,
		Value:        m.Value,
		Status:       m.Status,
		UsedBy:       m.UsedBy,
		UsedAt:       m.UsedAt,
		Notes:        derefString(m.Notes),
		CreatedAt:    m.CreatedAt,
		ExpiresAt:    m.ExpiresAt,
		MaxUses:      m.MaxUses,
		UsedCount:    m.UsedCount,
		PerUserLimit: m.PerUserLimit,
		BatchKey:     m.BatchKey,
		GroupID:      m.GroupID,
		ValidityDays: m.ValidityDays,
	}
	if m.Edges.User != nil {
		out.User = userEntityToService(m.Edges.User)
	}
	if m.Edges.Group != nil {
		out.Group = groupEntityToService(m.Edges.Group)
	}
	return out
}

func redeemCodeEntitiesToService(models []*dbent.RedeemCode) []service.RedeemCode {
	out := make([]service.RedeemCode, 0, len(models))
	for i := range models {
		if s := redeemCodeEntityToService(models[i]); s != nil {
			out = append(out, *s)
		}
	}
	return out
}
