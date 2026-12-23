## ADDED Requirements

### Requirement: FR-001 Exclusion input

`complyctl scan` MUST accept comma-separated and repeated
control IDs using `--exclude-control`. IDs MUST be matched
exactly and case-sensitively against the resolved policy's
catalogs, including imports. The CLI MUST trim whitespace,
deduplicate IDs, and reject empty items before workspace
access. Empty-item errors MUST identify an explicit policy
ID or, if none is supplied, the target. With neither, they
MUST state the policy is unresolved. Unknown IDs MUST
produce an error naming the policy and available control IDs,
escaping terminal control characters.
Supplying `--include-control` and `--exclude-control`
together MUST fail, including when either value is empty.

#### Scenario: Multiple exclusions

- **Given** the resolved policy contains `AC-1` and `AC-2`
- **When** a scan excludes `AC-1, AC-2,AC-1`
- **Then** the exclusion request contains each ID once

#### Scenario: Unknown control

- **Given** `AC-9` is absent from the resolved policy
- **When** a scan excludes `AC-9`
- **Then** the command MUST fail and list available IDs
- **And** no provider Generate or Scan call MUST occur

### Requirement: FR-002 Scoped execution

The exclusion request MUST pass through the shared selection
pipeline. Excluded controls and their requirements MUST NOT
execute at providers. Runtime exclusion MUST NOT change the
source policy or rebuild OCI artifacts. If no assessment
plans remain, the command MUST fail before provider execution
and MUST NOT write a new report. An unfiltered scan MUST
retain its existing control scope. Generation coordination
follows the policy-generation requirements.

#### Scenario: Excluded requirements

- **Given** a policy has plans for `AC-1` and `AC-2`
- **When** a scan excludes `AC-1`
- **Then** provider execution MUST omit `AC-1` requirements
- **And** the shared pipeline MUST retain `AC-2` plans

### Requirement: FR-003 Report exclusions

A successful exclusion scan MUST record explicitly excluded
controls with assessment requirements as `Not Run` with an
exclusion message in the EvaluationLog. A control without
assessment requirements MUST be omitted from the report.
Not Run entries MUST NOT alter the aggregate result of
evaluated controls. JSON and YAML logs MUST validate against
the pinned Gemara schema. The implementation MUST NOT invent
assessment requirements or relax schema validation.

For a real excluded requirement with no executed steps, the
assessment log MUST use `Not executed` as a step placeholder.
Its message and the control message MUST say that the control
was not executed because it was excluded. The placeholder
MUST NOT imply that a provider executed the step.

#### Scenario: Excluded control has no requirements

- **Given** `AC-1` has no assessment requirements
- **And** another control has a runnable assessment plan
- **When** a scan excludes `AC-1` and succeeds
- **Then** the EvaluationLog MUST omit `AC-1`
- **And** the log MUST satisfy the pinned Gemara schema

#### Scenario: Excluded control has requirements

- **Given** `AC-1` has a real assessment requirement
- **And** another control has a runnable assessment plan
- **When** a scan excludes `AC-1` and succeeds
- **Then** `AC-1` MUST appear as `Not Run`
- **And** its assessment MUST use the `Not executed` placeholder
- **And** its messages MUST identify the exclusion as the reason
