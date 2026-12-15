# Tasks: Cleanup and Coordination Hardening

**Input**: Design documents from `specs/006-cleanup-coordination-hardening/`

**Prerequisites**: `plan.md`, `spec.md`, `research.md`, `data-model.md`

**Tests**: Included. The spec requires regression coverage for the provider
recovery/fail-closed matrix, busy-then-retry invalidation, and
publication/inventory behavior.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependency)
- **[Story]**: US1..US4
- Exact file paths are repo-relative.

## Delivery / PR Plan

Four sequenced PRs, one per story, each independently reviewable and revertible:

1. PR-1 = US1 (provider recovery, P1)
2. PR-2 = US2 (publication robustness, P1)
3. PR-3 = US3 (invalidation atomicity, P2)
4. PR-4 = US4 (cleanup hygiene, P3)

US2 and US4 may run in parallel after US1 lands. Each PR references `#1008` and
this spec.

---

## Phase 1: Setup (Shared Test Infrastructure)

**Purpose**: Add reusable fixtures so each story's tests are deterministic.

- [ ] T001 [P] Add a shared test helper that acquires a real `workspacecoord`
  shared lock and exposes a hook for releasing it, under
  `internal/workspacecoord/*_test.go` or `cmd/complyctl/cli/*_test.go`.
- [ ] T002 [P] Add a report fixture builder for oversized (> current bound) and
  legacy (no-manifest) reports under `internal/evidencecleanup/*_test.go` /
  `internal/workspacecoord/*_test.go`.
- [ ] T003 [P] Add a writer-shaped Markdown fixture that embeds the full
  `markdownLogStart` literal and a code fence in provider findings text, under
  `internal/evidencecleanup/*_test.go`.

**Checkpoint**: Fixtures compile and are unused no-ops.

---

## Phase 2: User Story 1 — Provider recovery (Priority: P1) 🎯 PR-1

**Goal**: A discovery-only `Describe` failure with confirmed normal shutdown no
longer retains the workspace activity record; all genuine uncertainty stays
fail-closed.

**Independent Test**: `go test ./pkg/provider/... ./cmd/complyctl/cli/... -run 'CleanupNormal|ProviderCommands'`.

### Implementation

- [x] T004 [US1] Add discovery-only/served-operation state beside the existing
  `uncertain`/`startupUncertain` flags in `pkg/provider/client.go` (clear naming,
  document why it exists).
- [x] T005 [US1] Stop calling `uncertain.Store(true)` on `Describe` error in
  `pkg/provider/client.go:240`; keep the `Generate` (`:271`) and `Scan` (`:294`)
  store calls.
- [x] T006 [US1] Ensure `pkg/provider/manager.go` retains the client for shutdown
  accounting but does not treat discovery-only noise as uncertain; preserve
  `startupUncertain` (`:70,145`) and `CleanupNormal` (`:143-152`) semantics.
- [x] T007 [US1] Confirm the `closeNormal` exit predicate still retains on
  force-kill (`!Success`), non-zero prior self-exit, and missing process state;
  `startupUncertain` retention remains enforced by `Manager.CleanupNormal`. A
  status-0 self-exit racing the pre-shutdown sample is a documented bounded
  limitation (see spec Clarifications), not a regression.

### Tests

- [x] T008 [P] [US1] Update/extend `TestManager_CleanupNormal_TracksRPCCompletion`
  so `describe-rpc` expects no error while `generate-rpc`/`scan-rpc` still
  expect uncertainty.
- [x] T009 [P] [US1] Update `TestProviderCommands_HandledVersusUncertain` so
  `describe-error` with graceful exit yields `unresolved=false`, no
  "retaining uncertain activity record" log, and a subsequent no-op
  `withWorkspaceMutation` succeeds.
- [x] T010 [P] [US1] Keep `TestProviderCommands_ForcedShutdownRetainsRecord` and
  add CLI `describe-exit` (exit 44) and `startup-fail` rows asserting the record
  is retained; verify the pre-existing manager-level startup-failure test still
  passes.
