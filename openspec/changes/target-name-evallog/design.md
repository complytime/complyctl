# Design

## Context

See `proposal.md` — Why.

The relevant current state (verified at HEAD `7b765b27`):

- `TargetConfig` (`internal/complytime/config.go:175-179`) holds `ID`,
  `Policies`, and `Variables`; `Validate()` (`:433`, target loop `:459-480`)
  enforces non-empty, unique `ID` only. `complytime.yaml` is the
  user-facing config contract.
- `NewEvaluator(...)` (`internal/output/evaluator.go:60`) is an exported
  constructor with six parameters and a single production call site
  (`cmd/complyctl/cli/scan.go:628`) plus 45 test call sites.
- `GemaraLog()` (`internal/output/evaluator.go:148-152`) sets
  `gemara.Resource{Id: e.targetID, Name: e.targetID, Type: Software}`;
  `Name` has no `omitempty` in the vendored go-gemara struct, so it always
  serializes.
- Providers receive only `provider.Target{TargetID, Variables}`
  (`cmd/complyctl/cli/scan.go:844-847`, `pkg/provider/client.go:63-66`).
- Routing, result aggregation, and every report filename are keyed on
  `Target.Id` (`scan.go:611,635,816,819`; `markdown.go:146,158`;
  `oscal.go:74`; `sarif.go:34`; `filename.go`).
- `injectWorkspaceIntoTargets` (`scan.go:946-953`) copies the whole
  `TargetConfig` struct, so a new field carries through automatically.
- The pinned Gemara CUE schema (`github.com/gemaraproj/gemara@v1.6.0`)
  declares `#Resource.name` as a required string with no length, pattern,
  or charset constraint, so a distinct name validates; an empty name also
  validates, which is why the fallback is required for stable output rather
  than for schema acceptance.

## Goals / Non-Goals

**Goals:**

- Carry an optional `targets[].name` from workspace config to
  `EvaluationLog.target.name` for both YAML and JSON output.
- Centralize the name/ID resolution rule in one testable place.
- Guarantee byte-identical output when `name` is omitted.
- Keep `id` as the only routing, aggregation, provider, and filename key.

**Non-Goals:**

- Sending the name to providers (no proto or `pkg/provider.Target` change).
- Changing report filenames or OSCAL/SARIF/Markdown target rendering; those
  remain keyed on `target.id` (preserves the #773 invariant).
- An interactive `complyctl init` prompt for `name` (documentation only).
- Uniqueness constraints on `name` (names may duplicate).

## Decisions

### D1: Optional `Name` field plus a single `EffectiveName()` resolver

**Decision**: Add `Name string \`yaml:"name,omitempty"\`` to `TargetConfig`
and a method `EffectiveName() string` that returns `strings.TrimSpace(Name)`
when non-empty, otherwise `ID`.

**Rationale**: The config package owns the meaning of a target, so the
fallback belongs there and is unit-testable without touching the evaluator.
`omitempty` keeps existing config round-trips byte-identical. A single
resolver avoids scattering the fallback across `scan.go` and `evaluator.go`.

**Alternatives considered**:

- Compute the fallback inline in `buildEvaluators()`: smaller diff, but
  duplicates the rule and is harder to test directly.
- Mirror `EffectiveID()`: not applicable — `EffectiveID()` derives from an
  OCI `PolicyEntry.URL`; `TargetConfig.Name` has no derivation source other
  than `ID`.
- Let the evaluator own the fallback only: hides a config-level rule inside
  the output package.

### D2: Extend `NewEvaluator` with a `targetName` parameter

**Decision**: Change the signature to
`NewEvaluator(policyID, targetID, targetName string, reqToControl,
reqToPlan, reqToComplypackRef map[string]string,
mappingReferences []gemara.MappingReference)` and update all call sites.

**Rationale**: The identity pair (`targetID`, `targetName`) reads naturally
together, matches the project's established pattern of growing this
positional constructor (e.g. `reqToPlan`, `complypackRef`,
`mappingReferences` were each added this way), and keeps the name explicit
at every construction site. A test helper (`newTestEvaluator`) minimizes
per-site churn.

**Alternatives considered**:

- Functional option (`WithTargetName`): avoids editing 46 call sites, but
  makes the name optional at construction and easy to forget, and diverges
  from existing style.
- Options struct: larger refactor with no immediate payoff; better pursued
  as a separate cleanup.
- Setter on `Evaluator`: mutability after construction and the same
  forget-to-call risk.

### D3: Defensive non-empty guard in `GemaraLog()`

**Decision**: `GemaraLog()` writes `Name: e.targetName`, but falls back to
`e.targetID` if `e.targetName` is empty.

**Rationale**: `EffectiveName()` already guarantees non-empty input, but
`Resource.Name` has no `omitempty` and must never serialize empty. A one-line
guard in the evaluator makes the invariant local and robust against future
callers that bypass the resolver.

### D4: Keep the name display-only and ID-keyed everywhere else

**Decision**: Do not use `name` for scan scoping (`resolveTarget` stays
ID-based), result aggregation, provider requests, or report filenames. Do not
add the name to the pretty Markdown table, OSCAL subject, or SARIF target in
this change.

**Rationale**: Preserves the #773 filename-uniqueness invariant and existing
provider contract. Names may duplicate, so using them as keys would introduce
collisions. Surfacing names in human reports is a separable enhancement.

## Risks / Trade-offs

- [46 `NewEvaluator` call sites change] → Mitigation: mechanical update via a
  test helper; the compiler flags any missed site.
- [Output drift when `name` is omitted] → Mitigation: explicit ID fallback
  plus YAML **and** JSON golden tests asserting byte-identical `target.name`.
- [Empty/whitespace semantics not specified by the issue] → Mitigation: D1
  trims and treats empty/whitespace/null as omitted; pinned by config and
  evaluator tests.
- [Renderer divergence: report table shows ID, embedded log shows name] →
  Mitigation: documented non-goal; can be a follow-up.
- [CUE schema rejection of distinct name] → Mitigation: verified pinned
  schema imposes no constraint; add a schema-validation fixture with
  `name != id` to guard against future schema tightening.
- [Whitespace/control characters in names] → Mitigation: trim whitespace;
  names never reach filenames or terminal tables, and YAML/JSON serializers
  escape them. The pretty Markdown report embeds the raw EvaluationLog in a
  fenced block, so a name is visible there; goccy indents multiline scalars,
  but embedding must keep sanitizing/fencing if that code changes.

## Migration Plan

Additive and backward compatible; no state or cache migration. Existing
configs without `name` keep current output. Rollback is a plain revert; the
new config field and fallback leave no persistent artifacts.

## Open Questions

- Should `name` later surface in the Markdown report, OSCAL subject, or
  SARIF target? Deferred; does not affect this change's specs or tasks.
- Should `complyctl init` eventually prompt for a name? Deferred; this
  change only documents the field.
- Should `NewEvaluator` migrate to an options struct? Deferred cleanup,
  independent of this behavior.
