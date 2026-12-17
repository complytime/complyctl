# evaluation-log-definition-references Specification

## Purpose

Let auditors and software trace reported controls, requirements,
and assessment plans to their owning resolved Gemara documents
without treating a configured policy selector as document identity.

## Requirements

### Requirement: FR-001 Reference the owning control catalog

Every reported control and requirement MUST identify its owning
resolved control catalog through `reference-id`. Their `entry-id`
values MUST exist in that catalog, and both references MUST name
the same catalog. A configured policy selector MUST NOT replace
the catalog identity.

#### Scenario: Catalog identity differs from the configured selector

- **Given** selector `team/branch-policy` resolves a Policy
- **And** catalog `repo-branch-protection` owns control
  `force-push-restriction` and requirement `block-force-push`
- **When** a scan reports that requirement
- **Then** both reference IDs MUST identify that catalog
- **And** their entry IDs MUST identify the control and requirement

#### Scenario: Multiple resolved catalogs

- **Given** two catalogs with distinct control and requirement IDs
- **When** a scan reports assessments from both catalogs
- **Then** each result MUST reference its own catalog
- **And** inventory order MUST NOT select the owner

### Requirement: FR-002 Reference the declaring Policy for each plan

Every reported assessment plan MUST identify its declaring resolved
Policy through `reference-id`, and its actual plan ID through
`entry-id`. Imported plans MUST retain their declaring Policy
identity. Plan IDs MUST NOT be inferred from requirement spelling.

#### Scenario: Plan and requirement have different IDs

- **Given** Policy `branch-policy` declares plan `check-force-push`
- **And** that plan assesses requirement `block-force-push`
- **When** the provider returns the plan-scoped result
- **Then** the plan entry ID MUST remain `check-force-push`
- **And** its reference ID MUST identify `branch-policy`
- **And** the requirement entry ID MUST remain `block-force-push`

#### Scenario: Imported Policy owns an assessment plan

- **Given** a root Policy imports Policy `additional-checks`
- **And** `additional-checks` declares the returned plan
- **When** the scan writes the assessment log
- **Then** its plan MUST reference `additional-checks`
- **And** it MUST NOT reference the root Policy instead

### Requirement: FR-003 Provide unambiguous document mappings

Each definition `reference-id` MUST match exactly one mapping
reference in the EvaluationLog metadata. The mapping MUST identify
the actual owning document. New mappings MUST use known source
metadata without inventing versions or URLs. Compatible existing
mappings MUST be reused without duplicate IDs.

#### Scenario: Existing catalog reference and missing Policy reference

- **Given** a catalog mapping already identifies the resolved owner
- **And** no mapping identifies the declaring Policy
- **When** the scan assembles definition references
- **Then** it MUST retain one catalog mapping
- **And** it MUST add one mapping for the declaring Policy
- **And** an unavailable document version MUST remain empty
- **And** a new mapping without a known URL MUST omit its URL

#### Scenario: An authored document alias exists

- **Given** an authored mapping uses a local reference alias
- **And** the resolved inventory establishes the owning document
- **When** a new definition binding needs a canonical document mapping
- **Then** it MUST identify the owner by its real metadata ID
- **And** it MUST NOT rewrite unrelated authored aliases or URLs
- **And** it MUST NOT infer ownership from a matching title alone

### Requirement: FR-004 Refuse fabricated or ambiguous bindings

The scan MUST return an actionable error instead of publishing an
affected report with missing or ambiguous definition ownership.
Diagnostics MUST identify the affected entry and document context.
Synthetic graph IDs, input order, and fallback to the configured
selector MUST NOT fabricate successful definition bindings.

#### Scenario: Missing catalog metadata identity

- **Given** a resolved catalog has only an internal fallback ID
- **And** a reported requirement belongs to that catalog
- **When** the scan prepares definition mappings
- **Then** it MUST refuse the affected report with a diagnostic
- **And** it MUST NOT change unrelated inventory fallback behavior

#### Scenario: Provider reports an unknown requirement

- **Given** a result has no requirement in the resolved catalogs
- **When** the scan prepares its report
- **Then** it MUST return an error identifying the unknown entry
- **And** it MUST NOT invent a control or definition mapping

#### Scenario: Definition identity conflicts with another document

- **Given** one definition reference ID would name two documents
- **When** the scan assembles its definition mappings
- **Then** it MUST fail with the ID and both document contexts
- **And** it MUST NOT select an owner by merge order

#### Scenario: Added definition mapping would replace evidence meaning

- **Given** a new definition mapping conflicts with an evidence mapping
- **When** the scan merges mapping references for the affected target
- **Then** it MUST refuse the affected report
- **And** it MUST NOT rename tokens or redirect the evidence reference

### Requirement: FR-005 Preserve unambiguous plan fallback

An explicit valid plan ID MUST retain its declaring Policy binding.
A requirement-only result MUST acquire a plan binding only when
exactly one resolved plan assesses that requirement. If several
plans qualify, the report MUST omit the optional plan mapping
rather than choose one arbitrarily.

#### Scenario: Unique requirement-only fallback

- **Given** one resolved plan assesses a reported requirement
- **When** the provider returns only that requirement ID
- **Then** the report MUST use that plan and its declaring Policy

#### Scenario: Several plans assess one requirement

- **Given** two distinct plans assess the same requirement
- **When** their results include their respective plan IDs
- **Then** each assessment MUST retain its own plan and Policy
- **When** a result identifies only the shared requirement
- **Then** its assessment log MUST omit the optional plan mapping
- **And** its control and requirement mappings MUST remain valid

### Requirement: FR-006 Preserve evidence and routing contracts

Correcting definition references MUST NOT change evidence IDs,
source fields, provider evidence mapping-reference IDs, target
identity/display names, configured policy selectors, report instance
IDs, filenames, provider dispatch, or cleanup eligibility rules.
Existing reports and retained artifacts MUST NOT be rewritten.

#### Scenario: Evidence-backed scan

- **Given** a scan result contains retained evidence mappings
- **When** the host corrects its definition references
- **Then** evidence tokens, coordinates, and digests MUST remain intact
- **And** unrelated evidence mapping metadata MUST remain intact
- **And** source digests MUST still match the same retained bytes
- **And** existing report and artifact files MUST remain untouched

### Requirement: FR-007 Deliver the same joins across report paths

Split-layer and bundle policy inputs MUST produce correct
definition mappings in both JSON and YAML EvaluationLogs. Shared
report consumers MUST receive those mappings without a new Gemara
schema or provider protocol. Definition identity correction MUST
NOT claim to repair existing URLs or provide portable packaging.

#### Scenario: Serialize both EvaluationLog formats

- **Given** equivalent split-layer and bundle fixtures
- **When** scans write JSON and YAML EvaluationLogs
- **Then** all four combinations MUST carry equivalent definition joins
- **And** each output MUST pass the supported Gemara schema checks
- **And** semantic checks MUST also verify referenced entry ownership

#### Scenario: Shared formatter and cleanup consumers

- **Given** a corrected EvaluationLog with retained evidence
- **When** existing report conversion and cleanup parsing run
- **Then** corrected definition mappings MUST remain usable
- **And** evidence discovery and existing safety refusals MUST remain
- **And** no consumer MUST require a provider protocol update
