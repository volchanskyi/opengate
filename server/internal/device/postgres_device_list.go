package device

import (
	"context"
	"database/sql"

	"github.com/google/uuid"
	"github.com/volchanskyi/opengate/server/internal/dbtx"
)

// Both list statements read one parameter list: $1 to $3 the scope, $4 to $9 what narrows it,
// $10 and $11 the position a page starts after and $12 the page's size plus one.
const (
	// listDevicesPageQuery spells deviceSelect out in one literal, which a test holds equal to it.
	listDevicesPageQuery = `SELECT d.id, d.organization_id, d.site_id, d.hostname, d.os, d.os_display, d.agent_version, d.capabilities, d.status, d.last_seen, d.created_at, d.updated_at,
	        d.maintenance_on, d.maintenance_since, d.maintenance_by, d.maintenance_reason,
	        d.identity_shared_at, d.identity_shared_addresses,
	        h.amt_available, a.status, a.uuid,
	        s.user_id, s.created_at, COALESCE(NULLIF(u.display_name, ''), u.email, '')
	 FROM devices d
	 LEFT JOIN device_hardware h ON h.device_id = d.id
	 LEFT JOIN amt_devices a ON a.device_id = d.id
	 LEFT JOIN agent_sessions s ON s.device_id = d.id
	 LEFT JOIN users u ON u.id = s.user_id WHERE d.tenant_id = current_setting('app.current_tenant')::uuid
	   AND ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR d.organization_id = $1::uuid)
	   AND ($2::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR d.site_id = $2::uuid)
	   AND (NOT $3::boolean OR d.site_id IS NULL)
	   AND ($4::text = '' OR strpos(lower(d.hostname), lower($4::text)) > 0
	        OR strpos(lower(d.os), lower($4::text)) > 0)
	   AND ($5::text = '' OR ($5::text = 'online') = (d.status = 'online'))
	   AND (NOT $6::boolean OR d.maintenance_on)
	   AND (NOT $7::boolean OR (d.id = ANY($8::uuid[])) <> $9::boolean)
	   AND ($11::uuid = '00000000-0000-0000-0000-000000000000'::uuid
	        OR (d.hostname, d.id) > ($10::text, $11::uuid))
	 ORDER BY d.hostname, d.id
	 LIMIT $12::integer`

	// countDevicesQuery counts the machines the narrowing keeps beside the machines of the scope.
	countDevicesQuery = `SELECT count(*) FILTER (
	          WHERE ($4::text = '' OR strpos(lower(d.hostname), lower($4::text)) > 0
	                 OR strpos(lower(d.os), lower($4::text)) > 0)
	            AND ($5::text = '' OR ($5::text = 'online') = (d.status = 'online'))
	            AND (NOT $6::boolean OR d.maintenance_on)
	            AND (NOT $7::boolean OR (d.id = ANY($8::uuid[])) <> $9::boolean)),
	        count(*)
	 FROM devices d
	 WHERE d.tenant_id = current_setting('app.current_tenant')::uuid
	   AND ($1::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR d.organization_id = $1::uuid)
	   AND ($2::uuid = '00000000-0000-0000-0000-000000000000'::uuid OR d.site_id = $2::uuid)
	   AND (NOT $3::boolean OR d.site_id IS NULL)`
)

// List implements Repository with one page statement, and on a first page one count statement.
func (p *PostgresDevices) List(ctx context.Context, filter Filter) (Page, error) {
	if filter.WithoutSite && filter.SiteID != uuid.Nil {
		return Page{}, ErrSiteFilterContradicts
	}
	size := filter.pageSize()
	args := listArgs(filter, size+1)
	var page Page
	err := dbtx.Scoped(ctx, p.db, func(tx *sql.Tx) error {
		devices, err := queryDevices(ctx, tx, listDevicesPageQuery, args...)
		if err != nil {
			return err
		}
		page = pageOf(devices, size)
		if !filter.After.IsZero() {
			return nil
		}
		page.Counted = true
		return tx.QueryRowContext(ctx, countDevicesQuery, args[:9]...).Scan(&page.Total, &page.ScopeTotal)
	})
	return page, err
}

// listArgs spells filter out as the list statements' parameters, reading fetch rows at most.
func listArgs(filter Filter, fetch int) []any {
	among := filter.Among != nil
	var ids []uuid.UUID
	exclude := false
	if among {
		// The copy is never nil: a nil array reaches Postgres as NULL, which keeps no row.
		ids = append([]uuid.UUID{}, filter.Among.IDs...)
		exclude = filter.Among.Exclude
	}
	return []any{
		filter.OrganizationID, filter.SiteID, filter.WithoutSite,
		filter.Search, string(filter.Presence), filter.InMaintenance,
		among, ids, exclude,
		filter.After.Hostname, filter.After.ID, fetch,
	}
}

// pageOf keeps size of devices, read one past it, and names where the next page starts.
func pageOf(devices []*Device, size int) Page {
	if len(devices) <= size {
		return Page{Devices: devices}
	}
	kept := devices[:size]
	last := kept[size-1]
	return Page{Devices: kept, Next: Cursor{Hostname: last.Hostname, ID: last.ID}}
}
