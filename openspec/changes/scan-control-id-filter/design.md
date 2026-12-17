# Design

## Intent

Let operators rerun selected Gemara controls on a target using the
Policy, catalogs, and complypacks already configured in their
workspace. An EvaluationLog from such a run describes that selection.

## Approaches

- **Filter reports after a full scan.** Simple and provider-agnostic,
  but the target still undergoes a full scan.
- **Filter generation and reporting (chosen).** Use the existing
  assessment configurations to convey scope. This keeps provider
  interfaces intact but requires safe generation reuse and engine
  verification for every supported provider.
- **Add an explicit scope to the RPC.** Makes capability negotiation
  and request-scoped execution possible, at the cost of coordinated
  interface changes. Reconsider separately if generation cannot safely
  convey scope.

## Resolve and execute

The inclusion input uses `--include-control`, with no `--control-id`
or `-c` alias. It continues to use the existing selection pipeline;
it MUST NOT add a separate filtering algorithm. Until the separate
exclusion implementation lands, register `--exclude-control` as a
hidden guard. Reject it alone as unsupported and reject both flags
together with an explicit mutual-exclusion error. Detect presence,
including empty values, before workspace or provider access.

In `cmd/complyctl/cli/scan.go`, resolve the workspace, target, Policy,
and dependency graph as today. Use Cobra's flag presence to distinguish
an unset flag from an explicitly empty value. Resolve the selection in
`internal/policy/selection.go` against parsed control entries, rather
than deriving valid IDs solely from plans or the requirement map.
This lets the CLI distinguish unknown IDs from known controls with no
plans. Unknown IDs report the available catalog IDs. Preserve multiple
plans for the same requirement and leave
the original graph intact.

Apply the selection before grouping by evaluator. Bypass the existing
empty-config grouping fallback for a filtered scan with no plans. Keep
generation across all targets of the Policy and keep execution scoped
to the requested target, if any. Use the existing complypack lookup
and the filtered evaluator groups for both Generate and Scan.

## Keep shared generation consistent

Add an optional `requirement_scope` to
`internal/policy/generation_state.go`. The value is a hash of a
canonical, sorted, unique list of requirement IDs in the filtered
plans. The resolved tree digest already identifies the plans, their
bindings, and their parameters. Reserve an empty scope for full
generation, including existing state files and `complyctl generate`.
Use the same evaluator scope when comparing and saving complypack
digests; an unrelated installed complypack must not make a filtered
state perpetually stale.

Provider artifacts are shared by evaluator within the workspace.
Separate state files would still point at shared artifacts. Serialize
workspace generation, scan consumption, and `get` artifact
invalidation with a lock that honors cancellation while waiting.
Hold it from the freshness check through the last Scan RPC (or through
state publication for `generate`). Reuse evaluator-based invalidation
before the first provider write; if invalidation fails, do not
generate. Publish state only after all required Generate calls succeed.
Do not remove evaluator directories or retained evidence for this
feature. Switching scopes may regenerate; there is no per-scope
artifact cache in this change.

## Verify the provider contract

Use the existing provider Describe identity and version to admit only
builds with verified behavior for filtered scans. Deliver this feature
with verified Ampel and OPA builds enabled. Missing or
unrecognized versions must fail closed. Check every routed evaluator
before touching generation state. No provider compatibility check is
needed when no plans match or when the flag is omitted.

In the neighboring providers checkout, Ampel matches granular
policies during Generate. Its zero-match path returns success before
updating the target index. Correct that behavior in the provider
repository before enabling affected builds: Generate must fail or make
the target's current selection empty when no checks match. OPA writes
matched namespaces for Conftest, which receives a `--namespace`
argument for each entry; verify that zero matches cannot invoke
Conftest without the restriction. Verify both across warm
full-to-filtered transitions before recording compatible versions.

## Report the selected controls

Resolve returned plan IDs using the full graph. Discard assessments
outside the selected plans' requirements before aggregating reports,
counts, or exit status. Keep assessment-to-target association and
provider operational errors. Group only retained assessments into
control entries. Gemara's pinned schema requires at least one
assessment per control and one control per EvaluationLog. Omit a
selected control with no assessment and skip targets with no retained
results, emitting a diagnostic for each skipped target.

When no plans match, return an actionable error before provider
discovery or output generation. Preserve the existing zero-assessed
and operational-error exit rules for scans that invoke providers.
Use the existing YAML, JSON, and derived report writers for targets
that have in-scope results.

## Constitution alignment

Reuse the resolver, provider requests, and Gemara result aggregation.
Keep selection and generation-state logic focused and independently
testable. Preserve machine-readable output and full-scan defaults.
The feature needs no additional user configuration.
