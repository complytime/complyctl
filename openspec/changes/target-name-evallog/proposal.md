# Proposal

## Why

`complyctl scan` records each target's configured `id` into both
`target.id` and `target.name` in the EvaluationLog
(`internal/output/evaluator.go:148-152`). For SOA scans the Jira ticket
key is the target `id`, while the CMDB ID is the human-meaningful name;
because the name is currently hard-wired to the ID, that human identity is
lost. Issue
[complytime/complyctl#1010](https://github.com/complytime/complyctl/issues/1010)
requests an optional `targets[].name` that is written to `target.name`,
defaulting to `id` when omitted. The change is additive and backward
compatible, so existing configs and outputs stay byte-identical.

## What Changes

- Add an optional `name` field to `targets[]` in the workspace config
  (`.complytime/complytime.yaml`), alongside the existing `id`,
  `policies`, and `variables` fields.
- Resolve an effective target name: use `targets[].name` when present and
  non-empty; otherwise fall back to `targets[].id`. Empty, whitespace-only,
  or `null` values are treated as omitted so `target.name` is never emitted
  empty.
- Thread the effective name through the scan pipeline into the evaluator
  and write it to `target.name` in the EvaluationLog for both YAML (default)
  and JSON (`--log-format json`) serialization.
- Preserve existing behavior when `name` is omitted: `target.name` equals
  `target.id`, matching current output.
- Keep target `id` as the sole routing, join, scoping, and filename key.
  Names are display metadata only: they MAY duplicate across targets and
  MUST NOT be used to select, scope, or name report files.
- Update workspace config, EvaluationLog, and quick-start/man documentation,
  and add tests for the override and fallback paths.
- No **BREAKING** changes: the config field is optional, the fallback keeps
  current output, and the provider gRPC boundary is untouched.

## Capabilities

### New Capabilities

- `target-identity`: The identity and labeling of configured scan
  targets, specifically the distinction between a stable target `id`
  (routing, join, and filename key; unique) and an optional human-readable
  `name` (display metadata; defaults to `id`; may duplicate), and how that
  identity is recorded in EvaluationLog output.

### Modified Capabilities

<!-- None: no existing openspec capability defines target config or
     EvaluationLog identity requirements, so this change introduces a new
     capability rather than modifying one. -->

## Impact

- `internal/complytime/config.go`: add optional `Name` to `TargetConfig`
  and an `EffectiveName()` resolver (trim, fall back to `ID`). `Validate()`
  requires no change: it already enforces only `ID` uniqueness, so absent
  or duplicate names are accepted.
- `internal/output/evaluator.go`: carry the effective target name on the
  evaluator and write it to `gemara.Resource.Name` in `GemaraLog()`, with
  fallback to the target ID.
- `cmd/complyctl/cli/scan.go`: compute the effective name in
  `buildEvaluators()` and pass it to the evaluator; provider
  `Target{TargetID, Variables}` is unchanged; `injectWorkspaceIntoTargets`
  already copies the struct wholesale, so a new field carries through.
- Tests: existing `NewEvaluator` call sites (46: 34 evaluator_test, 8
  cli_test, 2 oscal_test, 1 evaluator_internal_test, 1 production
  `scan.go:628`) plus new config, evaluator (YAML and JSON), scan wiring,
  and schema-validation coverage.
- Docs: `docs/man/complyctl.md` (source; regenerate `docs/man/complyctl.1`
  with `make man`), `docs/QUICK_START.md`, `README.md`, `CHANGELOG.md`, and
  `AGENTS.md` Recent Changes.
- Unchanged surfaces: provider proto and `pkg/provider.Target`; report
  filenames and OSCAL/SARIF/Markdown target rendering (they remain keyed on
  `target.id`, preserving the #773 invariant).

Related issue: complytime/complyctl#1010.
