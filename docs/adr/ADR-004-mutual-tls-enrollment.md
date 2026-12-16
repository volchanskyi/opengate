---
number: 4
title: ECDSA P-256 mutual TLS, with enrollment by signing request
---

# ADR-004 — ECDSA P-256 mutual TLS, with enrollment by signing request

## Context

Agents run on untrusted networks, so agent and server authenticate each other,
without depending on a public certificate authority.

## Decision

The server is its own certificate authority, on a ten-year P-256 certificate.
An agent enrolls by posting a PKCS#10 signing request to
`/api/v1/enroll/{token}`; the server ignores the request's subject, chooses the
device number, and returns a certificate for that number with the trust bundle.
How the certificate is renewed, admitted and re-signed under a new master key is
[ADR-128](ADR-128-machine-identity-lifecycle.md). TLS 1.3 minimum.

Enrollment tokens are issued by an administrator with a use cap and an expiry,
for one customer and, when the administrator picks one, one of its sites. A
machine's first sign-in finds the use row naming it and lands in that token's
customer and site, so a rollout files itself; a later sign-in keeps wherever the
machine was moved. Deleting a site clears it from its tokens, which keep their
customer, as it clears it from its machines; deleting a customer deletes its
tokens with its machines.
Each enrolment is a row of its own, and a token's use count is the number of its
rows, so the enrolments of a mass rollout share no row. A token with a cap locks
its own row while an enrolment counts the uses and writes its row, so the cap
holds however many machines arrive at once; the use is released when the
certificate cannot be issued. A token with no cap takes no lock, and its use is
written once the certificate is issued.

## Consequences

Losing the master key means re-enrolling every agent.
