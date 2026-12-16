# Implementation Plan: Cleanup and Coordination Hardening

**Branch**: `006-cleanup-coordination-hardening` | **Date**: 2026-12-11 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `specs/006-cleanup-coordination-hardening/spec.md`

## Summary

Deliver four independently shippable fixes to the evidence-cleanup and provider
coordination pipeline: (1) recover from discovery-only provider `Describe`
failures while keeping genuine uncertainty fail-closed; (2) make report
publication and cleanup inventory robust to large reports and delimiter-bearing
Markdown; (3) make complypack invalidation atomic with cache/state mutation; and
(4) apply LOW-severity cleanup correctness and bookkeeping follow-ups. Each
story is a separate PR; the epic is delivered as a Speckit spec committed before
implementation.

## Technical Context

**Language/Version**: Go 1.26.11

**Primary Dependencies**: Cobra (CLI), HashiCorp go-plugin + gRPC (provider
lifecycle), `oras-go` (OCI cache), `testify` (tests), Gemara types

**Storage**: XDG cache/data (`~/.cache/complytime`, `~/.local/share/complytime`)
plus workspace-local `.complytime/` coordination, generation, and scan
directories

**Testing**: stdlib `testing` + `testify`; `make test-unit` (race + coverage);
targeted package tests for `pkg/provider`, `internal/evidencecleanup`,
`internal/workspacecoord`, `internal/output`, and `cmd/complyctl/cli`

**Target Platform**: Linux and macOS (existing support matrix)

**Project Type**: CLI tool (single Go module)

**Performance Goals**: Bounded memory for report publication/inventory; no
unbounded `io.ReadAll` of reports; no user-visible latency regression on `get`,
`scan`, or `clean`

**Constraints**: Preserve fail-closed coordination; no changes to public
provider proto; no spec-artifact edits during implementation; CRAP <= 30 for new
functions; SPDX header on every new Go file

**Scale/Scope**: Provider count in single digits (ampel/opa/openscap); reports
typically < 1 MiB but may legitimately exceed 8 MiB; inventories bounded at
256 MiB / 10,000 entries

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Single Source of Truth | PASS | Story 4 centralizes the managed directory and provider allowlist; no new magic strings/numbers. |
| II. Simplicity & Isolation | PASS | One concern per user story/PR; provider state, publication, invalidation, cleanup kept in their existing packages. |
| III. Incremental Improvement | PASS | Story 4 hygiene is its own PR; cross-cutting edits stay scoped to the touched packages. |
| IV. Readability First | PASS | Explicit names (`servedOperation`, `pendingInvalidation`) and comments explaining *why* fail-closed semantics differ. |
| V. Do Not Reinvent the Wheel | PASS | Uses existing go-plugin shutdown, `oras-go`, and stdlib `io.Copy`/SHA-256; no new dependencies planned. |
| VI. Composability | PASS | Format and reason outputs stay machine-readable; no changes to report formats. |
| VII. Convention Over Configuration | PASS | Reuses existing constants, manifest versioning, and cleanup group semantics. |

No constitution violations; no complexity-tracking exceptions required.

## Project Structure

### Documentation (this feature)

```text
specs/006-cleanup-coordination-hardening/
├── spec.md              # Feature specification (this epic)
├── plan.md              # This file
├── research.md          # Verified findings + decisions
├── data-model.md        # Coordination/state entities
├── quickstart.md        # Verification commands
├── tasks.md             # Phased task breakdown
└── checklists/
    └── requirements.md  # Requirements-quality checklist
```

### Source Code (repository root)

```text
pkg/provider/
├── client.go            # Describe/Generate/Scan uncertainty; closeNormal
└── manager.go           # retained clients, CleanupNormal, startupUncertain

cmd/complyctl/cli/
├── workspace_access.go  # activity retain/release, withWorkspaceMutation
├── get.go               # complypack sync -> invalidation ordering
├── clean_human.go       # cleanup output producer
├── clean_human_test.go  # output assertions
└── scan_publication.go  # bind report -> validate

internal/workspacecoord/
├── activity*.go         # activity records, CheckNoActivity
├── directory*.go        # workspace lock (shared/exclusive)
└── publication*.go      # bounded report read + manifest binding

internal/reportpublication/
└── publication.go       # MaxBytes / aggregates / manifest schema

internal/evidencecleanup/
├── discovery.go         # managed directory + provider allowlist
├── removal*.go          # provider allowlist use
├── preview.go           # age window vs lock
├── run.go               # execution invariant (reference)
├── consts.go            # dead maxAgeDays
├── reports.go           # inventory read bound + failure tagging
└── report_adapters.go   # Markdown delimiter framing
```

