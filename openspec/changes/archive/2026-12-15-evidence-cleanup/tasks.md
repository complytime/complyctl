# Tasks

Implementation MUST NOT begin until these artifacts have been
reviewed, strictly validated, committed, and published as required by
repository policy. Implementation push requires separate confirmation
after the required council review. Historical statuses MUST remain
unchanged.

## 1. Workspace coordination and interrupted activity

- [x] 1.1 Implement canonical workspace-directory locking with Linux
  and Darwin backends and filesystem refusal in
  `internal/workspacecoord/`; verify shared/exclusive contention, alias
  paths, independent workspaces, unsupported filesystems, and read-only
  acquisition on both operating systems with subprocess tests, without
  creating a lock file (FR-007, FR-008, FR-010).
- [x] 1.2 Implement uniquely owned activity records persisted before
  provider startup and removed only after confirmed shutdown; verify
  normal errors, record-write failures, malformed records, failed
  shutdown, and a killed host leave the required safe state, using
  barriers and subprocesses rather than sleeps (FR-009).
- [x] 1.3 Integrate access into scan, generate, relevant get artifact
  removal, and init; verify contention fails before conflicting work,
  nested generation reuses access, and scan holds protection through
  report publication and provider cleanup with existing unchanged
  provider clients (FR-008, FR-009, FR-010).
- [x] 1.4 Document coordination support, crash refusal, and platform
  limitations in `docs/EVIDENCE.md`, requiring Linux and macOS cleanup
  and distinguishing OS support from supported local filesystems;
  verify claims against release configuration and lifecycle tests on
  both operating systems (FR-009, FR-010).
- [x] 1.5 Add exact-record diagnostics and manual interrupted-scan
  recovery guidance to errors and `docs/EVIDENCE.md`; verify messages
  require stopping all writers and pausing new scans, explain complete
  environment restart if needed, and do not recommend automatic PID
  killing. In subprocess tests, stop controlled writers, remove only
  their record, and verify preview resumes, other records remain
  blocking, and a live lock cannot be bypassed (FR-009, FR-014).

## 2. Report inventory, grouping, and preflight

- [x] 2.1 Implement centralized naming rules, positive day parsing,
  overflow checks, and a fixed-clock cutoff in
  `internal/evidencecleanup/`; verify valid input, invalid units,
  fractions, leading zeroes, overflow, and strict cutoff boundaries
  with table-driven tests (FR-002, FR-003).
- [x] 2.2 Implement confined discovery for the three approved provider
  results roots and bounded label grammar; verify nested labels,
  malformed/future dates, old retained-layout evaluations, incomplete
  units, optional metadata, and unrecognized layouts using temporary
  synthetic workspaces (FR-003, FR-004, FR-005, FR-012).
- [x] 2.3 Implement complete managed-report inventory and typed
  relationship adapters for YAML/JSON EvaluationLogs and Markdown,
  OSCAL, and SARIF variants; verify existing outputs without new
  sidecars, embedded logs, cross-second filenames, naming collisions,
  missing evidence, unresolved variants, malformed reports, and
  out-of-scope references. Verify filenames alone never authorize
  associations, and unbounded uncertainty blocks workspace cleanup
  before mutation (FR-005, FR-012, FR-015).
- [x] 2.4 Build transitive report/evaluation groups and whole-group
  preflight; verify reports sharing any evaluation merge, even when
  they cite different contained files. Verify one newer, inaccessible,
  unsafe, or unresolved member preserves every member byte-for-byte.
  Verify reportless evaluations qualify only after complete inventory
  establishes no report references, and report ages follow every
  connected evaluation timestamp (FR-003 through FR-006, FR-015,
  FR-016).
- [x] 2.5 Implement shared preview planning and deterministic group
  results; verify every group member and blocker is shown in stable
  order, busy/unresolved activity is refused, and workspace contents
  remain unchanged without configuration or provider installation
  (FR-001, FR-007 through FR-009, FR-013).
- [x] 2.6 Document group membership, collection-start age, shared
  evidence, orphan handling, conservative ambiguity refusal, and
  preview in `docs/EVIDENCE.md`; verify examples against fixed-clock
  and inventory fixtures and state external/renamed report copies
  are outside managed scope (FR-002 through FR-007, FR-012, FR-015).

## 3. Confined group deletion and runtime failures

- [x] 3.1 Implement descriptor-relative deletion in Linux and Darwin
  backends with identity revalidation and no-follow/no-mount-crossing
  constraints; verify symlinked roots, labels, units, nested symlinks,
  special files, replaced candidates, nested mounts, and unavailable
  platform facilities cannot redirect deletion outside approved units.
  Verify a normal APFS workspace works without Linux-only APIs and
  ambiguous mount layouts refuse deletion (FR-010, FR-011, FR-012).
- [x] 3.2 Implement evidence-first group execution after complete
  preflight; verify no member changes when preflight fails, reports
  are removed only after all group evidence succeeds, and injected
  unexpected failures stop that group with exact partial progress.
  Verify independent safe groups can proceed, no rollback is promised,
  errors return nonzero, and no-match/repeated cleanup return zero
  (FR-006, FR-013, FR-016).
- [x] 3.3 Add behavioral fixtures covering all three provider layouts
  and all managed report variants; verify fully eligible groups lose
  both reports and evidence, while blocked groups retain old and newer
  evidence and reports byte-for-byte. Verify CLI logs, excluded files,
  and a second workspace remain unchanged (FR-004 through FR-006,
  FR-012, FR-015, FR-016).
- [x] 3.4 Document irreversible report/evidence expiry and unexpected
  partial failures in `docs/EVIDENCE.md`; verify guidance distinguishes
  whole-group preflight from transactional rollback, describes
  evidence-first deletion and remaining reports after failures, and
  recommends preview without implying it reserves later groups
  (FR-006, FR-007, FR-013, FR-016).

## 4. CLI, documentation, and end-to-end behavior

- [x] 4.1 Add and register the thin clean command, required age flag,
  workspace selection, preview, text results, and exit behavior; verify
  registration, argument validation, precedence, missing workspace,
  no registry/provider requirement, blocked-group output, and partial
  runtime failure using CLI tests (FR-001, FR-002, FR-006, FR-013,
  FR-015, FR-016).
- [x] 4.2 Adapt command hooks so preview including debug mode writes
  diagnostics only to streams; verify a before/after workspace
  inventory contains no created or changed logs, config, activity
  records, reports, or evidence (FR-007).
- [x] 4.3 Add command-level subprocess tests for scan-first and
  cleanup-first ordering, long-running old evaluations, generation,
  late publication, normal failure, and interrupted hosts; verify
  supported activity is protected with unchanged provider binaries
  and different workspaces remain independent (FR-008 through FR-010).
- [x] 4.4 Update `docs/man/complyctl.md`, regenerate its man page with
  `make man`, and add a `CHANGELOG.md` entry; assess `README.md` impact
  and update `AGENTS.md` for the new command/packages. Verify help and
  guidance agree on scope, expiry, support boundary, and errors.

## 5. Integrated verification

- [x] 5.1 Run `make build`, `make build-test-provider`,
  `make test-unit`, `make lint`, and `make vet`; verify they pass
  without modifying quality gates. Record environmental failures
  separately.
- [x] 5.2 Run `make test-e2e`, `make test-integration`, and
  `make test-cross-repo-evidence`; verify mapping and generation
  regressions remain intact and cleanup uses synthetic workspaces.
- [x] 5.3 Run applicable live cross-repository and schema checks from
  `.github/workflows/ci_cross_repo_integration.yml` with unchanged
  provider binaries and required credentials; verify mapped evidence,
  JSON/YAML logs, and retained evidence still satisfy existing checks.
  If prerequisites are unavailable, record the missing validation
  explicitly rather than treating it as passed.
- [ ] 5.4 Record runtime results for the shared cleanup behavior and
  platform-backend tests on Linux and macOS, covering amd64 and arm64
  and the baseline filesystems, including macOS APFS. Verify busy-lock,
  preview, complete group deletion, whole-group preflight retention,
  runtime partial-failure handling, interrupted-operation refusal, and
  manual recovery. Treat unavailable platforms as missing
  verification; cross-compilation alone cannot complete this task.
  Use existing runners or development machines without changing CI
  workflow gates (FR-006 through FR-016).

