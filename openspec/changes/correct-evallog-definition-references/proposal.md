# Proposal

## Why

EvaluationLogs currently use the configured policy selector as the
reference ID for controls, requirements, and plans, even when no
mapping reference identifies that document. Auditors and tools
cannot follow those joins to the catalog and Policy definitions.

Related story: https://redhat.atlassian.net/browse/GRCAUTO-673

## What Changes

- Retain the declaring Policy identity for each resolved plan,
  including plans from imported Policies.
- Derive control and requirement references from their owning
  catalog and plan references from their declaring Policy.
- Include one unambiguous mapping reference for each referenced
  definition document, without inventing versions or URLs.
- Reject missing or ambiguous ownership instead of publishing
  fabricated definition bindings.
- Cover split-layer and bundle inputs, distinct plan/requirement
  IDs, shared requirements, and JSON/YAML serialization.
- Preserve evidence tokens, coordinates, digests, routing IDs,
  report instance IDs, target names, and retention behavior.

The output field shapes remain unchanged. Reference values change
intentionally; consumers MUST resolve them through mapping references
rather than assuming that every reference equals the policy selector.

## Capabilities

### New Capabilities

- `evaluation-log-definition-references`: Unambiguous joins from
  reported controls, requirements, and plans to their owning
  resolved Gemara documents.

### Modified Capabilities

None. Existing bundle inventory, plan disambiguation, and generation
freshness requirements remain in effect.

## Impact

- `internal/policy/`: Preserve Policy ownership and document
  metadata through root/import and split-layer resolution.
- `cmd/complyctl/cli/scan.go`: Carry validated definition bindings
  into per-target evaluators without changing provider dispatch.
- `internal/output/evaluator.go`: Use document-qualified mappings
  rather than the configured policy selector for definitions.
- Existing formatter, cleanup, schema, and scan tests MUST protect
  consumers of the shared EvaluationLog.
- `docs/EVIDENCE.md` and `CHANGELOG.md`: Explain corrected joins
  and their compatibility boundary during implementation.
- No provider protocol, public provider API, Gemara schema,
  dependency, or quality-gate changes are planned.

Catalog URL repair, portable packaging, archival storage, report ID
redesign, step identities, and token/label changes are out of scope.
The completed retention story remains independent:
https://redhat.atlassian.net/browse/GRCAUTO-287
