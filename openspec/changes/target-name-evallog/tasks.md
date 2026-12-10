# Tasks

## 1. Configuration model

- [x] 1.1 Add `Name string \`yaml:"name,omitempty"\`` to `TargetConfig` in
      `internal/complytime/config.go` and implement
      `EffectiveName() string` (returns `strings.TrimSpace(Name)` when
      non-empty, else `ID`). Verify `go build ./internal/complytime/...`.
- [x] 1.2 Add config unit tests in `internal/complytime/config_test.go`:
      name set trims and is preserved; `name` omitted, empty, whitespace-only,
      and YAML `null` all resolve to `ID`; duplicate names across targets are
      accepted (uniqueness remains on `ID`). Verify with
      `go test ./internal/complytime/ -run 'Target|EffectiveName'`.

## 2. Evaluator and EvaluationLog output

- [x] 2.1 Add a `targetName` field to `Evaluator` and change
      `NewEvaluator` in `internal/output/evaluator.go` to accept
      `targetName string` after `targetID`. In `GemaraLog()`, write
      `Target.Name` from `TargetName()`, which trims the raw name and
      falls back to `targetID` when empty/whitespace. Verify
      `go build ./internal/output/...`.
- [x] 2.2 Update every `NewEvaluator` call site for the new signature:
      34 in `internal/output/evaluator_test.go`, 8 in
      `cmd/complyctl/cli/cli_test.go`, 2 in `internal/output/oscal_test.go`,
      1 in `internal/output/evaluator_internal_test.go`, and the production
      call in `cmd/complyctl/cli/scan.go`. Add package-local test helpers where
      they reduce churn. Verify `go build ./... && go test ./internal/output/...
      ./cmd/complyctl/cli/...`.
- [x] 2.3 Add evaluator tests asserting: a distinct name reaches
      `GemaraLog().Target.Name`; an empty name falls back to the target ID;
      the EvaluationLog YAML **and** JSON (`--log-format json`) both serialize
      the name while `target.id` is unchanged. Verify
      `go test ./internal/output/ -run 'GemaraLog|TargetName'`.

## 3. Scan wiring

- [x] 3.1 In `buildEvaluators()` (`cmd/complyctl/cli/scan.go`), pass the raw
      `target.Name` into `NewEvaluator` while continuing to pass `target.ID`
      as the target ID; `Evaluator.TargetName()` resolves it once. Verify a
      scan test asserts the written EvaluationLog has `target.id == id` and
      `target.name == effective name`.
- [x] 3.2 Confirm and test that the provider boundary and target routing
      remain ID-only: assert the provider request carries only the target `id`
      and variables (no `name`), `provider.Target{TargetID: target.ID, ...}` is
      unchanged, positional target scoping still resolves by `ID`, and
      duplicate names do not affect selection. Verify with a struct-shape /
      compile-time guard (`provider.Target` has only `TargetID` and
      `Variables`) and `go test ./cmd/complyctl/cli/ -run 'Scan|Target'`.

## 4. Schema validation

- [x] 4.1 Add or extend a fixture under `tests/schema-validation/` with
      `target.name` distinct from `target.id` (keep an omitted-name fixture
      resolving to `id`). Verify the pinned `github.com/gemaraproj/gemara@v1.6.0`
      `#EvaluationLog` schema accepts the distinct name via
      `make test-schema-validation` (or the schema validation regression target).
      - Fixture added; execution is deferred to CI per 6.3 (`cue` unavailable
        in this environment).

## 5. Documentation

- [x] 5.1 Update the `targets` section of `docs/man/complyctl.md` to document
      optional `name` (defaults to `id`) and keep `docs/man/complyctl.1` in
      sync. `pandoc` is unavailable in this environment, so the `.1` was
      hand-synced to match; regenerate via `make man` in CI.
- [x] 5.2 Update the target examples/field tables in `docs/QUICK_START.md` and
      `README.md` to include optional `name`. Verify the examples match the
      implemented config behavior.
- [x] 5.3 Add a `CHANGELOG.md` entry under Unreleased/Added and an
      `AGENTS.md` "Recent Changes" entry describing optional `targets[].name`
      and the default-to-`ID` behavior. Verify both entries are present.

## 6. Integration verification

- [x] 6.1 Add or extend an integration/E2E scenario that scans a config with
      a distinct `name` and asserts both YAML and JSON EvaluationLogs carry the
      distinct name, while an omitted-name config yields `name == id`. Verify
      with `make test-integration` (and `make test-e2e` if the scenario is added
      there).
- [x] 6.2 Run `make lint`, `make vet`, and `make test-unit`; verify all pass
      with no signature-related build failures.
- [x] 6.3 Validate the distinct-name fixture against the pinned schema.
      Verified by `make test-schema-validation-regression` in passing
      cross-repo CI and a local run of
      `bash tests/schema-validation/validate_test.sh` (8/8 passed).

## Workflow follow-up

- Run `/uf.review-council` before PR submission per the project's behavioral rules.
- Archive the change after the project's review requirements are satisfied and
  verify the archived result.

<!-- spec-review: passed -->
<!-- code-review: passed -->
