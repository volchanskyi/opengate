package main

import (
	"context"

	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// registeringLife enrols a machine and, as the server does, writes its row a moment after the
// registration only while the connection is still open; a nil server writes nothing.
func registeringLife(credentials agentCredentials, api *fakeAPI) installFunc {
	return func(ctx context.Context, machine tenantAgent, whileConnected func()) error {
		config, err := credentials.forAgent(ctx, machine)
		if err != nil {
			return err
		}
		id, _ := deviceIDFrom(config)
		var open atomic.Bool
		open.Store(true)
		written := make(chan struct{})
		go func() {
			defer close(written)
			time.Sleep(20 * time.Millisecond)
			if open.Load() && api != nil {
				api.land(id)
			}
		}()
		whileConnected()
		open.Store(false)
		<-written
		return nil
	}
}

func TestEachMachineIsFiledWhileItsFirstConnectionIsOpen(t *testing.T) {
	filer, api := aFiler(t, 3, 3)
	api.registerOnly()
	plan := planAgents(3, 1, "soak")

	count := enrolFirst(context.Background(), plan, registeringLife(filer.credentials, api), filer, 3)

	assert.Equal(t, 3, count.Installed)
	filed, refused := filer.counts()
	assert.Equal(t, 3, filed, "the estate is filed before the walk, its rows written while connected")
	assert.Zero(t, refused)
	assert.Len(t, api.filedToCustomer, 3)

	for _, machine := range plan {
		filer.file(context.Background(), machine)
	}
	assert.Len(t, api.filedToCustomer, 3, "an arrival in the walk files nothing again")
}

func TestAMachineWhoseFirstConnectionFailedIsLeftToFileOnArrival(t *testing.T) {
	filer, api := aFiler(t, 3, 3)
	api.registerOnly()
	failing := func(context.Context, tenantAgent, func()) error { return ErrEnrollmentFailed }

	count := enrolFirst(context.Background(), planAgents(3, 1, "soak"), failing, filer, 2)

	assert.Equal(t, 3, count.Failed)
	assert.Zero(t, api.attemptsAtFiling(), "a machine with no row is never offered for filing")
}
