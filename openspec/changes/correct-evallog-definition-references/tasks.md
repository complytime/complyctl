# Tasks

## 1. Preserve resolved definition ownership

- [x] 1.1 Before source edits, verify that reviewed spec artifacts
  are committed and pushed on the feature branch; record the commit.
  Verified commit `46b4d0e0` pushed to
  `origin/opsx/correct-evallog-definition-references`.
- [x] 1.2 Retain root/imported Policy metadata and each plan's owner
  in `internal/policy/`; test split-layer and bundle resolution with
  different selector, document, requirement, and plan IDs.
- [x] 1.3 Add ownership context tests for imported plans, distinct
  catalogs, duplicate owner identities, and missing catalog metadata;
  verify existing duplicate-ID and catalog fallback tests still pass.
- [x] 1.4 Update the explicit resolved-tree projection for semantic
  plan ownership; test owner changes, deterministic equivalent trees,
  unchanged-tree reuse, and existing generation upgrade behavior.

## 2. Bind and serialize definition references

- [x] 2.1 Add the typed definition context and canonical document
  mapping assembly; test reuse, missing mappings, authored aliases,
  unknown URLs, empty versions, and conflicting document identities.
- [x] 2.2 Thread ownership into scan/evaluator assembly without
  changing provider requests; verify control/catalog joins and
  declaring-Policy plan joins through parsed JSON and YAML logs.
- [x] 2.3 Preserve explicit plan IDs and unique requirement fallback;
  test two plans from different Policies sharing one requirement
  and omission of the ambiguous optional plan mapping.
- [x] 2.4 Reject missing ownership and unknown returned entries before
  writing the affected report; verify contextual errors and no invalid
  report publication, while retaining unrelated inventory fallbacks.
- [x] 2.5 Guard new definition/evidence reference collisions before
  merge; test refusal without token renaming or evidence redirection
  and preserve existing unrelated merge-collision behavior.
- [x] 2.6 Update `docs/EVIDENCE.md` and `CHANGELOG.md` for corrected
  joins and compatibility; verify examples use real document
  ownership and do not claim URL repair. Record the impact on
  `AGENTS.md` and `README.md` without unrelated edits.
  Documentation assessment: `AGENTS.md` Recent Changes records ownership
  and evaluator API behavior; no command, convention, package-layout, or
  project-description change requires a `README.md` edit. Evidence,
  testing-environment, and man-page guidance are synchronized.

## 3. Verify scan and consumer integration

- [x] 3.1 Exercise equivalent bundle and split-layer fixtures through
  scan reporting in JSON and YAML; assert every definition reference
  joins once and every entry exists in its owning source document.
- [x] 3.2 Protect shared formatter and cleanup readers with corrected
  logs; run output/cleanup regressions and verify evidence bytes,
  tokens, source fields, historical files, report filenames, target
  names, and configured routing selectors remain unchanged.
- [x] 3.3 Run `make test-unit`, `make test-e2e`, and
  `make test-integration` from `.github/workflows/ci_local.yml`;
  record results without changing gates or weakening fixtures.
- [x] 3.4 Run `make build`, `make lint`, `make vet`,
  `make api-compatibility`, and `make crapload-check`; record results
  and investigate failures without changing baselines or thresholds.
- [x] 3.5 Run `make test-cross-repo-evidence`, the existing live
  `make test-cross-repo` with unchanged providers when prerequisites
  are available, and `make test-schema-validation-regression`; use
  `make test-schema-validation` against generated JSON/YAML logs.
  Record prerequisite blockers rather than claiming unrun checks.
- [x] 3.6 Validate this change with
  `openspec validate correct-evallog-definition-references --strict`;
  verify diff whitespace and that all changed source behavior maps
  to the approved requirements before marking implementation complete.

### Verification checkpoint

- Passed: focused ownership/binding/serialization/cleanup tests with
  `-race -count=1`; `make test-unit`; `make lint` (zero issues);
  `make vet`; `make test-cross-repo-evidence`;
  `make test-schema-validation-regression`; `make build`;
  `make test-e2e`; `make test-integration`;
  `openspec validate correct-evallog-definition-references --strict`;
  `git diff --check`.
