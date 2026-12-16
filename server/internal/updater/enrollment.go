package updater

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// EnrollmentToken authorises agent enrollment and CA certificate retrieval. A machine it enrols
// lands in its customer, and in its site when it names one.
type EnrollmentToken struct {
	ID             uuid.UUID `json:"id"`
	Token          string    `json:"token"`
	Label          string    `json:"label"`
	CreatedBy      uuid.UUID `json:"created_by"`
	OrganizationID uuid.UUID `json:"organization_id"`
	// SiteID is uuid.Nil for a token that places its machines under the customer alone.
	SiteID    uuid.UUID `json:"site_id"`
	MaxUses   int       `json:"max_uses"`
	UseCount  int       `json:"use_count"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// ErrExhausted is returned by ReserveUse when the token's uses have reached its limit.
var ErrExhausted = errors.New("enrollment token exhausted")

// ErrPlacementNotFound is returned by Create when the token's customer is not in the caller's
// tenant, or its site is not in that customer.
var ErrPlacementNotFound = errors.New("enrollment token customer or site not found")

// EnrollmentTokenRepository is the persistence port for agent enrollment tokens. Each enrolment
// is a use row of its own, and a token's use count is the number of its rows.
type EnrollmentTokenRepository interface {
	// Create refuses with ErrPlacementNotFound a customer or site the caller's tenant does not hold.
	Create(ctx context.Context, t *EnrollmentToken) error
	// GetByToken counts the token's uses only when it has a limit, so the enrol read of an
	// unlimited token reads no use rows.
	GetByToken(ctx context.Context, token string) (*EnrollmentToken, error)
	List(ctx context.Context, createdBy uuid.UUID) ([]*EnrollmentToken, error)
	Delete(ctx context.Context, id uuid.UUID) error
	// RecordUse writes one use of the token naming the machine it enrolled, and takes no lock.
	RecordUse(ctx context.Context, tokenID, deviceID uuid.UUID) error
	// ReserveUse locks the token, counts its uses and writes one naming no machine yet, or
	// returns ErrExhausted at the limit.
	ReserveUse(ctx context.Context, tokenID uuid.UUID) (uuid.UUID, error)
	// NameUse names the machine a reserved use enrolled.
	NameUse(ctx context.Context, useID, deviceID uuid.UUID) error
	// ReleaseUse deletes a reserved use whose enrolment failed.
	ReleaseUse(ctx context.Context, useID uuid.UUID) error
}
