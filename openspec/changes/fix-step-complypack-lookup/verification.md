# Implementation Verification

## Planning prerequisite

The maintainer replaced the commit/push prerequisite in `AGENTS.md`
and directed implementation to resume using local planning artifacts.
Task 1.1 and the design now reflect that direction. No commit or push
was performed.

## Behavior

- New parsed JSON/YAML output regressions failed before the fix:
  distinct plan IDs lost qualifiers, requirement sources could leak
  into plan-scoped steps, and shared plans lost their own sources.
- After the fix, `go test -race -mod=vendor ./internal/output
  -count=1` passed.
- `go test -race -mod=vendor ./cmd/complyctl/cli
  -run TestBuildEvaluators_ComplypackStepReferences -count=1` passed.
  This connects cache state, evaluator groups, ID resolution, and
  evaluator assembly without requirement aliases. It verifies both
  result orders and formats, unique/ambiguous fallback, absent
  complypack/digest, provider names/results/order/count, evidence,
  target names/isolation, selectors, filenames, and historical bytes.

## Documentation impact

- `docs/EVIDENCE.md`: documents source selection and bare fallback.
- `CHANGELOG.md`: records the user-visible qualification fix.
- `AGENTS.md`: the separately requested local-first workflow edit
  remains; no new structure, command, or convention needs documenting.
  Its Recent Changes index is intentionally unchanged; the behavior fix
  is documented in `CHANGELOG.md` and `docs/EVIDENCE.md`.
- `.opencode/commands/uf.agent-brief.md` section 7 still emits the
  superseded planning commit/push prerequisite. This `uf v0.17.0`
  scaffolded template needs an upstream unbound-force correction, not
  a local fork. Until that correction, the maintainer-amended
  `AGENTS.md` is authoritative; regeneration must preserve its
  local-first rule.
- `README.md`: no overview or invocation changes.
- `docs/man/complyctl.md` and `docs/man/complyctl.1`: no CLI flags,
  arguments, defaults, or configuration changes.

## Requirement mapping

- FR-001: `assessmentMatchID` selects the resolved plan, with no
  requirement retry; parsed output tests pin both-key/missing cases.
- FR-002: output and CLI tests preserve requirement-only lookup and
  existing unique/ambiguous resolution.
- FR-003: shared-requirement tests use different references in both
  result orders and formats.
- FR-004: `formatStepIdentity` is unchanged; parsed tests protect empty
  names/references and missing cache sources.
- FR-005: builder-to-report tests use actual persisted cache state
  and exact builder keys for parsed JSON/YAML steps.
  They assemble `resolvedMappings` directly; the unchanged scan
  call-site wiring remains covered by existing E2E execution rather
  than a new scan-entrypoint qualifier assertion.
- FR-006: integration assertions preserve unrelated fields and
  retained bytes; production changes only source lookup and GoDoc.
  Provider-request shape and generation reuse rely on existing E2E
  regressions, not newly added provider-request assertions.

## Verification environment

`/tmp/opencode` is not writable in this session. Temporary verification
logs use `/tmp/step-refs.4Co9x7` instead.

## Required checks

- PASS: `make build`, `make lint` (zero issues), `make vet`.
- PASS: `make test-unit`.
- PASS: `make test-e2e`, including generation-freshness regressions.
- PASS: `make test-integration`.
- PASS: `make test-schema-validation-regression` (eight scenarios).
- PASS: `make test-schema-validation
  SCAN_OUTPUT_DIR=/tmp/step-refs.4Co9x7/schema-fixtures`. Fresh reports
  produced by `Evaluator.Write` passed pinned Gemara v1.6.0 CUE
  validation in both JSON and YAML. The temporary generator was removed.
- PASS: `openspec validate fix-step-complypack-lookup --strict`.
- PASS: `git diff --check`.
- Initial targeted regression coverage: `resolveComplypackRef`,
  `toSerializable`, and `formatStepIdentity` each have 100% statement
  coverage in `/tmp/step-refs.4Co9x7/lookup-coverage.out`.
