package db

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
)

// devicesByHostnameIndex is the order the paged device list reads a tenant's machines in.
const devicesByHostnameIndex = "idx_devices_tenant_hostname_id"

func assertDevicesByHostname(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	assert.True(t, indexExists(t, ctx, db, devicesByHostnameIndex), "026 orders a tenant's machines by hostname")
}

func assertDevicesByHostnameDownReversal(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	assert.False(t, indexExists(t, ctx, db, devicesByHostnameIndex), "the 026 rollback drops the order")
}
