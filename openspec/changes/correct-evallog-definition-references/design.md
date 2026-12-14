# Design

## Context

See the proposal's Why section for motivation.

`internal/policy/resolver.go` preserves parsed catalog metadata but
discards Policy metadata identity when extracting assessment plans.
Its root and imported plans share the same graph. Split-layer
catalog graph IDs can differ from authored `metadata.id`.

`cmd/complyctl/cli/scan.go` builds requirement/control and plan/
requirement maps. It preserves explicit plan IDs and omits ambiguous
requirement-to-plan fallbacks. `internal/output/evaluator.go` then
assigns the configured selector to all three definition references.

Existing bundle inventory rules already reject duplicate downstream
IDs and conflicting authored mappings. They also retain synthetic
graph IDs for catalogs lacking metadata IDs. This change preserves
those inventory rules; an internal fallback is not an authored
document identity suitable for a successful report binding.

`internal/output/scan_summary.go` merges policy/provider references
with policy-wins warnings. Adding definition mappings must not
silently redirect evidence through that existing merge behavior.

## Goals / Non-Goals

**Goals:**

- Carry authored ownership once from resolution to reporting.
- Validate joins before writing the affected report.
- Reuse existing mapping and plan-disambiguation behavior.
- Keep provider dispatch and evidence publication independent.

**Non-Goals:**

- A new identity registry, provider namespace, schema, or dependency.
- Downloading definitions, repairing authored URLs, or snapshotting
  cached definitions into a new archive.
- Changing document instance IDs or the other deferred work listed
  in the proposal.

## Decisions

### 1. Preserve document ownership in the resolved graph

Retain the metadata identity, title, and available version of the
root and imported Policies, and associate each plan with its actual
declaring Policy. Reuse parsed control catalog metadata to identify
controls and requirements. Carry this as report-definition context
through internal types, not provider parameters or protobuf fields.

Do not use `DependencyGraph.PolicyID`, a synthetic catalog graph ID,
an OCI tag, or an artifact filename as a substitute for a document's
authored metadata ID.

Alternative rejected: rereading policy files after provider scans.
That duplicates parsing and risks binding reports to different
content from the resolved execution tree.

### 2. Build a small validated report-definition binding

Extend the existing scan mapping assembly with typed mappings for:

- Requirement ID to control/catalog ownership.
- Plan ID to declaring Policy ownership.
- The document metadata needed for definition mapping references.

Keep this logic in the domain/output layers; Cobra only coordinates
the existing flow. Pass one definition context rather than adding
several interchangeable string-map parameters.

Validate known source ownership before provider execution where
practical. Validate received assessment IDs and merged references
before writing the affected target's reports. An unknown requirement
must not become a fabricated control through the current fallback.
Return contextual errors; do not publish an invalid partial report.
Do not add a new transaction or roll back reports from other targets.

Alternative rejected: add the missing configured-selector mapping.
The selector does not own the catalog's controls or requirements.

### 3. Preserve explicit plan identity and narrow fallback

Keep `resolveAssessmentIDs` and `reverseMap` semantics: explicit
known plan IDs win; requirement-only results get an optional plan
only when the resolved plan is unique. Attach Policy ownership
through the selected plan, never through the root selector.

Two plans assessing one requirement remain valid, including plans
declared in different imported Policies. An ambiguous optional plan
is omitted, not treated as a reason to invent one or discard the
otherwise valid requirement result.

### 4. Assemble canonical definition references without URL repair

Use real owning document metadata IDs as canonical definition
reference IDs. Reuse an existing mapping when the resolved context
establishes that it identifies that owner. Preserve its authored
version, title, and URL rather than inventing replacements.

If no canonical mapping exists, add one from known source metadata.
An absent source version becomes the required empty version string;
an unknown URL stays omitted. Preserve unrelated authored aliases.
Titles alone do not establish ownership.

Reject conflicting required owner identities, including duplicate
Policy metadata IDs naming distinct declarations. Equal references
to one established owner can coalesce. Continue the existing
resolver's rejection of conflicting authored declarations.

Check new definition reference IDs against per-target provider
references before the existing merge. If adding a definition mapping
would reinterpret evidence, return an error without renaming its
tokens. Do not redesign unrelated policy/provider collision rules.

Alternative rejected: synthesize file or OCI URLs. URL repair and
retrieval portability need a separate contract and are out of scope.

### 5. Keep generation freshness explicit

`internal/policy/resolved_tree.go` explicitly projects assessments
into the generation tree and currently converts matching structs.
Update that projection deliberately when ownership fields are
added; do not accidentally serialize source paths or raw bytes.

Preserve authored Policy identity needed to distinguish semantic
plan ownership in the deterministic tree. Assemble report-only
mapping references outside the graph's authored reference list so
report synthesis does not independently churn generation state.
Keep generation and scan on the same projection; no freshness
algorithm, baseline, or gate changes are needed.

### 6. Validate semantic joins as well as schema shapes

Use fixtures with different selector, Policy, catalog, plan, and
requirement IDs. Assert that every emitted definition reference
joins exactly once and that its entry exists in the owning source.
CUE schema validation alone does not establish those joins.

Cover bundle roots/imports and split layers, shared requirements,
missing owner metadata, unknown results, and conflicting mappings.
Exercise the mandatory JSON/YAML logs through scan assembly and
the shared formatters/cleanup readers, without claiming to repair
legacy SARIF provenance or catalog URLs.

Use filesystem-isolated tests to compare evidence tokens, source
fields, bytes, and historical files before and after reporting.
Preserve target display names introduced by the completed
`target-name-evallog` change.

## Risks / Trade-offs

- Consumers may equate every reference with the selector ->
  document the corrected values and test existing converters.
- Older incomplete fixtures may rely on fabricated references ->
  give positive fixtures real definitions and add explicit negative
  tests instead of retaining a silent success path.
- Catalogs without metadata IDs may still resolve internally ->
  reject only the affected report binding; preserve inventory
  fallback behavior required by the existing bundle spec.
- Authored URLs may remain unusable -> distinguish identity joins
  from retrieval and leave URL repair to separate work.
- New semantic ownership data can change a tree digest once ->
  retain normal regeneration and unchanged-tree reuse tests; do
  not add a bespoke state migration.

## Migration Plan

Commit and push the reviewed specification artifacts before source
implementation, as repository policy requires. Implement as a
host-only change; no paired provider release or schema migration is
required. Do not rewrite old logs or retained artifacts.

Explain changed definition reference values in the changelog and
existing evidence documentation. Assess `AGENTS.md` and `README.md`
impact without adding unrelated structural changes.

Rollback uses a prior host binary and does not mutate existing
reports. It can restore the former incorrect reference behavior,
so it is not an audit-trail repair.