- [x] T011 [US1] Add a cross-story regression (tagged `// T011` at the
  `withWorkspaceMutation` assertion in `workspace_access_test.go`): after US1, a
  discovery-only Describe failure no longer leaves a record that fails
  `CheckNoActivity` inside `withWorkspaceMutation`
  (`cmd/complyctl/cli/workspace_access.go:44`). Keep
  `TestWorkspaceMutation_UnresolvedActivityPreventsRemoval` as the fail-closed
  counterpart.

### PR-1 review follow-up: Describe cancellation boundary (HIGH on client.go:263)

- [x] T045 [US1] Retain uncertainty when `Describe` fails by cancellation or
  deadline: in `pkg/provider/client.go` (`:262-263`), store `uncertain` when
  `ctx.Err() != nil` or `status.Code(err)` is `Canceled`/`DeadlineExceeded`
  (conservative even for server-reported completed errors);
  non-cancellation errors (e.g. `codes.Unavailable`) stay non-uncertain.
  Update the `uncertain` field comment (`:202-206`) and the
  `Manager.CleanupNormal` GoDoc (`manager.go:136-145`). Keep the check inside
  `Client.Describe`: the manager cancels its 30s context immediately after
  the call (`manager.go:76-78`), so a manager-side check would retain every
  provider.
- [x] T046 [P] [US1] Regression: add a literal blocked-handler `describe-hang`
  mode to both harnesses (`lifecycleProvider.Describe`,
  `pkg/provider/lifecycle_test.go:36-46`; `coordTestProvider.Describe`,
  `cmd/complyctl/cli/workspace_access_test.go:140-148` — block, never
  sleep-and-return). Add a fast same-package test (`package provider`, e.g.
  `client_internal_test.go`): `NewClient` + short-context `Describe` +
  `closeNormal` asserts the retain. Add the CLI end-to-end row asserting the
  record is retained and a subsequent `withWorkspaceMutation` is refused
  (patterns at `workspace_access_test.go:589,642`); the CLI leg waits the
  real 30s `describeTimeout` — do not gate it behind a build tag.
