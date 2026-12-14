# Feature Specification: Cleanup and Coordination Hardening

**Feature Branch**: `006-cleanup-coordination-hardening`

**Created**: 2026-12-11

**Status**: In Progress (US1 implemented; US2–US4 pending)

**Input**: User description: "Triage of complytime/complyctl#1008: address the #991 review (6248521345) and #1009 review (6265362155) follow-ups — provider recovery from Describe-only failures, cleanup correctness, complypack invalidation atomicity, and report publication robustness."

## Overview

Two merged changes in the evidence-cleanup pipeline left follow-up defects:

- **#991** (`opsx/evidence-cleanup`) introduced coordinated report and evidence
  cleanup and manual-recovery semantics. Its review identified one MEDIUM
  provider-recovery defect and five LOW correctness/cleanup items.
- **#1009** (`de96afdd`, merged into `main` at `404f1057`) added report
  publication binding. Its review identified two HIGH and one MEDIUM robustness
  defects in invalidation ordering and report publication.

This feature consolidates both finding sets into a single Speckit epic. It is
deliberately split into four independently shippable user stories (one concern
per story) so it can be implemented as sequenced pull requests rather than one
large multi-domain diff. Streaming this as `spec.md` -> `plan.md` -> `tasks.md`
satisfies the project rule that spec artifacts are committed before
implementation begins.

## Clarifications

### Session 2026-12-11

- Q: One issue or four child issues? -> A: One epic (this spec) with four user
  stories; implement as multiple sequenced PRs. `#1008` remains the umbrella
  tracking issue.
- Q: Is the complypack invalidation finding HIGH? -> A: No. Adjudicated
  **MEDIUM**. A later `scan` self-heals via digest comparison
  (`scan.go` `needsRegeneration` + `generation_state.go` `IsFresh`); the
  residual harm is stale on-disk artifacts plus a spurious `get` failure, not
  consumption of stale results. The report-size finding remains **HIGH**; the
  Markdown-delimiter finding remains **MEDIUM**.
- Q: Should `Describe` failures recover unconditionally? -> A: No. Recovery is
  limited to a discovery-only failure whose provider shut down normally (exit
  0). Force-killed-hung, non-zero prior-self-exit, and `startupUncertain`
  handshake failures stay fail-closed per the "when provider shutdown is
  confirmed" criterion. A status-0 self-exit that races the pre-shutdown
  sample is treated as confirmed normal shutdown; this bounded limitation is
  documented at `closeNormal` and a race-free re-probe is a follow-up.
- Q: Should the 8 MiB report bound be removed? -> A: No. Reads stay bounded.
  The bound may be raised and/or streamed, but per-report failures must be
  localized so one bad report cannot globally refuse cleanup inventory.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Recover from a discovery-only provider failure (Priority: P1)

A user upgrades or installs a provider binary that fails only during the
`Describe` discovery RPC but never serves `Generate` or `Scan`. Today the scan
returns non-zero and a persistent workspace activity record blocks every later
`clean`, `get`, and `init` until the user manually deletes the record. After a
confirmed normal provider shutdown, the record must not persist, and the
workspace must remain usable.

**Why this priority**: A single stale provider binary currently strands the
whole workspace behind manual file deletion. It is the most user-visible and
longest-lived failure.

**Independent Test**: Run a scan against a provider whose `Describe` fails but
which exits cleanly; then run `get`, `init`, and `clean --dry-run` and confirm
each proceeds without a retained-activity error.

**Acceptance Scenarios**:

1. **Given** a provider whose `Describe` RPC fails and which then exits with
   status 0, **When** the scan completes, **Then** no persistent activity record
   is retained and `get`, `init`, and clean preview all succeed.
2. **Given** a provider whose `Describe` RPC fails and which is force-killed
   (non-zero exit), **When** the scan completes, **Then** the activity record is
   retained (fail-closed) and manual recovery is still required.
3. **Given** a provider that fails to start or handshake before `Describe`,
   **When** the scan completes, **Then** the record is retained (fail-closed).
