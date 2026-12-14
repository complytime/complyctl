# Proposal

## Why

ORAS 2.7.1 exposes an invalid SHA-384 sync test fixture in PR #1019:
the mock labels SHA-256 manifest content with an unrelated SHA-384
digest. PR #1019's recorded GitHub Actions and six RPM build logs
show that failure, which prevents its dependent RPM smoke tests
from running. That observed count describes the PR's original
matrix, not the current Packit configuration.

## What Changes

- Replace the fabricated digest fixture with real SHA-384 manifest
  content and exercise the existing sync path offline.
- Assert successful copying, digest-based resolution, and persisted
  state instead of relying only on a recorded mock lookup string.
- Cover rejection of a different digest without installing content
  or publishing policy state.
- Validate against both the current dependency and ORAS 2.7.1.

## Capabilities

### New Capabilities

None. This change repairs test infrastructure only.

### Modified Capabilities

None. Existing runtime requirements remain unchanged.
The change sets `skip_specs: true` rather than inventing a runtime
requirement for a fixture correction.

## Impact

The intended implementation scope is
`internal/cache/sync_test.go`, with a test helper extracted only if
needed for clarity. Production behavior, provider APIs, dependency
versions, vendored files, CI workflows, and quality gates remain
unchanged. The fix branch targets `main`; PR #1019 retains ownership
of the ORAS dependency update.

Related PR: https://github.com/complytime/complyctl/pull/1019
