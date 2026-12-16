package api

import (
	"context"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/volchanskyi/opengate/server/internal/devicecert"
	"github.com/volchanskyi/opengate/server/internal/updater"
)

// Enroll implements StrictServerInterface on a public endpoint that needs no authentication.
func (s *Server) Enroll(ctx context.Context, request EnrollRequestObject) (EnrollResponseObject, error) {
	if s.cert == nil {
		return nil, fmt.Errorf("cert provider not configured")
	}

	et, resp, err := s.validateEnrollmentToken(ctx, request.Token)
	if err != nil {
		return nil, err
	}
	if resp != nil {
		return resp, nil
	}

	host, quicHost := s.deriveEnrollHosts(ctx)

	result := Enroll200JSONResponse{
		CaPem:        string(s.cert.CACertPEM()),
		ServerAddr:   quicHost + ":9090",
		ServerDomain: host,
	}

	if s.signing != nil {
		key := s.signing.PublicKeyHex()
		result.UpdateSigningKey = &key
	}

	// An empty csr_pem is the install script's probe: it validates the token without a use.
	if request.Body != nil && request.Body.CsrPem != "" {
		issued, refused, err := s.enrolMachine(ctx, et, request.Body.CsrPem)
		if err != nil {
			return nil, err
		}
		if refused != nil {
			return refused, nil
		}
		result.CertPem = &issued.certPEM
		result.DeviceId = &issued.deviceID
	}

	return result, nil
}

// msgTokenExhausted answers an enrolment on a token whose uses have reached its limit.
const msgTokenExhausted = "enrollment token exhausted"

// issuedCert is the number and certificate an enrolment hands the machine.
type issuedCert struct {
	deviceID uuid.UUID
	certPEM  string
}

// enrolMachine issues the machine its certificate and records the use. A token with a limit
// reserves its use first, so enrolments arriving together never pass the limit.
func (s *Server) enrolMachine(ctx context.Context, et *updater.EnrollmentToken, csrPEM string) (issuedCert, EnrollResponseObject, error) {
	if et.MaxUses <= 0 {
		issued, refused, err := s.issueOrRefuse(ctx, csrPEM)
		if refused != nil || err != nil {
			return issuedCert{}, refused, err
		}
		if err := s.enrollment.RecordUse(ctx, et.ID, issued.deviceID); err != nil {
			return issuedCert{}, nil, fmt.Errorf("record token use: %w", err)
		}
		return issued, nil, nil
	}

	useID, err := s.enrollment.ReserveUse(ctx, et.ID)
	if errors.Is(err, updater.ErrExhausted) {
		return issuedCert{}, Enroll410JSONResponse{Error: msgTokenExhausted}, nil
	}
	if err != nil {
		return issuedCert{}, nil, fmt.Errorf("reserve token use: %w", err)
	}
	issued, refused, err := s.issueOrRefuse(ctx, csrPEM)
	if refused != nil || err != nil {
		if releaseErr := s.enrollment.ReleaseUse(ctx, useID); releaseErr != nil {
			s.logger.Warn("a failed enrolment kept its token use", "error", releaseErr)
		}
		return issuedCert{}, refused, err
	}
	if err := s.enrollment.NameUse(ctx, useID, issued.deviceID); err != nil {
		return issuedCert{}, nil, fmt.Errorf("name token use: %w", err)
	}
	return issued, nil, nil
}

// issueOrRefuse signs the request, answering 400 for a request the issuer cannot accept.
func (s *Server) issueOrRefuse(ctx context.Context, csrPEM string) (issuedCert, EnrollResponseObject, error) {
	deviceID, certPEM, err := s.issueEnrolment(ctx, csrPEM)
	if errors.Is(err, devicecert.ErrInvalidRequest) {
		s.logger.Warn("enrollment request refused", "error", err)
		return issuedCert{}, Enroll400JSONResponse{Error: "invalid enrollment request"}, nil
	}
	if err != nil {
		return issuedCert{}, nil, fmt.Errorf("issue enrollment certificate: %w", err)
	}
	return issuedCert{deviceID: deviceID, certPEM: certPEM}, nil, nil
}

// validateEnrollmentToken fetches the token and checks expiry/usage limits.
// Returns (token, nil, nil) on success, or (nil, response, nil) for client errors.
func (s *Server) validateEnrollmentToken(ctx context.Context, token string) (*updater.EnrollmentToken, EnrollResponseObject, error) {
	et, err := s.enrollment.GetByToken(ctx, token)
	if err != nil {
		if errors.Is(err, updater.ErrNotFound) {
			return nil, Enroll404JSONResponse{Error: "invalid enrollment token"}, nil
		}
		return nil, nil, fmt.Errorf("get enrollment token: %w", err)
	}

	if time.Now().UTC().After(et.ExpiresAt) {
		return nil, Enroll410JSONResponse{Error: "enrollment token expired"}, nil
	}

	if et.MaxUses > 0 && et.UseCount >= et.MaxUses {
		return nil, Enroll410JSONResponse{Error: msgTokenExhausted}, nil
	}

	return et, nil, nil
}

// deriveEnrollHosts extracts the hostname and QUIC address from the request context.
func (s *Server) deriveEnrollHosts(ctx context.Context) (host, quicHost string) {
	httpReq := httpRequestFromContext(ctx)
	host = httpReq.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}

	quicHost = host
	if s.quicHost != "" {
		quicHost = s.quicHost
	}
	return host, quicHost
}

// issueEnrolment decodes a PEM certificate request and has it signed under a device number the
// server chooses, returning that number and the certificate as PEM.
func (s *Server) issueEnrolment(ctx context.Context, csrPEM string) (uuid.UUID, string, error) {
	block, _ := pem.Decode([]byte(csrPEM))
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return uuid.Nil, "", fmt.Errorf("%w: not a PEM certificate request", devicecert.ErrInvalidRequest)
	}
	deviceID, certDER, err := s.cert.Enroll(ctx, block.Bytes)
	if err != nil {
		return uuid.Nil, "", err
	}
	return deviceID, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})), nil
}

// GetServerCA implements StrictServerInterface.
func (s *Server) GetServerCA(ctx context.Context, _ GetServerCARequestObject) (GetServerCAResponseObject, error) {
	if s.cert == nil {
		return nil, fmt.Errorf("cert provider not configured")
	}
	return GetServerCA200JSONResponse{Pem: string(s.cert.CACertPEM())}, nil
}
