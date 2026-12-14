# Runtime Control Exclusion Implementation Plan

> **For agentic workers:** Use `executing-plans` or
> `subagent-driven-development` to implement task by task.
> Track the checkboxes in `tasks.md`.

**Goal:** Exclude named controls from provider execution and
record eligible exclusions as Not Run.

**Architecture:** Extend the inclusion branch's shared
selector with an explicit mode. Carry excluded IDs alongside
the selected configurations into reporting, without passing
excluded requirements to providers. Construct exclusion
records from resolved catalog definitions, not provider
results.

**Tech Stack:** Go 1.26.11, Cobra, Gemara, CUE, testify.

**Spec:** `specs/scan-control-exclusion/spec.md` and
`design.md` in this change.

## Global constraints

- Build on `feat/adds-control-scan-filter` commits replayed
  onto `main`; reconcile changes made since this plan.
- No source policy mutation, OCI artifact rebuild, workspace
  fields, new `generate` flags, environment precedence, shell
  completion, provider protocol change, or schema change.
- Reuse the inclusion pipeline's scope freshness, locking,
  provider compatibility checks, and zero-plan failure.
  GRCAUTO-301 and GRCAUTO-302 own their broader guarantees.
- No Not Run report for a control with no requirements.
  Never invent requirement IDs or provider evidence.
- The pinned schema is `github.com/gemaraproj/gemara@v1.6.0`.
  Never weaken schema or other quality gates.
- Keep unfiltered control scope unchanged. Reject ambiguous
  ownership and apply coordination safety in both modes.
  No direct commits to `main`.

## Review focus

- Empty values and simultaneous flags fail before access.
- Imported controls and duplicate IDs resolve deterministically.
- A known exclusion with no requirements remains valid input.
- A stale or overbroad provider response cannot add excluded
  results or affect exit status.
- Definition ownership, missing applicability, and provider
  evidence collisions fail closed rather than invent data.

## File map

- `internal/policy/selection.go` and `selection_test.go`:
  mode-aware selection and effective scope.
- `cmd/complyctl/cli/scan.go`, `scan_control.go`, and
  `scan_control_test.go`: flag handling, routing, and target
  report integration.
- `internal/output/evaluator.go`, `definitions.go`, and
  their tests: definition-bound Not Run records and encoding.
- `tests/e2e/scan_control_test.go` and
  `tests/cross-repo/control_filter_test.sh`: observable CLI
  and provider-engine coverage.
- `tests/schema-validation/validate_test.sh`: pinned CUE
  regression coverage for Not Run records in both formats.
- `docs/QUICK_START.md`, `docs/man/complyctl.md`,
  `docs/man/complyctl.1`, `README.md`, `CHANGELOG.md`, and
  `AGENTS.md`: affected user and contributor guidance.

## Task 1: Shared selection and flag handling

**Interfaces:**

- Add `policy.ControlSelectionMode` with
  `policy.IncludeControls` and `policy.ExcludeControls`.
- Change `policy.ResolveControlSelection` to accept
  `(graph *DependencyGraph, requested []string,
  mode ControlSelectionMode) (ControlSelection, error)`.
- Retain `ControlSelection.ControlIDs`, `Configs`, and
  `ScopeDigest()` for the effective selection; add
  `ExcludedControlIDs []string` and
  `ExcludedRequirementIDs []string` for reporting.

1. Add failing tests in `selection_test.go` using the
   inclusion branch's `selectionTestGraph()`: excluding
   `AC-1` retains `plan-1` and `plan-2`; excluding
   `AC-1,AC-2` leaves no configs; excluding `AC-3` retains
   all configs and records `AC-3`. Assert sorted,
   deduplicated IDs, imports, whitespace, exact case,
   empty items, available-ID errors, graph immutability, and
   equivalent effective scope digests across modes.
2. Run `go test ./internal/policy -run
   TestResolveControlSelection -count=1`; expect failure.
3. Implement the mode-aware selector and update inclusion
   call sites. Preserve every plan and its evaluator and
   parameters. Reject ambiguous requirement ownership if it
   prevents proving that an excluded requirement is absent.
4. Run the same command; expect PASS.
5. Add failing command tests for repeated exclusions,
   `--exclude-control=`, both conflict orders including
   empty values, visible help, and no flags. Conflicts MUST
   precede workspace and provider access.
6. Run `go test ./cmd/complyctl/cli -run
   TestScanCommand -count=1`; expect failure.
7. Replace the hidden unsupported guard with an exclusion
   string-array flag and route its presence and values to the
   shared selector. Preserve conflict checking before hooks.
