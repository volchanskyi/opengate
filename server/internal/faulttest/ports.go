package faulttest

import (
	"context"

	"github.com/volchanskyi/opengate/server/internal/device"
	"github.com/volchanskyi/opengate/server/internal/session"
)

// Each override passes the caller's context to the fault and to the real call,
// so the tenant scope always survives.

// FaultDevices decorates a device.Repository.
type FaultDevices struct {
	device.Repository
	faults *faultSet
}

// WrapDevices returns a device.Repository decorator around real.
func WrapDevices(real device.Repository) *FaultDevices {
	return &FaultDevices{Repository: real, faults: newFaultSet()}
}

// Arm sets the fault for the named method.
func (f *FaultDevices) Arm(method string, s Spec) { f.faults.arm(method, s) }

// Clear removes the fault armed for method.
func (f *FaultDevices) Clear(method string) { f.faults.clear(method) }

// Get consults the "Get" fault, then delegates.
func (f *FaultDevices) Get(ctx context.Context, id device.DeviceID) (*device.Device, error) {
	if delegate, err := f.faults.apply(ctx, "Get"); !delegate {
		return nil, err
	}
	return f.Repository.Get(ctx, id)
}

// List consults the "List" fault, then delegates.
func (f *FaultDevices) List(ctx context.Context, filter device.Filter) (device.Page, error) {
	if delegate, err := f.faults.apply(ctx, "List"); !delegate {
		return device.Page{}, err
	}
	return f.Repository.List(ctx, filter)
}

// FaultSessions decorates a session.Repository.
type FaultSessions struct {
	session.Repository
	faults *faultSet
}

// WrapSessions returns a session.Repository decorator around real.
func WrapSessions(real session.Repository) *FaultSessions {
	return &FaultSessions{Repository: real, faults: newFaultSet()}
}

// Arm sets the fault for a method name.
func (f *FaultSessions) Arm(method string, s Spec) { f.faults.arm(method, s) }

// Clear removes the fault armed for method.
func (f *FaultSessions) Clear(method string) { f.faults.clear(method) }

// Get consults the "Get" fault, then delegates.
func (f *FaultSessions) Get(ctx context.Context, token string) (*session.Session, error) {
	if delegate, err := f.faults.apply(ctx, "Get"); !delegate {
		return nil, err
	}
	return f.Repository.Get(ctx, token)
}

var (
	_ device.Repository  = (*FaultDevices)(nil)
	_ session.Repository = (*FaultSessions)(nil)
)
