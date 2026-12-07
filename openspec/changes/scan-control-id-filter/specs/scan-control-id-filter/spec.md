## ADDED Requirements

### Requirement: FR-001 Select controls by catalog ID

`complyctl scan` MUST accept exact, case-sensitive Gemara control IDs
via `--control-id` (`-c`). The flag MUST support comma-separated and
repeated values. The CLI MUST trim surrounding whitespace and treat
duplicate IDs as one selection. It MUST validate against the resolved
Policy's control catalogs, including imported catalogs, before calling
Generate or Scan. Empty items and unknown IDs MUST be rejected with an
actionable error that identifies the invalid input and selected Policy.
Omitting the flag MUST retain the existing scan scope and behavior.

#### Scenario: Select controls using both forms

- **Given** the resolved Policy declares `AC-2` and imports `AC-3`
- **When** the user runs
  `complyctl scan prod -c AC-2 --control-id "AC-3, AC-2"`
- **Then** `AC-2` and `AC-3` MUST each be selected once
- **And** the existing target and Policy resolution rules MUST apply

#### Scenario: Reject an invalid selection

- **Given** `ac-2` is not an ID in the resolved Policy's catalogs
- **When** the user supplies `--control-id AC-2,ac-2` or
  an empty item such as `--control-id AC-2,`
- **Then** the command MUST exit nonzero before generating artifacts or
  scanning any target

### Requirement: FR-002 Execute only selected assessments

For a filtered scan the CLI MUST send only assessment configurations
whose requirement IDs belong to selected controls. It MUST preserve
every matching plan, its evaluator binding, and its parameters. It MUST
apply the existing complypack lookup and MUST NOT invoke an evaluator
with an empty selection. Providers invoked for a filtered scan MUST
honor the selected scope. If any participating provider build lacks
verified scoped execution, the CLI MUST reject the request before
Generate or Scan and identify the unsupported evaluator.

#### Scenario: Select a subset that spans several evaluators

- **Given** selected and unselected plans across several evaluators
- **When** the user scans with a control filter
- **Then** only evaluators with selected plans MUST be asked to run
- **And** their engine invocations MUST be limited to checks mapped
  to those plans, including when other checks share a complypack

#### Scenario: No plans match any selected control

- **Given** every requested control exists but has no matching plans
- **When** the user runs the filtered scan
- **Then** no provider Generate or Scan RPCs MUST be invoked
- **And** each target's EvaluationLog MUST record the requested
  controls as `NotRun` and the command MUST exit nonzero with a
  diagnostic that no assessment plans matched

#### Scenario: An evaluator cannot establish a safe selection

- **Given** a previous scan generated a broader set of engine checks
- **When** a filtered request has no matching complypack checks for a
  participating evaluator
- **Then** the evaluator MUST surface an operational failure or return
  an empty result without running checks
- **And** it MUST NOT reuse the previous selection or fall back to an
  engine default that executes unselected checks

### Requirement: FR-003 Report only requested controls

Every filtered EvaluationLog, in YAML or JSON, MUST contain exactly one
entry per requested control per scanned target. Returned assessment
IDs MUST be resolved using the Policy's plan and requirement mappings
before output scoping. Only requirements in the selected plans MAY
contribute results. A selected control with no such assessment MUST
be `NotRun`, with an explanatory message and no invented
assessment or evidence. Existing aggregate result rules, including
`NotApplicable` and errors, MUST apply to returned assessments.
Unselected results MUST NOT affect the terminal summary, derived
reports, or the zero-assessed exit check. Provider operational failures
MUST retain their existing effect on exit status.

#### Scenario: Some selected controls do not produce results

- **Given** `AC-2` passes, `AC-3` returns no results, `AC-4` returns
  `NotApplicable`, and an unselected assessment is returned
- **When** the scan reports the results for `AC-2,AC-3,AC-4`
- **Then** the EvaluationLog MUST contain only `AC-2` as passed,
  `AC-3` as `NotRun`, and `AC-4` as `NotApplicable`
- **And** the unselected assessment MUST NOT appear in derived output

#### Scenario: Only out-of-scope results are returned

- **Given** none of the requested controls receive assessments
- **When** the CLI receives only out-of-scope results
- **Then** the EvaluationLog MUST mark the requested controls `NotRun`
- **And** the command MUST exit nonzero for zero assessed requirements