- [ ] T047 [P] [US1] Docs: qualify discovery-only recovery in
  `docs/EVIDENCE.md` (~:960), both man pages, and `CHANGELOG.md`, and add the
  cancellation carve-out to the PR fail-closed matrix row ("discovery-only
  `Describe` failure + host-confirmed exit 0 | released"). Keep this PR-caused
  regression distinct from the pre-existing status-0 sample-window
  limitation; T044 remains open.

**Checkpoint**: Recovery and documented fail-closed boundaries covered except
the Describe cancellation boundary (T045–T047 above, from the PR review);
PR-1 ready only after those tasks are implemented and verified.

---

## Phase 3: User Story 2 — Publication and inventory robustness (Priority: P1) 🎯 PR-2

**Goal**: Large reports publish with bounded memory; a single oversized/legacy/
delimiter-affected report is localized to its group instead of wedging the whole
workspace; Markdown framing is unambiguous.

**Independent Test**: `go test ./internal/workspacecoord/... ./internal/evidencecleanup/... ./internal/output/...`.

### Implementation

- [ ] T012 [P] [US2] Add bounded-but-larger and/or streaming SHA-256 reads for
  publication in `internal/workspacecoord/publication_unix.go:56-61`; keep
  `reportpublication.MaxBytes` semantics explicit.
- [ ] T013 [P] [US2] Apply the same bounded/streaming read in
  `internal/evidencecleanup/reports.go` (`readManagedReport:226-244`,
  `maxReportBytes`).
- [ ] T014 [US2] Demote per-report failures from global `CodeDiscovery`
  refusal to a localized report/group `Reason` in
  `internal/evidencecleanup/reports.go` (`:149-154`) and group assembly, so
  `InventoryReports` no longer returns nil for a single bad report; preserve
  the `:60-64` intent. Demote only when the report's complete membership is
  trustworthy (read, parsed, references resolved); a read, size, parse, or
  evidence-resolution failure that hides references keeps the global refusal
  per FR-016/FR-017, and shared references from another report do not prove
  the failing report has no other links.
- [ ] T015 [P] [US2] Writer: select the smallest backtick fence length (>=3) not
  present in the embedded log in `internal/output/markdown.go:292-307`.
- [ ] T016 [P] [US2] Parser: anchor on the last `markdownLogStart` and require the
  exact matching closing suffix in
  `internal/evidencecleanup/report_adapters.go:158-171`; do not escape YAML.
- [ ] T017 [US2] Preserve aggregate `MaxInventoryBytes` (256 MiB) and
  `MaxEntries` (10,000) as global refusals in
  `internal/reportpublication/publication.go`.

### Tests

- [ ] T018 [P] [US2] Test a > bound report binds and the scan exits 0
  (`internal/workspacecoord`, `cmd/complyctl/cli/scan_publication`).
- [ ] T019 [P] [US2] Test a legacy report above the former 8 MiB limit whose
  references are established reliably localizes to its group while
  independent groups remain plannable/removable
  (`internal/evidencecleanup`).
- [ ] T020 [P] [US2] Test a writer-shaped Markdown report whose findings contain
  the full delimiter literal validates and the extracted log byte-matches
  (`internal/evidencecleanup`).
- [ ] T021 [P] [US2] Test fence-length collision handling and the retained
  defense-in-depth rejection of genuinely ambiguous documents
  (`internal/output`, `internal/evidencecleanup`).
- [ ] T022 [P] [US2] Test aggregate-cap global refusal is unchanged
  (`internal/reportpublication`).
- [ ] T048 [P] [US2] Test an unreadable or over-bound report that is an
  evaluation's only reference refuses inventory globally (`CodeDiscovery`)
  for both preview and run, retains the evaluation, and deletes nothing
  (`internal/evidencecleanup`; spec US2 scenario 6). Include a variant where
  another readable report shares the evaluation, proving shared references
  do not enable localization.

**Checkpoint**: HIGH-severity wedge closed; PR-2 ready.

---

## Phase 4: User Story 3 — Complypack invalidation atomicity (Priority: P2) 🎯 PR-3

**Goal**: Cache/state mutation and generation invalidation are atomic, or a busy
retry reliably re-invalidates; no stale artifacts remain.

**Independent Test**: `go test ./cmd/complyctl/cli/... ./internal/cache/... -run 'Invalidat|Busy'`.

### Implementation

- [ ] T023 [US3] Acquire coordination before cache/`state.json` mutation, or
  persist a pending-invalidation marker at mutation time honored on retry.
  Touch `cmd/complyctl/cli/get.go` (`:750,765-787`) and/or
  `internal/cache/complypack_sync.go` (`:127-130,206-219`).
- [ ] T024 [US3] Remove the silent skip: a retry with a matching digest must still
  invalidate when a pending invalidation exists
  (`cmd/complyctl/cli/get.go:750`, `invalidateGenerationForComplypack`).
- [ ] T025 [US3] Return an actionable busy error with explicit retry semantics;
  do not leave "mutated but not invalidated" state.

### Tests

- [ ] T026 [P] [US3] Busy-then-retry regression: hold a shared lock, run `get`
  for a changed complypack, release, retry, assert generation state and
  `.complytime/<evalID>/` artifacts are removed.
- [ ] T027 [P] [US3] Assert the self-heal backstop remains: a subsequent scan
  regenerates on digest mismatch (`scan.go:699-714`,
  `generation_state.go:75-79`).
- [ ] T028 [P] [US3] Cross-story: with US1 applied, no Describe-only record
  remains to wedge invalidation; assert pure lock contention is handled by
  re-invalidation on retry.

**Checkpoint**: MEDIUM invalidation defect closed; PR-3 ready.

---

## Phase 5: User Story 4 — Cleanup correctness and bookkeeping (Priority: P3) 🎯 PR-4

**Goal**: Single source of truth for cleanup constants/allowlist, preview cutoff
under lock, dead code removed, redundant success output removed, and honest tasks
bookkeeping.

**Independent Test**: `go test ./internal/evidencecleanup/... ./cmd/complyctl/cli/... -run 'Clean'`.

### Implementation

- [ ] T029 [P] [US4] Replace `managedDirectory = ".complytime"` in
  `internal/evidencecleanup/discovery.go:17` with the shared
  `complytime.WorkspaceDir`; compose report-directory constants so drift cannot
  recur.
- [ ] T030 [P] [US4] Introduce one shared provider allowlist (e.g.
  `internal/complytime/consts.go`) and use it in
  `internal/evidencecleanup/discovery.go:100` and `removal_unix.go:100`.
- [ ] T031 [US4] Move `NewAgeWindow` after `workspacecoord.Acquire` in
  `internal/evidencecleanup/preview.go:108-114`, matching `run.go:105-106`.
- [ ] T032 [P] [US4] Remove `maxAgeDays` and the `math` import from
  `internal/evidencecleanup/consts.go:6,12`.
- [ ] T033 [US4] Remove the `✅ ... completed` producer in
  `cmd/complyctl/cli/clean_human.go:43`; update
  `clean_human_test.go:67,149,176`, `docs/EVIDENCE.md:611`,
  `openspec/changes/evidence-cleanup/design.md:1049`.
- [ ] T034 [US4] Reconcile `openspec/changes/evidence-cleanup/tasks.md` 11.12/
  11.13 only against a final-head council verdict plus archival; update stale
  "No implementation push" text; cite `:693-698,782-787,826-828`.

### Tests

- [ ] T035 [P] [US4] Test discovery uses the shared directory constant.
- [ ] T036 [P] [US4] Test discovery and removal agree on the shared allowlist.
- [ ] T037 [P] [US4] Test preview captures the age cutoff while holding the lock.
- [ ] T038 [P] [US4] Test `clean` output contains no `✅ ... completed` forms and
  docs/tests updated.

**Checkpoint**: LOW-severity hygiene closed; PR-4 ready.

---

## Phase 6: Polish & Cross-Cutting

- [ ] T039 [P] Update `CHANGELOG.md` for each merged story (US1 entry added in
  PR-1; remaining stories land with their PRs).
- [ ] T040 [P] Documentation gate: assess/update `AGENTS.md` Recent Changes,
  `docs/EVIDENCE.md`, `README.md`, and `docs/man` only where contracts/output
  change (US1: EVIDENCE, man pages, CHANGELOG, and AGENTS Recent Changes updated
  in PR-1).
- [ ] T041 Run `make test-unit`, `make lint`, `make vet`; run
  `openspec validate evidence-cleanup --strict` only if that change file is
  edited.
- [ ] T042 Run `/speckit.analyze` across spec/plan/tasks and resolve findings.
- [ ] T043 Reviewer completes `checklists/requirements.md` and leaves findings.
- [ ] T044 [P] Follow-up: design a race-free prior-exit re-probe to close the
  status-0 self-exit sample window documented as a bounded limitation in
  `pkg/provider/client.go` and `specs/006-cleanup-coordination-hardening/`.

## Dependencies

- US1 -> US2/US4 parallelizable after US1; US3 depends on US1's recovery
  semantics for the cross-story case.
- PR-1 must merge (or be reviewed) before PR-2/PR-4 to keep spec-before-code and
  avoid overlapping `cmd/complyctl/cli` edits.
- T045–T047 (Describe cancellation boundary, PR-1 review follow-up) belong to
  PR-1 and precede its readiness; T048 (sole-reference regression) rides with
  PR-2.
- PR-3 after US1 to exercise the lingering-record interaction.

## Parallel Execution Examples

- US2: T012/T013 (read bound), T015/T016 (framing) are file-disjoint [P].
- US4: T029/T030/T032 are file-disjoint [P].
- Tests marked [P] touch distinct `_test.go` files.

## Implementation Strategy

MVP-first: ship US1 (stops workspace stranding), then US2 (closes the HIGH
wedge), then US3 (atomicity), then US4 (hygiene). Stop after each checkpoint for
review. Do not bundle stories into one PR.
