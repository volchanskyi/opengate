package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildFixtureCreatesEveryCustomerAndSiteThePlanDeclares(t *testing.T) {
	fleet := buildFleet(t, FixtureSmall, 7)

	assert.Len(t, fleet.api.organizations, len(fleet.plan.Customers), "one customer per plan row")
	assert.Len(t, fleet.api.sites, fleet.plan.Sites, "one site per plan row")
	assert.Len(t, fleet.api.registered, len(fleet.plan.Users), "one account per plan row")
	assert.Equal(t, "enrol-secret", fleet.fixture.EnrollmentToken, "the machines need a way in")
	assert.Equal(t, fleet.plan.Devices, fleet.fixture.PlannedDevices)

	for _, name := range fleet.api.organizations {
		assert.True(t, strings.HasPrefix(name, loadTestMarker), "customer %q carries no marker", name)
	}
}

func TestBuildFixtureStopsAtTheFirstRefusal(t *testing.T) {
	plan := smallPlan(t)

	api := &fakeAPI{failAt: "/api/v1/sites"}
	client := newFixtureClient(t, api)
	require.NoError(t, client.SignIn("admin@service.invalid", "secret"))

	_, err := client.BuildFixture(plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "site")
}

func TestBuildFixtureNeedsASession(t *testing.T) {
	plan := smallPlan(t)

	api := &fakeAPI{}
	client := newFixtureClient(t, api)

	_, err := client.BuildFixture(plan)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sign in")
}

func TestTheEnrolmentCredentialOutlivesTheRunThatSpendsIt(t *testing.T) {
	plan := smallPlan(t)

	api := &fakeAPI{}
	client := newFixtureClientForRun(t, api, 5*time.Hour)
	require.NoError(t, client.SignIn("admin@service.invalid", "secret"))

	_, err := client.BuildFixture(plan)
	require.NoError(t, err)

	hours := api.hoursAsked()
	require.Len(t, hours, 1)
	assert.GreaterOrEqual(t, hours[0], 6,
		"the credential covers the walk and the fixture build that precedes it")
}

func smallPlan(t *testing.T) FixturePlan {
	t.Helper()
	plan, err := PlanFixture(FixtureSmall, 1)
	require.NoError(t, err)
	return plan
}
