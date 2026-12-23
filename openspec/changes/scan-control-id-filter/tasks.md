# Control ID Filter Implementation Plan

**Goal:** Make `complyctl scan --include-control` scope execution and
reporting to selected Gemara controls.

**Architecture:** Resolve the selection once from the Policy graph and
use it to narrow generation and outputs. Reuse the provider RPCs and
track the active requirement scope with existing generation state.

**Tech Stack:** Go, Cobra, Gemara, existing provider RPCs and
cross-repository harness.

**Spec:** `specs/scan-control-id-filter/spec.md` and
`specs/policy-generation/spec.md` in this change.

## 1. Resolve the selection

- [x] 1.1 Add tests in `internal/policy/selection_test.go` for
  imported controls, whitespace, duplicates, exact case, empty items,
  unknown IDs, and a known catalog control with no plans. Verify two
  plans for the same selected requirement survive.
- [x] 1.2 Add `ResolveControlSelection` in
  `internal/policy/selection.go` to return selected controls and filter
  assessment configurations. Verify equivalent requests yield the
  same scope fingerprint. Run `go test ./internal/policy`.

## 2. Protect generation state

- [x] 2.1 Add tests in `internal/policy/generation_state_test.go` and
  `cmd/complyctl/cli/generation_upgrade_test.go` for legacy full state,
  full-to-filtered and filtered-to-full transitions, equivalent
  selections, differing scopes, and unrelated complypack digests.
- [x] 2.2 Record `requirement_scope` in
  `internal/policy/generation_state.go` and compare it during scan
  freshness checks in `cmd/complyctl/cli/scan.go`. Keep explicit
  `generate` full-scoped. Run `go test ./internal/policy
  ./cmd/complyctl/cli`.
- [x] 2.3 Add regression coverage for two Policies that share an
  evaluator, a Generate failure after the first write, cancellation
  while waiting for workspace access, and overlapping scan and
  generation operations.
- [x] 2.4 Coordinate artifact access across `scan.go`, `generate.go`,
  and the generation invalidation path in `get.go`. Reuse
  `InvalidateForEvaluator` before provider writes. Verify previous
  state cannot be reused after partial failure and retained evidence
  remains accessible. Run `go test -race ./cmd/complyctl/cli`.

## 3. Route filtered execution and verify providers

- [x] 3.1 Test that only selected configs and evaluators receive
  Generate and Scan requests, and that invalid selections,
  unverified providers, and no-plan selections cause no such calls.
- [x] 3.2 Wire flag presence and the selection into `scanPolicy` in
  `cmd/complyctl/cli/scan.go`. Check participating provider versions
  before mutating generation state; preserve existing unfiltered
  routing. Run `go test ./cmd/complyctl/cli`.
- [x] 3.3 Add a scoped-execution scenario under `tests/cross-repo/`
  using two independently observable engine checks per provider.
  After a full scan, run a filtered scan, a no-match scan, and a full
  scan again. Assert the actual engine selection or invocation as
  well as the EvaluationLog. Verify against pinned Ampel and OPA
  builds, record the tested versions, and track any failed cases in
  `complytime-providers` before admitting those builds.
  `control_filter_test.sh` passed in Podman using Ampel 1.4.2,
  Conftest 0.68.2, and a deterministic Snappy attestation. Verified
  providers: `0.3.0-dev.g7ff0a37` (Ampel) and `0.3.0-89-g6d934f8`
  (OPA).
- [x] 3.4 Fix or obtain an Ampel build whose zero-match generation
  cannot reuse an earlier selection. Enable Ampel and OPA builds in
  `cmd/complyctl/cli/scan_control.go` only after task 3.3 verifies
  their actual execution and no-match behavior.

## 4. Report scoped results

- [x] 4.1 Test mixed pass, `NotApplicable`, and missing results
  across targets; plan-ID resolution; extra provider results; and no
  reports when no selected results are returned.
- [x] 4.2 Filter assessments after ID resolution in `scan.go` and
  remove synthetic missing-control entries. For a filtered scan,
  skip reports for targets with no selected results and emit a
  diagnostic. Keep existing operational exit checks. Run
  `go test ./internal/output ./cmd/complyctl/cli`.
- [x] 4.3 Extend `tests/e2e/` to exercise the Cobra command and inspect
  JSON and YAML logs. Cover both flag forms, a scoped scan followed by
  a full scan, and a no-plans scan that writes no report and exits
  nonzero. Run `make test-e2e` and validate both log formats against
  the Gemara schema with `make test-schema-validation`.

## 5. Document and verify

- [x] 5.1 Update scan help, `docs/man/complyctl.md`,
  `docs/QUICK_START.md`, and `CHANGELOG.md` with examples, scope,
  supported providers, and exit behavior. Assess documentation
  impact on `README.md` and `AGENTS.md`.