**Structure Decision**: Single Go module, CLI layout. No new packages are
required; changes stay in the existing provider, workspace coordination,
publication, evidence-cleanup, and CLI packages. Story-level file ownership is
listed in `tasks.md`.

## Complexity Tracking

No violations. The only structural choice is to *not* extract a new provider
lifecycle package: the client owns `uncertain` and the manager owns
`startupUncertain`, so
adding a minimal `servedOperation` flag beside them is simpler than moving state.

## Phase 0: Research

See [research.md](./research.md). Confirmed against `origin/main` `404f1057`:

- Provider recovery causal chain and the `closeNormal` exit predicate.
- Cleanup duplicated constants/allowlist and the preview/run ordering.
- `get` sync-before-invalidate ordering and digest-gated retry skip.
- Bounded report read in publication and inventory; global `CodeDiscovery`
  refusal path.
- Markdown delimiter count-before-cut parser behavior.
- `evidence-cleanup` tasks bookkeeping state.

## Phase 1: Design

See [data-model.md](./data-model.md). Key design decisions:

1. **Provider recovery**: recover only completed `Describe` errors
   carrying an exact single versioned SDK completion trailer. The
   server adapter adds that trailer after the implementation returns;
   the client captures it with `grpc.Trailer`. Unattested errors,
   including from older providers, retain uncertainty. No protobuf,
   dependency, or public signature change is needed. Classify
   discovery-only failures; conservatively
   retain uncertainty for a `Describe` cancellation/deadline (local
   `ctx.Err()` or gRPC `Canceled`/`DeadlineExceeded`, even when the server
   reports a completed error); keep `startupUncertain`, `Generate`, `Scan`,
   forced kill, and prior self-exit fail-closed. Minimal state addition
   (`servedOperation`/discovery-only) beside existing flags.
2. **Publication**: bounded-but-larger or streamed hashing; localize per-report
   failures into group reasons rather than global `CodeDiscovery`, but only
   when the report's complete membership is trustworthy — read, size, parse,
   or evidence-resolution failures that hide references keep the global
   refusal (missing-bound-report precedent).
   Publication, inventory, and Markdown embedding MUST share a
   limit-parameterized reader in `internal/reportpublication`, retaining
   each caller's confinement, identity checks, and selected byte limit.
   The inventory's pre-read size rejection remains an optimization;
   the shared reader MUST also reject growth beyond the bound.
3. **Framing**: writer picks a collision-free fence length after a bounded
   embedding read and propagates embedding errors through the existing
   secondary formatter warning path. Parser anchors the last start
   delimiter + exact suffix, rejects earlier complete embedded logs,
   and tolerates incomplete delimiter lookalikes; YAML bytes untouched.
   Fully parsed large reports follow normal cleanup eligibility unless
   a separate bounded blocker requires group retention.
4. **Invalidation**: acquire coordination before mutation, or persist a pending
   invalidation honored on retry; add busy-then-retry test.
5. **Cleanup**: shared constants/allowlist; move age window under lock; delete
   dead constant; remove `✅` output; reconcile tasks only with final-head
   evidence.

## Phase 2: Task Planning Approach

`tasks.md` groups tasks by user story (US1 P1, US2 P1, US3 P2, US4 P3) with a
shared setup phase and a final polish phase. Each story ends with a checkpoint
that must pass before the next story is proposed as a PR. Tests are included
because the spec requires regression coverage for the recovery/fail-closed
matrix, the busy-then-retry path, and the publication/inventory behavior.

## Delivery Strategy

- Four sequenced PRs, one per user story, each on a short-lived `NNN-*`-style
  Speckit feature branch (or `opsx/*` if a story is routed to OpenSpec) derived
  from `main` after this spec is merged (or on the epic branch until the spec is
  merged). Each PR references this spec and `#1008`.
- PR order: US1 (provider recovery) -> US2 (publication robustness) -> US3
  (invalidation) -> US4 (cleanup hygiene), with US2 and US4 parallelizable once
  US1 lands if reviewers permit.
- Documentation gate: update `CHANGELOG.md`; update `AGENTS.md` "Recent Changes"
  only if behavior/contracts change; update `docs/EVIDENCE.md` and the man page
  only where cleanup output/protocol changes.

## Post-Design Constitution Re-check

All seven principles still PASS. The localized-failure work in Story 2
strengthens Simplicity & Isolation and Composability (one bad report of
trustworthy membership no longer blocks unrelated groups, while
membership-breaking failures keep the global refusal); the Story 1
cancellation guard strengthens fail-closed safety; the shared-constant work
strengthens Single Source of Truth.
