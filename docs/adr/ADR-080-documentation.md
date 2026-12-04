---
number: 80
title: How documentation and decisions are kept
---

# ADR-080 — How documentation and decisions are kept

## Context

The same fact lived in several places and the copies drifted. Measured on the
state files: 85% of an index row's distinctive terms already appeared in the ADR
it pointed at, but only 5% of the words matched, so the two said the same thing
differently and no diff ever showed them disagreeing.

## Decision

**Documentation lives in the repository, under [`docs/`](../).** It is versioned
with the code it describes and reviewed in the same change.

**A fact has one home and everything else links to it.** Numbers, versions,
flags and paths are not copied into prose. The test for a sentence: if the code
changed, would this sentence need editing? Then it should have been a link.

**Three trees, and one question decides which.** Can a technician or a customer
see or do this, or is it how we build, deploy and run it?
[`product/`](../product/) is the first, [`architecture/`](../architecture/) is
how it is built, [`infrastructure/`](../infrastructure/) is how it runs. A
chapter lives in exactly one tree, appears in exactly one row of
[`Home.md`](../Home.md), and a product chapter links no build path.

**Documentation describes live state only.** Nothing narrates what was removed
or replaced. Both the seam and this are gates, not conventions.
The live-state gate
([`docs-live-state.test.sh`](../../scripts/tests/docs-live-state.test.sh))
matches paragraph-joined text, so a phrase straddling an 80-column wrap is
caught, and carries no allowlist. Its phrase list is narrower than the rule:
`used to `, `the old ` and `the previous ` are left out, since each also reads
as plain description — "the namespace used to construct the endpoint" — in a
dozen live pages. Its scope covers `docs/**` minus the decision records, whose
Context sections state the problem a decision solved.

**Every page opens with its contents.** Each page under `docs/` except the
decision records starts, right after its title, with a list linking every
`##` to `####` heading in order, and its headings are short, plain and unique on
the page. A long page is navigated rather than read top to bottom, and the list
is what a reader navigates by; one written by hand falls behind the first heading
anybody adds, so the link check holds the list to the headings with the anchors it
already resolves, and a renamed heading has its links repointed in the same
change. Decision records are read by number rather than navigated, so they are
left out.

**Every ADR is editable and describes what is true now.** There is no superseded
status and no supersession chain: when a decision changes, the ADR that holds it
is rewritten, and if the old decision left nothing behind, it is deleted. What
changed is in git history, which is where a history belongs.

**Minor work does not get an ADR.** A fix, a patch or a repair belongs in the
ADR whose decision it refines, or nowhere.

**The ADR is the only home of a decision and its reasoning.** The state files
are pointers with just enough text to choose a link:
[`decisions.md`](../../.claude/decisions.md) is the index,
[`phases.md`](../../.claude/phases.md) is the ledger, and
[`techdebt.md`](../../.claude/techdebt.md) is the register. Index rows are
capped at 200 characters of prose and ledger rows at 300, and a row is shortened
by moving its content into the ADR, never by deleting it.

**The root README sells; `docs/` explains.** No protocol, library or file path
appears in the README.

## Consequences

An ADR that nobody can edit rots, and a reader cannot tell a rotted ADR from a
current one. Mutability costs the ability to read a decision as it was
originally written, which git provides.