4. **Given** a provider whose `Generate` or `Scan` RPC fails with an uncertain
   outcome, or whose operation is force-killed, **Then** the record is retained
   (fail-closed); handled application errors in a successful RPC do not retain,
   and only discovery-only normal shutdown recovers.

---

### User Story 2 - Publish and inventory large or delimiter-bearing reports (Priority: P1)

A scan produces a valid report larger than the 8 MiB publication bound, or a
valid Markdown report whose provider-authored findings text contains the
embedded-log delimiter. Today publication fails and turns a successful scan into
an error; once on disk, the report also wedges cleanup inventory for the entire
workspace. After this story, large reports publish without unbounded reads, and
a single problematic report is retained with an explicit reason while
independent groups remain plannable and removable.

**Why this priority**: This is the only HIGH-severity item. It both breaks the
scan exit-code contract and can permanently block all evidence cleanup.

**Independent Test**: Generate a ~9 MiB report and a report whose findings text
embeds the full `<details>`/` ```yaml ` log delimiter; confirm both scans exit 0,
both bind to the publication manifest, and `clean --dry-run` plans independent
groups while clearly retaining only the affected group when a report exceeds the
new bound.

**Acceptance Scenarios**:

1. **Given** a successful scan producing a report above the current 8 MiB bound,
   **When** publication runs, **Then** the scan exits 0 and the report is bound
   to the manifest without reading it unboundedly into memory.
2. **Given** a managed report that exceeds the configured bound, **When**
   `clean --dry-run` or `clean --older-than` runs, **Then** only that report's
   connected group is retained with an explicit reason and all other groups
   remain plannable/removable.
3. **Given** a legacy report larger than the bound written before this feature,
   **When** cleanup runs, **Then** it must not globally refuse the workspace.
4. **Given** a writer-produced Markdown report whose provider findings text
   contains the full embedded-log start literal or a code fence, **When**
   validated and inventoried, **Then** it passes and the embedded log is
   extracted byte-for-byte.
5. **Given** an aggregate inventory above the aggregate caps, **Then** the
   global refusal is preserved.

---

### User Story 3 - Invalidate complypack artifacts atomically (Priority: P2)

A user runs `get` to refresh a complypack while a scan or cleanup holds the
workspace lock. Today the cache and `state.json` are updated before generation
invalidation is attempted; the invalidation fails on the busy workspace, and a
retry skips invalidation because the digest already matches. Stale generated
artifacts remain on disk. After this story, invalidation is atomic with the
cache/state mutation (or reliably retried), so a busy retry never leaves stale
artifacts.

**Why this priority**: Results self-heal on the next scan, so this is a
maintenance/availability defect rather than a correctness one — but it
contradicts the documented coordination invariant and leaks disk state.

**Independent Test**: Hold a shared workspace lock, run `get` for a changed
complypack (observe a busy error), release the lock, re-run `get`, and confirm
evaluator artifacts and generation state were invalidated.

**Acceptance Scenarios**:

1. **Given** a changed complypack and a busy workspace, **When** `get` runs,
   **Then** the command fails closed with an actionable busy message and no
   partial "mutated but not invalidated" state is left.
2. **Given** the same changed complypack after the workspace is free, **When**
   `get` is retried, **Then** invalidation occurs (artifacts and generation
   state removed) even though the cached digest already matches.
3. **Given** a subsequent scan, **Then** regeneration is forced by digest
   comparison as a defense-in-depth backstop.

---

### User Story 4 - Apply cleanup correctness and documentation follow-ups (Priority: P3)

Maintainers want the LOW-severity cleanup items resolved so the cleanup code has
a single source of truth, no dead code, a consistent preview/run invariant, and
clean output without a redundant success line. They also need the merged
`evidence-cleanup` change bookkeeping reconciled honestly.

**Why this priority**: Correctness hygiene; no current functional failure, but
drift and stale bookkeeping are latent traps and violate project conventions.

**Independent Test**: Static checks and focused unit tests confirm shared
constants/allowlist, preview cutoff captured under the lock, removed dead
constant, absent `✅ ... completed` output, and reconciled tasks with citations.

**Acceptance Scenarios**:

1. **Given** the cleanup code, **Then** the managed directory and provider
   allowlist each come from a single shared definition, with no hardcoded
   duplicates.
2. **Given** `clean` preview, **Then** the age cutoff is captured while holding
   the workspace lock, matching `clean` execution.
3. **Given** the cleanup constants, **Then** the unused `maxAgeDays` and its
   `math` import are gone.
4. **Given** `clean` success output, **Then** it no longer prints
   `✅ Cleanup completed.` or `✅ Cleanup preview completed.`; tests and docs are
   updated to match.
5. **Given** `openspec/changes/evidence-cleanup/tasks.md`, **Then** tasks
   11.12/11.13 are reconciled only against a final-head council verdict plus
   archival — never from a pre-head verdict.

### Edge Cases

- Provider crashes or self-exits non-zero during `Describe` (record retained).
- Provider self-exits 0 during `Describe` within the pre-shutdown sample window
  (treated as confirmed normal shutdown; bounded limitation).
- Provider hangs during `Describe` and is force-killed (record retained).
- Provider fails handshake before `Describe` (`startupUncertain` retained).
- `get` invalidation races a concurrent scan holding a shared lock.
- A lingering Describe-only activity record triggers the invalidation-skip path
  even without concurrency (cross-story interaction: Story 1 and Story 3).
- Legacy pre-#1009 report already exceeds the bound on disk.
- Markdown findings text contains the full delimiter literal or fence lines.
- Report is within the per-report bound but the inventory aggregate exceeds its
  cap (global refusal must remain).

## Requirements *(mandatory)*

### Functional Requirements

**Provider recovery (Story 1)**

- **FR-001**: The system MUST NOT mark a provider client permanently uncertain
  solely because a `Describe` discovery RPC failed.
- **FR-002**: The system MUST release the workspace activity record after a
  discovery-only `Describe` failure when the provider shut down normally
  (exit 0).
- **FR-003**: The system MUST keep fail-closed behavior (retain the activity
  record) for force-killed-hung providers, providers that self-exit/crash with
  a non-zero status during `Describe`, `startupUncertain` handshake/start
  failures, and any uncertain `Generate` or `Scan` outcome. A status-0
  self-exit that races the pre-shutdown sample is treated as normal shutdown
  (bounded limitation; see Clarifications).
- **FR-004**: The system SHOULD track whether a client actually served an
  operation (or an explicit startup-skipped state) so discovery-only noise is
  classified distinctly from operation failures.
- **FR-005**: Regression tests MUST cover both the recovery path and each
  fail-closed boundary.

**Cleanup correctness (Story 4)**

- **FR-006**: The cleanup managed-directory value MUST derive from a single
  shared constant, not a hardcoded literal, and MUST not silently drift from the
  report-directory and workspace-directory definitions.
- **FR-007**: Discovery and removal MUST share one provider allowlist
  definition; adding or removing a provider MUST NOT require editing two lists.
- **FR-008**: `clean` preview MUST capture its age cutoff while holding the
  workspace lock, matching the `clean` execution path.
- **FR-009**: The unused `maxAgeDays` constant and its `math` import MUST be
  removed.
- **FR-010**: The `evidence-cleanup` change bookkeeping MUST be reconciled
  against a final-head council verdict and archival; pre-head verdicts MUST NOT
  be used to check tasks 11.12/11.13.
- **FR-011**: `clean` success output MUST NOT print
  `✅ Cleanup completed.` or `✅ Cleanup preview completed.`; producing code,
  tests, and documentation MUST be updated together.

**Complypack invalidation atomicity (Story 3)**

- **FR-012**: Complypack generation invalidation MUST be atomic with the
  cache/`state.json` mutation, or MUST reliably re-invalidate on retry after a
  busy failure.
- **FR-013**: A busy-failed `get` MUST NOT leave a state where the cache/state
  is updated but invalidation is silently skipped on retry.
- **FR-014**: A busy-then-retry regression test MUST exercise a real workspace
  lock holder.

**Report publication robustness (Story 2)**

- **FR-015**: Report reads MUST remain bounded (no unbounded in-memory reads),
  while reports larger than the current 8 MiB bound MUST be supported through a
  raised bound and/or streaming/chunked validation.
- **FR-016**: A per-report read/size failure MUST be localized to the affected
  report's connected group as an explicit reason; it MUST NOT globally refuse
  cleanup inventory for unrelated groups.
- **FR-017**: Legacy oversized reports already on disk MUST NOT prevent cleanup
  of independent groups.
- **FR-018**: Markdown report framing MUST be unambiguous: the writer MUST
  choose a fence length absent from the embedded log, and the parser MUST anchor
  on the last log-start delimiter with an exact matching suffix.
- **FR-019**: The system MUST NOT escape or mutate the embedded YAML log
  content to achieve unambiguous framing.
- **FR-020**: The aggregate inventory caps (total bytes and entry count) MUST be
  preserved as global refusals.

**Cross-cutting**

- **FR-021**: A lingering Describe-only activity record MUST NOT silently wedge
  complypack invalidation through the shared `CheckNoActivity` gate.
- **FR-022**: All changes MUST follow the project spec-before-code workflow, use
  `// SPDX-License-Identifier: Apache-2.0` headers on new Go files, and keep new
  functions within the CRAP threshold of 30.

