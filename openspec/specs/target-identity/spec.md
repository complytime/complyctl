# target-identity Specification

## Purpose

Define how configured scan targets are identified and labeled: a stable,
unique `id` used for routing and file naming, and an optional
human-readable `name` recorded in EvaluationLog output.

## Requirements

### Requirement: FR-001 Optional target name in workspace configuration

The workspace configuration SHALL accept an optional `name` field on each
`targets[]` entry. An absent, null, empty, or whitespace-only name SHALL be
treated as omitted. Validation MUST NOT require `name`, and MUST NOT
require names to be unique.

#### Scenario: Name configured

- **GIVEN** a workspace configuration with a `targets[]` entry
- **WHEN** the entry sets both `id: soar-123` and `name: APP-001`
- **THEN** the configuration is valid and the name is retained for that
  target

#### Scenario: Name omitted

- **GIVEN** a workspace configuration with a `targets[]` entry
- **WHEN** the entry sets `id: host-1` and no `name`
- **THEN** the configuration is valid and the target has no explicit name

#### Scenario: Empty or whitespace name treated as omitted

- **GIVEN** a workspace configuration with a `targets[]` entry
- **WHEN** the entry sets `name: ""`, `name: null`, or a whitespace-only
  value
- **THEN** the configuration is valid and the value is treated as omitted

#### Scenario: Duplicate names allowed

- **GIVEN** a workspace configuration with two `targets[]` entries
- **WHEN** both entries share the same `name` but have distinct `id` values
- **THEN** validation succeeds because uniqueness applies only to `id`

### Requirement: FR-002 Effective target name defaults to the target ID

The system SHALL compute an effective target name per target: the trimmed
configured `name` when present and non-empty, otherwise the target `id`.
The EvaluationLog `target.name` SHALL always be a non-empty value.

#### Scenario: Configured name is normalized

- **GIVEN** a target with `id: soar-123`
- **WHEN** the target sets `name: "  APP-001  "`
- **THEN** the effective name is `APP-001` with surrounding whitespace
  removed

#### Scenario: Missing name falls back to ID

- **GIVEN** a target with a non-empty `id`
- **WHEN** the target omits `name`, or provides an empty or whitespace-only
  value
- **THEN** the effective name equals the target `id`

#### Scenario: Name is never emitted empty

- **GIVEN** any configured target
- **WHEN** a scan produces an EvaluationLog for that target
- **THEN** `target.name` is non-empty

### Requirement: FR-003 EvaluationLog records the effective target name

The EvaluationLog SHALL write the configured target `id` to `target.id`
and the effective target name to `target.name`, for both YAML (the
default format) and JSON (`--log-format json`) serialization.

#### Scenario: Distinct name in YAML

- **GIVEN** a target with `id: soar-123` and `name: APP-001`
- **WHEN** a scan runs with the default YAML log format
- **THEN** the YAML EvaluationLog contains `target.id: soar-123` and
  `target.name: APP-001`

#### Scenario: Distinct name in JSON

- **GIVEN** a target with `id: soar-123` and `name: APP-001`
- **WHEN** a scan runs with `--log-format json`
- **THEN** the JSON EvaluationLog contains `target.id` `"soar-123"` and
  `target.name` `"APP-001"`

#### Scenario: Omitted name serializes as the ID

- **GIVEN** a target with `id: host-1` and no `name`
- **WHEN** a scan runs
- **THEN** the EvaluationLog contains `target.id: host-1` and
  `target.name: host-1`

### Requirement: FR-004 Target ID remains the sole routing and filename key

Target `id` SHALL remain the only key used for scan scoping, result
aggregation, and report filenames. Target `name` is display metadata and
MUST NOT be used to select targets or to name output files. The target
`name` MUST NOT alter the target fields emitted in OSCAL, SARIF, or
Markdown reports, which remain derived from `id`.

#### Scenario: Positional target selection uses ID

- **GIVEN** a configuration where a target has `id: soar-123` and another
  target's `name` is `soar-123`
- **WHEN** the user runs `complyctl scan soar-123`
- **THEN** the scan scopes to the target whose `id` is `soar-123`

#### Scenario: Result aggregation uses ID

- **GIVEN** two targets that share the same `name` but have distinct `id`
  values
- **WHEN** a scan runs for both targets
- **THEN** each target's results are aggregated under its own `id`, with
  no cross-contamination from the shared name

#### Scenario: Report filenames use ID

- **GIVEN** a target with a distinct `name`
- **WHEN** a scan writes EvaluationLog, OSCAL, SARIF, or Markdown reports
- **THEN** each report filename is derived from the target `id`, not the
  `name`

#### Scenario: Duplicate names do not collide in filenames

- **GIVEN** two targets that share the same `name` but have distinct `id`
  values
- **WHEN** both targets produce reports
- **THEN** their report filenames remain distinct because they are keyed by
  `id`

#### Scenario: Report target fields stay derived from ID

- **GIVEN** a target with a distinct `name`
- **WHEN** OSCAL, SARIF, and Markdown reports are written
- **THEN** those reports' target fields remain derived from `id` and are
  unchanged by `name`

### Requirement: FR-005 Provider boundary unaffected by target name

The target `name` SHALL NOT be sent to providers. Provider requests SHALL
continue to carry only the target `id` and target variables.

#### Scenario: Provider receives no name

- **GIVEN** a target with a distinct `name`
- **WHEN** a scan runs
- **THEN** the provider request contains the target `id` and variables only

### Requirement: FR-006 Backward-compatible output when name is omitted

When no target `name` is configured, the system SHALL produce output
identical to the current behavior, where `target.name` equals `target.id`.

#### Scenario: Existing configuration unchanged

- **GIVEN** a pre-existing configuration with no `targets[].name`
- **WHEN** the configuration is scanned
- **THEN** the EvaluationLog matches current output, with `target.name`
  equal to `target.id`
