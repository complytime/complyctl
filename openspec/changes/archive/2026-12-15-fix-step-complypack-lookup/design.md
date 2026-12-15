# Design

## Context

See `proposal.md` for motivation.

`buildReqToComplypackRef` already builds a match-ID map from cache
state and evaluator groups. `AssessmentConfiguration.MatchID()`
prefers a nonempty plan ID. Existing CLI tests assert plan-keyed
entries when plan and requirement IDs differ.

`providerToGemaraAssessment` already preserves explicit plans and
uses `reqToPlan` only for a unique requirement fallback. The rendered
assessment therefore has its selected plan before serialization.
However, `toSerializable` currently passes only the requirement ID
to `resolveComplypackRef`.

The existing output unit fixture masks this mismatch: it supplies a
requirement-keyed reference alongside a different resolved plan ID,
instead of using the key produced by the real builder.

## Goals / Non-Goals

**Goals:**

- Align serialization lookup with the builder's existing contract.
- Consume the resolved assessment identity once, without rebuilding
  evaluator ownership or reversing maps in the formatter.
- Pin safe missing-reference behavior and both serialization paths.

**Non-Goals:**

- New provider step names, schema fields, or provider releases.
- Changes to complypack selection, duplicate-cache handling, ID
  namespace validation, registry qualification, or reference creation.
- Changes to definition ownership, including PR #1015's independent
  correction, or generation/retention algorithms.

## Decisions

### 1. Select from the resolved assessment

Change the private source-lookup helper to consume the resolved
assessment, or an equivalently clear resolved match identity.
Use its nonempty plan entry ID when present; otherwise use its
requirement entry ID. Perform one exact lookup in the existing map.

Do not change the constructor's shape or add another parallel map.
Update misleading requirement-only comments to describe match keys.

Alternative rejected: add requirement aliases to builder output.
Two plans can share a requirement while belonging to different
evaluators and complypacks; aliases can overwrite or obscure the
plan-specific association.

### 2. Absence is not permission to select another identity

When a plan is selected but its reference is unavailable or empty,
keep the bare provider name. Do not retry under the requirement key,
even if that key has a reference.

When there is no resolved plan, preserve the existing exact
requirement-key behavior. Do not enumerate plans or choose one
from an ambiguous requirement. Unique fallback remains owned by
the existing assessment-resolution path, not this helper.

Alternative rejected: try plan lookup and then requirement lookup.
That can attach an unrelated source after a missing plan reference.

### 3. Preserve the formatter and prove the boundary

Keep `formatStepIdentity` unchanged: known nonempty reference plus
nonempty name emits `reference#name`; otherwise preserve the name.
Use the same selection before JSON and YAML serialization.

Correct the existing positive fixture to use a plan-keyed map, and
add a builder-to-report integration test that uses real cache state,
evaluator groups, assessment-ID resolution, and evaluator assembly.
Do not manufacture requirement aliases in that integration.

Test two plan-scoped results sharing a requirement with different
complypack digests in both result orders. Test requirement-only
lookup, unique fallback, ambiguous-plan omission, missing/empty
reference, matching IDs, and empty step names.

Alternative rejected: assert only the map builder or private helper.
Those checks already miss the contract mismatch at serialization.
Parsed JSON/YAML assertions must pin the final step strings.

## Risks / Trade-offs

- Synthetic callers may rely on requirement aliases even when a plan
  exists -> correct fixtures and document the authoritative match key;
  do not keep an unsafe fallback for a misleading fixture.
- Optional plans can be ambiguous -> leave plan selection unchanged
  and retain bare names when no exact source key is available.
- Qualification is not richer check identity -> preserve provider
  names and explicitly defer their redesign.
- PR #1015 touches nearby serialization code -> remain based on
  `main`; reconcile any overlap before final review, then rerun the
  relevant checks without importing unrelated changes.

## Migration Plan

Use local planning artifacts before implementation, per `AGENTS.md`.
No planning commit or push is required.
No paired provider release or data migration is needed. Only new
reports gain previously missing qualifiers; existing report files
remain untouched.

Record the fix in `CHANGELOG.md` and explain source qualification in
`docs/EVIDENCE.md`. Assess AGENTS, README, and man-page impact without
unrelated edits. Reverting the host fix restores the prior missing
or incorrect qualifier but does not modify retained reports.
