package device

import "github.com/google/uuid"

// The device list is read in pages of DefaultPageSize, and no page holds more than MaxPageSize.
const (
	DefaultPageSize = 100
	MaxPageSize     = 500
)

// Presence narrows a device list by whether a machine is online.
type Presence string

// PresenceOnline keeps online machines; PresenceOffline keeps every machine not online,
// connecting ones included. The zero Presence keeps both.
const (
	PresenceOnline  Presence = "online"
	PresenceOffline Presence = "offline"
)

// IDSet names machines a list keeps, or with Exclude the machines it drops.
type IDSet struct {
	IDs     []DeviceID
	Exclude bool
}

// Cursor is where a page ended: the last row's hostname and number, which order the list uniquely.
type Cursor struct {
	Hostname string
	ID       DeviceID
}

// IsZero reports whether the cursor names no position, which starts a list at its first page.
func (c Cursor) IsZero() bool { return c.ID == uuid.Nil }

// Filter narrows a device list. A zero field matches everything, and set fields narrow together.
type Filter struct {
	SiteID         SiteID
	OrganizationID OrganizationID
	// WithoutSite narrows to devices filed under no site.
	WithoutSite bool
	// Search keeps machines whose hostname or operating system holds it, ignoring case.
	Search        string
	Presence      Presence
	InMaintenance bool
	// Among, when set, keeps or drops the machines it names.
	Among *IDSet
	// After starts the page past this position; Limit is the page's size, brought into
	// 1 to MaxPageSize with DefaultPageSize for zero.
	After Cursor
	Limit int
}

// pageSize is the filter's page size brought into the bounds a page keeps.
func (f Filter) pageSize() int {
	switch {
	case f.Limit <= 0:
		return DefaultPageSize
	case f.Limit > MaxPageSize:
		return MaxPageSize
	default:
		return f.Limit
	}
}

// Page is one page of a device list and where the next one starts.
type Page struct {
	Devices []*Device
	// Next is the position the following page starts after; zero when this page reached the end.
	Next Cursor
	// Counted marks a first page, which carries Total, the machines the filter keeps, and
	// ScopeTotal, the machines of its customer and site before the other fields narrow them.
	Counted    bool
	Total      int
	ScopeTotal int
}
