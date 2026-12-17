# Tasks

## 1. Retire the legacy workflow bootstrap

- [x] 1.1 Delete `scripts/setup-github-workflows.py`; verify it is
  absent and no executable replacement remains.
- [x] 1.2 Remove obsolete active usage guidance if found; verify a
  repository reference search classifies each retained historical,
  planning, or protected-config reference.
- [x] 1.3 Add the retirement changelog entry and assess README and
  AGENTS impact; verify the entry names org-infra as the replacement
  direction without claiming an unverified equivalent command.
- [x] 1.4 Validate the retirement diff and planning artifacts; create
  the first signed-off, AI-attributed commit with the agreed subject,
  verifying commit lint and the commit's file list.

## 2. Harden SPDX access and error handling

- [x] 2.1 Add isolated regression tests for FR-001 through FR-004;
  demonstrate failures against the original script without touching
  real repository sources or outside sentinel files.
- [x] 2.2 Implement script-root confinement, metadata-path rejection,
  safe descriptor traversal, and regular/single-link validation;
  verify traversal, absolute-path, symlink substitution, hard-link,
  directory, and FIFO regression cases.
- [x] 2.3 Separate failures from empty content and report actual
  repair outcomes; verify mocked read/write errors, invalid UTF-8,
  missing paths, mixed batches, and absence of false success messages.
- [x] 2.4 Preserve compliant bytes, body, shebangs, modes, supported
  extensions, and direct-call vendor behavior; verify positive cases,
  repeat runs, unsupported-file skipping, and existing scope tests.
- [x] 2.5 Add `make test-spdx`, contributor safety/usage guidance,
  changelog entry, and applicable AGENTS build-command updates;
  verify the documented commands and assess README impact.
- [x] 2.6 Run Ruff lint and format checks on changed Python, relevant
  Markdown checks, `make test-spdx`, and real-hook scope regressions
  using external temp directories; retain exact results and versions.
- [x] 2.7 Verify CI parity using checked-in and pinned shared workflow
  commands applicable to the diff; record unavailable mandatory gates
  as blockers without changing gates or silently skipping checks.
- [x] 2.8 Create the second signed-off, AI-attributed commit with the
  agreed subject; verify commit lint, file list, and exactly two
  focused commits for the initial submission relative to the
  starting main revision.

## 3. Initial integration review

- [x] 3.1 Run strict OpenSpec validation and `git diff --check`;
  verify the final diff leaves hook/CI configurations and historical
  records unchanged, with only maintainer-authored scanner cleanup.
- [x] 3.2 Run `/uf.review-council`, resolve all REQUEST CHANGES,
  rerun affected validation, and retain final approval before PR
  submission with no subsequent code changes.

## 4. PR #1032 shebang-preservation feedback

- [x] 4.1 Recover the physical-line fix from `bc184779`, add
  exact-byte, mode, repeat-run, physical-line-count, and executable
  regressions, and demonstrate failure before and success after.
- [x] 4.2 Run focused lint/format, strict spec validation, the
  real-hook scope suite, and applicable aggregate checks; retain
  current-head results separately from historical evidence.
- [ ] 4.3 Commit the focused repair, run a new full-branch council,
  and resolve all REQUEST CHANGES before publication. Keep source
  and tests unchanged after final approval.

## Workflow follow-up

- Submit both commits in one PR only with authorized remote actions;
  follow the repository PR template and title validator.
- Confirm remote Sonar reanalysis resolves all eight matching alerts;
  local test success alone does not establish alert closure.
- Add CI execution of `make test-spdx` in a separate maintainer-owned
  change; this PR deliberately leaves CI configuration unchanged.
- Preserve the maintainer-authored `.gitleaks.toml` cleanup in the
  retirement commit; do not make additional scanner gate edits.
- Archive this change after implementation and review requirements
  are satisfied, when requested.
