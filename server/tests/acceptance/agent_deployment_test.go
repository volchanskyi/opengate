package acceptance

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// enrolmentToken is the credential a machine being installed presents to enrol.
type enrolmentToken struct {
	ID       uuid.UUID `json:"id"`
	Token    string    `json:"token"`
	Label    string    `json:"label"`
	MaxUses  int       `json:"max_uses"`
	UseCount int       `json:"use_count"`
}

// enrolmentTokens is the administrator's token list, each token with its use count.
func (a *Technician) enrolmentTokens() []enrolmentToken {
	a.t.Helper()
	var tokens []enrolmentToken
	reply := a.Get("/api/v1/enrollment-tokens")
	require.Equalf(a.t, http.StatusOK, reply.Status, "reading the token list failed: %s", reply.Text())
	reply.Into(&tokens)
	return tokens
}

// mintEnrolmentToken creates the token an install command carries, placing its machines in the
// technician's customer.
func (a *Technician) mintEnrolmentToken(label string) enrolmentToken {
	a.t.Helper()
	return a.mintToken(map[string]any{
		"label": label, "max_uses": 0, "expires_in_hours": 24, "organization_id": a.Customer,
	})
}

// mintSiteToken creates a token placing its machines in one site of the technician's customer.
func (a *Technician) mintSiteToken(label string, site uuid.UUID) enrolmentToken {
	a.t.Helper()
	return a.mintToken(map[string]any{
		"label": label, "max_uses": 0, "expires_in_hours": 24, "organization_id": a.Customer,
		"site_id": site,
	})
}

func (a *Technician) mintToken(body map[string]any) enrolmentToken {
	a.t.Helper()
	var token enrolmentToken
	reply := a.Post("/api/v1/enrollment-tokens", body)
	require.Equalf(a.t, http.StatusCreated, reply.Status, "minting a token failed: %s", reply.Text())
	reply.Into(&token)
	require.NotEmpty(a.t, token.Token)
	return token
}

// createSite creates a site of the technician's customer and returns its number.
func (a *Technician) createSite(name string) uuid.UUID {
	a.t.Helper()
	var site struct {
		ID uuid.UUID `json:"id"`
	}
	created := a.Post("/api/v1/sites", map[string]any{"name": name, "organization_id": a.Customer})
	require.Equalf(a.t, http.StatusCreated, created.Status, "creating a site failed: %s", created.Text())
	created.Into(&site)
	return site.ID
}

// deviceSummary is a machine as the device list shows it.
type deviceSummary struct {
	ID          uuid.UUID `json:"id"`
	Hostname    string    `json:"hostname"`
	Status      string    `json:"status"`
	LastSeen    time.Time `json:"last_seen"`
	AnomalyRate *float64  `json:"anomaly_rate"`
}

func (a *Technician) devices() []deviceSummary {
	a.t.Helper()
	var listed []deviceSummary
	reply := a.Get(a.InCustomer("/api/v1/devices"))
	require.Equalf(a.t, http.StatusOK, reply.Status, "reading the device list failed: %s", reply.Text())
	reply.Into(&listed)
	return listed
}

func TestAMachineEnrolsWithATokenAndAppearsOnline(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)

	token := admin.mintEnrolmentToken("Head Office rollout")
	machine := product.Machine(token.Token, "contoso-reception-pc")

	machine.AwaitOnline()

	listed := admin.devices()
	require.Len(t, listed, 1, "the machine that enrolled is the machine in the list")
	assert.Equal(t, machine.DeviceID, listed[0].ID)
	assert.Equal(t, "contoso-reception-pc", listed[0].Hostname)
	assert.Equal(t, "online", listed[0].Status)
}

func TestAnEnrolmentTokenUsedTwiceGivesTwoDistinctMachines(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)

	token := admin.mintEnrolmentToken("shared install command")
	first := product.Machine(token.Token, "contoso-till-1")
	second := product.Machine(token.Token, "contoso-till-2")

	first.AwaitOnline()
	second.AwaitOnline()

	assert.NotEqual(t, first.DeviceID, second.DeviceID,
		"two installations are two machines, never one overwriting the other")
	assert.Len(t, admin.devices(), 2)
}

func TestATokensUseCountIsTheMachinesThatEnrolledWithIt(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)

	token := admin.mintEnrolmentToken("front desk rollout")
	product.Machine(token.Token, "contoso-desk-1").AwaitOnline()
	product.Machine(token.Token, "contoso-desk-2").AwaitOnline()

	listed := admin.enrolmentTokens()
	require.Len(t, listed, 1)
	assert.Equal(t, token.ID, listed[0].ID)
	assert.Equal(t, 2, listed[0].UseCount, "the token list counts each machine that enrolled")
}

func TestAMachineEnrolledWithASiteTokenAppearsInThatSite(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	product.arrangeCustomer("Northwind")
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)
	headOffice := admin.createSite("Head Office")

	token := admin.mintSiteToken("Head Office rollout", headOffice)
	machine := product.Machine(token.Token, "contoso-head-office-pc")
	machine.AwaitOnline()

	var inSite []deviceSummary
	reply := admin.Get(admin.InCustomer("/api/v1/devices?site_id=" + headOffice.String()))
	require.Equalf(t, http.StatusOK, reply.Status, "listing the site's machines failed: %s", reply.Text())
	reply.Into(&inSite)
	require.Len(t, inSite, 1, "the machine is filed under the site its token names")
	assert.Equal(t, machine.DeviceID, inSite[0].ID)
}

func TestAnExhaustedEnrolmentTokenIsRefused(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	contoso := product.arrangeCustomer("Contoso")
	admin := product.Administrator(contoso)

	var token enrolmentToken
	reply := admin.Post("/api/v1/enrollment-tokens", map[string]any{
		"label": "one machine only", "max_uses": 1, "expires_in_hours": 24, "organization_id": contoso,
	})
	require.Equal(t, http.StatusCreated, reply.Status)
	reply.Into(&token)

	product.Machine(token.Token, "contoso-laptop").AwaitOnline()

	assert.Equal(t, http.StatusGone, product.enrolAttempt(token.Token).Status,
		"a token that has been spent must not enrol a second machine")
}

func TestAnUnknownEnrolmentTokenIsRefused(t *testing.T) {
	t.Parallel()

	product := newProduct(t)
	product.arrangeCustomer("Contoso")

	assert.Equal(t, http.StatusNotFound, product.enrolAttempt("not-a-real-token").Status)
}

// csrNaming is a request for a fresh key whose subject names cn.