8. Run the same command; expect PASS.

## Task 2: Truthful Not Run records

**Interface:** Add
`func (e *Evaluator) AddExcludedControls(
graph *policy.DependencyGraph, controlIDs []string)`.
It uses the evaluator's existing sticky `Err()` convention.
The caller binds real excluded requirement owners before
calling it, alongside owners of provider results.

1. Add failing evaluator tests with two controls in different
   catalogs: one excluded control has two real requirements
   with applicability, and the other has none. Assert the
   former is `Not Run`, its real requirement mappings are
   bound to the correct catalog, both messages explain the
   exclusion, and each assessment has step `Not executed`,
   zero executed steps, no provider evidence, and no invented
   start timestamp. Assert the latter is omitted.
2. Test a passed in-scope result plus exclusion retains the
   passed aggregate. Test ambiguous owners, missing catalog
   applicability, and mapping-reference collisions refuse
   publication through `Err()`; no fake defaults.
3. Run `go test ./internal/output -run
   'Test.*Excluded' -count=1`; expect failure.
4. Implement `AddExcludedControls`, extending definition
   binding as needed to include excluded requirement owners
   before evaluator mutation. Use actual catalog applicability
   and requirement text; attach a plan mapping only when its
   real ownership is established. Keep the placeholder's
   serialized step name independent of executable provider
   steps. Preserve provider evidence collision checks.
5. Make an absent start timestamp omit cleanly in JSON and
   YAML serialization; do not fabricate execution timestamps.
   Verify no unrelated nonempty-result serialization changes.
6. Run the command from step 3 and `go test ./internal/output`;
   expect PASS.
7. Serialize both formats and validate each with
   `./tests/schema-validation/validate.sh <fixture-dir>`.
   Expect both files to pass the pinned schema. Include a
   `Not Run` assessment with `Not executed` and the exclusion
   message; never change the validator to obtain a pass.

## Task 3: Scan integration and execution proof

**Interfaces:** The CLI passes the Task 1 selection to the
existing generation and result-scoping path and passes
`ExcludedControlIDs` plus the resolved graph to Task 2.

1. Add failing CLI tests showing `AC-1` exclusion sends only
   `AC-2` configurations to Generate and only its evaluator
   to Scan. Assert extra returned `AC-1` results cannot affect
   reports, summary, or zero-assessed checks. Preserve
   provider operational errors.
2. Add tests for all plans excluded, unknown and empty IDs,
   no provider calls or new reports on error, a target with
   no in-scope results, and unchanged unfiltered behavior.
3. Run `go test ./cmd/complyctl/cli -run
   'Test.*(Control|Exclud)' -count=1`; expect failure.
4. Route exclusions through the shared scope, including the
   existing freshness and verified-provider checks. Bind
   excluded definitions for each reportable target before
   adding Not Run records. Keep skipped-target and
   zero-assessed decisions based on real in-scope results,
   not placeholders.
5. Run the command from step 3; expect PASS.
6. Extend `tests/e2e/scan_control_test.go` for JSON and YAML,
   one and multiple exclusions, no-requirement omission,
   unknown IDs, conflicting flags, and a full scan after a
   filtered scan. Assert actual report contents and exit
   codes, not just command output.
7. Extend `tests/cross-repo/control_filter_test.sh` to inspect
   actual engine selection for full, exclusion, and restored
   full scopes with independently observable checks. A report
   alone is not evidence that an excluded check did not run.
8. Run `make test-e2e` and the scoped provider harness with
   the verified provider builds; retain engine evidence and
   report unavailable dependencies without claiming success.

## Task 4: Documentation and CI parity

1. Add exclusion examples, mutual exclusion, Not Run
   reporting, no-requirement omission, no-plan errors, and
   verified-provider limitations to scan help, the quick
   start, the man source, README, and changelog. Regenerate
   the man page with `make man` when pandoc is available.
   Assess `AGENTS.md` for structural changes.
2. Run the applicable checks from `.github/workflows/`:
   `make test-unit`, `make test-e2e`, `make test-integration`,
   `make test-cross-repo-evidence`, `make api-compatibility`,
   `buf lint`, and the live `make test-cross-repo` and schema
   validation with their documented prerequisites. Also run
   `make lint`.
3. Run `make test-schema-validation-regression` and validate
   the retained JSON and YAML exclusion reports with
   `./tests/schema-validation/validate.sh <report-dir>`.
   Record missing tools, credentials, or provider builds as
   limitations; do not relax checks or claim unrun coverage.
4. Review the full diff and update the task checkboxes.
   Assess the documentation gate before marking complete.
