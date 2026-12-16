package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"sync"
)

// agentCredentials issues the TLS material one simulated machine dials with.
type agentCredentials interface {
	forAgent(ctx context.Context, plan tenantAgent) (*tls.Config, error)
}

// newAgentCredentials enrols every machine through the server, which admits only the
// certificates it recorded issuing; tokenFor names the token the machine at an index spends.
func newAgentCredentials(enrollURL string, tokenFor func(index int) string) (agentCredentials, error) {
	if enrollURL == "" {
		return nil, errors.New("the harness enrols through the server: pass -enroll-url, since the server admits only the certificates it issued")
	}
	if tokenFor(0) == "" {
		return nil, errors.New("enrolling needs a token; mint one through the admin API before the run")
	}
	if err := CheckTarget(enrollURL); err != nil {
		return nil, err
	}
	return enrolledCredentials{baseURL: enrollURL, tokenFor: tokenFor}, nil
}

// enrolledCredentials asks the server for a certificate, keeping private keys on the harness
// and sending only signing requests.
type enrolledCredentials struct {
	baseURL  string
	tokenFor func(index int) string
}

func (c enrolledCredentials) forAgent(ctx context.Context, plan tenantAgent) (*tls.Config, error) {
	issued, err := EnrollAgent(ctx, EnrollOptions{
		BaseURL:         c.baseURL,
		EnrollmentToken: c.tokenFor(plan.agentIndex),
		Hostname:        plan.hostname,
		// The machine's enrolment and its arrival share one per-address allowance.
		PresentedAddress: presentedAddress(plan.agentIndex),
	})
	if err != nil {
		return nil, fmt.Errorf("enroll %s: %w", plan.hostname, err)
	}
	return issued.AgentTLSConfig()
}

// enrolOnce wraps a credential source so a machine's identity is minted once, keyed by its name,
// and reused on every reconnect.
func enrolOnce(source agentCredentials) agentCredentials {
	return &heldCredentials{source: source, held: map[string]*heldCredential{}}
}

// heldCredentials is the identities the run has minted so far.
type heldCredentials struct {
	source agentCredentials
	mu     sync.Mutex
	held   map[string]*heldCredential
}

// heldCredential is one machine's identity, and the guard that keeps a fleet
// starting together from minting it more than once.
type heldCredential struct {
	once   sync.Once
	config *tls.Config
	err    error
}

func (c *heldCredentials) forAgent(ctx context.Context, plan tenantAgent) (*tls.Config, error) {
	c.mu.Lock()
	entry, known := c.held[plan.hostname]
	if !known {
		entry = &heldCredential{}
		c.held[plan.hostname] = entry
	}
	c.mu.Unlock()

	entry.once.Do(func() { entry.config, entry.err = c.source.forAgent(ctx, plan) })

	if entry.err != nil {
		// A refusal is forgotten so the next start asks again.
		c.forget(plan.hostname, entry)
		return nil, entry.err
	}
	return entry.config, nil
}

// forget drops one machine's failed enrolment, unless a later start has already
// replaced it.
func (c *heldCredentials) forget(hostname string, entry *heldCredential) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.held[hostname] == entry {
		delete(c.held, hostname)
	}
}
