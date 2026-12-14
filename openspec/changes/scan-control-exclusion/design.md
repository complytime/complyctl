# Runtime control exclusion

## Intent

Build on the proposed control-inclusion feature so operators
can omit named controls while verifying remediations. The
source is [issue #889][issue]; this change is scoped to
exclusion under GRCAUTO-300.

## Approaches

- Extend the shared selector with an exclusion mode. This
  passes the request through the shared pipeline and retains
  the excluded IDs for reporting. **Chosen.**
- Convert exclusions to an inclusion list before selection.
  This reuses the selector as-is but needs a separate path
  to retain exclusions for reporting.

## Design

- `scan --exclude-control` accepts comma-separated and
  repeated exact, case-sensitive control IDs. It trims
  whitespace and deduplicates IDs, like inclusion.
- Flag presence makes `--include-control` and
  `--exclude-control` mutually exclusive, including empty
  values. Empty or unknown IDs fail; unknown-ID diagnostics
  list controls in the resolved policy's catalogs, including
  imports. Empty items fail before workspace access, naming
  an explicit policy ID or target when available.
- The shared selector receives an exclusion request,
  validates it against the resolved policy, and supplies the
  remaining assessment configurations and excluded
  requirement IDs to the existing scan pipeline. Excluded
  controls and their requirements MUST NOT execute at
  providers. The source policy and OCI artifacts remain
  unchanged.
- On a successful exclusion scan, each explicitly excluded
  control with assessment requirements appears as `Not Run`
  in the EvaluationLog with an exclusion message. An excluded
  control without requirements is omitted from the report.
  Not Run entries MUST NOT change the aggregate result of
  evaluated controls.
- For a real excluded requirement with no executed steps,
  use a `Not executed` step placeholder. The control and
  assessment messages state that execution did not occur
  because the control was excluded. The placeholder MUST NOT
  claim that a provider ran.
- If no assessment plans remain, the command fails before
  provider execution and writes no new report. With neither
  flag, the existing control scope remains unchanged.
- The inclusion branch's existing scoped-generation and
  provider-safety mechanisms apply. Orchestration belongs to
  GRCAUTO-301; freshness and restoration guarantees belong
  to GRCAUTO-302. Provider fixes, if required, are separate.
- Workspace configuration, `generate` flags, environment
  precedence, and shell completion are outside this change.
  Environment precedence and completion belong to GRCAUTO-628
  and GRCAUTO-305 respectively.

## Reporting constraint

The pinned Gemara v1.6.0 schema requires at least one
assessment log per control evaluation, and each assessment
log requires a requirement mapping, applicability, and steps.
Use real requirement identities and applicability from the
resolved catalog; the `Not executed` step is an explicitly
non-executed placeholder. Do not invent requirements or relax
validation to make the report pass. An excluded control
without requirements remains valid input but cannot be
included in the report. No upstream schema change is in scope.

## Verification

Test single and multiple exclusions, normalization, unknown
IDs, conflicting flags, no remaining plans, and unchanged
unfiltered scans. Assert that excluded requirements never
reach provider execution. Validate JSON and YAML reports,
including Not Run entries and aggregate results, against the
pinned Gemara schema. Exercise derived formats and preserve
provider operational errors.

[issue]: https://github.com/complytime/complyctl/issues/889
