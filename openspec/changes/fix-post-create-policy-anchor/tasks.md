# Tasks

## 1. Reproduce and establish the offline harness

- [ ] 1.1 Verify reviewed spec artifacts are committed and pushed
  before any source edit. Record the spec commit and remote evidence.
- [ ] 1.2 Reproduce the defect against the shipped fixture. Copy
  `tests/cross-repo/testdata/complytime.yaml`, run the current
  `^targets:` logic for one bundle, and verify the new entry lands
  under `complypacks:` (not `policies:`).
- [ ] 1.3 Build the fixture corpus for the FR-005 matrix from the
  shipped config: shipped order, complypacks-before-policies,
  policies-last, `policies: []`, and key-absent-with-targets. Verify
  each fixture is a distinct file and its baseline shape is correct
  via grep/awk assertions (no YAML library required).

## 2. Policies-anchored insertion helper

- [ ] 2.1 Add `.devcontainer/scripts/register-bundle-policy.sh` with
  a POSIX-awk state machine anchoring on `^policies:`, in-block
  insertion, and an `END` flush. Verify FR-001 fixtures (shipped
  order, reordered, policies-last) place exactly one entry inside
  `policies:` and leave other sections byte-identical.
- [ ] 2.2 Handle section shapes: convert `policies: []` to a list and
  emit a valid `policies:` block when the key is absent (or fail
  clearly). Verify FR-002 fixtures produce no bare top-level
  sequence and a valid result or a clear non-zero error.
- [ ] 2.3 Document the supported config convention (column-0 keys,
  two-space list items) in the helper header and in the Private
  Bundles section of `docs/TESTING_ENVIRONMENT.md`. Verify the
  documented example matches the shipped fixture shape.

## 3. Idempotency and misfiled detection

- [ ] 3.1 Detect presence by the exact rendered `url` line with
  `grep -qxF`, not an unanchored substring. Verify a second run
  yields exactly one entry, and that registering `foo` inserts
  despite an existing `.../policies/foo-bar` entry (FR-003).
- [ ] 3.2 Classify where a matching line already lives. Verify an
  entry inside `policies:` is a no-op, and an entry misfiled under
  `complypacks:` produces a warning naming the line without
  duplicating it as a policy (FR-003).

## 4. Safe atomic rewrite

- [ ] 4.1 Replace the fixed `.tmp` path with a same-directory
  `mktemp`, a `trap` cleanup, and mode preservation before the
  atomic `mv`. Verify FR-004: an interrupted rewrite leaves the
  original unchanged with no stray temp file, and a successful
  rewrite retains the original file mode (assert with `stat`).

## 5. Wire, integrate, and document

- [ ] 5.1 Replace the inline awk in Step 4b of
  `.devcontainer/scripts/post-create.sh` with a call to the helper.
  Verify the step still prints its registration messages and the
  script passes `bash -n`.
- [ ] 5.2 Add `tests/post_create_registration_test.sh` that runs the
  helper against the fixture corpus and asserts the full FR-001
  through FR-004 matrix, plus the FR-005 negative control that the
  `^targets:` anchor reintroduction fails. Verify it exits zero on
  the fix and non-zero when the old anchor is restored.
- [ ] 5.3 Add a `make test-post-create-registration` target that runs
  the suite offline (no Docker, registry, or network) and verify it
  passes from a clean checkout.
- [ ] 5.3a Wire the offline suite into CI: add a step that runs
  `make test-post-create-registration` to
  `.github/workflows/ci_local.yml`. Verify the job needs no Go setup,
  Docker, registry, credentials, or network. If the job must gate
  releases, add it to the hard-coded `ci_checks` list in
  `.github/workflows/release.yml` and verify the release preflight
  accepts it.
- [ ] 5.4 Update `docs/TESTING_ENVIRONMENT.md` (test target and
  behavior), `AGENTS.md` Recent Changes, and `CHANGELOG.md`. Verify
  documented commands run as written and links resolve.

## Workflow follow-up

- Run `/uf.review-council` and resolve all REQUEST CHANGES before PR
  submission.
- Run the full offline suite and CI-parity checks, then open the PR.
- Archive the change after the project's review requirements are
  satisfied.
