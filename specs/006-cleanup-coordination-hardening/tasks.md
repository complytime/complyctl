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

**Goal**: A completed discovery error with the SDK completion trailer
and confirmed normal shutdown no longer retains workspace activity;
unattested errors and all genuine uncertainty stay fail-closed.

**Independent Test**: `go test ./pkg/provider/... ./cmd/complyctl/cli/... -run 'CleanupNormal|ProviderCommands'`.

### Implementation

- [x] T004 [US1] Add discovery-only/served-operation state beside the existing
  `uncertain`/`startupUncertain` flags in `pkg/provider/client.go` (clear naming,
  document why it exists).
- [x] T005 [US1] Stop calling `uncertain.Store(true)` on `Describe` error in
  `pkg/provider/client.go:240`; keep the `Generate` (`:271`) and `Scan` (`:294`)
  store calls. Historical initial implementation; the recovery policy
  is superseded by T045 and T050.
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
  completed non-cancellation errors stay recoverable only with the
  completion evidence required by T050.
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
- [x] T047 [P] [US1] Docs: qualify discovery-only recovery in
  `docs/EVIDENCE.md` (~:960), both man pages, and `CHANGELOG.md`, and add the
  cancellation carve-out to the PR fail-closed matrix row ("discovery-only
  `Describe` failure + host-confirmed exit 0 | released"). Keep this PR-caused
  regression distinct from the pre-existing status-0 sample-window
  limitation; T044 remains open.

### PR-1 transport-completion follow-up

- [x] T049 [US1] Reproduce a real early/interrupted Describe response
  with its implementation blocked, followed by provider exit 0.
  Verify activity retention and subsequent mutation refusal;
  demonstrate failure on the original PR client and retention on base.
- [x] T050 [US1] Emit one private versioned completion trailer only
  after the SDK adapter observes Describe return. Require that exact
  single value on errored client calls; preserve sticky cancellation,
  operation, startup, force-kill, and abnormal-exit boundaries.
- [x] T051 [US1] Cover completed errors, absent/invalid/duplicate
  trailers, conservative cancellation, sticky state, and legacy
  providers without the trailer using unit and real gRPC regressions.
- [ ] T052 [US1] Run CI-parity local checks and final council before submission;
  disclose any unavailable gate and do not change quality thresholds.
  Documentation synchronization is recorded by T047, not this gate.
- [ ] T053 [US1] Maintainer rollout follow-up under #1008:
  after the SDK release containing this change, update the
  `complytime-providers` SDK dependency, rebuild/publish provider
  binaries, and verify completed-error recovery with the updated
  host. Record the first compatible release/version boundary.
  No cross-repository implementation or publication is claimed here.

**Checkpoint**: T047 and T049–T051 are verified: all three new
transport regressions fail against the original PR client, pass
against the fix, and pass ten race-enabled repetitions. The early
response/activity and stream-reset cases retain against the base.
Full unit/race, lint, vet, E2E, integration, and release-baseline
API analyses pass locally. Both Describe methods have CRAP 2 and
100% line coverage; the new helpers have CRAP 6 and 2.
The repository-wide baseline gate still fails (120 failures
reproduced on frozen base, plus provider measurement differences
against baseline zeros); no baseline/threshold changes were made.
Final council and gate reconciliation remain pending in T052;
the provider rollout prerequisite remains pending in T053.
T044 and US2–US4 remain separate work.

---

## Phase 3: User Story 2 — Publication and inventory robustness (Priority: P1) 🎯 PR-2

**Goal**: Large reports publish with bounded memory; a single oversized/legacy/
delimiter-affected report is localized to its group instead of wedging the whole
workspace; Markdown framing is unambiguous.

**Independent Test**: `go test ./internal/workspacecoord/... ./internal/evidencecleanup/... ./internal/output/...`.

### Implementation

- [x] T012 [P] [US2] Add bounded-but-larger and/or streaming SHA-256 reads for
  publication in `internal/workspacecoord/publication_unix.go`
  (`ReadPublicationReport`); keep
  `reportpublication.MaxBytes` semantics explicit.
- [x] T013 [P] [US2] Apply the same bounded/streaming read in
  `internal/evidencecleanup/reports.go` (`readBoundedInventoryFile`,
  `maxReportBytes`); manifests select `reportpublication.MaxBytes` separately.
- [x] T014 [US2] Localize per-report failures only when complete own membership is
  trustworthy (read, parsed, references resolved); a read, size, parse, or
  evidence-resolution failure that hides references keeps the global refusal
  per FR-016/FR-017, and shared references from another report do not prove
  the failing report has no other links.
  Preserve global read/size refusal in `inventoryReportEntry`; larger fully
  parsed reports use the existing bounded group blockers. Verified by
  `TestReportLimits_UnknownMembershipRefusesBeforeMutation` and
  `TestReportLimits_LargeKnownMembershipRetainsOnlyItsGroup`.
- [x] T015 [P] [US2] Writer: select the smallest backtick fence length (>=3) not
  present in the embedded log in `internal/output/markdown.go`
  (`markdownLogFence`).
- [x] T016 [P] [US2] Parser: anchor on the last writer-shaped log opener and require the
  exact matching closing suffix in
  `internal/evidencecleanup/report_adapters.go`
  (`extractInventoryMarkdownLog`); do not escape YAML.
- [x] T017 [US2] Preserve aggregate `MaxInventoryBytes` (256 MiB) and
  `MaxEntries` (10,000) as global refusals in
  `internal/reportpublication/publication.go`.

### Tests

- [x] T018 [P] [US2] Test a > bound report binds and the scan exits 0
  (`internal/workspacecoord`, `cmd/complyctl/cli/scan_publication`).
  `TestScanPublication_LargeReportsBindAndExitZero` runs the real provider
  host, confirms exit 0 and released activity, and verifies both large report
  bindings against their bytes. Reader coverage:
  `TestReadPublicationReport_AllowsLargeReport`.
- [x] T019 [P] [US2] Test a legacy report above the former 8 MiB limit whose
  references are established reliably localizes to its group while
  independent groups remain plannable/removable
  (`internal/evidencecleanup`).
  `TestReportLimits_LargeKnownMembershipRetainsOnlyItsGroup` verifies a
  fully parsed large report with a bounded missing-evidence blocker retains
  its group while preview plans and execution removes an independent unit.
- [x] T020 [P] [US2] Test a writer-shaped Markdown report whose findings contain
  the full delimiter literal validates and the extracted log byte-matches
  (`internal/evidencecleanup`).
- [x] T021 [P] [US2] Test fence-length collision handling and the retained
  defense-in-depth rejection of genuinely ambiguous documents
  (`internal/output`, `internal/evidencecleanup`).
- [x] T022 [P] [US2] Test aggregate-cap global refusal is unchanged
  (`internal/evidencecleanup`; manifest parsing/membership caps also in
  `internal/reportpublication`).
  `TestPublication_ManifestReadRetainsEightMiBLimit` additionally proves
  over-limit manifests are rejected during the read, not only by parsing.
- [x] T048 [P] [US2] Test an unreadable or over-bound report that is an
  evaluation's only reference refuses inventory globally (`CodeDiscovery`)
  for both preview and run, retains the evaluation, and deletes nothing
  (`internal/evidencecleanup`; spec US2 scenario 6). Include a variant where
  another readable report shares the evaluation, proving shared references
  do not enable localization.
  `TestReportLimits_UnknownMembershipRefusesBeforeMutation` covers both
  failures, sole/shared references, nil inventory/preview/run, CodeDiscovery,
  no removals, byte-identical retained content, and recovery after restoring
  the readable complete report. Permission-denial variants require non-root.
  Manifest caps remain covered in `internal/reportpublication`; the fixed
  aggregate budget is covered by
  `TestInventoryReportEntry_AggregateByteLimitRemainsGlobal`.

### PR #1027 review follow-up

- [x] T054 [US2] Reject multiple complete embedded Markdown logs before
  resolving membership. Preserve delimiter-lookalike support. Add
  distinct-reference inventory, preview, and run regressions proving
  global refusal and zero deletions; retain positive framing coverage.
  Targeted race regressions fail on the original parser and pass with
  the ambiguity check. Full CI-parity and council remain in T056.
- [x] T055 [US2] Bound Markdown embedding reads with `MaxReportBytes`;
  propagate read/size errors through `Markdown.Write` and the existing
  secondary formatter warning path. Cover exact/over-bound reads,
  unreadable input, and absence of partial Markdown output.
  Focused race tests cover the boundary, missing/read-failing inputs,
  no partial output, and continuation to a successful OSCAL formatter.
- [ ] T056 [US2] Verify normal eligibility of otherwise valid reports
  above the former limit and localized retention with a separate blocker.
  Run relevant CI-parity checks and final local council review; record
  actual results without claiming epic-wide or native-matrix completion.
  Normal large-report eligibility and localized-blocker regressions pass.
  Full race/coverage, E2E, integration, lint, vet, Buf, and registration
  checks pass locally. All four new helpers score below CRAP 30.
  The committed CRAP baseline still fails with the same 16 regressions
  reproduced on frozen `main`; its three remaining new-function
  violations also exist there. The cached pre-push unit-test hook fails
  its fixed 30-second timeout, reproduced on frozen `main`; no timeout,
  baseline, or gate was changed. Final local council results are tracked
  in the PR feedback journal; inherited validation failures remain open.

- [x] T057 [US2] Centralize bounded byte consumption in
  `internal/reportpublication.ReadBounded`. Keep explicit caller-selected
  report/manifest limits, inventory pre-read size rejection, contextual
  errors, and nil partial results. Test exact/over bounds, invalid limits,
  read failures, and consumption limited to the bound plus one byte.
  All affected packages pass full race/coverage, lint, vet, E2E, and
  integration checks. `ReadBounded` has 100% line and contract coverage
  and CRAP 5. The full council rerun is tracked separately in T056.

**Checkpoint**: T054/T055/T057 complete; T056 retains the inherited
validation limitations.

---

## Phase 4: User Story 3 — Complypack invalidation atomicity (Priority: P2) 🎯 PR-3

**Goal**: Cache/state mutation and generation invalidation are atomic, or a busy
retry reliably re-invalidates; no stale artifacts remain.

**Independent Test**: `go test ./cmd/complyctl/cli/... ./internal/cache/... -run 'Invalidat|Busy'`.

### Implementation

- [x] T023 [US3] Acquire coordination before cache/`state.json` mutation, or
  persist a pending-invalidation marker at mutation time honored on retry.
  Touch `cmd/complyctl/cli/get.go` (`syncSingleComplypack`) and/or
  `internal/cache/complypack_sync.go` (`SyncComplypack`).
  Chose the pending-state alternative. After PR #1029 feedback,
  `UpdateComplypackStateWithVerification` assigns an opaque
  `InvalidationGeneration`; `ComplypackSync` persists it through
  `UpdateState`. Completion is recorded per canonical workspace and
  repository, while `InvalidationPending` is read-only legacy input.
  On Linux/macOS, targeted latest-state writes take an exclusive
  data-directory lock; no lock spans network fetching. Other platforms
  retain their existing uncoordinated non-cleanup behavior.
- [x] T024 [US3] Remove the silent skip: a retry with a matching digest must still
  invalidate when a pending invalidation exists
  (`cmd/complyctl/cli/get.go`, `completeComplypackInvalidation`).
  `completeComplypackInvalidation` invalidates on `fetched || pending`; the
  decision table (`TestCompleteComplypackInvalidation_Decision`) covers the
  pending-only and `fetched && pending` rows,
  `TestComplypackInvalidation_SyncSkipKeepsPendingMarker` pins that
  `SyncComplypack`'s skip leaves the persisted marker untouched, the
  helper-level retry is `TestComplypackInvalidation_BusyThenRetry`, and the
  wiring through `syncComplypacks` (incremental skip → marker-driven
  invalidation) is `TestComplypackInvalidation_SyncBusyThenRetry`.
  `TestComplypackInvalidation_WorkspacesKeepIndependentRetries`
  proves B cannot consume A's retry and workspace aliases share a
  completion. `state_update_test.go` covers unrelated updates surviving
  completion, refusal of newer same-digest generations, legacy markers,
  and concurrent writers retaining every reported successful update.
- [x] T025 [US3] Return an actionable busy error with explicit retry semantics;
  do not leave "mutated but not invalidated" state.
  The busy error wraps `workspacecoord.ErrBusy` and names the pending
  invalidation plus the `complyctl get` retry; the marker stays set so the
  retry re-invalidates (`get.go` `completeComplypackInvalidation`).
  State-store contention is distinguished from workspace contention.
  Lock-capability/permission errors require recovery, not blind retries.
  `state_update_internal_test.go` covers the uncoordinated update path
  and validation/save failures without changing the caller's snapshot.

### Tests

- [x] T026 [P] [US3] Busy-then-retry regression: hold a shared lock, run `get`
  for a changed complypack, release, retry, assert generation state and
  `.complytime/<evalID>/` artifacts are removed.
  Two layers in `cmd/complyctl/cli/get_complypack_invalidation_test.go`:
  `TestComplypackInvalidation_BusyThenRetry` drives the
  `completeComplypackInvalidation` helper with a held shared
  `workspacecoord.Access` (marker persistence asserted against raw
  `state.json` bytes), and `TestComplypackInvalidation_SyncBusyThenRetry`
  runs the real `syncComplypacks` wiring against a local OCI layout — the
  busy fetch persists the marker and keeps artifacts, and the released-lock
  retry invalidates through `SyncComplypack`'s incremental skip
  (fetched=false), so deleting the `completeComplypackInvalidation` call in
  `syncSingleComplypack` fails the integration test.
- [x] T027 [P] [US3] Assert the self-heal backstop remains: a subsequent scan
  regenerates on digest mismatch (`scan.go`, `needsRegeneration`;
  `generation_state.go`, `IsFresh`).
  `TestCompleteComplypackInvalidation_SelfHealBackstop` pins `IsFresh` false
  and `needsRegeneration` true on a complypack digest mismatch; the generic
  path stays covered by the pre-existing
  `TestNeedsRegeneration_ComplypackDigestChanged` (`cli_test.go`).
- [x] T028 [P] [US3] Cross-story: with US1 applied, no Describe-only record
  remains to wedge invalidation; assert pure lock contention is handled by
  re-invalidation on retry.
  `TestComplypackInvalidation_BusyThenRetry` holds a bare shared lock with no
  activity record. `TestComplypackInvalidation_UnresolvedActivityRequiresRecovery`
  covers FR-021's retained-record path: repeated retries preserve the marker,
  activity record, and artifacts and require recovery; retry after removal of
  the fixture's exact record completes invalidation. US1's
  `TestProviderCommands_HandledVersusUncertain` separately covers
  completion-attested Describe recovery.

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
  PR-1; US2 entry added in PR-2; US3 entry added in PR-3; US4 lands
  with its PR).
- [ ] T040 [P] Documentation gate: assess/update `AGENTS.md` Recent Changes,
  `docs/EVIDENCE.md`, `README.md`, and `docs/man` only where contracts/output
  change (US1: EVIDENCE, man pages, CHANGELOG, and AGENTS Recent Changes updated
  in PR-1; US2: read bounds and fail-closed membership boundary documented
  in EVIDENCE, CHANGELOG, and AGENTS Recent Changes in PR-2;
  US3: pending-marker state/retry behavior documented in EVIDENCE
  and AGENTS Recent Changes in PR-3; README and man pages assessed, with no
  command/flag or project-description changes requiring updates).
- [ ] T041 Run `make test-unit`, `make lint`, `make vet`; run
  `openspec validate evidence-cleanup --strict` only if that change file is
  edited.
- [ ] T042 Run `/speckit.analyze` across spec/plan/tasks and resolve findings.
- [ ] T043 Reviewer completes the epic-wide `checklists/requirements.md`
  and leaves findings. This remains pending for the complete epic;
  the US1 code council does not certify the US2–US4 requirements.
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
