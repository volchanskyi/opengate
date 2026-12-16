package acceptance

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/volchanskyi/opengate/server/internal/dbtx"
)

// fleetSummary is the count strip at the top of the dashboard.
type fleetSummary struct {
	Total   int `json:"total"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
}

// dashboard is the summary a technician's fleet page opens on.
func (a *Technician) dashboard() fleetSummary {
	a.t.Helper()
	var summary fleetSummary
	reply := a.Get(a.InCustomer("/api/v1/devices/summary"))
	require.Equalf(a.t, http.StatusOK, reply.Status, "reading the dashboard failed: %s", reply.Text())
	reply.Into(&summary)
	return summary
}

// fileUnder moves a machine to a customer.
func (a *Technician) fileUnder(machine *Machine, customer any) Reply {
	a.t.Helper()
	return a.Put("/api/v1/devices/"+machine.DeviceID.String()+"/organization",
		map[string]any{"organization_id": customer})
}

func TestTheDashboardAgreesWithTheDeviceList(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	token := admin.mintEnrolmentToken("Head Office").Token

	online := product.Machine(token, "contoso-desk-01")
	online.AwaitOnline()
	departed := product.Machine(token, "contoso-desk-02")
	departed.AwaitOnline()
	departed.Disconnect()

	require.Eventually(t, func() bool {
		return admin.dashboard().Offline == 1
	}, eventually, poll, "a machine that left the network is offline on the dashboard")

	summary := admin.dashboard()
	assert.Equal(t, 2, summary.Total)
	assert.Equal(t, 1, summary.Online)
	assert.Len(t, admin.devices(), summary.Total,
		"the count strip and the list below it describe one estate")
}

func TestATechnicianSeesOneCustomersMachinesAtATime(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	fabrikam := product.arrangeCustomer("Fabrikam")
	admin := product.Administrator(contoso)
	token := admin.mintEnrolmentToken("rollout").Token

	contosoMachine := product.Machine(token, "contoso-desk-01")
	contosoMachine.AwaitOnline()
	fabrikamMachine := product.Machine(token, "fabrikam-desk-01")
	fabrikamMachine.AwaitOnline()
	require.Equal(t, http.StatusOK, admin.fileUnder(fabrikamMachine, fabrikam).Status)

	looking := product.Administrator(fabrikam)
	fabrikamList := looking.devices()
	require.Len(t, fabrikamList, 1)
	assert.Equal(t, fabrikamMachine.DeviceID, fabrikamList[0].ID,
		"Fabrikam's page shows Fabrikam's machine")

	contosoList := admin.devices()
	require.Len(t, contosoList, 1)
	assert.Equal(t, contosoMachine.DeviceID, contosoList[0].ID,
		"and Contoso's page does not show it")
	assert.Equal(t, 1, looking.dashboard().Total,
		"the counts narrow with the list, or the dashboard describes somebody else's estate")
}

func TestNotAssignedListsOnlyTheMachinesWithNoSite(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	token := admin.mintEnrolmentToken("Head Office").Token

	frontDesk := product.Machine(token, "contoso-front-desk")
	frontDesk.AwaitOnline()
	loose := product.Machine(token, "contoso-spare-laptop")
	loose.AwaitOnline()

	var site struct {
		ID uuid.UUID `json:"id"`
	}
	created := admin.Post("/api/v1/sites", map[string]any{"name": "Front Desk", "organization_id": contoso})
	require.Equalf(t, http.StatusCreated, created.Status, "creating a site failed: %s", created.Text())
	created.Into(&site)
	filed := admin.Patch("/api/v1/devices/"+frontDesk.DeviceID.String(), map[string]any{"site_id": site.ID})
	require.Equalf(t, http.StatusOK, filed.Status, "filing a machine failed: %s", filed.Text())

	unfiled := admin.page(admin.InCustomer("/api/v1/devices?without_site=true")).Items
	require.Len(t, unfiled, 1)
	assert.Equal(t, loose.DeviceID, unfiled[0].ID)

	both := admin.Get(admin.InCustomer("/api/v1/devices?without_site=true&site_id=" + site.ID.String()))
	assert.Equal(t, http.StatusBadRequest, both.Status, "a machine cannot be in a site and in none")
}

// devicePage is one page of the device list and where the next one starts.
type devicePage struct {
	Items      []deviceSummary `json:"items"`
	NextCursor *string         `json:"next_cursor"`
	Total      *int            `json:"total"`
	ScopeTotal *int            `json:"scope_total"`
}

// page reads one page of the device list at path, which carries the request's filters.
func (a *Technician) page(path string) devicePage {
	a.t.Helper()
	var page devicePage
	reply := a.Get(path)
	require.Equalf(a.t, http.StatusOK, reply.Status, "reading the device list failed: %s", reply.Text())
	reply.Into(&page)
	return page
}

// everyPage reads the device list at path, which carries a query, from its first page to its last.
func (a *Technician) everyPage(path string) []devicePage {
	a.t.Helper()
	pages := []devicePage{a.page(path)}
	for next := pages[0].NextCursor; next != nil; next = pages[len(pages)-1].NextCursor {
		require.Lessf(a.t, len(pages), 100, "the device list at %s never reached its end", path)
		pages = append(pages, a.page(path+"&cursor="+url.QueryEscape(*next)))
	}
	return pages
}

// machinesOn lists the machines of every page in the order the pages showed them.
func machinesOn(pages []devicePage) []deviceSummary {
	var machines []deviceSummary
	for _, p := range pages {
		machines = append(machines, p.Items...)
	}
	return machines
}

func TestTheDeviceListReadsAHundredMachinesAPageInHostnameOrder(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	product.arrangeMachines(arrangeTenantContext(), contoso, 250)

	pages := admin.everyPage(admin.InCustomer("/api/v1/devices"))
	require.Len(t, pages, 3)
	assert.Len(t, pages[0].Items, 100)
	assert.Len(t, pages[1].Items, 100)
	assert.Len(t, pages[2].Items, 50)
	assert.NotNil(t, pages[0].NextCursor, "the first page names the second")
	assert.NotNil(t, pages[1].NextCursor, "the second page names the third")
	require.NotNil(t, pages[0].Total)
	assert.Equal(t, 250, *pages[0].Total)

	machines := machinesOn(pages)
	hostnames := make([]string, 0, len(machines))
	seen := make(map[uuid.UUID]bool, len(machines))
	for _, m := range machines {
		hostnames = append(hostnames, m.Hostname)
		seen[m.ID] = true
	}
	assert.True(t, slices.IsSorted(hostnames), "the pages run in hostname order")
	assert.Len(t, seen, 250, "every machine shows once across the pages")
}

func TestASearchAndTheOnlineFilterNarrowOnTheServer(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	reception := product.Machine(admin.mintEnrolmentToken("Head Office").Token, "contoso-reception-pc")
	reception.AwaitOnline()
	product.arrangeMachines(arrangeTenantContext(), contoso, 150)

	searched := admin.page(admin.InCustomer("/api/v1/devices?q=RECEPTION"))
	require.Len(t, searched.Items, 1, "the search ignores case and reaches past the first page")
	assert.Equal(t, reception.DeviceID, searched.Items[0].ID)
	require.NotNil(t, searched.Total)
	require.NotNil(t, searched.ScopeTotal)
	assert.Equal(t, 1, *searched.Total, "the count names the machines the search matched")
	assert.Equal(t, 151, *searched.ScopeTotal, "and the customer's whole fleet beside it")

	online := admin.page(admin.InCustomer("/api/v1/devices?status=online"))
	require.Len(t, online.Items, 1)
	assert.Equal(t, reception.DeviceID, online.Items[0].ID)
	assert.Nil(t, online.NextCursor)

	offline := machinesOn(admin.everyPage(admin.InCustomer("/api/v1/devices?status=offline")))
	assert.Len(t, offline, 150)
	for _, m := range offline {
		assert.NotEqual(t, reception.DeviceID, m.ID, "an online machine is no offline page's row")
	}
}

func TestNoPageOfTheDeviceListShowsAnotherTenantsMachines(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	product.arrangeMachines(arrangeTenantContext(), contoso, 120)
	northwind := dbtx.WithTenant(arrangeTenantContext(), product.arrangeSeparateTenant("Northwind"), false)
	foreign := product.arrangeMachines(northwind, uuid.Nil, 120)

	machines := machinesOn(admin.everyPage("/api/v1/devices?limit=50"))
	assert.Len(t, machines, 120, "the tenant's list holds its own machines alone")
	for _, m := range machines {
		assert.Falsef(t, foreign[m.ID], "Northwind's machine %s shows on Contoso's list", m.Hostname)
	}
}

// listed is the row the device list shows for one machine.
func (a *Technician) listed(machine *Machine) deviceSummary {
	a.t.Helper()
	for _, d := range a.devices() {
		if d.ID == machine.DeviceID {
			return d
		}
	}
	require.FailNowf(a.t, "machine missing from the device list", "%s", machine.Hostname)
	return deviceSummary{}
}

func TestAMachineThatDisconnectsShowsOfflineWithTheTimeItLeft(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	laptop := product.Machine(admin.mintEnrolmentToken("Head Office").Token, "contoso-laptop-07")
	laptop.AwaitOnline()
	require.Equal(t, "online", admin.listed(laptop).Status)

	left := time.Now()
	laptop.Disconnect()
	require.Eventually(t, func() bool {
		return admin.listed(laptop).Status == "offline"
	}, eventually, poll, "a machine that left the network shows offline")
	assert.WithinDuration(t, left, admin.listed(laptop).LastSeen, 5*time.Second,
		"the list shows the time the machine left")

	laptop.Reconnect()
	require.Eventually(t, func() bool {
		return admin.listed(laptop).Status == "online"
	}, eventually, poll, "a machine that comes back shows online again")
}
