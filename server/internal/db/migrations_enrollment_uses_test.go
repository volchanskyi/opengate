package db

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	rehearsalSpentToken     = "00000000-0000-0000-0000-000000000105"
	rehearsalSpentTokenUses = 3
)

// seedSpentToken gives the rehearsal's enrolment token three uses on the counter 025 replaces.
func seedSpentToken(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	rehearsalExecNoTx(t, ctx, db,
		`UPDATE enrollment_tokens SET use_count = $2, max_uses = 5 WHERE id = $1`,
		rehearsalSpentToken, rehearsalSpentTokenUses)
}

// assertEnrolmentUsesCarried checks 025 turned each counted use into a row of its own.
func assertEnrolmentUsesCarried(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	assertEnrolmentUsesTable(t, ctx, db)

	var uses, unnamed, atCreation, inTokenTenant int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT COUNT(*),
		        COUNT(*) FILTER (WHERE u.device_id IS NULL),
		        COUNT(*) FILTER (WHERE u.enrolled_at = t.created_at),
		        COUNT(*) FILTER (WHERE u.tenant_id = t.tenant_id)
		   FROM enrollment_uses u JOIN enrollment_tokens t ON t.id = u.token_id
		  WHERE u.token_id = $1`, rehearsalSpentToken).Scan(&uses, &unnamed, &atCreation, &inTokenTenant))
	assert.Equal(t, rehearsalSpentTokenUses, uses, "every counted use becomes a row")
	assert.Equal(t, uses, unnamed, "a carried use names no machine")
	assert.Equal(t, uses, atCreation, "a carried use is dated at its token's creation")
	assert.Equal(t, uses, inTokenTenant, "a carried use belongs to its token's tenant")

	var takesDefault, namesSite bool
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT o.is_default, t.site_id IS NOT NULL
		   FROM enrollment_tokens t JOIN organizations o ON o.id = t.organization_id
		  WHERE t.id = $1 AND o.tenant_id = t.tenant_id`, rehearsalSpentToken).Scan(&takesDefault, &namesSite))
	assert.True(t, takesDefault, "an existing token takes its tenant's default customer")
	assert.False(t, namesSite, "an existing token names no site")
}

// assertEnrolmentUsesTable checks a use is a tenant row found by its token, with no counter left.
func assertEnrolmentUsesTable(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	require.True(t, tableExists(t, ctx, db, "enrollment_uses"))
	assert.True(t, indexExists(t, ctx, db, "idx_enrollment_uses_token"))
	assert.True(t, indexExists(t, ctx, db, "idx_enrollment_uses_device"),
		"a first sign-in finds its use row by the machine's number")
	assertForcedRowSecurity(t, ctx, db, "enrollment_uses")
	assert.False(t, columnExists(t, ctx, db, "enrollment_tokens", "use_count"),
		"a token's use count is the number of its rows")
}

// assertEnrolmentUsesDownReversal checks the 025 rollback counts each token's rows back.
func assertEnrolmentUsesDownReversal(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	assert.False(t, tableExists(t, ctx, db, "enrollment_uses"))
	var count int
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT use_count FROM enrollment_tokens WHERE id = $1`, rehearsalSpentToken).Scan(&count))
	assert.Equal(t, rehearsalSpentTokenUses, count)
	assert.False(t, columnExists(t, ctx, db, "enrollment_tokens", "organization_id"))
	assert.False(t, columnExists(t, ctx, db, "enrollment_tokens", "site_id"))
}