Task 5.4 remains deliberately unchecked. The team has Apple Silicon macOS but
no native Intel (amd64) Mac and cannot emulate a native Intel runtime. This is
an unavailable-platform gap, not a waiver: cross-compilation does not satisfy
the task, and `docs/EVIDENCE_NATIVE_TESTING.md:32-38` still lists Linux amd64,
macOS amd64/APFS, and Linux ext4/XFS/Btrfs as remaining. Do not mark 5.4
complete from the four Fedora mount artifacts (task 10.9) or from tasks
8.6/9.4.

- [x] 5.5 Validate the change with
  `openspec validate evidence-cleanup --strict` and run
  `/uf.review-council` before PR submission; resolve blocking findings
  and verify no code changes occur after the approving review.

## 6. PR #991 accepted feedback: specification only

These historical tasks track accepted items 2 (duration) and 3
(output). The later AUTHOR-ACCEPTED item 1 is tracked separately in
section 10. Prior completion states, including 5.4, MUST remain
intact. All new tasks MUST stay unchecked in this spec phase.

- [x] 6.1 Review proposal, design, and requirements for strict `d/h/m`
  parsing, unit bounds, exact durations, one UTC capture, and the
  unchanged exclusive cutoff (FR-001 through FR-003).
- [x] 6.2 Review concise/verbose text and versioned JSON contracts,
  early-error token handling, null unknowns, service-owned outcomes,
  failure visibility, and stdout-failure recovery. Confirm FR-006,
  FR-007, FR-013, FR-017, and FR-018 agree; no behavioral or gate
  changes are authorized beyond the accepted duration/output fixes.
- [x] 6.3 Validate, commit, and push the spec update before source work
  begins, using the user's explicit execution authorization.

## 7. PR #991 accepted feedback: source and reference updates

Source work MUST wait for 6.1 through 6.3. It MUST NOT alter existing
grouping, eligibility checks, deletion order, coordination, or exit
semantics. Presentation MUST preserve underlying service failures.

- [x] 7.1 Extend the duration parser with strict single-unit `d/h/m`
  grammar and pre-multiplication unit bounds. Preserve one UTC clock
  capture and the exclusive cutoff (FR-002, FR-003).
- [x] 7.2 Add service-owned structured statuses, reason codes,
  exclusions, and exact removed-path progress, including contained
  removals before failure. Keep rendering separate from service policy
  and do not derive structured outcomes from English text (FR-017).
- [x] 7.3 Add concise default and verbose text renderers, report and
  evaluation outcome totals, plain age reasons, and unhidden safety,
  access, discovery, and partial errors (FR-006, FR-007, FR-013).
- [x] 7.4 Add `--format text|json`, the complete versioned envelope,
  nullable unknowns, one-document stdout, and clean-local early-error
  handling including format tokens after invalid arguments/flags.
  Keep verbose JSON unfiltered and diagnostics on stderr (FR-017,
  FR-018).
- [x] 7.5 Preserve write errors together with service errors and emit
  available exact progress/recovery details to writable stderr without
  deletion retries or duplicate JSON output (FR-018).
- [x] 7.6 Update clean help, evidence guidance, command reference/man
  page, and changelog for accepted duration/output changes. Retain
  irreversible/non-transactional warnings and move routine reference
  text out of successful output. Assess README and AGENTS impact;
  leave user-owned untracked documents alone (FR-006, FR-007, FR-013).

## 8. PR #991 accepted feedback: verification

- [x] 8.1 Add table-driven duration tests for all units, rejected
  grammar, minimums, exact per-unit maxima and maxima plus one,
  integer parse overflow, equivalent durations, daylight saving,
  and before/at/after cutoff decisions (FR-002, FR-003).
- [x] 8.2 Test concise execution/preview summaries, unique member
  counts, ordinary age reasons without `Blocker`, verbose detail,
  exclusions, mixed age/safety findings, and partial/failed member
  totals with exact progress (FR-006, FR-007, FR-013, FR-016).
- [x] 8.3 Test one JSON document through EOF for preview, execution,
  failure, verbose, and debug; assert schema, null unknowns, partial
  inventories, typed reasons, exclusions, exact removed paths, and
  structured errors without parsing English (FR-017).
- [x] 8.4 Test missing required age, bad positional arguments, invalid
  values, unknown/malformed flags, both format spellings/orderings,
  repeated formats, unreadable final format, and `--` boundaries.
  Assert early JSON errors start no service/hooks/logs and preserve
  null unknowns and known-empty removal progress (FR-018).
- [x] 8.5 Inject stdout failures in text and JSON, with and without
  service failure/partial progress; assert nonzero, preserved causes,
  stderr recovery/progress, and no deletion retry. Verify preview is
  read-only in default, verbose, JSON, and debug modes (FR-007,
  FR-018).
- [x] 8.6 Run applicable existing CI-parity checks and spec validation
  for these fixes; record unavailable checks separately. Reassess
  documentation consistency and run the existing required review.
  This duration/output task MUST NOT change mount tests, Testing Farm,
  task 5.4, workflows, or quality gates. The separately approved
  filesystem addition is tracked only in section 10.

Final verification recorded for items 7 and 8.1–8.5 (2026-11-30):

- The verification agent completed 14 commands: 13 passed and one
  pre-existing pre-push test hit its 30-second DNS timeout, reproduced
  on `origin/main` at `b30b9ed7`. No branch-caused command failures
  occurred. Go 1.26.10 matches `go.mod` and CI.
- Full `make test-unit` passed across 14 packages, with 2073 passing
  test/subtest results and two skips. All 12 nested-mount cases
  actually passed; mount tests were not edited. The exact command was:

  ```bash
  TMPDIR=/tmp/opencode GOTMPDIR=/tmp/opencode GOFLAGS="'-exec=env TMPDIR=/dev/shm GOTMPDIR=/dev/shm'" make test-unit
  ```

  Log: `/tmp/opencode/pr991-unit-runtime-tmpfs-JhvSQv.log`.
- Build passed; E2E passed with 42 results; integration passed with
  29 assertions; offline evidence regressions passed with 64 + 13 + 3
  cases. Lint reported zero issues. Vet, buf lint, API compatibility
  against `v1.2.0`, and 85 Python tests passed.
- Pre-commit passed on all files in an isolated source snapshot.
  Yamllint passed on the exact source snapshot (4131 files plus the
  four new files); ambient untracked YAML was excluded, with a
  byte-for-byte snapshot check. Log:
  `/tmp/opencode/pr991-yaml-current-exact-Y4UMSu.log`.
- Rebuilt Gaze analyzed 785 functions with 71.5% statement coverage.
  Its raw gate FAILED: 36 regressions outside this follow-up and two
  new cumulative cleanup GazeCRAP violations, `ParseEvaluationName`
  and `CompleteNormal`, with demonstrated assertion-mapping gaps.
  No new function exceeded CRAP 30. This is NOT a passing gate.
  Report: `/tmp/opencode/pr991-gaze-rebuilt-crap.json`.
- Help, evidence guide, README, AGENTS, changelog, and existing man
  source/roff edits were checked for duration/output consistency.
  `make man` remains unavailable because `pandoc` is absent;
  regeneration is unverified. Native Fedora/Darwin full-matrix
  certification remained incomplete; task 5.4 remains open. Item 1
  was held at that time; section 10 records its later acceptance.
- Task 8.6 closed (2026-12-08) after the required review completed on
  PR head `73d3b659` (scoped council artifact
  `.uf/artifacts/dispatch/212abd8d-ece3-4a61-be1c-d7d0d9945aec.json`,
  verdict APPROVE, 6/6 runs, no findings or advisories). This closes
  only 8.6 on its section-8 CI-parity and documentation record above;
  it does not close 5.4 or 9.4 (FR-021). User-owned untracked docs/logs
  are intact.

## Workflow follow-up

- Preserve the user's report of team-lead confirmation of grouped
  report/evidence cleanup. Have the team reconcile GRCAUTO-286 and
  GRCAUTO-283 with that scope through its normal process; do not claim
  this session independently verified or posted a Jira approval.
- Commit and publish specification artifacts before implementation only
  after explicit user authorization; do not create a PR or post
  comments through this specification workflow.
- Archive the change after implementation and required review. Archival
  is not part of the tracked implementation tasks.

