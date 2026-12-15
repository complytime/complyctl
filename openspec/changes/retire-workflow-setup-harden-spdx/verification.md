# Verification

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

## SPDX regression evidence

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

## Local validation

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

## Gaze quality baseline

Gaze v2.3.0 completed CRAP, quality, classification, and document
analysis. The Go-only report covers 878 functions, with average
complexity 4.26, line coverage 73.4%, and CRAP 7.45. Its CRAP gate
comparison fails against the unchanged July 2026 baseline.
Quality/classification/document commands succeed. No Go source,
module, or vendored input changes on this branch; these metrics
are pre-existing and cannot assess the Python fix.

## Council review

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

## Commit and publication checkpoint

The branch retains exactly two focused commits relative to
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
