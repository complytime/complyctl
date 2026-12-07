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

In `cmd/complyctl/cli/scan.go`, resolve the workspace, target, Policy,
and dependency graph as today. Use Cobra's flag presence to distinguish
an unset flag from an explicitly empty value. Resolve the selection in
`internal/policy/selection.go` against parsed control entries, rather
than deriving valid IDs solely from plans or the requirement map.
This lets the CLI distinguish unknown IDs from known controls with no
plans. Preserve multiple plans for the same requirement and leave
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
builds with verified behavior for filtered scans. Missing or
unrecognized versions must fail closed. Check every routed evaluator
before touching generation state. No provider compatibility check is
needed when no plans match or when the flag is omitted.

In the neighboring providers checkout, Ampel matches granular
policies during Generate. Its zero-match path returns success before
updating the target index; that path cannot currently establish that
Scan will avoid a stale selection. OPA writes matched namespaces for
Conftest, which receives a `--namespace` argument for each entry;
verify that zero matches cannot invoke Conftest without the intended
restriction. Verify both across warm full-to-filtered transitions
before recording compatible versions. Track any needed fixes in the
provider repository and keep affected builds unsupported until proven.

## Report the selected controls

Resolve returned plan IDs using the full graph. Discard assessments
outside the selected plans' requirements before aggregating reports,
counts, or exit status. Keep assessment-to-target association and
provider operational errors. In `internal/output/evaluator.go`, add a
missing control entry after processing each target's assessments.
Use a reason such as `No assessment plan matched this control` or
`No assessment result was returned for this control`. Leave the
assessment list empty. Preserve provider-derived results for controls
with returned assessments; the presence of an omitted requirement
does not change the existing aggregate rules for that control.

Distinguish all-known/no-plans from invalid IDs: report `NotRun` and
exit nonzero in the first case; reject the second before reporting.
Use the existing reporting path for YAML, JSON, and derived formats.

## Constitution alignment

Reuse the resolver, provider requests, and Gemara result aggregation.
Keep selection and generation-state logic focused and independently
testable. Preserve machine-readable output and full-scan defaults.
The feature needs no additional user configuration.
