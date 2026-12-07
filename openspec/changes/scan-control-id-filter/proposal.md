# Proposal

## Why

`complyctl scan` accepts `--control-id` but currently ignores it. Users
need to evaluate particular Gemara controls on a target and receive an
EvaluationLog that represents only the requested controls.

## What Changes

- Resolve control IDs from the selected Policy's Gemara catalogs and
  narrow provider generation to their assessment configurations.
- Enable filtered scans for Ampel and OPA builds that pass
  scoped-execution verification.
- Keep generation state consistent across full and filtered scans,
  including when different Policies share a provider's artifacts.
- Include only selected controls with returned assessment results in
  each target's EvaluationLog. Skip the report if no such results
  exist for that target.

## Capabilities

### New Capabilities

- `scan-control-id-filter`: Control selection, scoped provider
  execution, and scoped scan reporting.

### Modified Capabilities

- `policy-generation`: Include control selection and shared artifact
  ownership in generation freshness.

## Impact

- Host implementation: `cmd/complyctl/cli/`, `internal/policy/`, and
  `internal/output/`.
- Reuse `GenerateRequest.configurations` and the existing complypack
  lookup. No new workspace settings, environment variables, public Go
  API, or protobuf fields.
- Ampel and OPA execution proofs are required before enabling those
  provider builds for filtered scans. Provider fixes, if needed, are
  tracked separately in `complytime-providers`.
- Update CLI help, the man page, the quick start, and the changelog.
