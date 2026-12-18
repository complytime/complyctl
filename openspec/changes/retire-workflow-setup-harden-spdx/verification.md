# Verification

The initial sections retain historical implementation evidence.
They do not certify the PR-feedback repair described in the final
section, which requires a fresh council review before publication.

## Retirement

- Starting revision: `72b66acb14adcb40a34415bead7315eb891b98d4`.
- Branch: `opsx/retire-workflow-setup-harden-spdx`.
- Source history: introduced in #321; retirement suggested in #375.
- No active usage instructions or callers were found. AGENTS'
  generic workflow-setup directory description was removed during
  the documentation-impact pass. Retained script-name references
  describe retirement in this change and the changelog.
- The maintainer removed the script's `.gitleaks.toml` allowlist
  entry before implementation and requested inclusion in commit one.
  No agent-authored scanner configuration changes were made.
- README needs no change: complyctl runtime and installation are
  unaffected. AGENTS' script-directory description and the new SPDX
  test command are updated with the documentation changes.

## Initial SPDX regression evidence

- Before implementation, four selected test methods produced five
  failures against the original script: outside paths were accepted,
  missing files were created, decode errors reached repair handling,
  and unsupported extensions did not cleanly skip.
- The complete candidate suite passes: 32 tests, no skips.
  It includes leaf/ancestor symlink substitution, write-time
  substitution, hard links, FIFOs, changed content/inodes, decode
  failures, short writes, write/flush/truncate/close failures,
  read-only compliant files, modes, CRLF bodies, and repeat runs.
- Existing real-hook compatibility: 85 tests pass, no skips, using
  actual pinned hooks in disposable normal Git repositories.
- Council reproduced a test-fixture portability defect by setting
  TMPDIR to a symlink: the empty-source repair assertion failed.
  Canonicalizing the fixture's sandbox path fixes that defect; all
  32 cases now pass with both normal and symlinked TMPDIR paths.
  This emulates macOS temp-path aliases on Linux, not native macOS
  certification. The production confinement boundary is unchanged.
- The final suite uses pytest, as required by the Python convention
  pack, reusing the paired hook suite's existing test prerequisite.
  No convention waiver or runtime dependency was introduced.
  Negative-path assertions require handled per-file diagnostics,
  reject tracebacks, and check operation-specific failure causes.
- README requires no change; developer-hook scope is documented in
  `docs/STYLE_GUIDE.md`. Hook configuration remains byte-identical.

## Initial local validation

Versions: Python 3.14.10, Ruff 0.15.22, pytest 9.0.2,
pre-commit 4.7.0, Go 1.26.11 (distro `-X:nodwarf5` build suffix),
markdownlint-cli2 0.24.2 / markdownlint 0.42.2.

The preferred `/tmp/opencode` location was not writable. Evidence
and fixture files instead use the unique external directory
`/tmp/complyctl-spdx-validation.TJNe3M`.

| Check | Result |
| --- | --- |
| `make test-spdx` | PASS, 32 tests |
| `make test-pre-commit-scope` | PASS, 85 tests |
| Ruff, shared CI B/B904 rules | PASS |
| Ruff, additional B/E/F/I/UP checks, 99 columns | PASS |
| Ruff format check, 99 columns | PASS |
| `make lint` | PASS, golangci-lint reports 0 issues |
| Markdown, style guide and change artifacts | PASS |
| Markdown, AGENTS and changelog | Six pre-existing findings |
| YAML, change metadata | PASS |
| Gitleaks, changed Python files | PASS |
| Gitleaks, entire checkout | Five pre-existing findings |
| All-files hooks, pre-commit stage, disposable clone | PASS |
| All-files hooks, pre-push stage, disposable clone | Existing Go-hook failures |

CI applicability derives from `.github/workflows/ci_checks.yml`,
`.github/workflows/ci_local.yml`, `.mega-linter.yml`, and the pinned
org-infra reusable CI workflow at
`8f347ba1aa2c7e9eb3b70e69c1709ddb456cd64a`. Its fallback Ruff
configuration selects B, ignores B904, and uses a 99-column limit
with Python 3.9 syntax targeting. Local checks replicate those rules
and also apply stricter lint/format checks without changing config.
Go runtime tests, provider API checks, and container integration are
not selected by this developer-script diff. No CI flags or gates
were changed by the agent.

Real-hook invocation:

```bash
TMPDIR=/tmp/complyctl-spdx-validation.TJNe3M \
PYTHONDONTWRITEBYTECODE=1 \
PYTEST_ADDOPTS='--basetemp=/tmp/complyctl-spdx-validation.TJNe3M/pytest -o cache_dir=/tmp/complyctl-spdx-validation.TJNe3M/pytest-cache' \
make test-pre-commit-scope
```

