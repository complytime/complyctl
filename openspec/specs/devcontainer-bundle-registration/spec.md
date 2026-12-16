# devcontainer-bundle-registration Specification

## Purpose

Define how the devcontainer post-create step registers mounted Gemara
policy bundles into the workspace `complytime.yaml` `policies:` list so
the standard `complyctl get` -> `generate` -> `scan` workflow resolves
them as policies regardless of config section ordering.

## Requirements

### Requirement: FR-001 Policies-block placement

The registration step MUST insert each mounted bundle entry inside the
top-level `policies:` list. It MUST NOT place entries under
`complypacks:`, under any other top-level key, or at the document root.
Placement MUST be correct for every section ordering the config may
use.

#### Scenario: Shipped ordering

- **GIVEN** a config ordered `policies:` -> `complypacks:` ->
  `targets:`
- **WHEN** a mounted bundle is registered
- **THEN** its `url` and `id` appear as list items inside `policies:`
- **AND** the `complypacks:` and `targets:` blocks are unchanged

#### Scenario: Complypacks precedes policies

- **GIVEN** a config where `complypacks:` appears before `policies:`
- **WHEN** a mounted bundle is registered
- **THEN** the entry still lands inside `policies:`

#### Scenario: Policies is the final block

- **GIVEN** a config with `policies:` as the last top-level block and
  no `targets:`
- **WHEN** a mounted bundle is registered
- **THEN** the entry is appended inside `policies:` at end of file

### Requirement: FR-002 Section-shape handling

Registration MUST handle a `policies:` key whose value is an empty flow
list and a config that lacks a `policies:` key. It MUST NOT emit a bare
top-level sequence. When the key is absent it MUST create a valid
`policies:` block containing the entry; a missing key is not, by
itself, an error shape.

#### Scenario: Empty policies flow list

- **GIVEN** a config containing `policies: []` followed by other
  sections
- **WHEN** a mounted bundle is registered
- **THEN** the `policies:` value becomes a valid list containing the
  entry
- **AND** the remaining sections stay valid

#### Scenario: Missing policies key

- **GIVEN** a config with `targets:` but no `policies:` key
- **WHEN** a mounted bundle is registered
- **THEN** a valid `policies:` block containing the entry is created
- **AND** no bare top-level sequence is written

### Requirement: FR-003 Idempotency and pre-existing entries

Registration MUST be idempotent, detecting existing entries by exact
policy identity rather than an unanchored substring. A bundle name
that is a prefix or suffix of another registered path MUST NOT
suppress registration. An entry misfiled under `complypacks:` MUST
NOT be duplicated; the run MUST warn, and optional self-heal MUST
remove only the verified two-line item. Line-ending normalization is
a non-goal; LF is assumed.

#### Scenario: Re-run yields one entry

- **GIVEN** a bundle already registered under `policies:`
- **WHEN** registration runs again
- **THEN** exactly one entry for that bundle exists under `policies:`

#### Scenario: Substring collision

- **GIVEN** an existing `.../policies/foo-bar` entry
- **WHEN** bundle `foo` is registered
- **THEN** `foo` is inserted and is not treated as already present

#### Scenario: Pre-misfiled entry

- **GIVEN** a prior entry for the bundle placed under `complypacks:`
- **WHEN** registration runs
- **THEN** the run reports a warning identifying the misfiled entry
  AND does not duplicate it
- **OR**, when self-heal is performed, the bundle ends with exactly
  one policy entry under `policies:` and the removal is logged

### Requirement: FR-004 Safe atomic rewrite

Registration MUST write through a temp file created in the same
directory with trap-based cleanup, MUST preserve the original file mode
on replacement, and MUST leave the original file intact if the rewrite
fails or aborts.

#### Scenario: Interrupted rewrite

- **GIVEN** registration begins rewriting the config
- **WHEN** the script aborts before replacement
- **THEN** the original `complytime.yaml` is unchanged
- **AND** no stray temp file remains

#### Scenario: Successful rewrite preserves mode

- **GIVEN** a config file with a non-default mode
- **WHEN** registration replaces it
- **THEN** the replacement retains the original mode

### Requirement: FR-005 Offline regression coverage

The change MUST provide an offline, fixture-driven regression suite that
runs the real script logic without Docker, a registry, or network. The
suite MUST cover reordering, policies-last, key-absent, empty-list,
idempotent re-run, pre-misfiled, and substring-collision cases and MUST
fail if the original anchor regression is reintroduced.

#### Scenario: Original regression fails the suite

- **GIVEN** the suite fixtures derived from the shipped config
- **WHEN** the `^targets:`-anchored insertion is restored
- **THEN** at least the shipped-ordering case fails the suite
