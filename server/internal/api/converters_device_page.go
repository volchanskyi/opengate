package api

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/volchanskyi/opengate/server/internal/dbtx"
	"github.com/volchanskyi/opengate/server/internal/device"
)

// errUnreadableDeviceCursor marks a cursor that names no place in the device list; it is refused
// so a list is never silently restarted from its first page.
var errUnreadableDeviceCursor = errors.New("cursor does not name a position in the device list")

// encodeDeviceCursor renders where a page ended, empty when the page reached the end of the list.
func encodeDeviceCursor(cursor device.Cursor) string {
	if cursor.IsZero() {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(cursor.Hostname + "|" + cursor.ID.String()))
}

// decodeDeviceCursor reads a position back; the number follows the last bar, since a hostname
// may hold one.
func decodeDeviceCursor(encoded string) (device.Cursor, error) {
	if encoded == "" {
		return device.Cursor{}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return device.Cursor{}, errUnreadableDeviceCursor
	}
	at := strings.LastIndexByte(string(raw), '|')
	if at < 0 {
		return device.Cursor{}, errUnreadableDeviceCursor
	}
	id, err := uuid.Parse(string(raw[at+1:]))
	if err != nil || id == uuid.Nil {
		return device.Cursor{}, errUnreadableDeviceCursor
	}
	return device.Cursor{Hostname: string(raw[:at]), ID: id}, nil
}

// deviceFilterFromParams turns the query string into the repository filter. An absent parameter
// leaves its field zero, which does not narrow.
func (s *Server) deviceFilterFromParams(ctx context.Context, params ListDevicesParams) (device.Filter, error) {
	after, err := decodeDeviceCursor(deref(params.Cursor))
	if err != nil {
		return device.Filter{}, err
	}
	filter := device.Filter{
		WithoutSite:   deref(params.WithoutSite),
		Search:        deref(params.Q),
		InMaintenance: deref(params.Maintenance),
		After:         after,
		Limit:         deref(params.Limit),
	}
	if params.SiteId != nil {
		filter.SiteID = *params.SiteId
	}
	if params.OrganizationId != nil {
		filter.OrganizationID = *params.OrganizationId
	}
	if params.Status != nil {
		filter.Presence = device.Presence(*params.Status)
	}
	if params.Health != nil {
		filter.Among = s.healthBandMachines(ctx, *params.Health)
	}
	return filter, nil
}

// healthBandMachines names the machines whose shared anomaly reading falls in band; unknown
// drops every machine with a reading.
func (s *Server) healthBandMachines(ctx context.Context, band ListDevicesParamsHealth) *device.IDSet {
	rates := s.tenantAnomalyRates(ctx)
	if band == ListDevicesParamsHealthUnknown {
		set := &device.IDSet{Exclude: true}
		for id := range rates {
			set.IDs = append(set.IDs, id)
		}
		return set
	}
	set := &device.IDSet{IDs: []device.DeviceID{}}
	for id, rate := range rates {
		if healthBandOf(rate) == band {
			set.IDs = append(set.IDs, id)
		}
	}
	return set
}

// tenantAnomalyRates is the tenant's shared reading of finite rates. Absent telemetry or a failed
// read leaves every machine unknown, as the dashboard counts it.
func (s *Server) tenantAnomalyRates(ctx context.Context) map[device.DeviceID]float32 {
	tenant, ok := dbtx.TenantFromContext(ctx)
	if s.telemetryReader == nil || !ok {
		return nil
	}
	rates, err := s.anomalyRates(ctx, tenant.TenantID)
	if err != nil {
		s.logger.WarnContext(ctx, "anomaly-rate health filter query failed", "error", err)
		return nil
	}
	known := make(map[device.DeviceID]float32, len(rates))
	for id, rate := range rates {
		if !math.IsNaN(float64(rate)) && !math.IsInf(float64(rate), 0) {
			known[id] = rate
		}
	}
	return known
}

// healthBandOf is the band a known anomaly rate falls in, on the dashboard's boundaries.
func healthBandOf(rate float32) ListDevicesParamsHealth {
	switch {
	case rate >= anomalousThreshold:
		return ListDevicesParamsHealthAnomalous
	case rate >= watchThreshold:
		return ListDevicesParamsHealthWatch
	default:
		return ListDevicesParamsHealthHealthy
	}
}

// devicePageToAPI is the page the list answers with; a first page carries both counts.
func devicePageToAPI(page device.Page, items []Device) DevicePage {
	out := DevicePage{Items: items}
	if next := encodeDeviceCursor(page.Next); next != "" {
		out.NextCursor = &next
	}
	if page.Counted {
		out.Total = &page.Total
		out.ScopeTotal = &page.ScopeTotal
	}
	return out
}