### Key Entities

- **Workspace activity record**: A coordination file under
  `.complytime/coordination/operations/` that gates `clean`/`get`/`init` while
  present.
- **Provider client lifecycle state**: Per-client flags distinguishing
  discovery-only failure, served-operation uncertainty, startup uncertainty, and
  confirmed shutdown.
- **Generation state**: Per-policy record of resolved-tree and complypack
  digests used to decide regeneration.
- **Publication manifest**: Versioned binding of successful report paths and
  hashes with bounded size/entry caps.
- **Managed report**: A report file under `.complytime/scan/` eligible for
  cleanup inventory and removal.
- **Evaluation group**: The connected report/evaluation/metadata unit that must
  be retained or removed as a whole.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: After a discovery-only `Describe` failure with normal shutdown,
  `get`, `init`, and `clean` preview complete successfully with zero manual file
  deletion.
- **SC-002**: In tests, force-killed, non-zero self-exit, startup-failure, and
  `Generate`/`Scan` uncertainty cases all still retain the activity record.
- **SC-003**: A scan producing a report above 8 MiB exits 0 and the report is
  bound to the manifest.
- **SC-004**: With one over-bound report present, cleanup plans/removes all
  independent groups and reports an explicit retained reason for only the
  affected group.
- **SC-005**: A writer-produced Markdown report whose findings text contains the
  full delimiter literal validates and inventories, with the extracted log
  matching byte-for-byte.
- **SC-006**: A busy-then-retry `get` for a changed complypack leaves no stale
  evaluator artifact directory or generation state.
- **SC-007**: Static checks find zero duplicated managed-directory literals and
  zero duplicated provider allowlists in the cleanup code.
- **SC-008**: `clean` output contains zero occurrences of `✅ Cleanup completed.`
  or `✅ Cleanup preview completed.`.
- **SC-009**: The `evidence-cleanup` tasks file is reconciled with citations to a
  final-head council verdict and archival status, or explicitly records why not.

## Assumptions

- This epic is implemented as multiple sequenced PRs, one per user story, each
  independently reviewable and revertible.
- No unrelated CLI behavior changes; fail-closed boundaries are preserved
  deliberately.
- The 8 MiB bound was not a hard product requirement; retaining *bounded* reads
  is required, but the exact value may change.
- Aggregate inventory caps (256 MiB total, 10,000 entries) remain global
  refusals.
- Replacement `clean` output text (beyond removing the `✅` line) is a product
  decision; removing the line and updating tests/docs is in scope.
- The `.uf` dispatch artifacts and the GitHub review-thread UI were unavailable
  during triage; all mechanisms were verified directly against `origin/main`
  `404f1057`.
