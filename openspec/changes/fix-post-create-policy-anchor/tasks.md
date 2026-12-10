# Tasks

## 1. Reproduce and establish the offline harness

- [x] 1.1 Verify reviewed spec artifacts are committed and pushed
  before any source edit. Record the spec commit and remote evidence.
- [x] 1.2 Reproduce the defect against the shipped fixture. Copy
  `tests/cross-repo/testdata/complytime.yaml`, run the current
  `^targets:` logic for one bundle, and verify the new entry lands
  under `complypacks:` (not `policies:`).
- [x] 1.3 Build the fixture corpus for the FR-005 matrix from the
  shipped config: shipped order, complypacks-before-policies,
  policies-last, `policies: []`, and key-absent-with-targets. Verify
  each fixture is a distinct file under
  `tests/post_create_registration/testdata/` (or generated under
  `mktemp -d` per the `tests/cross-repo/` convention) and its
  baseline shape is correct via grep/awk assertions (no YAML
  library required). The idempotent, pre-misfiled, and substring
  cases are derived at run time per tasks 3.1-3.2.

## 2. Policies-anchored insertion helper

- [x] 2.1 Add `.devcontainer/scripts/register-bundle-policy.sh` with
  a POSIX-awk state machine anchoring on `^policies:`, in-block
  insertion, and an `END` flush. Verify FR-001 fixtures (shipped
  order, reordered, policies-last) place exactly one entry inside
  `policies:` and leave other sections byte-identical.
- [x] 2.2 Handle section shapes: convert `policies: []` to a list and
  emit a valid `policies:` block when the key is absent. Verify
  FR-002 fixtures produce no bare top-level sequence and a valid
  `policies:` block; the missing-key fixture must create the block,
  not fail.
- [x] 2.3 Document the supported config convention (column-0 keys,
  two-space list items) in the helper header and in the Private
  Bundles section of `docs/TESTING_ENVIRONMENT.md`. Verify the
  documented example matches the shipped fixture shape.

## 3. Idempotency and misfiled detection

- [x] 3.1 Detect presence by the exact rendered `url` line with
  `grep -qxF`, not an unanchored substring. Verify a second run
  yields exactly one entry, and that registering `foo` inserts
  despite an existing `.../policies/foo-bar` entry (FR-003).
- [x] 3.2 Classify where a matching line already lives. Verify an
  entry inside `policies:` is a no-op, and an entry misfiled under
  `complypacks:` produces a warning naming the line without
  duplicating it as a policy (FR-003). If self-heal is implemented,
  verify it removes the two-line `url` + `id` item and never leaves
  an orphaned `id:` line.

## 4. Safe atomic rewrite

- [x] 4.1 Replace the fixed `.tmp` path with a same-directory
  `mktemp`, a `trap` cleanup, and mode preservation before the
  atomic `mv`. Verify FR-004: drive the abort deterministically with
  a PATH-injected failing `mv` shim (the `tests/cross-repo/
  harness_test.sh` fault-bin pattern), assert the original is
  byte-identical via `cmp`, and assert no same-directory temp file
  remains. A successful rewrite retains the original file mode
  (assert with GNU `stat -c '%a'`).

## 5. Wire, integrate, and document

- [x] 5.1 Replace the entire Step 4b presence/insertion block in
  `.devcontainer/scripts/post-create.sh` (`grep -q` guard,
  `^targets:` branch, awk, `mv`, and printf fallback) with one call
  to the helper that captures its stdout token. Set
  `NEW_BUNDLES_ADDED=true` only on `inserted`, preserve the
  `Added`/`already present` messages and `BUNDLE_COUNT` increment,
  and wrap the call so an optional-step failure warns and continues
  instead of aborting under `set -e`. Verify no caller-side
  `grep -q ".../policies/${bundle_name}"` or `^targets:` branch
  remains, the registry-restart branch still fires on a new bundle,
  and the script passes `bash -n`.
- [x] 5.2 Add `tests/post_create_registration_test.sh` that copies
  each fixture into a `mktemp -d` with `trap` cleanup and runs the
  helper there (never against committed fixtures). Assert the full
  FR-001 through FR-004 matrix, including the two-line pre-misfiled
  check, plus the FR-005 negative control that the `^targets:`
  anchor reintroduction fails. Verify it exits zero on the fix and
  non-zero when the old anchor is restored.
- [x] 5.3 Add a `make test-post-create-registration` target that runs
  the suite offline (no Docker, registry, or network) and verify it
  passes from a clean checkout.
- [x] 5.3a Wire the offline suite into CI: add a step that runs
  `make test-post-create-registration` to
  `.github/workflows/ci_local.yml`. Verify the job needs no Go setup,
  Docker, registry, credentials, or network. If the job must gate
  releases, add it to the hard-coded `ci_checks` list in
  `.github/workflows/release.yml` and verify the release preflight
  accepts it.
- [x] 5.4 Update `docs/TESTING_ENVIRONMENT.md` (test target,
  behavior, and misfiled-entry remediation in Troubleshooting),
  `AGENTS.md` (Recent Changes, Build & Test Commands table, and
  Project Structure tree for the helper, suite, and make target),
  and `CHANGELOG.md`. Verify documented commands run as written and
  links resolve.

## Workflow follow-up

- Run `/uf.review-council` and resolve all REQUEST CHANGES before PR
  submission.
- Run the full offline suite and CI-parity checks, then open the PR.
- Archive the change after the project's review requirements are
  satisfied.