### Baseline findings

Markdown baseline was reproduced from the exact `main` versions
of AGENTS and CHANGELOG in a disposable directory with the same
Markdown configuration and tool version:

- AGENTS' existing CI table has one MD060 alignment finding.
- CHANGELOG has five existing MD024 duplicate headings.
- The candidate has the same six findings, shifted only by added
  documentation lines. No configuration or unrelated text was changed
  to suppress them.

The full-checkout Gitleaks run reports generic-api-key findings at
`internal/evidencecleanup/naming_test.go:35,57`,
`internal/evidencecleanup/discovery_test.go:21`, and
`tests/cross-repo/cross_repo_integration_test.sh:189,203`.
All three files are byte-identical to `main`; changed Python files
individually pass. Reports are redacted and retained outside the
checkout; no detected values are copied into this document.

The explicit pre-push aggregate additionally exercised YAML, gofmt,
and the unchanged legacy Go hook. Formatting and YAML checks pass.
The Go hook runs `go test -tags=unit -timeout 30s -short -v` for all
packages per filename batch; the all-files run encounters package
timeouts and the cache test
`TestLocalPolicySourceCopyPolicy_ContextDeadlineLeavesDestinationEmpty`.
The identical hook also fails on that cache test in an isolated
clone of `main`. The single baseline invocation does not reproduce
the high-fanout package timeouts. All Go inputs and hook settings
remain byte-identical; no timeouts or other gates were changed.

## Initial Gaze quality baseline

Gaze v2.3.0 completed CRAP, quality, classification, and document
analysis. The Go-only report covers 878 functions, with average
complexity 4.26, line coverage 73.4%, and CRAP 7.45. Its CRAP gate
comparison fails against the unchanged July 2026 baseline.
Quality/classification/document commands succeed. No Go source,
module, or vendored input changes on this branch; these metrics
are pre-existing and cannot assess the Python fix.

## Initial council review

The first review identified required corrections to canonicalize
temporary fixture paths, add changelog spec references, strengthen
negative-path assertions, and follow the pytest convention. These
are fixed. The missing automated execution path is explicitly tracked
as a separate maintainer-owned CI follow-up in `tasks.md`; no CI
configuration was changed. Guidance explains canonical absolute paths,
hard-link recovery, and header/body line endings. The AGENTS tree
lists the new regression file.

All nine discovered reviewers returned APPROVE on the full 14-path
branch diff at reviewed head `b70f4b0f`, after one fix iteration:

| Reviewer | Final verdict |
| --- | --- |
| divisor-adversary | APPROVE |
| divisor-architect | APPROVE |
| divisor-guard | APPROVE |
| divisor-testing | APPROVE |
| divisor-sre | APPROVE |
| divisor-curator | APPROVE |
| divisor-envoy | APPROVE |
| divisor-herald | APPROVE |
| divisor-scribe | APPROVE |

No standard reviewer role was absent. There are no remaining
REQUEST CHANGES. After final approval, only this verification record
and the council task checkbox changed; production code, tests,
Makefile, other documentation, and gates remained untouched.

Non-blocking observations retained for later work include raw
filename display, diagnostic wording, extra parameterized test
cases, and pytest cache/bytecode hygiene. The documented local runs
use external temp/cache directories and disable bytecode; a plain
developer pytest invocation can still create local cache files,
as with the paired existing suite. Unsupported extensions are
skipped without content access even outside the checkout; no
outside content is read or written. POSIX fail-closed behavior is
documented and tested. No additional code changes were made for
these accepted observations. CI wiring remains the explicit
maintainer-owned follow-up in `tasks.md`.

## Initial commit and publication checkpoint

The initial submission retained two focused commits relative to
`72b66acb14adcb40a34415bead7315eb891b98d4`:

1. `chore: retire legacy workflow setup script` (`5f82383b`).
2. `fix: confine SPDX hook file access` (reviewed at `b70f4b0f`,
   then amended only for the final council bookkeeping above).

Both commit messages pass the installed commit-message hook and
include Signed-off-by and Assisted-by trailers. Final source/test
approval precedes publication; no source or test edits are allowed
between that approval and PR submission.
SonarCloud alert closure requires remote reanalysis and is not
established by local test results.

## PR #1032 shebang-preservation repair

The reviewed PR head `398837a7ab57dcab576bd78601a8a96f0dc2f250`
did not contain the fix previously referenced in the PR discussion.
This repair recovers the production change and 40 regression cases
from local commit `bc184779a0fa8cce090134e5d2b1153327a68a45`
without importing its historical validation or approval claims.
Eight additional cases execute source fixtures through their actual
shebangs before and after repair. They use the current interpreter
directly, so the automated suite does not require `env -S`.