## 9. Lossless JSON path bytes: approved specification follow-up

The user approved the additive version 1 `path_bytes` contract in
FR-017, FR-018, and design decision 5b. These specification changes
MUST be committed and published before implementation, separately
from implementation commits.
Preserve all prior task states. Task 5.4 remains uncertified, task 8.6
remains open. Item 1 was held for this path-byte follow-up; its later
acceptance is tracked in section 10. This path-byte spec phase MUST
NOT change source, tests, reference docs, native matrices, workflows,
or quality gates.

- [x] 9.1 Record the approved lossless path-byte contract, exhaustive
  path-field coverage, deterministic RFC 6901 pointer and standard
  base64 rules, service ownership, early-error context, and unchanged
  eligibility in the specification and design (FR-017, FR-018).
- [x] 9.2 After publication and renewed implementation authorization,
  implement service-owned `path_bytes` metadata for the final envelope.
  Include `{}` on every empty/early-error result, index every invalid
  UTF-8 path occurrence, and preserve existing valid strings, nulls,
  array order, selection, safety, deletion, and exit behavior (FR-017,
  FR-018).
- [x] 9.3 Add independent nested wire and byte-round-trip tests for all
  path fields, path-derived group IDs, recursive error causes, repeated
  occurrences, RFC 6901 token escaping, standard padded base64, and
  `{}` versus null/absence. Verify two distinct invalid UTF-8 filenames
  retain exact successful removal order before an injected later
  failure; failed/unattempted removals MUST NOT be reported as removed.
  Verify valid UTF-8 paths, including literal U+FFFD, remain unchanged,
  and early errors perform no discovery (FR-017, FR-018).
- [x] 9.4 During the authorized implementation phase, update the output
  contract guidance and changelog; assess README/AGENTS impact. Run
  applicable CI-parity checks, strict OpenSpec validation, and required
  review, recording missing verification without changing task 5.4,
  task 8.6, native matrices, workflows, or quality gates. Item 1's
  separately approved implementation belongs to section 10.

9.4 closed (2026-12-08) on its own section-9 evidence. This is not closed by
the Fedora filesystem run or task 10.9's narrower evidence (FR-021), and it
supersedes the earlier "task 8.6/9.4 remains open" status notes in sections 9
and 10. Only task 5.4 remains deliberately open.

