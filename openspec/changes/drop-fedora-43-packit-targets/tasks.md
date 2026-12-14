# Tasks

## 1. Retire Fedora 43

- [x] 1.1 Remove Fedora 43 from all six Packit jobs; verify exact
  baseline-minus-Fedora-43 YAML equality, retained matrices, YAML
  lint, and Packit offline validation.
- [x] 1.2 Align current matrix prose in Testing Farm docs and
  AGENTS, add a changelog entry, and verify historical evidence
  and test obligations remain unchanged; assess README impact.

## 2. Integration Validation

- [x] 2.1 Run local CI build, unit, E2E, and integration targets,
  plus offline filesystem-runner regressions; record exit results
  and any unavailable external prerequisites.
- [ ] 2.2 Run strict OpenSpec validation and `git diff --check`,
  then obtain review-council approval before ready-for-review.

## Workflow follow-up

- Create a draft PR and confirm retained Packit/Testing Farm jobs.
- Preserve native evidence and maintainer verification requirements.

## Validation Results

- YAML lint and `packit validate --offline`: passed.
- Parsed-YAML comparison against base
  `404f1057d0e748907530d34031358b483cde98a0`: passed. All six
  jobs differ only by Fedora 43 removal; unchanged baseline is
  rejected as a negative control. Retained Fedora/CentOS matrices,
  branch lists, EPEL repositories, selectors, and settings match.
- Historical native evidence text and both TMT plans are unchanged.
  AGENTS differs only in the current target list, not obligations.
  README needs no change: runtime behavior and usage are unchanged.
- `make test-unit`, `make test-e2e`, `make test-integration`, and
  `make test-filesystem-runner`: passed. E2E and integration targets
  also built complyctl and the test provider.
- Strict OpenSpec validation and `git diff --check`: passed.
- Review-council approval remains pending before ready-for-review.
  The user requested a draft PR, matching the providers change.
  No current-head native Testing Farm execution is claimed.
