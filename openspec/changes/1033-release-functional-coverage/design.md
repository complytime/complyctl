# Design

## Context

See `proposal.md` for motivation. `tests/e2e/` already locates the
built host, installs a test provider, isolates XDG directories, and
serves OCI fixtures. Cleanup has service-level fixture examples in
`internal/evidencecleanup/publications_test.go`; the current binary
cleanup tests skip unsupported fixture storage.

## Goals / Non-Goals

**Goals:** independently assert observable binary behavior, with
explicit cleanup fixture safety and no new infrastructure.

**Non-Goals:** runtime fixes, API changes, a new CI job, complete
#1033 coverage, or certification of the native filesystem matrix.

## Decisions

- Add separate cleanup and scan test files under `tests/e2e/`.
  Reuse existing helpers instead of introducing another harness.
- Confine destructive fixtures to `t.TempDir()` beneath the
  effective temporary root. Require a managed `.complytime/`
  subtree before executing cleanup.
- Snapshot artifact paths and bytes, excluding coordination files
  legitimately maintained by the command. Preview and refusals
  MUST leave those artifacts unchanged.
- Exercise success fixtures on cleanup-supported storage. When
  the default temporary root is unsupported, use an isolated
  writable tmpfs temporary root where available. An unsupported
  fixture MUST assert binary refusal; it MUST NOT silently pass
  as successful deletion coverage. If no supported fixture is
  available, report a validation blocker rather than claim success.
- Assert all 11 JSON keys independently of service output structs.
  Compare explicit expected `removed_paths` order and filesystem
  outcomes. This verifies the binary's reported order; existing
  lower-level tests remain responsible for syscall ordering.
- Build publication and abandoned-activity fixtures with existing
  first-party APIs where practical. Recovery removes only the
  fixture-owned stale record after asserting its exact path.
- Seed isolated OCI inputs for missing/ambiguous definition owners.
  Reuse the provider's generated plan IDs. Add narrowly scoped
  test-provider behavior only if mixed valid/refused targets cannot
  be exercised using existing fixtures; defaults MUST not change.
- Run duplicate-name full scans and ID-selected scans in separate
  workspaces so report timestamp collisions cannot mask routing.
- Keep four implementation commits. Include each commit's task
  bookkeeping and relevant documentation with its tests. Perform
  full CI parity and one final council before PR submission.

## Risks / Trade-offs

- Unsupported storage can hide deletion coverage → require an
  executed supported success fixture and explicit refusal coverage.
- Root bypasses permission faults → do not use permission failures
  as the mechanism for these release-slice tests.
- Timing causes flakes → use far-past fixture timestamps, separate
  workspaces, and bounded subprocess contexts instead of sleeps.
- Provider fixture changes expand scope → prefer authored OCI
  data; test any necessary provider mode's default and opt-in paths.
- A regression reveals a runtime defect → report the defect before
  expanding this tests-only change; do not silently refactor.

## Migration Plan

No deployment or data migration is required. Existing release jobs
run the extended E2E suite without workflow changes.
