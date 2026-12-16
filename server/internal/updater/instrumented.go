package updater

import (
	"context"

	"github.com/google/uuid"

	"github.com/volchanskyi/opengate/server/internal/observe"
)

// Observer records the duration and success of a single repository call.
type Observer = observe.Observer

// InstrumentedDeviceUpdates decorates a DeviceUpdateRepository with per-call observation.
type InstrumentedDeviceUpdates struct {
	inner    DeviceUpdateRepository
	observer Observer
}

// NewInstrumentedDeviceUpdates wraps inner with metric observation.
func NewInstrumentedDeviceUpdates(inner DeviceUpdateRepository, observer Observer) *InstrumentedDeviceUpdates {
	return &InstrumentedDeviceUpdates{inner: inner, observer: observer}
}

func (i *InstrumentedDeviceUpdates) Create(ctx context.Context, du *DeviceUpdate) error {
	return observe.Call0(i.observer, "updater.DeviceUpdate.Create", func() error { return i.inner.Create(ctx, du) })
}

func (i *InstrumentedDeviceUpdates) SetStatus(ctx context.Context, deviceID uuid.UUID, version string, status Status, errMsg string) error {
	return observe.Call0(i.observer, "updater.DeviceUpdate.SetStatus", func() error { return i.inner.SetStatus(ctx, deviceID, version, status, errMsg) })
}

func (i *InstrumentedDeviceUpdates) ListByVersion(ctx context.Context, version string) ([]*DeviceUpdate, error) {
	return observe.Call(i.observer, "updater.DeviceUpdate.ListByVersion", func() ([]*DeviceUpdate, error) { return i.inner.ListByVersion(ctx, version) })
}

// InstrumentedEnrollment decorates an EnrollmentTokenRepository with per-call
// observation.
type InstrumentedEnrollment struct {
	inner    EnrollmentTokenRepository
	observer Observer
}

// NewInstrumentedEnrollment wraps inner with metric observation.
func NewInstrumentedEnrollment(inner EnrollmentTokenRepository, observer Observer) *InstrumentedEnrollment {
	return &InstrumentedEnrollment{inner: inner, observer: observer}
}

func (i *InstrumentedEnrollment) Create(ctx context.Context, t *EnrollmentToken) error {
	return observe.Call0(i.observer, "updater.Enrollment.Create", func() error { return i.inner.Create(ctx, t) })
}

func (i *InstrumentedEnrollment) GetByToken(ctx context.Context, token string) (*EnrollmentToken, error) {
	return observe.Call(i.observer, "updater.Enrollment.GetByToken", func() (*EnrollmentToken, error) { return i.inner.GetByToken(ctx, token) })
}

func (i *InstrumentedEnrollment) List(ctx context.Context, createdBy uuid.UUID) ([]*EnrollmentToken, error) {
	return observe.Call(i.observer, "updater.Enrollment.List", func() ([]*EnrollmentToken, error) { return i.inner.List(ctx, createdBy) })
}

func (i *InstrumentedEnrollment) Delete(ctx context.Context, id uuid.UUID) error {
	return observe.Call0(i.observer, "updater.Enrollment.Delete", func() error { return i.inner.Delete(ctx, id) })
}

func (i *InstrumentedEnrollment) RecordUse(ctx context.Context, tokenID, deviceID uuid.UUID) error {
	return observe.Call0(i.observer, "updater.Enrollment.RecordUse", func() error { return i.inner.RecordUse(ctx, tokenID, deviceID) })
}

func (i *InstrumentedEnrollment) ReserveUse(ctx context.Context, tokenID uuid.UUID) (uuid.UUID, error) {
	return observe.Call(i.observer, "updater.Enrollment.ReserveUse", func() (uuid.UUID, error) { return i.inner.ReserveUse(ctx, tokenID) })
}

func (i *InstrumentedEnrollment) NameUse(ctx context.Context, useID, deviceID uuid.UUID) error {
	return observe.Call0(i.observer, "updater.Enrollment.NameUse", func() error { return i.inner.NameUse(ctx, useID, deviceID) })
}

func (i *InstrumentedEnrollment) ReleaseUse(ctx context.Context, useID uuid.UUID) error {
	return observe.Call0(i.observer, "updater.Enrollment.ReleaseUse", func() error { return i.inner.ReleaseUse(ctx, useID) })
}