- E2E fixtures now declare real `AC-1-req`/`AC-2-req` requirements
  and bind their plans to those entries. Existing workflow,
  freshness, and formatter assertions remain intact.
- API compatibility passed against release `v1.2.0`
  (`f10c1426f3674bbcb967a8aad8ca529b32e21212`) with the approved
  process-local isolation:
  `env GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 make api-compatibility`.
  The personal init template no longer injects its commit hook into
  disposable fixture repositories. Repository/global Git configuration
  and hooks were not edited.
- Actual CLI scans using equivalent local OCI split-layer and bundle
  fixtures produced four JSON/YAML logs. All four passed semantic
  ownership joins and `make test-schema-validation`. Retained logs:
  `/tmp/complyctl-definition-checks.Y07oiH/both-shapes/`.
- Initial CRAP causality comparison used detached `main` at `404f1057`.
  Before council corrections, main and the candidate reported
  36 Gaze regressions and
  the same four pre-existing new-function violations. Every new
  branch function has CRAP and available GazeCRAP below 30; the
  binding method's GazeCRAP improved from 50.472 to 14.184.
  Existing functions have no increased ordinary CRAP versus main.
  Local targeted quality analysis identified a receiver-tracing gap:
  the constructor-returned pointer was not mapped to the existing
  `controlOrder` assertions. A concrete evaluator value in the test
  preserves those checks and makes the mutation traceable.
  `AddTarget` now has 100% line and contract coverage, and its
  GazeCRAP fell from 42 to 6. Focused race tests, the full unit stage
  of `make crapload-check`, lint, and whitespace checks passed.
  The strict Make comparison still fails: main reports 118 entries
  and the branch 121. The added tests expose Gaze metrics that were
  absent on main and compared as zero by the Make script, even at
  full contract coverage. The stored ordinary CRAP for `AddTarget`
  is 3, whereas both main and the branch score 6 at 100% line
  coverage; more coverage cannot reduce that complexity floor.
  The command remains nonpassing; the user directed that the
  unrelated baseline issue be handled separately rather than block
  this change. Task 3.4 records execution and causality investigation,
  not a successful gate result. No baseline, threshold, quality
  configuration, or gate was changed. Latest diagnostics:
  `/tmp/complyctl-definition-checks.Y07oiH/coverage-fixed-crap.json`.
  Reports and logs are retained under
  `/tmp/complyctl-definition-checks.Y07oiH/`; the baseline worktree
  and temporary mock registry have been removed/stopped.
- Live `make test-cross-repo` remains unrun because
  `PROVIDERS_BIN_DIR` and `GITHUB_TOKEN` are unset. Do not infer
  live provider acceptance from offline or test-provider runs.
  Task 3.5's conditional live run was unavailable; its prerequisite
  blocker is recorded as requested by the task. Offline, schema
  regression, and four generated-log schema checks passed.
- Requirement trace: resolver ownership and deterministic projection
  cover FR-001/FR-002; canonical mappings and refusal tests cover
  FR-003/FR-004; imported shared-requirement tests cover FR-005;
  retained-byte/history/target/filename regressions cover FR-006;
  four scan/schema combinations and shared consumer tests cover
  FR-007.

## Workflow follow-up

- Obtain review-council approval before implementation PR submission,
  as repository policy requires; resolve requested changes and keep
  the approved candidate unchanged through submission.
- Archive only after implementation and required verification/review
  are complete. Keep Jira scope tied to GRCAUTO-673 and leave the
  completed GRCAUTO-287 closed.

### Council correction pass

- Corrected the cross-repo consumer and offline fixtures to distinguish
  repository identity from catalog/control ownership. All prior evidence
  byte/hash/path/history checks remain; 70 evidence cases and 13 host
  harness cases pass, including six new definition-owner refusals.
- Guarded actual evidence source tokens, including undeclared references,
  against newly synthesized definition IDs. Authored reference reuse keeps
  the existing collision semantics; matching titles do not prove URL identity.
- `NewEvaluator` is strict for nonempty results; historical fixture replay
  now explicitly uses `NewLegacyEvaluator`. `AddTarget` revalidates before
  mutation, records a sticky `Err()`, and report writers refuse errors before
  filesystem I/O or secondary formatting. Empty logs remain supported.
