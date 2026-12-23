## MODIFIED Requirements

### Requirement: FR-002 Resolved-tree generation freshness

Generation state MUST record the resolved tree identifier after
successful generation. Missing or different identifiers MUST be stale.
Equal identifiers and complypack digests MUST remain fresh when the
requested assessment scope matches and the required artifacts still
represent that generation. A policy OCI digest change alone MUST NOT
invalidate generation. Missing-artifact and failure behavior MUST
persist. An omitted persisted scope MUST mean full-policy generation.

The original projection-version requirement is superseded by FR-003
and FR-004 in
`openspec/specs/bundle-artifact-inventory/spec.md`.

#### Scenario: Upgrade from unversioned generation state

- **Given** persisted unversioned state, unchanged digests for the
  Policy and complypacks, and existing nonempty evaluator directories
- **When** an unfiltered scan checks whether to generate
- **Then** it MUST require generation with the current resolved plans
- **And** successful generation MUST persist the resolved tree ID
- **And** the next unchanged scan MUST reuse that generated state

#### Scenario: Change or remove the control filter

- **Given** fresh generation state for a filtered assessment scope
- **When** the user requests a different scope or omits the filter
- **Then** the CLI MUST regenerate before scanning
- **And** equivalent selections MUST compare equal regardless of
  ordering, whitespace, or duplicate IDs

#### Scenario: Shared artifacts are replaced or partially updated

- **Given** generation state for a Policy and a second operation that
  writes artifacts for an evaluator shared by that Policy
- **When** the second operation starts generation
- **Then** it MUST invalidate freshness for affected states before
  modifying the shared artifacts
- **And** a partial failure MUST NOT leave a state claiming those
  artifacts are reusable
- **And** concurrent workspace operations MUST NOT replace artifacts
  between the scan's freshness check and its last provider Scan
- **And** retained evaluation evidence MUST NOT be removed to switch
  scope
