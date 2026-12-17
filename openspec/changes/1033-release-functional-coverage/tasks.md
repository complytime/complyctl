# Tasks

## 1. Cleanup success and publication lifecycle commit

- [x] 1.1 Add confined supported-storage fixtures and binary JSON
  helpers; verify subprocess deadlines and temporary-path checks.
- [x] 1.2 Test eligible-group preview and execution; assert exact
  membership, retained counts, unchanged preview artifact bytes,
  all 11 JSON keys, totals, and explicit removed-path ordering.
- [x] 1.3 Test metadata-backed zero-evaluation expiration and legacy
  protection; verify report/manifest removal versus retention.
- [x] 1.4 Document these cases in `tests/e2e/README.md`, run their
  focused E2E tests, and commit the verified first group.

## 2. Cleanup refusal and recovery commit

- [x] 2.1 Test a missing bound report in preview and execution;
  assert nonzero status, actionable JSON, zero deletions, unchanged
  artifacts, and success after removing only the stale manifest.
- [x] 2.2 Test abandoned activity refusal in preview and execution;
  assert preserved artifacts and success after record recovery.
- [x] 2.3 Test SARIF and unsupported-filesystem refusal explicitly;
  assert diagnostic, exit status, and unchanged artifact snapshots.
  Retain supported success coverage; do not replace it with a skip.
- [x] 2.4 Document refusal fixture behavior, run focused E2E tests,
  and commit the verified second group.

## 3. Definition-reference binding and refusal commit

- [x] 3.1 Add binary scans whose selector, catalog, and declaring
  Policy identities differ; verify actual control, requirement,
  plan, and metadata reference joins in emitted EvaluationLogs.
- [x] 3.2 Add missing/ambiguous owner cases; assert nonzero exit,
  actionable diagnostics, and no affected report publication.
- [x] 3.3 Test mixed valid/refused targets; assert valid reports
  survive the overall failure. Verify default/opt-in behavior if
  a narrowly scoped test-provider fixture mode is needed.
- [x] 3.4 Document the cases, run focused E2E tests and affected
  provider tests if applicable, and commit the third group.

## 4. Duplicate-name target identity commit

- [x] 4.1 Scan two distinct IDs sharing a name; assert separate
  report files, correct target IDs/names, and no overwritten result.
- [x] 4.2 Scan one target by ID in a separate workspace; assert
  only that ID has results. Cover JSON and YAML serialization.
- [x] 4.3 Document these cases and assess CHANGELOG, README, and
  AGENTS impact; record why unchanged files need no update. Run
  focused E2E tests and commit the verified fourth group.

## 5. Final integration verification

- [x] 5.1 Run `make test-unit`, `make test-e2e`,
  `make test-integration`, `make api-compatibility`, `buf lint`,
  `make lint`, and `make vet` against the final candidate; retain
  failures without changing gates or claiming unavailable checks.
  Commands executed; combined API harness has the inherited local
  commit-hook failure detailed below, not a passing result.
- [x] 5.2 Run the final `/uf.review-council`; resolve REQUEST
  CHANGES and obtain approval before PR submission. Rerun affected
  tests and review if fixes change the approved candidate.
- [x] 5.3 Verify clean diffs, signed-off Conventional Commits,
  Assisted-by trailers, and no unintended runtime/CI changes.
  Report the final commit IDs and validation results; do not push
  until validation is complete and the user authorizes the push.

## Workflow follow-up

- Final council: all nine discovered Divisor reviewers APPROVE.
  Documentation requests were resolved and re-reviewed; no Go
  code changed after approval. Four signed-off implementation
  commits carry Assisted-by trailers. The user authorized push
  and one PR after validation on 2026-12-17.
- Final validation: full unit race/coverage passes with `TZ=UTC`,
  matching CI. Full E2E, full E2E with race, integration, standard
  lint, vet, Buf lint, pre-commit, publication-registration tests,
  YAML lint for new metadata, and strict OpenSpec validation pass.
  Full E2E race execution took 9.942s against its 120s timeout.
- Direct protobuf and Go API comparisons against v1.2.0 pass.
  Combined `make api-compatibility` is blocked by the inherited
  local commit-msg hook rejecting synthetic fixture commits;
  unchanged `main` at `adb852de` fails identically.
  No hook, quality gate, or regression test was bypassed.
- Additional E2E-tagged lint reports only the same three existing
  G306 findings in unchanged `tests/e2e/e2e_test.go` on both branch
  and baseline. New E2E files have no remaining lint findings.
- An initial non-UTC unit run hit a pre-existing time-location
  comparison failure, reproduced on `main`; the complete UTC run
  passes without changing tests.

- Documentation impact: `tests/e2e/README.md` documents all new
  tests and the opt-in standalone test-provider fixture.
  `CHANGELOG.md` records the tests-only release-assurance addition.
  Root `README.md` needs no update because user-visible behavior
  is unchanged. `AGENTS.md` needs no update:
  project structure, commands, and conventions remain unchanged.

- Local cleanup tests exercised tmpfs success, not an unsupported
  filesystem. The filesystem contract test asserts refusal when
  its actual temporary storage is unsupported; it never skips.

- Submit one PR that partially addresses #1033, without closing it.
- Leave age matrices, transitive grouping, partial-failure expansion,
  P1 features, and unrelated documentation for follow-up work.
- Archive after implementation and required review are complete.
