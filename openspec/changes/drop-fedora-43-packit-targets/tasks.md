# Tasks

## 1. Retire Fedora 43

- [ ] 1.1 Remove Fedora 43 from all six Packit jobs; verify exact
  baseline-minus-Fedora-43 YAML equality, retained matrices, YAML
  lint, and Packit offline validation.
- [ ] 1.2 Align current matrix prose in Testing Farm docs and
  AGENTS, add a changelog entry, and verify historical evidence
  and test obligations remain unchanged; assess README impact.

## 2. Integration Validation

- [ ] 2.1 Run local CI build, unit, E2E, and integration targets,
  plus offline filesystem-runner regressions; record exit results
  and any unavailable external prerequisites.
- [ ] 2.2 Run strict OpenSpec validation and `git diff --check`,
  then obtain review-council approval before ready-for-review.

## Workflow follow-up

- Create a draft PR and confirm retained Packit/Testing Farm jobs.
- Preserve native evidence and maintainer verification requirements.
