# Proposal

## Why

Step serialization looks up complypack references by requirement ID,
although scan assembly keys them by the provider match ID, preferring
plan ID. Distinct plan and requirement IDs therefore lose a known
digest qualifier and can resolve through an unrelated requirement key.

## What Changes

- Select the resolved plan ID for step-source lookup when present.
- Retain exact requirement-key lookup only when no plan is resolved.
- Leave provider step names unchanged when the selected key has no
  reference; do not borrow another plan or requirement's source.
- Protect JSON/YAML serialization and scan-to-evaluator wiring with
  distinct IDs, shared requirements, and missing-reference cases.
- Document that qualification uses the already selected complypack
  reference without changing provider check names or field shapes.

## Capabilities

### New Capabilities

- `evaluation-step-references`: Select an assessment's complypack
  reference using its resolved match identity when serializing steps.

### Modified Capabilities

None. Existing plan preservation, unique fallback, evaluator routing,
and generation-freshness requirements remain unchanged.

## Impact

- `internal/output/evaluator.go`: Match-ID-aware source lookup during
  serialization; preserve the existing qualification format.
- `internal/output/evaluator_test.go` and CLI scan tests: Connect
  builder-produced references to parsed JSON/YAML step assertions.
- `docs/EVIDENCE.md` and `CHANGELOG.md`: Describe the corrected
  qualification boundary and unchanged bare-name fallback.
- Assess `AGENTS.md`, `README.md`, and man-page documentation impact.
- No provider implementation, protobuf, public provider API, Gemara
  schema, dependency, configuration, or quality-gate changes.

This host-only change branches from `main` independently of PR #1015.
Provider step naming, richer execution-context modeling, registry
locator repair, cache-source selection, and historical report rewrites
are outside its scope.
