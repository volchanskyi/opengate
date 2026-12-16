package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// The answers to a token that names no customer, or a customer or site the tenant does not hold.
const (
	msgTokenNeedsCustomer = "an enrollment token names the customer its machines join"
	msgTokenPlaceNotFound = "customer or site not found"
)

// CreateEnrollmentToken implements StrictServerInterface.
func (s *Server) CreateEnrollmentToken(ctx context.Context, request CreateEnrollmentTokenRequestObject) (CreateEnrollmentTokenResponseObject, error) {
	if resp, denied := denyIfNotAdmin(ctx, CreateEnrollmentToken403JSONResponse{Error: msgAdminRequired}); denied {
		return resp, nil
	}
	if request.Body.OrganizationId == uuid.Nil {
		return CreateEnrollmentToken400JSONResponse{Error: msgTokenNeedsCustomer}, nil
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}
	tokenStr := hex.EncodeToString(tokenBytes)

	label := ""
	if request.Body.Label != nil {
		label = sanitizeText(*request.Body.Label, maxLabelLen)
	}
	maxUses := 0
	if request.Body.MaxUses != nil {
		maxUses = *request.Body.MaxUses
	}
	expiresInHours := 24
	if request.Body.ExpiresInHours != nil {
		expiresInHours = *request.Body.ExpiresInHours
	}

	et := &updater.EnrollmentToken{
		ID:             uuid.New(),
		Token:          tokenStr,
		Label:          label,
		CreatedBy:      ContextUserID(ctx),
		OrganizationID: request.Body.OrganizationId,
		MaxUses:        maxUses,
		UseCount:       0,
		ExpiresAt:      time.Now().UTC().Add(time.Duration(expiresInHours) * time.Hour),
	}
	if request.Body.SiteId != nil {
		et.SiteID = *request.Body.SiteId
	}

	err := s.enrollment.Create(ctx, et)
	if errors.Is(err, updater.ErrPlacementNotFound) {
		return CreateEnrollmentToken400JSONResponse{Error: msgTokenPlaceNotFound}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("create enrollment token: %w", err)
	}

	s.auditLog(ctx, ContextUserID(ctx), "enrollment.create", et.ID.String(),
		fmt.Sprintf("label=%s max_uses=%d expires_in=%dh", label, maxUses, expiresInHours))

	return CreateEnrollmentToken201JSONResponse(enrollmentTokenToAPI(et)), nil
}

// ListEnrollmentTokens implements StrictServerInterface.
func (s *Server) ListEnrollmentTokens(ctx context.Context, _ ListEnrollmentTokensRequestObject) (ListEnrollmentTokensResponseObject, error) {
	if resp, denied := denyIfNotAdmin(ctx, ListEnrollmentTokens403JSONResponse{Error: msgAdminRequired}); denied {
		return resp, nil
	}

	tokens, err := s.enrollment.List(ctx, ContextUserID(ctx))
	if err != nil {
		return nil, fmt.Errorf("list enrollment tokens: %w", err)
	}

	result := make([]EnrollmentToken, 0, len(tokens))
	for _, t := range tokens {
		result = append(result, enrollmentTokenToAPI(t))
	}
	return ListEnrollmentTokens200JSONResponse(result), nil
}

// DeleteEnrollmentToken implements StrictServerInterface.
func (s *Server) DeleteEnrollmentToken(ctx context.Context, request DeleteEnrollmentTokenRequestObject) (DeleteEnrollmentTokenResponseObject, error) {
	if resp, denied := denyIfNotAdmin(ctx, DeleteEnrollmentToken403JSONResponse{Error: msgAdminRequired}); denied {
		return resp, nil
	}

	if err := s.enrollment.Delete(ctx, request.Id); err != nil {
		if errors.Is(err, updater.ErrNotFound) {
			return DeleteEnrollmentToken404JSONResponse{Error: "token not found"}, nil
		}
		return nil, fmt.Errorf("delete enrollment token: %w", err)
	}

	s.auditLog(ctx, ContextUserID(ctx), "enrollment.delete", request.Id.String(), "")
	return DeleteEnrollmentToken204Response{}, nil
}

// optionalUUID is nil for uuid.Nil, so an absent site leaves the field out of the answer.
func optionalUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func enrollmentTokenToAPI(t *updater.EnrollmentToken) EnrollmentToken {
	return EnrollmentToken{
		Id:             t.ID,
		Token:          t.Token,
		Label:          t.Label,
		CreatedBy:      t.CreatedBy,
		OrganizationId: t.OrganizationID,
		SiteId:         optionalUUID(t.SiteID),
		MaxUses:        t.MaxUses,
		UseCount:       t.UseCount,
		ExpiresAt:      t.ExpiresAt,
		CreatedAt:      t.CreatedAt,
	}
}