- [x] 5.2 Run `make lint`, `make test-unit`, `make test-e2e`,
  `make test-integration`, and `make test-cross-repo-evidence`.
  Run live `make test-cross-repo` with the provider builds from
  task 3.3 and record engine evidence with provider version details.
  The offline scoped-engine harness does not require a token.
  The live Snappy collection run still needs `GITHUB_TOKEN`.
  Linux tmpfs unit/E2E/integration passed; live cross-repo passed
  19/19 with Ampel `0.3.0-dev.g7ff0a37`, OPA
  `0.3.0-89-g6d934f8`, Ampel engine 1.4.2, Conftest 0.68.2,
  and Snappy 0.2.6. All three exported logs passed CUE validation.
  Deferral (2026-12-23): that live run predates the final
  council-fix commits. Rerunning at the final head is explicitly
  deferred to a Linux host with the verified provider builds and
  a token (the verified builds are Linux-only and unavailable on
  the current macOS host). CI cross-repo checks pass at head.

## 6. Inclusion input revision

> Execution: implement inline, task by task, using the approved design.

**Goal:** Expose the finalized inclusion input and reject conflicting
exclusion input without implementing exclusion behavior.

**Architecture:** Parse and validate Cobra flag presence before
workspace access; pass included IDs to the existing selection pipeline.
The hidden exclusion flag is a temporary rejection guard.

**Tech Stack:** Go, Cobra, Gemara, existing scan pipeline.

**Spec:** `specs/scan-control-id-filter/spec.md` and `design.md`.

### Global constraints

- No `--control-id` or `-c` alias; no new filtering algorithm.
- Preserve the existing uncommitted selection and E2E changes.
- Exclusion behavior, environment precedence, and shell completion
  belong to separate work.
- Keep existing scoped reporting and full-policy behavior.

### Review focus

- Empty flag values: presence, not nonempty text, triggers conflict.
- Exclusion alone: fail before workspace or provider access.
- Invalid selection: list sorted available controls, including imports.
- Repeated, duplicate, or whitespace-padded IDs: preserve existing
  normalization and shared pipeline behavior.
- No flags: retain full-policy scan and generation behavior.

### 6.1 Cobra input and validation

**Files:** `cmd/complyctl/cli/scan.go`,
`cmd/complyctl/cli/scan_control.go`,
`cmd/complyctl/cli/scan_control_test.go`.

**Interfaces:** Keep `splitControlIDs([]string) []string`; existing
`scanOptions` supplies the inclusion values and flag-presence state to
`scanProtected`.

- [x] Add command tests for one and repeated comma-separated inclusion
  values, hidden exclusion, both flag orders, empty conflicting values,
  exclusion alone, no flags, and rejection of `--control-id` and `-c`.
  Assert conflict and unsupported errors occur without a workspace.
- [x] Run the new focused tests and confirm the old flag causes failure.
- [x] Register `--include-control` without a shorthand. Register a
  hidden string-array `--exclude-control` guard. Check `Changed` for
  both flags before validation or filesystem access; reject conflict
  and exclusion alone. Continue passing inclusion values to the current
  `policy.ResolveControlSelection` and retain the unfiltered path.
- [x] Run `go test -race -count=1 ./cmd/complyctl/cli` with a canonical
  temporary directory on macOS.

### 6.2 Diagnostics and end-to-end behavior

**Files:** `internal/policy/selection.go`,
`internal/policy/selection_test.go`, `tests/e2e/scan_control_test.go`,
`tests/cross-repo/control_filter_test.sh`.

**Interfaces:** Keep `policy.ResolveControlSelection(
graph *DependencyGraph, requested []string) (ControlSelection, error)`.

- [x] Update existing tests to expect `--include-control` diagnostics.
  Assert unknown IDs list available IDs in sorted order, and empty
  catalogs report `none`. Preserve the existing uncommitted tests.
- [x] Extend the E2E command tests for single and multiple inclusion
  IDs, unknown IDs, conflicting flags and full scan after a scoped scan.
  Verify results as well as exit statuses.
- [x] Run focused tests and confirm obsolete diagnostics or flags fail.
- [x] Update diagnostics and cross-repo harness to the new flag name
  without changing the selection or generation algorithms.
- [x] Run `go test -race -count=1 ./internal/policy`, the focused CLI
  tests, and the control-filter E2E test after rebuilding binaries.

### 6.3 Documentation and verification

**Files:** `CHANGELOG.md`, `docs/QUICK_START.md`,
`docs/man/complyctl.md`, `docs/man/complyctl.1` if regenerable.

- [x] Replace old flag and shorthand examples with `--include-control`;
  document the existing supported-provider and reporting behavior.
  Assess `README.md` and `AGENTS.md` impact.
- [x] Run `make lint`, `make test-unit`, `make test-e2e`,
  `make test-integration`, and `make test-cross-repo-evidence`; report
  any platform or dependency limitations rather than relaxing gates.
- [x] Verify the worktree retains the pre-existing edits and inspect
  the diff for stale flag names and unintended changes.
