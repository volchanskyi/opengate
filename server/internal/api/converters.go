package api

import (
	"github.com/google/uuid"
	"github.com/volchanskyi/opengate/server/internal/audit"
	"github.com/volchanskyi/opengate/server/internal/db"
	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/inventory"
	"github.com/volchanskyi/opengate/server/internal/organization"
	"github.com/volchanskyi/opengate/server/internal/protocol"
	"github.com/volchanskyi/opengate/server/internal/session"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// mapSlice converts a slice of one type to another using the given function.
func mapSlice[S, D any](items []S, fn func(S) D) []D {
	out := make([]D, len(items))
	for i, item := range items {
		out[i] = fn(item)
	}
	return out
}

func deviceToAPI(d *device.Device) Device {
	dev := Device{
		Id:             d.ID,
		OrganizationId: d.OrganizationID,
		SiteId:         d.SiteID,
		Hostname:       d.Hostname,
		Os:             d.OS,
		AgentVersion:   d.AgentVersion,
		Capabilities:   d.Capabilities,
		Status:         DeviceStatus(d.Status),
		LastSeen:       d.LastSeen,
		CreatedAt:      d.CreatedAt,
		UpdatedAt:      d.UpdatedAt,
	}
	if d.OsDisplay != "" {
		dev.OsDisplay = &d.OsDisplay
	}
	// The maintenance fields travel together and are set only while a device is in maintenance.
	if d.MaintenanceOn {
		on := true
		dev.MaintenanceOn = &on
		dev.MaintenanceSince = d.MaintenanceSince
		dev.MaintenanceBy = d.MaintenanceBy
		if d.MaintenanceReason != "" {
			dev.MaintenanceReason = &d.MaintenanceReason
		}
	}
	dev.Amt = deviceAMTToAPI(d.AMT)
	if d.IdentitySharedAt != nil {
		dev.IdentitySharedAt = d.IdentitySharedAt
		addresses := d.IdentitySharedAddresses
		dev.IdentitySharedAddresses = &addresses
	}
	if d.Session != nil {
		dev.Session = &SessionHolder{
			HolderId:   d.Session.HolderID,
			HolderName: d.Session.HolderName,
			StartedAt:  d.Session.StartedAt,
		}
	}
	return dev
}

// deviceAMTToAPI maps the device's Intel AMT property. Nil in, nil out: a device
// that neither supports AMT nor has an AMT connection carries no amt object.
func deviceAMTToAPI(a *device.AMT) *DeviceAMT {
	if a == nil {
		return nil
	}
	out := &DeviceAMT{Available: a.Available, Uuid: a.UUID}
	if a.Status != "" {
		status := DeviceAMTStatus(a.Status)
		out.Status = &status
	}
	return out
}

func devicesToAPI(ds []*device.Device) []Device {
	return mapSlice(ds, deviceToAPI)
}

func siteToAPI(s *device.Site) Site {
	return Site{
		Id:             s.ID,
		OrganizationId: s.OrganizationID,
		Name:           s.Name,
		CreatedAt:      s.CreatedAt,
		UpdatedAt:      s.UpdatedAt,
	}
}

func sitesToAPI(ss []*device.Site) []Site {
	return mapSlice(ss, siteToAPI)
}

func organizationToAPI(o *organization.Organization) Organization {
	return Organization{
		Id:         o.ID,
		Name:       o.Name,
		IsDefault:  o.IsDefault,
		ArchivedAt: o.ArchivedAt,
		CreatedAt:  o.CreatedAt,
		UpdatedAt:  o.UpdatedAt,
	}
}

func organizationsToAPI(os []*organization.Organization) []Organization {
	return mapSlice(os, organizationToAPI)
}

func userToAPI(u *db.User) User {
	return User{
		Id:          u.ID,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		IsAdmin:     u.IsAdmin,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func usersToAPI(us []*db.User) []User {
	return mapSlice(us, userToAPI)
}

// sessionToAPI names a session by its holder; the relay credential never leaves the server here.
func sessionToAPI(s *session.Session) AgentSession {
	return AgentSession{
		DeviceId:   s.DeviceID,
		UserId:     s.UserID,
		HolderName: s.HolderName,
		CreatedAt:  s.CreatedAt,
	}
}

func sessionsToAPI(ss []*session.Session) []AgentSession {
	return mapSlice(ss, sessionToAPI)
}

func permissionsToProtocol(p *Permissions) protocol.Permissions {
	if p == nil {
		// Default to all-true so sessions work when no permissions are specified.
		return protocol.Permissions{
			Desktop:   true,
			Terminal:  true,
			FileRead:  true,
			FileWrite: true,
			Input:     true,
		}
	}
	return protocol.Permissions{
		Desktop:   derefBool(p.Desktop),
		Terminal:  derefBool(p.Terminal),
		FileRead:  derefBool(p.FileRead),
		FileWrite: derefBool(p.FileWrite),
		Input:     derefBool(p.Input),
	}
}

func derefBool(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func derefStr[T ~string](s *T) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

func derefInt(p *int, fallback int) int {
	if p == nil {
		return fallback
	}
	return *p
}

func auditEventToAPI(e *audit.Event) AuditEvent {
	return AuditEvent{
		Id:        e.ID,
		UserId:    e.UserID,
		Action:    e.Action,
		Target:    e.Target,
		Details:   e.Details,
		CreatedAt: e.CreatedAt,
	}
}

func auditEventsToAPI(es []*audit.Event) []AuditEvent {
	return mapSlice(es, auditEventToAPI)
}

func manifestToAPI(m *updater.Manifest) AgentManifest {
	return AgentManifest{
		Version:   m.Version,
		Os:        m.OS,
		Arch:      m.Arch,
		Url:       m.URL,
		Sha256:    m.SHA256,
		Signature: m.Signature,
		CreatedAt: m.CreatedAt,
	}
}

func manifestsToAPI(ms []*updater.Manifest) []AgentManifest {
	return mapSlice(ms, manifestToAPI)
}

// deviceInventoryToAPI maps the tenant-scoped discovered components of a device
// into the flat inventory item list the API exposes.
func deviceInventoryToAPI(deviceID uuid.UUID, components []inventory.Component) DeviceInventory {
	return DeviceInventory{
		DeviceId: deviceID,
		Items:    mapSlice(components, inventoryComponentToAPI),
	}
}

func inventoryComponentToAPI(c inventory.Component) InventoryItem {
	return InventoryItem{
		Kind:      InventoryItemKind(c.Kind),
		Name:      c.Name,
		Version:   c.Version,
		Port:      int(c.Port),
		Proto:     c.Proto,
		State:     c.State,
		Runtime:   c.Runtime,
		Image:     c.Image,
		FirstSeen: c.FirstSeen,
		LastSeen:  c.LastSeen,
	}
}

func deviceHardwareToAPI(hw *device.Hardware) DeviceHardware {
	out := DeviceHardware{
		DeviceId:          hw.DeviceID,
		CpuModel:          hw.CPUModel,
		CpuCores:          hw.CPUCores,
		RamTotalMb:        hw.RAMTotalMB,
		DiskTotalMb:       hw.DiskTotalMB,
		DiskFreeMb:        hw.DiskFreeMB,
		NetworkInterfaces: mapSlice(hw.NetworkInterfaces, networkInterfaceToAPI),
		UpdatedAt:         hw.UpdatedAt,
		AmtAvailable:      hw.AMTAvailable,
	}
	// The AMT attributes follow the os_display / maintenance convention: present
	// only when they carry something, absent on the common non-AMT machine.
	if hw.AMTVersion != "" {
		out.AmtVersion = &hw.AMTVersion
	}
	if hw.AMTModel != "" {
		out.AmtModel = &hw.AMTModel
	}
	if hw.AMTFirmware != "" {
		out.AmtFirmware = &hw.AMTFirmware
	}
	return out
}

func networkInterfaceToAPI(ni device.NetworkInterfaceInfo) NetworkInterfaceInfo {
	return NetworkInterfaceInfo{
		Name: ni.Name,
		Mac:  ni.MAC,
		Ipv4: ni.IPv4,
		Ipv6: ni.IPv6,
	}
}

func deviceLogsToAPI(entries []device.LogEntry, total int, units []string, filter device.LogFilter) DeviceLogsResponse {
	apiEntries := make([]DeviceLogEntry, len(entries))
	for i, e := range entries {
		apiEntries[i] = DeviceLogEntry{
			Timestamp: e.Timestamp,
			Level:     e.Level,
			Target:    e.Target,
			Message:   e.Message,
		}
	}
	hasMore := filter.Offset+filter.Limit < total
	resp := DeviceLogsResponse{
		Entries: apiEntries,
		Total:   total,
		HasMore: hasMore,
	}
	if len(units) > 0 {
		resp.AvailableUnits = &units
	}
	return resp
}

// helpersToAPI lists each helper as its own server entry, the shape a browser's peer connection
// takes; an empty list stays an empty array.
func helpersToAPI(helpers []string) []ICEServer {
	out := make([]ICEServer, len(helpers))
	for i, helper := range helpers {
		out[i] = ICEServer{Urls: []string{helper}}
	}
	return out
}
