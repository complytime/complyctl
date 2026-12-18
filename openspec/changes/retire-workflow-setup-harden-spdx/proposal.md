# Proposal

## Why

Eight SonarCloud alerts identify unsafe command and path handling in
two developer scripts. The workflow bootstrap script predates
org-infra and was already identified for retirement; the active SPDX
hook needs confined file access and fail-closed error handling.

## What Changes

- Retire `scripts/setup-github-workflows.py` and obsolete active
  documentation, without rewriting historical records.
- Restrict SPDX reads and writes to supported regular source files
  inside the checkout containing the hook.
- Reject escaping paths and symlinks; preserve valid header repairs
  and shebangs.
- Prevent read failures from becoming destructive empty-file writes.
- Add offline security regressions and retain real-hook verification.
- Deliver retirement and SPDX hardening as two commits in one PR.

## Capabilities

### New Capabilities

- `source-license-hook`: Confined SPDX header checks, repairs, and
  truthful failure reporting for developer source files.

### Modified Capabilities

None. The archived `fix-pre-commit-vendor-scope` change is merged
into `openspec/specs/project-hook-scope/spec.md`. This change MUST
preserve its stages, policy, exclusions, and real-hook regression
coverage.

## Impact

- Retirement: workflow setup script and any active documentation
  that instructs contributors to use it.
- Hardening: SPDX script, focused Python tests, Makefile test target,
  contributor guidance, and changelog entries.
- No agent-authored complyctl runtime, provider API, dependency,
  CI configuration, hook configuration, or quality-gate changes.
- The maintainer removed the legacy `.gitleaks.toml` script-path
  allowlist entry and requested its inclusion in the retirement
  commit. Preserve that human-authored cleanup without further edits.
- Planning artifacts accompany the retirement commit; hardening
  implementation and its validation accompany the second commit.
