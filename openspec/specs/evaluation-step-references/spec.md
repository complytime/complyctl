# evaluation-step-references Specification

## Purpose

Qualify serialized assessment step names with the complypack selected
for the resolved match identity, without confusing plans and requirements.

## Requirements

### Requirement: FR-001 Prefer the resolved plan identity

When an assessment has a nonempty resolved plan ID, the host MUST use
that ID to select its step-source reference. A missing plan-keyed
reference MUST NOT fall back to a requirement-keyed reference.

#### Scenario: Plan and requirement IDs differ

- **Given** plan `check-a` assesses requirement `requirement-a`
- **And** the selected complypack reference is keyed by `check-a`
- **When** the host serializes that assessment's steps
- **Then** it MUST use the reference keyed by `check-a`
- **And** it MUST NOT require a `requirement-a` alias

#### Scenario: A requirement key points to another source

- **Given** a resolved plan ID with no available source reference
- **And** a reference exists under the assessment's requirement ID
- **When** the host serializes the assessment's steps
- **Then** it MUST retain bare provider step names
- **And** it MUST NOT borrow the requirement-keyed reference

### Requirement: FR-002 Preserve requirement-scoped compatibility

When no nonempty plan ID is resolved, the host MUST retain the existing
exact requirement-ID source lookup. It MUST NOT choose an arbitrary
plan reference when several plans assess that requirement.

#### Scenario: Legacy requirement-only configuration

- **Given** a requirement-scoped assessment without a resolved plan
- **And** a source reference exists under its exact requirement ID
- **When** the host serializes its steps
- **Then** it MUST use that requirement-keyed reference

#### Scenario: Unique plan fallback

- **Given** a requirement-only result resolves uniquely to `check-a`
- **And** a source reference exists under `check-a`
- **When** the host serializes the resolved result's steps
- **Then** it MUST use the resolved plan's reference

#### Scenario: Ambiguous plans without a requirement-scoped reference

- **Given** two plans assess the same requirement
- **And** the result identifies only that requirement
- **And** references exist only under the two plan IDs
- **When** the host serializes the result without a resolved plan
- **Then** it MUST retain bare provider step names
- **And** it MUST NOT select either plan's reference

### Requirement: FR-003 Keep shared requirements source-specific

Given already selected references, results identifying different plans
MUST use each plan's own reference even when they share a requirement.
Lookup MUST NOT depend on result or map iteration order.

#### Scenario: Different evaluators assess one requirement

- **Given** plans `check-a` and `check-b` assess `shared-requirement`
- **And** each plan has a different selected complypack reference
- **When** their plan-scoped results are serialized in either order
- **Then** each assessment MUST use its own plan's reference
- **And** neither result MUST overwrite the other's step source

### Requirement: FR-004 Preserve the qualification format

For a nonempty selected reference and nonempty provider step name, the
host MUST emit `<reference>#<step-name>`. Missing or empty references
MUST retain the original step name. Empty provider step names MUST
remain empty. The host MUST NOT invent digests, tags, names, or URLs.

#### Scenario: Known digest-qualified source

- **Given** a selected `repository@sha256:<digest>` reference
- **And** the provider returns step name `check-name`
- **When** the host serializes the step
- **Then** it MUST emit `repository@sha256:<digest>#check-name`

#### Scenario: Missing complypack or digest

- **Given** no reference exists for the selected match ID
- **When** the host serializes a nonempty provider step name
- **Then** the name MUST remain unchanged without a qualifier

#### Scenario: Empty names and empty reference values

- **Given** an empty provider step name or empty selected reference
- **When** the host serializes the step
- **Then** it MUST preserve the provider name verbatim
- **And** it MUST NOT emit a dangling `#` or substitute another key

### Requirement: FR-005 Deliver equivalent JSON and YAML steps

JSON and YAML EvaluationLogs MUST apply the same match-ID source
selection and emit equivalent step strings. References produced by
the host's real cache-state and evaluator-group assembly MUST work
without tests adding requirement aliases for plan-scoped entries.

#### Scenario: Builder-to-report integration

- **Given** cached complypack digests and evaluator configurations
- **And** those configurations have distinct plan and requirement IDs
- **When** a scan assembles references and writes JSON or YAML logs
- **Then** parsed steps MUST include the correct digest qualifier
- **And** the integration MUST use the builder's actual reference keys

### Requirement: FR-006 Preserve unrelated contracts

Apart from the required qualifier, the fix MUST NOT alter provider
step names, step order/count/results, plan resolution, definition
bindings, routing, evidence data, target identities, filenames, cleanup
rules, or generation freshness. Existing reports MUST NOT be rewritten.

#### Scenario: Previously valid and historical output

- **Given** plan and requirement IDs already match or no complypack exists
- **And** historical reports and retained evidence exist
- **When** the host applies corrected step-source selection to a new scan
- **Then** already correct or unqualified step strings MUST remain unchanged
- **And** evidence, other report fields, and historical files MUST
  remain unchanged
- **And** provider requests and generation reuse MUST remain unchanged