- PASS: supplemental `make api-compatibility-analysis` (protobuf and
  Go API comparison), against release `v1.2.0`, commit
  `f10c1426f3674bbcb967a8aad8ca529b32e21212`. This does not replace
  the failed aggregate check below.
- INHERITED ENVIRONMENT FAILURE: `make api-compatibility` exits 2
  before analysis. `tests/api_compat_helpers.sh` creates fixture
  commits with subjects `initial` and release tags, which the local
  Git template's commit linter rejects. Reproduced unchanged in a
  detached worktree at base commit `404f1057`; see `api.log` and
  `api-baseline.log`. No hook, gate, or test flag was disabled.
- PASS: uncached race-enabled output, evidence cleanup, and workspace
  coordination regressions (`go test -race -mod=vendor -count=1
  ./internal/output ./internal/evidencecleanup ./internal/workspacecoord`).
- Initial `make crapload-check` exits 2. Its unit prerequisite passes,
  but baseline comparison reports 119 regressions, including
  `resolveComplypackRef` CRAP 1 -> 3 from the required identity
  selection. The changed helper remains below the new-function
  threshold of 30; that does not waive its existing-function gate.
  `toSerializable` and `formatStepIdentity` score 5 and 3.
  No gate, threshold, baseline, or comparison flag was changed.
- Detached-base `make crapload-check` at `404f1057` also exits 2.
  Comparing exact diagnostic lines confirms 118 identical inherited
  findings and precisely one branch-only finding:
  `resolveComplypackRef` CRAP 1 -> 3. See `crapload.log`,
  `crapload-baseline.log`, `crapload-branch.json`, and
  `crapload-base.json` in the verification log directory.
  This initial branch-caused finding prompted the helper extraction
  below; it was not accepted as an exception.

## Focused helper follow-up

Identity selection now lives in pure `assessmentMatchID`, independent
of evaluator state or cache references. Serialization performs one exact
map lookup using that identity. The obsolete source-lookup wrapper was
removed; constructor and builder contracts remain unchanged.

- PASS after extraction: `make test-e2e`, `make test-integration`,
  `make lint`, `make vet`, and `make api-compatibility-analysis`.
  E2E/integration prerequisites rebuild the final implementation.
- PASS: parsed JSON/YAML step regressions under `-race -count=1`;
  `assessmentMatchID`, `toSerializable`, and `formatStepIdentity`
  each retain 100% statement coverage in
  `/tmp/step-refs.4Co9x7/lookup-coverage-final.out`.
- PASS: schema checks, strict OpenSpec validation, and diff whitespace.
- Final `make crapload-check` still exits 2, but its full unit
  prerequisite passes. Exact diagnostic-line comparison against the
  detached base confirms the same 118 inherited findings, with zero
  branch-only findings and zero base-only findings. The initial
  branch-caused finding is absent. See `crapload-final.log`,
  `crapload-final.json`, and `crapload-baseline.log`.
- Gaze reports unchanged `toSerializable` and `formatStepIdentity`
  scores of 5 and 3. Its `new_functions` output reports
  `assessmentMatchID` with complexity 3, 100% line coverage, CRAP 3,
  and status `new`, below the new-function threshold of 30.
  The quality reporter does not map the new tests; that is separate
  from CRAP scoring. The package-local diagnostic is retained in
  `gaze-output-final.json`/`gaze-output-final.log`; its five baseline
  regressions concern unchanged output functions.
- Final `make api-compatibility` repeats the inherited Git-template
  fixture-commit failure (`api-final.log`); the separately rerun
  protobuf/Go analysis passes (`api-analysis-final.log`).
- Task 2.3's execution, coverage recording, and failure investigation
  are complete. Neither aggregate check is claimed green. Remaining
  inherited checks require resolution before treating all gates as
  satisfied; no hook, gate, baseline, threshold, or flag was changed.
- Implementation finished without a commit, push, PR, or archive.
  Subsequent PR preparation is separate from that implementation run.
  Review council and
  outstanding inherited verification remain follow-up prerequisites
  for submission/finalization.
- The baseline still lists removed `resolveComplypackRef`; prune it
  only through a separately authorized baseline refresh, not by
  changing this branch's gates.
