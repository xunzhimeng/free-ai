//go:build unit

package repository

import (
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	"github.com/stretchr/testify/require"
)

func TestParseAccountSearchID(t *testing.T) {
	id, ok := parseAccountSearchID("42")
	require.True(t, ok)
	require.Equal(t, int64(42), id)

	id, ok = parseAccountSearchID("#128")
	require.True(t, ok)
	require.Equal(t, int64(128), id)

	for _, raw := range []string{"", "0", "-5", "abc", "#0", "#abc", "42abc"} {
		_, ok = parseAccountSearchID(raw)
		require.False(t, ok, "input=%q", raw)
	}
}

func TestAccountSearchPredicate_MultiFieldAndEscapedLike(t *testing.T) {
	sel := entsql.Dialect(dialect.Postgres).Select("*").From(entsql.Table(dbaccount.Table))
	accountSearchPredicate(`#42_a%b\c`)(sel)
	query, args := sel.Query()

	for _, needle := range []string{
		`"accounts"."name" ILIKE`,
		`"accounts"."notes" ILIKE`,
		`"accounts"."error_message" ILIKE`,
		`COALESCE("accounts"."credentials"->>'email', '') ILIKE`,
		`COALESCE("accounts"."credentials"->>'base_url', '') ILIKE`,
		`COALESCE("accounts"."extra"->>'email', '') ILIKE`,
		`COALESCE("accounts"."extra"->>'crs_account_id', '') ILIKE`,
		`ESCAPE '\'`,
		`"proxies"`,
		`"groups"`,
		`"deleted_at" IS NULL`,
	} {
		require.Contains(t, query, needle)
	}
	require.NotEmpty(t, args)
	require.Contains(t, args, `%#42\_a\%b\\c%`)

	// Numeric #id adds exact id equality predicate.
	selID := entsql.Dialect(dialect.Postgres).Select("*").From(entsql.Table(dbaccount.Table))
	accountSearchPredicate("#77")(selID)
	queryID, argsID := selID.Query()
	require.Contains(t, queryID, `"accounts"."id" =`)
	require.Contains(t, argsID, int64(77))
	require.Contains(t, argsID, `%#77%`)
}