- Target-specific binding failures preserve healthy target reports and
  return joined contextual errors without rollback. Tests cover both target
  orders, healthy diagnostics, unbound/changed assessments, undeclared
  evidence collisions, sticky failures, and formatter refusal.
- Added exact synthesized version/title assertions and multi-catalog
  inventory-order coverage. Known version conflicts remain fail-closed,
  with both versions and remediation in the diagnostic.
- Required document identities are also checked against unreported known
  owners, preventing an authored catalog mapping from masking a same-ID
  declaring Policy. Rebinding accumulated results is refused and sticky.
  Provider-locator diagnostics strip credential/query/fragment material.
- Updated migration/collision guidance and `AGENTS.md`. `make man` ran with
  Pandoc 3.7.0.2; its new section was synchronized into the shipped man page
  while preserving the existing Pandoc 2.14 formatting outside this change.
- Fresh unit/race, E2E, integration, lint, vet, isolated API compatibility,
  schema regressions, pre-commit and ShellCheck with source following pass.
  Current-binary split/bundle JSON/YAML scans pass schema checks.
- Refreshed Gaze evidence has 17 new functions, all at 100% line coverage;
  maximum new-function CRAP is 14, with no new branch violations.
  BindDefinitions has 100% contract coverage. The inherited comparison
  remains nonpassing (35 regressions versus main's 36, and the same four
  pre-existing violations), as recorded for separate follow-up.
  Full council re-review follows on this frozen candidate.

### Final council correction

- Reproduced the late-batch/provider-only reference case with a failing
  regression, then fixed it by retaining the exact validated document-owner
  snapshot at bind time. Later batches require captured owner membership
  and equality; merged provider references cannot establish ownership.
- Added a successful multi-batch counterpart, direct owner-snapshot
  assertions, and joined binding/write-failure cause/order coverage.
  Clarified the synthesized-reference return contract in GoDoc.
- Fresh full unit/race, E2E, integration, lint, vet, isolated API,
  pre-commit, offline evidence, and current-binary four-combination
  scan/schema checks pass. All 17 new functions retain 100% line
  coverage, maximum CRAP 14, and no new branch violations. The
  unrelated stored-baseline comparison remains separately documented.

### PR #1015 guidance-identity review correction

- [x] Rebase onto locally synced `upstream/main` at `91c5fb53`,
  retaining upstream step-source qualification and adapting its tests
  to strict definition binding or explicit legacy fixture replay.
- [x] Reproduce review discussion `4890447242`: a resolved guidance
  catalog sharing the declaring Policy ID allowed an authored guidance
  mapping to redirect the published plan reference in JSON and YAML.
  The publication-refusal regression failed before the fix.
- [x] Include parsed guidance document metadata in the ambiguity
  inventory without making guidance an owner of requirements or plans.
  Collision regressions now refuse publication; distinct guidance
  still permits correct joins without synthesized guidance mappings.
  Unit coverage also checks nil parsed guidance and missing IDs.
- [x] Verify focused race tests with `-count=1`, full `make test-unit`,
  `make test-e2e`, `make test-integration`, `make lint`, `make vet`,
  isolated `make api-compatibility`, `make test-cross-repo-evidence`,
  `make test-schema-validation-regression`, strict OpenSpec validation,
  formatting, and diff whitespace. All passed.
  Logs: `/tmp/complyctl-review-1015.iCNvq2/`.
- Targeted Gaze analysis reports `NewDefinitionContext` at 100% line
  and contract coverage, with CRAP/GazeCRAP 10. Its baseline comparison
  remains nonpassing on six other functions, with no new violations;
  this does not resolve or waive the previously recorded baseline issue.
- Documentation assessment: `CHANGELOG.md` clarifies guidance
  ambiguity refusal. Existing ownership guidance remains accurate;
  no structural, command, convention, or description changes require
  further `AGENTS.md` or `README.md` edits.
- The separate nonblocking terminal-summary comment remains unchanged.
  No push, remote review reply, or review-thread resolution performed.