Output contract guidance: `docs/EVIDENCE.md:740-790` ("Structured Cleanup
Output") documents the version 1 envelope, the always-present `path_bytes` map,
RFC 6901 pointers, standard padded base64 (`+/`, no line breaks), `{}` on
empty/early-error results, unchanged valid UTF-8 (including literal U+FFFD),
per-occurrence indexing, lexical key order, actual removal order, and unchanged
deletion roots. `CHANGELOG.md:57` records the additive `path_bytes` behavior
under Unreleased/Added. README/AGENTS assessment: no change needed because
CLI/install behavior is unchanged and developer guidance lives in
`docs/EVIDENCE.md`.

Targeted tests passed:
`go test -race ./internal/evidencecleanup/ -run 'TestFinalizeOutcome_|TestPointerChild_'`
and
`go test -race ./cmd/complyctl/cli/ -run 'TestCleanOutput_(InvalidUTF8Files|LateWorkspacePathBytes|EarlyErrorPathBytes|IndependentNestedWireValues|EarlyValidationJSON)'`.
The two filesystem-dependent cases were exercised by compiling the test binary
and running it with `TMPDIR=/dev/shm`, because `/tmp` is overlayfs
(`0x794c7630`) and `/dev/shm` is `noexec`:
`go test -race -c -o /tmp/opencode/cli.test ./cmd/complyctl/cli` then
`TMPDIR=/dev/shm /tmp/opencode/cli.test -test.run 'TestCleanOutput_(InvalidUTF8Files|LateWorkspacePathBytes)'`.
Both passed.

CI parity on PR head `73d3b659`: `make build`, `make build-test-provider`,
`make vet`, `make lint` (0 issues), `make test-unit` (no failures; 84.7%
statements), `make test-e2e` (pass), `make test-integration` (all checks pass;
one later invocation was interrupted and is not counted), and
`make test-cross-repo-evidence` (all checks pass). Strict validation:
`openspec validate evidence-cleanup --strict` returned "Change
'evidence-cleanup' is valid". Required review: scoped council at `73d3b659`
(`.uf/artifacts/dispatch/212abd8d-ece3-4a61-be1c-d7d0d9945aec.json`, verdict
APPROVE, 6/6 runs, no findings or advisories); the only post-approval delta is
tasks.md bookkeeping.

## 10. PR #991 item 1: AUTHOR-ACCEPTED filesystem verification

The user approved design decision 7a, superseding the former hold.
The entire Linux removal test file is new against upstream main;
its initial test placement does not weaken an established gate.
Validate, commit, and publish this four-file specification amendment
before implementing it. Preserve historical checkboxes; tasks 5.4,
8.6, and 9.4 remain open and independent.

### Specification publication prerequisite

- [x] 10.1 Validate this amendment with strict OpenSpec validation
  and diff checks, then commit and publish only the four amended
  spec artifacts before implementation. Integrate the published
  amendment into the local branch without publishing implementation
  commits.

### Implementation after publication

- [x] 10.2 Move only the real nested-mount test, helper, and exclusive
  declarations into the Linux `filesystem`-tagged file specified in
  decision 7a. Keep unavailable-facility tests default. Preserve all
  12 cases, private namespaces/propagation, safety assertions, and
  fail-closed setup/cleanup; add no capability skips (FR-019).
- [x] 10.3 Add Linux-only `make test-filesystem` and its focused
  runner: race/CGO=1 then CGO=0, vendored uncached execution, both
  statuses, retained logs/manifest, and exact parent/child test and
  12-scenario execution checks for each mode (FR-020).
- [x] 10.4 Verify the runner reports success only when all 12 real
  scenarios and their private child tests actually run and pass in
  both modes. Missing/skipped tests and zero-work children MUST NOT
  pass. Verify both failure statuses are preserved and the second
  mode runs after the first fails, using existing tooling (FR-020).
- [x] 10.5 Add the source-checkout filesystem TMT plan and independent
  automatic Packit tests job, with the prerequisites, Fedora-only
  x86_64 targets, identifiers, and exact selectors in decision 7a.
  Preserve RPM builds and smoke checks on Fedora and CentOS 9/10;
  explicitly select only the existing RPM plan there (FR-021).
- [x] 10.6 Update existing testing guidance for invocation, required
  facilities, distro Go, retained evidence, and failure diagnosis.
  Assess AGENTS, README, and changelog impact without unrelated
  documentation or global logging/privilege changes (FR-020,
  FR-021).

### Implementation verification

- [x] 10.7 Verify default/tagged test membership, unchanged mount
  assertions, false-green prevention, and CI parity.
  Validate Packit and FMF/TMT configuration and prove exact plan
  selection for all Fedora and CentOS jobs. Run strict OpenSpec
  validation and required review; preserve all gates (FR-019 through
  FR-021).

### External native evidence and maintainer verification

- [x] 10.8 Retain actual native Testing Farm runs for Fedora 43, 44,
  45, and rawhide x86_64. On each, prove all 12 scenarios passed in
  both modes, retaining logs, statuses, revision/dirty state, actual
  distro Go, kernel/architecture, SELinux, and namespace context.
  Record failures/missing runs honestly; configuration checks alone
  cannot complete this task or task 5.4 (FR-020, FR-021).
- [x] 10.9 Have maintainers verify the actual new checks and retained
  four-target evidence before merge through the existing review
  process. No GitHub settings changes, issues, comments, or PR
  creation are part of this work. Do not mark tasks 5.4, 8.6, or 9.4
  complete from this narrower evidence (FR-021).

Local implementation verification (2026-12-01, uncommitted):

- Tasks 10.2 through 10.6 are verified locally. Task 10.7 remains
  open for the parent's required review; its local checks below
  passed. No council approval or native Fedora pass is claimed.
- The unavailable-facility test body is byte-identical to integrated
  revision `53e92a1c`. The moved parent/helper retain all selectors
  and assertions; additions retain child transcripts and explicitly
  establish private mount propagation. Default/tagged membership
  was checked with `go test -list` and `go list`.
- The focused runner verified all 12 scenarios and private children
  in both modes on this Linux arm64 host with the installed Go
  1.26.11 binary explicitly on PATH. Evidence:
  `/tmp/opencode/filesystem-8r5sn9un/manifest.json`.
  Builds used `/tmp/opencode`; runtime fixtures used `/dev/shm`.
- The ordinary Go launcher resolved to Go 1.26.5 with
  `GOTOOLCHAIN=local`; both modes correctly failed incompatibility.
  Evidence: `/tmp/opencode/filesystem-y_67dcea/`. No replacement
  toolchain download or `go.mod` change was used by the runner.
- `make test-filesystem-runner` passed seven stdlib tests, including
  false-green subcases and both-mode status/order checks. Log:
  `/tmp/opencode/filesystem-runner-regression.log`.
- Unchanged `make test-unit` passed 14 packages with 2093 passing
  test/subtest results and two existing skips. Its build scratch
  used `/tmp/opencode` and its `-exec` wrapper set runtime TMPDIR
  and GOTMPDIR to `/dev/shm`. Log:
  `/tmp/opencode/filesystem-unit.log`.
- `make lint vet build`, tagged-package lint, E2E (42 results),
  integration (26 assertions), and offline cross-repo evidence
  (64 + 13 + 3 cases) passed. Logs:
  `/tmp/opencode/filesystem-lint-vet-build.log`,
  `/tmp/opencode/filesystem-tagged-lint.log`, and
  `/tmp/opencode/filesystem-e2e-integration-evidence.log`.
- Official Packit 1.18.0 offline validation and TMT 1.78.0 plan
  lint/discovery passed. All ten Fedora/CentOS job-target selections
  chose exactly their intended plan. Existing non-test jobs and RPM
  target/options were compared with HEAD and remain unchanged.
  Logs: `/tmp/opencode/filesystem-packit-validation.log`,
  `/tmp/opencode/filesystem-tmt-lint.log`, and
  `/tmp/opencode/filesystem-selectors.log`.
- TMT also executed the source plan locally with existing host
  prerequisites (no package installation). Both modes passed, with
  artifacts under the plan data directory. Local provisioning
  required explicit PATH/HOME and temporary-directory overrides;
  earlier local attempts retained toolchain/cache failures. Log:
  `/tmp/opencode/filesystem-tmt-local-verified.log`. This is not a
  native Fedora Testing Farm result.
- Changed-file pre-commit checks, Ruff lint/import/format checks,
  yamllint, strict OpenSpec validation, and diff checks passed.
  README needs no change: CLI behavior and installation are
  unchanged; developer guidance lives in TESTING_FARM, CONTRIBUTING,
  and AGENTS. No quality or agent settings changed. Dewey was
  unavailable; official validation tools were installed outside
  the checkout under `/tmp/opencode/filesystem-tools`.
- Tasks 10.8 and 10.9 remain open for actual four-target Testing Farm
  evidence and maintainer verification. Tasks 5.4, 8.6, and 9.4
  remain open and independent. User-owned untracked docs/logs were
  not edited. No commits, pushes, or GitHub writes were performed.

Native evidence verification (2026-12-02, supersedes the pending
10.7/10.8 status above):

- Task 10.7's local checks and complete cumulative council review
  finished at `b8d6c80f34f9ce585f31b00a0769b0ed91a5b427`.
  Six reviewers succeeded, none failed: APPROVE WITH ADVISORIES,
  canonical review-verdict 2.0.0 ESCALATED. The two MEDIUM findings
  remain open; no fresh review of later bookkeeping is claimed.
- Task 10.8 is verified from actual [Fedora 43][tf43],
  [Fedora 44][tf44], [Fedora 45][tf45], and [rawhide][tfrawhide]
  artifacts at that pushed revision. All used Linux x86_64,
  SELinux Enforcing, `GOTOOLCHAIN=local`, and a passing namespace
  probe. Fedora 43/44 used Go `1.26.11-X:nodwarf5`; Fedora
  45/rawhide used `1.27.4-X:nodwarf5`, not Go 1.26.11. Rawhide's
  OS release identifies Fedora 46 prerelease.
- Each target passed the parent and all 12 scenarios with real
  child transcripts, first race/CGO=1, then CGO=0. All eight full
  JSONL logs and 96 child transcripts passed independent checks
  rejecting skips, failures, cache hits, and zero-work output.
  Manifests retain commands, statuses, Go/kernel/namespace context,
  and dirty state; source receipts retain URLs, sizes, and SHA-256.
- Each native manifest reports no tracked changes and exactly
  three untracked TMT environment/inner-wrapper/outer-wrapper
  files. The full worktrees were NOT clean; their generated-file
  contents were not inspected. This evidence pins the code
  revision above, not the later docs-only bookkeeping commit.
- Task 10.9 remains OPEN for human maintainer verification of
  the actual checks and retained evidence. The actual PR base is
  `opsx/evidence-cleanup`; its effective branch-rules response was
  HTTP 200 with `[]`, while classic protection returned HTTP 403.
  Required-check enforcement cannot be certified from this access.
  No settings were changed and no all-CI-pass claim is made.
- Tasks 5.4, 8.6, and 9.4 remain open. This narrower filesystem
  evidence does not complete the broader native matrix, including
  Intel macOS/APFS. Website follow-up is tracked by existing #987;
  no missing-issue claim remains. Existing
  README/AGENTS/changelog need no update for this task record.

Maintainer verification (2026-12-08, closes 10.9 and 8.6; supersedes the
open statuses above):

- Task 10.9 verified by maintainer review. Pinned HEAD
  `73d3b6597d02b11d71879b32d55bd7aa29d3c775`; evidence revision
  `b8d6c80f34f9ce585f31b00a0769b0ed91a5b427`.
- The harness is unchanged between the evidence revision and HEAD:
  `git diff b8d6c80f..HEAD -- scripts/test-filesystem.py
  plans/test-filesystem.fmf .packit.yaml Makefile` is empty, and
  `git diff b8d6c80f..HEAD -- .github .packit.yaml plans scripts` is
  empty.
- The code under test differs: 61 files, 3,899 insertions, and 270
  deletions under `cmd/` and `internal/`. The maintainer assessed this
  delta and accepted the historical run as applicable because the
  retained checks and harness are unchanged. This evidence still pins
  `b8d6c80f`, not the current head.
- All four [Fedora 43][tf43], [Fedora 44][tf44], [Fedora 45][tf45], and
  [rawhide][tfrawhide] artifact manifests were re-fetched and matched
  their retained source-receipt byte sizes and SHA-256 values. The
  semantic verifier reported PASS on every target: 12/12 scenarios and
  12 real child transcripts in both race/CGO=1 and CGO=0, with no
  failures, skips, cache hits, or zero-work output; Linux x86_64,
  SELinux Enforcing, a passing namespace probe, actual distro Go
  (43/44 `1.26.11`, 45/rawhide `1.27.4`), and three expected untracked
  TMT wrapper files.
- The two source receipts matched `git show b8d6c80f:<path>`:
  `scripts/test-filesystem.py` (10,017 bytes, SHA-256
  `1336a6e2ad07eb447c5b714fb8a3f78ccecf60cf866f2a8af42211c8c598252b`)
  and `internal/evidencecleanup/removal_filesystem_linux_test.go`
  (3,686 bytes, SHA-256
  `61e2a1eb3449af964dd9f29e6767d9f97c833ca5897e3366b9e798ab83c965cf`).
- The merged checks are the retained ones: `TestRemovalLinux_NestedMounts`
  in `scripts/test-filesystem.py`, `make test-filesystem` in
  `plans/test-filesystem.fmf`, and the `filesystem` Packit job selecting
  `^/plans/test-filesystem$` on the Fedora targets.
- Classic branch protection returned HTTP 403 and the effective-rules
  response was empty, so required-check enforcement is not certified.
  No GitHub settings, issues, comments, or PR changes were made by this
  verification.
- Task 8.6 is closed on its own record, not on this filesystem evidence:
  the section-8 CI-parity and documentation reassessment above is
  retained, and the required review completed on HEAD `73d3b659`
  (scoped council artifact
  `.uf/artifacts/dispatch/212abd8d-ece3-4a61-be1c-d7d0d9945aec.json`;
  verdict APPROVE; 6/6 runs succeeded; no findings or advisories).
- Task 5.4 remains open. Task 9.4 is closed separately on its own section-9
  record above. This closeout does not certify the broader Linux/Darwin
  amd64/arm64 native matrix (FR-021).

[tf43]: https://artifacts.dev.testing-farm.io/c5099f53-993f-4147-99e6-44fd5f3b0ac1/work-test-filesystem1ua28zkh/plans/test-filesystem/data/filesystem/filesystem-atb04rgt/
[tf44]: https://artifacts.dev.testing-farm.io/3254f3c5-93b0-47c3-b3cd-9ace3542490d/work-test-filesystemp5owlqno/plans/test-filesystem/data/filesystem/filesystem-od5nij3t/
[tf45]: https://artifacts.dev.testing-farm.io/5a06f5a6-7a82-4f7c-8f05-5d450212a767/work-test-filesystemzv_8v5og/plans/test-filesystem/data/filesystem/filesystem-_y2w_zlr/
[tfrawhide]: https://artifacts.dev.testing-farm.io/222ae4ba-c1f1-422e-be48-8da742dd2b10/work-test-filesystemoe47rk9s/plans/test-filesystem/data/filesystem/filesystem-qfdudzge/

## 11. Confirmed clean output and zero-evaluation publications

Task 11.1 MUST finish before source tasks begin. Tasks 5.4, 8.6,
9.4, and 10.9 MUST NOT be completed by this follow-up.
Website tracking already exists as #987; blog #988 and SARIF #992
remain separate. Do not create issues or request new native machines.

- [x] 11.1 Review this revised four-file amendment.
  Retain accepted output and additive `metadata` kind decisions;
  remove allocation accounting and scan-concurrency changes. Validate
  strictly and check the diff. Commit and publish only specification
  artifacts before implementation, separately from source commits.
- [x] 11.2 After 11.1, centralize the
  no-age decision in typed preflight. Deduplicate codes/path identities
  without English parsing; retain all distinct blockers (FR-023).
- [x] 11.3 Bound incomplete-inventory observations to one global error
  plus local typed references. Select JSON before rendering any text.
  Test many observed entries plus one large error with linear output
  growth, all path causes, null totals, and no mutation (FR-023).
- [x] 11.4 Implement concise `[FAIL]` grouping and meaningful verbose
  detail with each actionable path/cause/recovery once. Label retained
  as including blocked, failures as overlapping, and counts as report
  files/evaluation directories; preserve partial order (FR-022).
- [x] 11.5 Add the successful-output-only clean error marker and narrow
  actual `main.go` handling for both duplicate sinks. Verify raw
  causes via `errors.Is/As`, nonzero exits, early unrendered errors,
  writer failures/stderr fallback, and unchanged unrelated commands.
  Exercise the built binary's real entrypoint, not a Cobra-only fake
  attributed to main (FR-018, FR-022).
- [x] 11.6 Implement pure publication types/validation and narrow
  persistence capabilities on existing workspacecoord access. Reuse
  activity ID/start via a typed accessor, without recapturing time or
  generating another ID. Preserve shared scan/generation access and
  startup preconditions. Use barriers to prove ordinary concurrent
  scans remain allowed and cleanup stays excluded through completed
  report/manifest publication, provider shutdown and activity
  completion. No allocation census/diff or provider ownership ledger
  is permitted (FR-025, FR-026).
- [x] 11.7 Collect report paths directly from all writer returns;
  refuse clobbering existing outputs. Keep secondary-format warnings,
  remaining attempts and exits unchanged. Collect only successfully
  closed reports, validate/hash bytes, then commit metadata last after
  shutdown for that nonempty proven set. Test unclaimed partial files,
  crash barriers, temporary files, collisions, short writes,
  sync/close/commit failures, provider operational-error publication,
  and unchanged OSCAL rejection/warning behavior. Metadata MUST NOT
  bypass malformed unclaimed report inventory or claim all requested
  formats succeeded. Preserve mandatory report errors as errors.
  Assert a secondary-warning-only failure leaves an otherwise
  successful evaluated scan's exit zero; do not use a zero-evaluation
  operational error to mask this exit regression.
  Do not add provider/Gemara fields or dependencies (FR-026).
- [x] 11.8 Integrate manifest inventory and proven-report-set grouping.
  Implement only the strict zero-evaluation scan-start age exception.
  Verify equal/future/newer/expired starts, report-reference-linked
  unit ages, independent newer/old orphan groups, metadata-free legacy
  refusal, and unchanged nonzero age/reference cases. Zero resolved
  paths MUST NOT imply zero evaluations. Verify manifest-bound strict
  zero-report groups with no evaluation directories can qualify.
  Valid manifests MUST NOT bypass assessments/evidence with bad
  mappings, missing files, malformed evidence or unsupported SARIF
  (FR-024, FR-025).
- [x] 11.9 Test bounds, missing/unknown/duplicate/case-fold keys,
  nulls, trailing data, overlap/conflicts, stale hashes, missing bound
  reports, invalid/control/byte paths, aliases, symlinks,
  hardlinks and native mount/identity changes. Verify bounded local
  refusal versus unknown-scope global refusal in preview and run.
  Preserve legacy valid path-byte behavior (FR-025, FR-027).
- [x] 11.10 Add explicit metadata outcome/removal support, excluded
  from existing totals, with evidence/report/manifest ordering.
  Replace the non-report-to-evaluation totals fallback with explicit
  kind dispatch; assert metadata enters no artifact count.
  Inject failure at each category, including metadata-only failure;
  assert exact ordered progress, nonzero, retained metadata, no
  rollback/retry, and independent group execution. Assert JSON keys,
  nulls, kind and path-byte pointers independently (FR-017, FR-027).
- [x] 11.11 Reproduce the user's two failed zero-evaluation JSON and
  Markdown files alongside successful reports and orphan units. Test
  concise/verbose and real binary stdout/stderr single ownership.
  Exercise actual scan publication with an unchanged test provider's
  operational failure, then manifest preview/expiry. Snapshot dry-run
  default/verbose/JSON/debug bytes; retain all safety controls and
  supported nonzero-report regressions (FR-022 through FR-027).
- [x] 11.12 Update existing evidence guidance, CLI/man reference and
  changelog during implementation; assess README and AGENTS impact.
  Document metadata schema/category, encoding, legacy retention,
  hash trust limit, and partial metadata failure. Run applicable
  CI-derived build/unit/lint/vet/E2E/integration/schema/evidence checks
  and strict validation. Record unavailable checks honestly; no native
  certification or gate/CI/agent changes are authorized here.
- [ ] 11.13 Run the exact required `/uf.review-council` after scoped
  source commits and resolve blocking findings. Obtain separate user
  confirmation before pushing implementation. Leave prior native
  tasks and maintainer verification open; do not treat this follow-up
  as website/blog/SARIF delivery.

### Section 11 implementation verification (updated 2026-12-04)

The implementation follows published specification `f2cffba1` and
requires a fresh council review before publication. No implementation
push or GitHub mutation occurred. Tasks 11.2 through 11.11 passed
their local checks;
11.12 remains open for the quality/tooling limitations below, and
11.13 remains pending. Historical task states remain unchanged.

- Runtime Go 1.26.11 matches `go.mod`. Build scratch uses
  `/tmp/opencode`; runtime fixtures use `/dev/shm` through the test
  execution wrapper, not as an executable build directory.
- Full `make test-unit` passed with race detection and coverage:
  1,228 top-level plus 950 nested test PASS records total 2,178 passes.
  Two existing
  case-equivalence cases skipped on case-sensitive tmpfs. Command:
  `TMPDIR=/tmp/opencode GOTMPDIR=/tmp/opencode` plus
  `GOFLAGS="'-exec=env TMPDIR=/dev/shm GOTMPDIR=/dev/shm' -count=1"`.
  Final log: `/tmp/opencode/section11-diagnostic-full-unit.log`.
  The earlier lifecycle run is retained separately in
  `/tmp/opencode/section11-unit-complete.log`.
- `make build build-test-provider lint vet test-e2e test-integration`
  passed before the focused diagnostic identity/scaling fix below.
  These lifecycle results are retained, not claimed as a new E2E or
  integration rerun after that fix. E2E recorded 19 top-level and
  23 nested passes, with its
  unsupported-storage cleanup fixture skipped under ordinary `/tmp`.
  Integration recorded 26 passed, zero failed. Log:
  `/tmp/opencode/section11-parity-complete.log`.
- The focused E2E actual-binary cleanup test passed separately using
  `go test -tags=e2e -mod=vendor` with the same `-exec` fixture wrapper,
  `-run TestE2E_CleanActualBinarySingleOwner -v -count=1 -timeout 120s`.
  It verifies one-owner text/JSON and a real broken stdout pipe after
  actual orphan removal, with progress preserved on stderr. The
  broken-pipe test failed before cleanup-scoped SIGPIPE handling and
  passed afterward. Other commands retain their signal behavior.
  Log: `/tmp/opencode/section11-binary-complete.log`.
- The generation-freshness E2E fixture archives its prior private
  report/publication directories before rescans. Its generation
  assertions remain intact without depending on same-second report
  overwrites or adding timing sleeps. Dedicated no-clobber tests
  require collisions to fail while preserving earlier report bytes.
- `make test-cross-repo-evidence` passed: 64 evidence, 13 harness, and
  three generation-index fixture checks. `make api-compatibility`
  passed its three regression suites and release-baseline analysis
  against `v1.2.0` (`f10c1426`). Logs:
  `/tmp/opencode/section11-evidence-api.log` and
  `/tmp/opencode/section11-api2.log`.
- Gaze CRAP comparison still fails on the same 36 pre-existing
  regression identifiers as the prior retained report. It reports
  zero new-function violations at the unchanged threshold of 30.
  No baseline or gate changed. Contract coverage was not computed.
  Final report: `/tmp/opencode/section11-diagnostic-crap.json`.
- `make man` could not run because pandoc is absent. Both man source
  and roff were updated; `groff -man -Tutf8` rendered the roff without
  diagnostics. CUE validation was not run because `cue` is absent.
  This is not a pandoc-regeneration or CUE-validation pass claim.
- CGO-disabled builds passed for Darwin amd64/arm64 and Linux amd64.
  These were compilation checks only. No new native mount/platform
  matrix completion or maintainer verification is claimed.
- An intermediate full run hit the unchanged cache context-deadline
  fixture's one-second transfer-start timeout under concurrent builds.
  Its isolated three-run recheck and subsequent full race runs passed;
  the timeout and its gate were not changed.
- Strict OpenSpec validation and `git diff --check` passed. Existing
  evidence/man/changelog guidance and AGENTS structure were updated.
  README assessment found no general CLI-description or flag change
  requiring an additional README edit. The separate scaling-fixture
  advisory remains unchanged; no broad fixture refactor was made.
- Final accepted diagnostic fixes preserve independent same-path/code
  causes through typed, process-local ownership identities, without
  changing JSON fields or parsing English for ownership. A real
  preflight fixture and independent same-scope error remain visible
  in default/verbose output; genuine reason/error mirrors occur once.
  The renderer builds one path matcher per render and uses ordered
  set membership. Benchmarks cover 100, 1,000, and 10,000 distinct
  and shared causes; the structural regression checks one matcher
  build, not an arbitrary elapsed-time threshold. Logs:
  `/tmp/opencode/section11-diagnostic-bench-before.log` and
  `/tmp/opencode/section11-diagnostic-bench-final.log`.
- Final affected cleanup/service race tests and `make lint vet`
  passed after those fixes. Lint reported zero issues. Logs:
  `/tmp/opencode/section11-diagnostic-service-race.log`,
  `/tmp/opencode/section11-diagnostic-clean-race.log`, and
  `/tmp/opencode/section11-diagnostic-lint-vet-final.log`.
  An intermediate broad CLI trace hit slow DNS in untouched registry
  tests; the final complete race run passed without changing network
  behavior, test exclusions, or timeout gates.

### Section 11 council iteration 1 follow-up (2026-12-04)

The cumulative project council at `c8d999e9` returned
APPROVE WITH ADVISORIES, artifact
`.uf/artifacts/dispatch/89807f78-d2cb-4fc6-9850-51c08352bd18.json`.
The following fixes address three independently verified advisories;
they do not extend that verdict to a later source head or complete
task 11.13. No implementation push or GitHub mutation occurred.

- `planGroup` now computes eligibility once while its input group is
  immutable. The report-only test builds a publication graph with
  10,000 reports, checks every planned report/metadata status and path,
  and confirms a final report lacking age authority retains the whole
  group. The positive case exercises the full report-only branch.
- Report-only planning benchmarks cover 100, 1,000, and 10,000 reports.
  Three-iteration local measurements at 10,000 reports changed from
  about 386 ms/op to 0.75 ms/op; allocation counts stayed unchanged.
  These are measurements, not a new elapsed-time quality threshold.
  Logs: `/tmp/opencode/section11-council1-report-only-before.log` and
  `/tmp/opencode/section11-council1-report-only-after.log`.
- The concurrent regression now writes real JSON and Markdown through
  both collectors. Barriers surround real metadata commits while
  shared access remains held. It verifies distinct activity IDs,
  reused activity starts, exact writer-returned paths and hashes, isolated
  manifest membership, and cleanup-busy before/between/after commits
  until both protected intervals finish. Workers return errors to the
  test goroutine; deadlines only guard hangs, with no timing sleeps.
  Ten race runs passed. Log:
  `/tmp/opencode/section11-council1-concurrent-publication-final.log`.
- The report-only race regression, entire cleanup service race suite,
  and CLI publication/cleanup race selection passed. The broader
  selections cover the shared planner and publication commit seam,
  without rerunning unrelated network-dependent module tests. Logs:
  `/tmp/opencode/section11-council1-report-only-race.log`,
  `/tmp/opencode/section11-council1-cleanup-race.log`, and
  `/tmp/opencode/section11-council1-cli-race.log`.
- `make lint vet` passed with zero lint issues. Log:
  `/tmp/opencode/section11-council1-lint-vet-final.log`. Strict OpenSpec and
  diff checks passed. The prior full-unit evidence above remains
  qualified to the pre-fix source, not a fresh full-module rerun.
- Testing Farm guidance and changelog now identify task 10.8's
  verified historical `b8d6c80f` four-target/96-child evidence. Its
  links remain intact. This does not certify the later/current head,
  complete task 5.4, or replace task 10.9's human verification.
- The old unsupported-temporary-filesystem scaling-fixture advisory
  remains unchanged and open; it is not a new section 11 regression.
  Task 11.12's tooling/Gaze limitations also remain open: the last raw
  Gaze comparison failed on 36 pre-existing regressions with zero new
  violations. No fresh Gaze pass or gate waiver is claimed here.

### Authorized scaling-fixture follow-up (2026-12-04)

The previously retained unsupported-temporary-filesystem advisory is
now locally addressed by a fixture-only change. This supersedes its
earlier open implementation status, not the requirement for fresh
council review. Task 11.13 remains unchecked; no push or GitHub write
occurred. No native/platform matrix completion is claimed.

- The ordinary temporary directory is tried first. On Linux only,
  production refusal as unsupported storage selects one private
  `/dev/shm` directory, which production checks probe again. There
  is no unbounded host search, mount, global environment mutation,
  skip, or production allowlist change. No usable candidate fails
  setup explicitly rather than bypassing scaling assertions.
- Acquired access has registered cleanup before support probing or
  a caller's fatal assertion. Idempotent release also runs before
  returning, so fallback cannot retain the primary directory lock.
  Allocation cleanup is registered immediately after creation.
- Setup tests cover supported and unsupported candidates, unavailable
  fallback, acquisition/allocation/probe/release errors, abort cleanup,
  real lock reacquisition, and real Preview/Run unsupported-storage
  refusal. A release failure never triggers fallback or hides an error.
- The parent's exact overlay invocation now passes, with no runtime
  environment override beyond its original command:
  `TMPDIR=/tmp/opencode GOTMPDIR=/tmp/opencode go test -mod=vendor`
  `-count=1 -timeout=90s -exec 'env TMPDIR=/var/tmp GOTMPDIR=/var/tmp'`
  `./internal/evidencecleanup`
  `-run '^TestOutcome_ActualBlockedServiceScaling$'`.
  Log: `/tmp/opencode/section11-scaling-fixture-exact-overlay-final.log`.
  The verbose evidence log confirms all four 64/10,000-report
  preview/execution assertion sets and non-nil service errors:
  `/tmp/opencode/section11-scaling-fixture-overlay.log`.
- The supported tmpfs race invocation passed the same real scaling
  assertions plus setup/resource tests. Log:
  `/tmp/opencode/section11-scaling-fixture-tmpfs-race-final.log`.
  The final setup suite additionally passed 4 top-level and 13 nested
  cases under ordinary overlay runtime storage. Log:
  `/tmp/opencode/section11-scaling-fixture-setup-final.log`.
- Existing filesystem support/refusal tests and the real overlay
  refusal branch passed unchanged; overlay remains unsupported for
  production cleanup. Log:
  `/tmp/opencode/section11-scaling-fixture-overlay-guards-race.log`.
  Scaling-related CLI races passed 6 top-level plus 10 nested cases
  on supported runtime storage. Log:
  `/tmp/opencode/section11-scaling-fixture-cli-race.log`.
- `make lint vet` passed with zero lint issues. Log:
  `/tmp/opencode/section11-scaling-fixture-lint-vet-final.log`.
  Strict OpenSpec and diff checks passed. Full-module, native-mount,
  and Gaze checks were not rerun for this test-only fixture change;
  previous results remain revision-qualified, not new pass claims.
- One parallel verification attempt exhausted this host's 64 MiB
  tmpfs while two 10,000-report fixtures ran simultaneously. Serial
  verification passed without changing size/allocation assertions,
  exclusions, or timeout gates. Earlier failure log retained:
  `/tmp/opencode/section11-scaling-fixture-tmpfs-race.log`.

## 12. Human cleanup status and grammatical summaries

This is a presentation-only amendment after the user's new explicit
request. Its implementation and verification MUST NOT alter
publication metadata, eligibility, coordination, deletion order,
progress, count semantics, quality gates, or native obligations.
Prior manual/council results remain pinned to their tested revisions,
not validation of this new presentation. Maintainer confirmation of
published PR checks does not certify the later local source head.

- [x] 12.1 Review these four artifacts, strictly validate, and check
  the exact diff. Publish only the approved spec amendment from an
  isolated origin-based worktree before source work when local
  implementation is unpublished. Do not publish implementation
  commits as part of spec publication. Integrate the published
  amendment without discarding those commits or user-owned files.
- [x] 12.2 Match doctor's human/text/JSON selection through existing
  `--format`: explicit values win; omitted/empty uses text only for
  nonempty `NO_COLOR`, otherwise human, including redirected output.
  Update help/completion without adding a flag, alias or env setting.
  Keep readable JSON early intent, `--` and precedence (FR-028).
- [x] 12.3 Share existing prose rendering and add one human aggregate
  heading with shared green/red glyphs. Cover completed preview,
  execution, no-op/repeat, age-only retention, refusal, partial loss,
  and metadata-only failure. Preserve labels, typed ownership,
  bounded rendering, actual progress and nonzero exits (FR-029).
- [x] 12.4 Render effective-human early errors once on stderr, with
  sanitized cause and no invented context. Keep plain-text routing
  and one-document JSON intent. Preserve reported-marker rules and
  raw causes; failed writer/encoding/broken-pipe fallback MUST show
  failure, never copy a green aggregate heading (FR-028, FR-029).
- [x] 12.5 Correct singular/plural independently for 0/1/many deleted,
  would-delete, retained, partial and failed counts in both prose
  modes. Preserve retained/failed overlap, unknown totals, all JSON
  fields/numbers and metadata exclusion (FR-030).
- [x] 12.6 Add isolated format/env/redirected-output tests, including
  unset/empty/nonempty `NO_COLOR`, explicit human override, empty and
  invalid formats, help/completion, early parse failures, mixed count
  grammar, success/failure headings and unique diagnostic ownership.
  Exercise real executable stdout/stderr and broken-pipe progress;
  preserve preview snapshots and existing lifecycle regressions.
- [x] 12.7 Update existing help/man/evidence/changelog guidance during
  implementation; assess README/AGENTS impact. Run affected races,
  lint/vet, appropriate shared-code parity, strict spec/diff checks,
  and fresh council before manual acceptance. Record limitations
  honestly. Any implementation push requires separate confirmation;
  do not complete older native/review tasks from these checks.

### Section 12 publication and implementation evidence (2026-12-07)

- Spec-only commit `dcf3728d150c0669bbb972a057c0e844876c07dd` was
  published from an isolated fresh origin-based worktree, with exactly
  the four approved artifacts and no local implementation ancestors.
  Remote publication was verified before this source work. Local
  integration `07b18496bd9a598a699c9a5d2e7c8cc4e273db99` preserved all
  implementation commits and historical task evidence; its tasks
  conflict was resolved to the complete published artifact.
- The latest prior council APPROVE at `77ab5450`, artifact
  `3cf70ea2-29b9-47b5-9998-e9d925e84c99`, remains revision-qualified.
  It does not approve this new presentation implementation. User
  confirmation of published PR checks/manual results likewise does
  not certify the new local source head. No manual acceptance
  workspace or original demo was scanned, cleaned, or modified.
- The shared doctor resolver supplies explicit-format precedence and
  nonempty `NO_COLOR` defaults. Human uses the existing status glyphs
  and shared prose rendering; explicit text has no aggregate heading.
  Early human errors are stderr-owned, readable JSON errors remain
  one stdout document, and failed output fallback never adds green.
- Presentation, raw-intent, independent JSON-wire, unknown-count,
  grammar, service-failure, metadata-failure, actual/repeat cleanup,
  preview-snapshot, doctor-resolution and real-main race checks passed:
  80 top-level plus 234 nested PASS records, zero skips. Log:
  `/tmp/opencode/section12-presentation-race-verified.log`.
- Focused built-binary E2E checks passed: 2 top-level plus 3 nested
  PASS records, including real broken stdout pipes in human/text/JSON
  after actual orphan removal. All fixtures are isolated. Log:
  `/tmp/opencode/section12-actual-binary.log`. It also records actual
  default/human/text/JSON no-op output samples with schema version 1.
- Build/test-provider build, lint and vet passed; final lint has zero
  issues. Logs: `/tmp/opencode/section12-build-lint-vet.log` and
  `/tmp/opencode/section12-lint-vet-verified.log`. Integration passed
  26 tests, zero failures, log `/tmp/opencode/section12-integration.log`.
- Strict OpenSpec and diff checks passed. Man source and roff were
  updated; groff rendered without diagnostics. Pandoc remains absent,
  so no regenerated-man claim is made. Evidence/man/changelog and
  AGENTS guidance were updated. README assessment found its existing
  command overview/link still accurate; no new flag was added.
- These affected/shared presentation checks replace no gates and do
  not claim a fresh full-module, CUE, Gaze, or native-platform run.
  The prior raw Gaze FAIL and other verification remain pinned to
  their recorded revisions. Task 12.7 remains open for parent-run
  council before manual acceptance. Implementation is local only;
  implementation push still requires separate confirmation.

### Section 12 council iteration 1 test fix (2026-12-07)

Council at `e1790af0` returned REQUEST CHANGES for one HIGH test
regression, artifact
`.uf/artifacts/dispatch/21cf4852-117a-4af4-a55a-47a569336f6c.json`.
Production human early-error behavior matches FR-029; the legacy-HOME
isolation test still expected its combined stdout/stderr buffer to
be empty and inherited the caller's `NO_COLOR`. Before the fix, the
exact test failed with empty `NO_COLOR` and passed when nonempty.

- The isolation regression now independently checks default, explicit
  human, and explicit text under empty/nonempty `NO_COLOR`. Human's
  exact red heading/workspace diagnostic and text's exact empty
  capture are asserted, not broadly relaxed. Raw causes, absence of
  legacy warnings, distinct fixture HOME/XDG paths, restoration after
  every subtest, and the original home/state snapshot remain checked.
  No production code, format behavior, or helper routing changed.
- Both outer environment reproductions passed under the race detector:
  one top-level plus six nested cases each. Logs:
  `/tmp/opencode/section12-council1-isolation-empty.log` and
  `/tmp/opencode/section12-council1-isolation-nonempty.log`.
  Targeted human/isolation/real-main races passed 12 top-level plus
  59 nested cases, log
  `/tmp/opencode/section12-council1-targeted-race.log`.
- Full `make test-unit` passed with `NO_COLOR` explicitly empty in
  both the command and runtime wrapper: 1,241 top-level plus 1,027
  nested PASS records total 2,268 passes; two existing case-equivalence
  cases skipped on case-sensitive tmpfs. Command environment:
  `NO_COLOR= TMPDIR=/tmp/opencode GOTMPDIR=/tmp/opencode`, with
  `GOFLAGS="'-exec=env NO_COLOR= TMPDIR=/dev/shm GOTMPDIR=/dev/shm' -count=1"`.
  Build scratch remained executable `/tmp/opencode`, separate from
  runtime fixtures. No timeout, exclusion, or gate changed. Log:
  `/tmp/opencode/section12-council1-full-unit-human.log`.
- `make lint vet`, strict OpenSpec, and diff checks passed. Lint had
  zero issues, log `/tmp/opencode/section12-council1-lint-vet.log`.
  No binary rebuild/E2E rerun was needed for this test-only change;
  full-unit real-main tests executed. The last raw Gaze FAIL and all
  native/CUE/man limitations remain revision-qualified, not new pass
  claims. Task 12.7 stays unchecked for parent-run council after the
  fix; no implementation push or GitHub mutation occurred.

### Section 12 final council and README correction (2026-12-07)

Council iteration 2 reviewed
`6a667624c5cba33e1eb04ff4393879a161259a4c` with six successful runs,
zero blocking findings, and one LOW README format-list advisory.
Artifact:
`.uf/artifacts/dispatch/7ba52772-3ad1-4fa0-97b9-3c0d3ec79dd1.json`.
Its payload verdict is APPROVE WITH ADVISORIES; the parent reports the
canonical decision as ESCALATED. Neither the artifact nor that decision
is rewritten or described as an unqualified approval.

- The independently verified README row now lists human/text/JSON
  and links the existing format/default/safety details, including
  doctor's nonempty `NO_COLOR` precedence. Only that README row and
  this task bookkeeping changed. The LOW item is addressed by this
  docs-only commit, not retroactively removed from council findings.
- The resulting local head is source-code-equivalent to reviewed
  `6a667624`; no fresh council run is claimed at the docs-only SHA.
  Task 12.7 records the completed checks, guidance and actual council
  review. It does not complete native, quality, or publication gates.
- Strict OpenSpec and diff checks passed. No code/unit rerun was
  needed for this documentation-only correction. The full human-default
  unit/race evidence above remains 2,268 passes and two existing skips,
  pinned to the reviewed code. Raw Gaze FAIL, CUE/man limitations and
  broader native obligations remain unchanged; no new pass is claimed.
- User-reported Linux arm64/tmpfs manual checks and populated scan
  dry-run snapshots passed and remain revision-qualified. Published
  PR CI/human-maintainer acknowledgment applies only to its published
  revision, not new native certification of the local docs-only head.
  No manual workspace, original demo, user-untracked artifact or
  secret was copied or modified by this documentation correction.
- Implementation remains unpublished. Any push needs separate
  confirmation; no push or GitHub mutation occurred.

## Archive-readiness reconciliation (2026-12-15)

This checkpoint supersedes earlier unpublished/pending summaries
only where the later evidence below applies. Historical test results,
failures, limitations, and review verdicts remain revision-qualified.

### Task 5.4: native Intel macOS remains unavailable

- Implementation merged through
  <https://github.com/complytime/complyctl/pull/1009> on 2026-12-09.
  Its final head was `9a788fa407a718d57453f77d9052f4821775a5f3`;
  the merge commit is `de96afddad012b22cdc76acc18556c0d600887bb`.
- The PR records native Linux amd64 passes on tmpfs, Btrfs, ext4,
  and XFS at `c8a8e527`, Linux arm64/tmpfs passes, and native macOS
  arm64/APFS passes with separate captured-errno follow-up evidence
  for `ce2b2004`. These are recorded historical results, not fresh
  runtime verification of the current branch.
- The PR explicitly retains the missing native macOS amd64/APFS
  run. Task 5.4 MUST remain unchecked. Use
  `docs/EVIDENCE_NATIVE_TESTING.md` on an available native Intel Mac
  and retain revision-qualified runtime results before completing it.
  The runbook's Linux rows still say "Remaining"; use the later PR
  record above when reconciling that historical status, not as a
  claim that the missing Intel Mac run occurred.

#### User disposition: accept unavailable Intel macOS coverage

On 2026-12-15 the user requested closeout rather than waiting for
unavailable Intel Mac hardware. The user accepts the residual risk
based on existing coverage and the absence of a reported Intel-specific
failure. Any newly discovered Intel macOS defect should follow the
normal bug-reporting process; no new hardware request, speculative bug,
or continuing test-run assignment is requested.

Record this as accepted but unverified coverage, not a passing native
test result. Task 5.4's checkbox remains an honest record of the
unperformed verification required by FR-010; this disposition does not
change that requirement or certify the platform. As with the Fedora 43
closeout, eventual archival may retain an explicitly accepted incomplete
historical task and its archived-task audit finding.

This disposition concerns missing Intel macOS evidence only. It does not
resolve task 11.13's independently confirmed walkthrough defect or claim
that a known problem is merely a hypothetical future bug.

### Task 11.12: completed with recorded limitations

- Existing section-11 evidence records documentation updates,
  README/AGENTS impact assessment, build/unit/lint/vet/E2E/integration,
  API and offline evidence checks, strict validation, and explicit
  unavailable-tool and failing-Gaze limitations.
- The later merged PR additionally records live cross-repository
  results (19 passed), schema regressions (7 passed), and exported
  JSON/YAML schema checks (2 passed). Its final-head CRAP CI check
  succeeded; that does not turn earlier local Gaze failures green.
- `docs/EVIDENCE.md` documents publication metadata, legacy retention,
  integrity limits, removal order, and metadata-only failures.
  The source and shipped man page remain present. Historical
  unavailable-pandoc results are not regeneration passes.
- Task 11.12 is now checked because it requires performing checks
  and honestly recording unavailable verification, not declaring
  native certification or every historical gate green. Current
  strict OpenSpec validation passes. No runtime suite was rerun
  for this task-record reconciliation.

### Task 11.13: publication occurred, review closure remains open

- The merged PR reports a six-reviewer council approval with zero
  findings for the captured-errno candidate. Publication therefore
  supersedes earlier statements that implementation is unpublished.
  This is reported historical review evidence, not a fresh council
  run or proof of the separate pre-push authorization exchange.
- A later automated review requested changes at the final PR head:
  <https://github.com/complytime/complyctl/pull/1009#issuecomment-7558094742>.
  Its HIGH finding identifies the E2E walkthrough deleting reports
  without their publication manifests. The current
  `tests/e2e/README.md` cleanup instructions still delete
  `.complytime/scan` without handling those manifests.
- Task 11.13 remains unchecked: resolve that finding in its approved
  documentation scope, reconcile the remaining review findings,
  and retain the required review/authorization evidence before
  archive. Merging does not establish that every requested change
  was resolved.
- The PR's final linter check failed; a maintainer recorded that the
  CI failure also occurs on main:
  <https://github.com/complytime/complyctl/pull/1009#issuecomment-7560515778>.
  This is a recorded inherited-failure disposition, not an all-CI-pass
  claim and not a disposition of the independent walkthrough defect.
- Tasks 8.6, 9.4, and 10.9 remain complete on their own existing
  evidence. No native task, gate, workflow marker, or protected
  setting changed during this reconciliation.

## Archival disposition (2026-12-15)

The user explicitly requested archival of the implemented and tested
change without waiting for further administrative closeout. Archive
with tasks 5.4 and 11.13 still unchecked as historical evidence, not
as continuing implementation assignments for this change.

The Intel macOS coverage gap is accepted but unverified. The walkthrough
review finding remains a known documentation follow-up, not a resolved
defect or a newly discovered Intel macOS failure. Its existing PR review
reference above retains the issue and remediation context.

Archival does not certify unrun tests, resolve external review threads,
or change quality gates. The archived-task completeness audit will
continue to identify these two incomplete historical tasks. No new
issue, remote mutation, hardware request, or source change is authorized
or performed as part of this archival disposition.
