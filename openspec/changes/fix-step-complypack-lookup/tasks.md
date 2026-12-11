# Tasks

## 1. Correct source lookup and preserve compatibility

- [x] 1.1 Before code edits, verify local planning artifacts are
  available on this feature branch. Per maintainer direction and the
  updated `AGENTS.md`, no planning commit or push is required.
- [x] 1.2 Select the resolved plan ID for step-source lookup, otherwise
  the requirement ID; update match-key GoDoc without changing the
  constructor or builder contract. Parsed JSON/YAML tests MUST cover
  distinct IDs, both keys present, a missing/empty plan reference with
  a populated requirement key, equal IDs, and empty step names.
- [x] 1.3 Add shared-requirement tests with two explicit plans and
  different complypack references; verify exact serialized strings
  in both formats and both result orders, without overwritten sources.
- [x] 1.4 Protect requirement-scoped compatibility, unique plan
  fallback, ambiguous plans with only plan-keyed references, and
  absent complypack/digest cases. Assert unchanged bare names and
  unchanged assessment identities rather than only successful writes.
- [x] 1.5 Update `docs/EVIDENCE.md` and `CHANGELOG.md` with corrected
  key precedence and missing-reference behavior. Verify examples do
  not claim renamed provider checks, invented sources, or URL repair;
  record `AGENTS.md`, `README.md`, and man-page impact.

## 2. Verify builder-to-report integration

- [x] 2.1 Connect actual cache state and evaluator groups through
  `buildReqToComplypackRef`, assessment-ID resolution, and evaluator
  assembly to parsed JSON/YAML logs. Verify plan-keyed digests reach
  steps without adding requirement aliases, and assert provider
  names, counts/results, evidence, target names, routing selectors,
  filenames, and historical fixture bytes remain unchanged.
- [x] 2.2 Run `make test-unit`, `make test-e2e`, and
  `make test-integration` from `.github/workflows/ci_local.yml`;
  record results and preserve existing generation/output regressions.
- [x] 2.3 Run `make build`, `make lint`, `make vet`,
  `make api-compatibility`, and `make crapload-check`. Record coverage
  for changed behavior; investigate branch-caused failures without
  changing gates, flags, baselines, or thresholds. Keep confirmed
  inherited Gaze comparison issues explicitly separate.
- [x] 2.4 Run existing output/cleanup regressions and supported schema
  checks against generated JSON/YAML fixtures when available; record
  any missing prerequisites. Validate this change with
  `openspec validate fix-step-complypack-lookup --strict`, verify
  `git diff --check`, and map the final diff to FR-001 through FR-006.

## Workflow follow-up

- Obtain `/uf.review-council` approval before PR submission; resolve
  requested changes and keep the approved source unchanged through
  submission. Do not amend or extend PR #1015 for this host-only fix.
- Archive only after implementation and required verification/review
  are complete. Provider step naming remains a separate follow-up.
