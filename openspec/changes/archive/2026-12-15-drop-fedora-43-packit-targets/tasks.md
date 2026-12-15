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

## Archive-readiness reconciliation (2026-12-15)

- Implementation merged through
  <https://github.com/complytime/complyctl/pull/1016> on 2026-12-14.
  The final reviewed head was `9a2cbdfc0f1b71b412b71f3d55d62fc8e8447a9b`;
  both final approvals apply to that head.
- The final PR checks report successful RPM builds and smoke tests
  on Fedora 44/45/rawhide and CentOS Stream 9/10, plus successful
  filesystem checks on Fedora 44/45/rawhide. This completes the
  remote-check follow-up, not the broader cleanup native matrix.
- Strict OpenSpec validation passes with the current CLI and its
  supported `skip_specs` declaration. The current documentation-only
  branch also passes diff whitespace checks. These fresh checks
  do not replace the implementation's recorded local CI results.
- Task 2.2 remains unchecked only for missing council evidence.
  The PR body still says council approval is pending; two maintainer
  approvals and a merged PR do not establish that it occurred.
  The user explicitly accepted archival during this reconciliation:
  "We can safely close the Fedora 43 one." Archive with that
  incomplete historical task, without certifying a council run or
  retroactively satisfying the pre-submission review requirement.
  The CLI's archived-task completeness audit will flag this item;
  that warning is retained, not hidden by changing its checkbox.
- The draft-PR creation follow-up is historical and complete.
  No settings, native-evidence obligations, or gates were changed
  during this reconciliation.
