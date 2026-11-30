package inventory

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
)

var errStatement = errors.New("statement refused")

// otherConnector opens connections of a driver other than pgx, as database/sql hands them.
type otherConnector struct{}

func (otherConnector) Connect(context.Context) (driver.Conn, error) { return otherConn{}, nil }
func (otherConnector) Driver() driver.Driver                        { return otherDriver{} }

type otherDriver struct{}

func (otherDriver) Open(string) (driver.Conn, error) { return otherConn{}, nil }

type otherConn struct{}

func (otherConn) Prepare(string) (driver.Stmt, error) { return nil, errStatement }
func (otherConn) Close() error                        { return nil }
func (otherConn) Begin() (driver.Tx, error)           { return nil, errStatement }

// failingTx refuses the statement at failAt, counting from one, as pgx reports a failed
// statement, and records every statement it was sent.
type failingTx struct {
	pgx.Tx
	failAt int
	sent   int
}

func (f *failingTx) step() error {
	f.sent++
	if f.sent == f.failAt {
		return errStatement
	}
	return nil
}

func (f *failingTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, f.step()
}

func (f *failingTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, f.step()
}

func oneComponent() []Component {
	return []Component{{Kind: "package", Name: "openssl", Version: "3.0.13"}}
}

func otherDatabaseRepository(t *testing.T) *PostgresInventoryRepository {
	t.Helper()
	db := sql.OpenDB(otherConnector{})
	t.Cleanup(func() { _ = db.Close() })
	return NewPostgresInventoryRepository(db)
}

func TestAStoreWhoseContextHasEndedReportsTheConnectionItCouldNotTake(t *testing.T) {
	ctx, cancel := context.WithCancel(dbtx.WithDefaultTenant(context.Background(), false))
	cancel()

	err := otherDatabaseRepository(t).Replace(ctx, uuid.New(), nowSecond(), oneComponent())
	require.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "take an inventory connection")
}

func TestADatabaseOnAnotherDriverIsRefusedBeforeAnyWrite(t *testing.T) {
	ctx := dbtx.WithDefaultTenant(context.Background(), false)

	err := otherDatabaseRepository(t).Replace(ctx, uuid.New(), nowSecond(), oneComponent())
	assert.ErrorContains(t, err, "holds no COPY")
}

func TestAFailedStepStopsTheStoreAndNamesTheStep(t *testing.T) {
	for _, tc := range []struct {
		failAt int
		step   string
	}{
		{failAt: 1, step: "set tenant scope"},
		{failAt: 2, step: "open the incoming inventory table"},
		{failAt: 3, step: "copy inventory components"},
		{failAt: 4, step: "merge inventory components"},
		{failAt: 5, step: "prune stale inventory"},
	} {
		t.Run(tc.step, func(t *testing.T) {
			tx := &failingTx{failAt: tc.failAt}
			tenant := dbtx.Tenant{TenantID: dbtx.DefaultTenantID}

			err := loadInventory(context.Background(), tx, tenant, uuid.New(), nowSecond(), oneComponent())
			require.ErrorIs(t, err, errStatement)
			assert.ErrorContains(t, err, tc.step)
			assert.Equal(t, tc.failAt, tx.sent, "no statement follows the one refused")
		})
	}
}
