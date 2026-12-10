# Tasks

## 1. Preserve resolved definition ownership

- [ ] 1.1 Before source edits, verify that reviewed spec artifacts
  are committed and pushed on the feature branch; record the commit.
- [ ] 1.2 Retain root/imported Policy metadata and each plan's owner
  in `internal/policy/`; test split-layer and bundle resolution with
  different selector, document, requirement, and plan IDs.
- [ ] 1.3 Add ownership context tests for imported plans, distinct
  catalogs, duplicate owner identities, and missing catalog metadata;
  verify existing duplicate-ID and catalog fallback tests still pass.
- [ ] 1.4 Update the explicit resolved-tree projection for semantic
  plan ownership; test owner changes, deterministic equivalent trees,
  unchanged-tree reuse, and existing generation upgrade behavior.

## 2. Bind and serialize definition references

- [ ] 2.1 Add the typed definition context and canonical document
  mapping assembly; test reuse, missing mappings, authored aliases,
  unknown URLs, empty versions, and conflicting document identities.
- [ ] 2.2 Thread ownership into scan/evaluator assembly without
  changing provider requests; verify control/catalog joins and
  declaring-Policy plan joins through parsed JSON and YAML logs.
- [ ] 2.3 Preserve explicit plan IDs and unique requirement fallback;
  test two plans from different Policies sharing one requirement
  and omission of the ambiguous optional plan mapping.
- [ ] 2.4 Reject missing ownership and unknown returned entries before
  writing the affected report; verify contextual errors and no invalid
  report publication, while retaining unrelated inventory fallbacks.
- [ ] 2.5 Guard new definition/evidence reference collisions before
  merge; test refusal without token renaming or evidence redirection
  and preserve existing unrelated merge-collision behavior.
- [ ] 2.6 Update `docs/EVIDENCE.md` and `CHANGELOG.md` for corrected
  joins and compatibility; verify examples use real document
  ownership and do not claim URL repair. Record the impact on
  `AGENTS.md` and `README.md` without unrelated edits.

## 3. Verify scan and consumer integration

- [ ] 3.1 Exercise equivalent bundle and split-layer fixtures through
  scan reporting in JSON and YAML; assert every definition reference
  joins once and every entry exists in its owning source document.
- [ ] 3.2 Protect shared formatter and cleanup readers with corrected
  logs; run output/cleanup regressions and verify evidence bytes,
  tokens, source fields, historical files, report filenames, target
  names, and configured routing selectors remain unchanged.
- [ ] 3.3 Run `make test-unit`, `make test-e2e`, and
  `make test-integration` from `.github/workflows/ci_local.yml`;
  record results without changing gates or weakening fixtures.
- [ ] 3.4 Run `make build`, `make lint`, `make vet`,
  `make api-compatibility`, and `make crapload-check`; record results
  and investigate failures without changing baselines or thresholds.
- [ ] 3.5 Run `make test-cross-repo-evidence`, the existing live
  `make test-cross-repo` with unchanged providers when prerequisites
  are available, and `make test-schema-validation-regression`; use
  `make test-schema-validation` against generated JSON/YAML logs.
  Record prerequisite blockers rather than claiming unrun checks.
- [ ] 3.6 Validate this change with
  `openspec validate correct-evallog-definition-references --strict`;
  verify diff whitespace and that all changed source behavior maps
  to the approved requirements before marking implementation complete.

## Workflow follow-up

- Obtain review-council approval before implementation PR submission,
  as repository policy requires; resolve requested changes and keep
  the approved candidate unchanged through submission.
- Archive only after implementation and required verification/review
  are complete. Keep Jira scope tied to GRCAUTO-673 and leave the
  completed GRCAUTO-287 closed.
