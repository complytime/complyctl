# Tasks

## 1. Correct the digest regression fixture

- [x] 1.1 Replace the SHA-384 mock fixture with real OCI manifest
  content hashed using SHA-384 and a local policy source; verify
  `TestSync_SHA384Digest` asserts a fresh copy, persisted
  digest/version, and resolvable copied bytes.
- [x] 1.2 Add the different-digest failure case; verify the expected
  version-not-found error leaves no installed policy store or
  persisted policy entry.
- [x] 1.3 Assess documentation impact and record the result:
  add a concise CHANGELOG entry if appropriate; README and AGENTS
  need no changes unless implementation changes structure or usage.
  Verify the final diff contains no unrelated changes.

## 2. Integration validation and submission

- [x] 2.1 Run the focused SHA-384 regressions and cache suite with
  the race detector against the pinned ORAS dependency; verify all
  tests pass and preserve their output as validation evidence.
- [x] 2.2 In an isolated temporary checkout, reproduce the original
  failure with ORAS 2.7.1, then apply the fixture correction and
  verify the focused regressions and cache suite pass. Confirm the
  fix branch retains its original go.mod, go.sum, and vendor files.
- [x] 2.3 Derive required local checks from .github/workflows,
  run them including make test-unit, and classify any failures
  against main before claiming CI parity.
- [x] 2.4 Run /uf.review-council on the full branch diff and resolve
  all REQUEST CHANGES; verify final approval with no subsequent
  code edits.
- [x] 2.5 Create signed-off Conventional Commit(s) with the actual
  Assisted-by trailer, push the fix branch, and open a PR against
  main using .github/pull_request_template.md. Verify its validated
  title, related link to PR #1019, and accurate validation summary.

## Workflow follow-up

- Inspect the new PR's remote RPM builds and smoke checks.
- Merge the fixture fix before updating PR #1019; rerun the
  dependency PR's checks to obtain ORAS 2.7.1 RPM evidence.

## Validation evidence

- ORAS 2.7.0: focused SHA-384 tests and the serial cache suite
  pass with `-race -count=1`.
- ORAS 2.7.1: the original test fails with the reported digest
  mismatch; the corrected cache suite passes with `-race -count=1`.
  The full `make test-unit` suite also passes in the isolated
  ORAS 2.7.1 checkout. The fix branch retains its original dependency
  and vendor files.
- Local CI commands pass: `make test-unit`, `make test-e2e`,
  `make test-integration`, `buf lint`, and
  `make test-post-create-registration`. `make lint`,
  `make api-compatibility-analysis`, `make test-cross-repo-evidence`,
  tracked-file YAML lint, and pre-commit checks also pass.
- `make api-compatibility` cannot complete its fixture regression
  suite because the machine's global commit hook rejects the
  fixtures' commit subjects. A clean `main` worktree fails
  identically; no hook or gate configuration was changed.
- Broad YAML lint fails only on pre-existing ignored scan reports.
  Tracked YAML and the new change metadata pass; a clean `main`
  worktree also passes YAML lint.
- One unchanged context-deadline cache test failed during concurrent
  validation. The serial cache rerun and full unit suite pass; the
  focused unchanged test also passes ten runs on clean `main`.
- The explicit pre-push hook-stage run fails its fixed 30-second
  unit-test hook. Clean `main` reproduces the timeouts and the
  context-deadline failure, confirming these failures predate this
  change. Normal pre-commit checks pass; no hook was bypassed.
- Container acceptance, live cross-repository, native filesystem,
  and remote RPM evidence remain distinct from these local checks.
- Council round 1: all nine discovered reviewers returned APPROVE.
  No blocking findings remain. Documentation clarifies the observed
  historical RPM target count and the actual fixture construction;
  optional code suggestions remain non-blocking. No code changed
  after the final approval.
- Fix PR: https://github.com/complytime/complyctl/pull/1026