The fix uses `io.StringIO` with `newline=""` to recognize LF, CRLF,
and CR without translating their bytes or treating form feeds,
vertical tabs, and Unicode separators as line boundaries.
It addresses existing FR-003 preservation requirements without
changing confinement, dependencies, hook settings, or CI gates.

All 48 added cases failed against the reviewed production script.
With the fix, all 80 SPDX cases pass without skips. The 40 recovered
cases cover eight separators, four newline variants, exact bytes,
modes, repeat runs, and the physical three-line compliance window.
The eight executable cases verify successful execution and output
before and after repair in addition to bytes and executable mode.

An independent executable reproduction uses the review's exact
`#!/usr/bin/env -S python3 -X "foo\x0cbar"` payload and its
vertical-tab variant. Both execute successfully before repair.
The reviewed implementation breaks both with exit 125 and
`env: no terminating quote in -S string`, then incorrectly reports
compliance on repeat. The fixed implementation preserves bytes,
exit 0, and `ok` output; repeat checks correctly exit 0.

Current validation evidence is retained externally under
`/tmp/opencode/pr-1032-validation.D97DPs`.

| Check | Current result |
| --- | --- |
| Added regression cases before fix | 48 failed as expected |
| `make test-spdx` | PASS, 80 tests |
| `make test-pre-commit-scope` | PASS, 85 tests |
| Ruff, pinned shared-CI configuration | PASS |
| Ruff B/E/F/I/UP and format, 99 columns | PASS |
| `make lint` | PASS, 0 issues |
| Strict OpenSpec validation | PASS |
| Change metadata YAML | PASS |
| Markdown, style guide and change artifacts | PASS |
| Markdown, AGENTS and changelog | Six pre-existing findings |
| Gitleaks, each changed Python file | PASS |
| Gitleaks, entire checkout | Five pre-existing findings |
| All-files pre-commit-stage hooks | PASS in disposable checkout |
| All-files pre-push-stage hooks | Pre-existing Go-hook failures |

Commands derive from the same checked-in and pinned shared
workflows identified above. The shared Ruff configuration was
fetched again at the pinned revision and run without alteration.
Versions remain Python 3.14.10, Ruff 0.15.22, pytest 9.0.2,
Go 1.26.11 with the distro build suffix, and markdownlint-cli2
0.24.2 / markdownlint 0.42.2.

The pre-push run uses one permitted CPU to limit pre-commit batch
fan-out, without changing any hook flags, timeouts, or configuration.
Whitespace, EOF, YAML, file-size, and gofmt checks pass. The Go hook
fails on `TestSyncPolicy_ContextCancellationPreservesExistingCacheAndState`
and a 30-second CLI-package timeout. Running that same hook with
the same environment and affinity on `origin/main` at `adb852de`
reproduces both failures. These are pre-existing, not bypassed or
reported as passing. The baseline also reproduces the same six
Markdown and five full-checkout Gitleaks findings.

The changelog records the repaired preservation behavior.
README and AGENTS need no further changes: this follow-up changes
no runtime behavior, structure, prerequisites, or build commands.
Per author triage, automatic CI execution of `make test-spdx`
remains the separate maintainer-owned follow-up in `tasks.md`;
no workflow edit or new tracking issue is included.

Initial or unpublished earlier approvals do not certify this
repair. Its fresh council completion is recorded below.

### Fresh council preparation

The current full Gaze run covers 880 unchanged Go functions with
average CRAP 7.45 and line coverage 73.5%. Its July-baseline
comparison fails; quality, classification, and document scans
complete. These numbers describe the repair's Go tree, not the
older initial snapshot above, and do not assess Python behavior.
No baseline or quality gate was edited.

Other sessions switched branches in the shared checkout during
the first Gaze pass, so Gaze repeated analysis on a quiescent tree.
Focused tests reran in detached source snapshot `bd5cd64f`,
passing 80 SPDX and 85 real-hook cases. Source and tests are
byte-identical to the second-round reviewed head `cf5f8dc7`.
The first council round identified an outdated proposal reference
to the now-archived hook-scope change. The reference now points
to `openspec/specs/project-hook-scope/spec.md`; no requirement or
implementation behavior changed. The corrected documentation
received the second full-branch council round recorded below.

### Fresh council completion

All nine discovered reviewers returned APPROVE on the full
14-path branch diff at
`cf5f8dc751f9e8a84d976e747b5c85be11ef1eea`: adversary, architect,
guard, testing, sre, curator, envoy, herald, and scribe.
The second round resolved the sole first-round change request;
no REQUEST CHANGES remain. Optional observations were not folded
into this focused repair.

Only this completion record, its evidence-locator clarification,
and task 4.3's checkbox changed after final approval. No source,
test, Makefile, dependency, or gate change followed that approval.
