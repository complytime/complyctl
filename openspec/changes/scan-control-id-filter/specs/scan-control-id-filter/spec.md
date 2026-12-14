## ADDED Requirements

### Requirement: FR-001 Select controls by catalog ID

`complyctl scan` MUST accept exact, case-sensitive Gemara control IDs
via `--include-control`. The flag MUST support comma-separated and
repeated values. The CLI MUST trim surrounding whitespace and treat
duplicate IDs as one selection. It MUST validate against the resolved
Policy's control catalogs, including imported catalogs, before calling
Generate or Scan. Empty items MUST be rejected before workspace access,
naming the flag and explicit Policy ID if supplied, or the target if
provided. Without either, the error MUST state that the Policy is
unresolved.
Unknown IDs MUST identify the resolved Policy and list available
controls, escaping terminal control characters. Omitting the flag MUST
retain the existing scan scope and behavior. `--control-id` and `-c`
MUST NOT be aliases.

#### Scenario: Select controls using both forms

- **Given** the resolved Policy declares `AC-2` and imports `AC-3`
- **When** the user runs
  `complyctl scan prod --include-control AC-2
  --include-control "AC-3, AC-2"`
- **Then** `AC-2` and `AC-3` MUST each be selected once
- **And** the existing target and Policy resolution rules MUST apply

#### Scenario: Reject an invalid selection

- **Given** `ac-2` is not an ID in the resolved Policy's catalogs
- **When** the user supplies `--include-control AC-2,ac-2` or
  an empty item such as `--include-control AC-2,`
- **Then** the command MUST exit nonzero before generating artifacts or
  scanning any target

#### Scenario: Conflicting or unsupported exclusion input

- **Given** exclusion behavior is not yet implemented
- **When** the user supplies both `--include-control` and
  `--exclude-control`, even with an empty value
- **Then** the command MUST reject the combination before workspace
  or provider access with an error naming both flags
- **And** exclusion alone MUST fail as unsupported rather than scan
- **And** the exclusion guard MUST remain hidden from normal help

### Requirement: FR-002 Execute only selected assessments

For a filtered scan the CLI MUST send only assessment configurations
whose requirement IDs belong to selected controls. It MUST preserve
every matching plan, its evaluator binding, and its parameters. It MUST
apply the existing complypack lookup and MUST NOT invoke an evaluator
with an empty selection. Ampel and OPA MUST support filtered scans
once their builds pass scoped-execution verification. Providers
invoked for a filtered scan MUST honor the selected scope. If any
participating provider build lacks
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
- **And** no new EvaluationLog MUST be written
- **And** the command MUST exit nonzero with a diagnostic that no
  assessment plans matched

#### Scenario: An evaluator cannot establish a safe selection

- **Given** a previous scan generated a broader set of engine checks
- **When** a filtered request has no matching complypack checks for a
  participating evaluator
- **Then** the evaluator MUST surface an operational failure or return
  an empty result without running checks
- **And** it MUST NOT reuse the previous selection or fall back to an
  engine default that executes unselected checks

### Requirement: FR-003 Report only requested controls

Every inclusion-filtered EvaluationLog, in YAML or JSON, MUST contain
one entry for each requested control with a returned in-scope
assessment for that target. Returned assessment IDs MUST be resolved
using the Policy's plan and requirement mappings before output scoping.
Only requirements in the selected plans MAY contribute results. The
log MUST omit controls without in-scope assessments. If a target has no
in-scope assessments, the CLI MUST skip writing its EvaluationLog and
derived reports and identify the target in a diagnostic. Existing
aggregate result rules, including `NotApplicable` and errors, MUST
apply to returned assessments. Unselected provider results MUST NOT
affect the terminal summary, derived reports, or the zero-assessed exit
check. Provider operational failures MUST retain their existing effect
on exit status. Exclusion reporting follows the
[exclusion requirements][exclusion-spec].

[exclusion-spec]: ../../../scan-control-exclusion/specs/scan-control-exclusion/spec.md

#### Scenario: Some selected controls do not produce results

- **Given** `AC-2` passes, `AC-3` returns no results, `AC-4` returns
  `NotApplicable`, and an unselected assessment is returned
- **When** the scan reports the results for `AC-2,AC-3,AC-4`
- **Then** the EvaluationLog MUST contain only `AC-2` as passed and
  `AC-4` as `NotApplicable`
- **And** the unselected assessment MUST NOT appear in derived output

#### Scenario: Only out-of-scope results are returned

- **Given** none of the requested controls receive assessments
- **When** the CLI receives only out-of-scope results
- **Then** no new EvaluationLog MUST be written for those targets
- **And** the command MUST exit nonzero for zero assessed requirements

#### Scenario: Only one target produces selected results

- **Given** two targets and in-scope assessments for only one of them
- **When** the CLI reports a filtered scan
- **Then** only the target with in-scope assessments MUST have a
  new EvaluationLog
- **And** the diagnostic MUST identify the target with no report
- **And** existing operational and zero-assessed exit rules MUST apply
