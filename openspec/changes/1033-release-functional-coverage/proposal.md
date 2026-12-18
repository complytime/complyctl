# Proposal

## Why

Issue #1033 identifies gaps in executable-level release assurance.
Cover its agreed v1.3.0 subset in one PR without changing runtime
behavior or multiplying maintainer approval cycles.

## What Changes

- Add binary cleanup success, preview, and publication lifecycle tests.
- Add binary cleanup refusal and documented recovery tests.
- Add scan definition-binding and affected-target refusal tests.
- Add duplicate target-name identity and routing tests.
- Deliver four focused test commits, followed by final validation.
- Leave exhaustive age/grouping/partial-failure and P1 coverage deferred.

## Capabilities

### New Capabilities

None. This change adds verification of existing behavior.

### Modified Capabilities

None. Existing `evidence-cleanup`,
`evaluation-log-definition-references`, and `target-identity`
contracts remain unchanged. This tests-only change uses the schema's
`skip_specs` option rather than inventing runtime requirements.
The proposal, design, and tasks still precede implementation.

## Impact

Primary paths are `tests/e2e/` and its testing documentation.
Test fixtures/helpers and, only if required, `cmd/test-provider/`
may change. Production code, provider API, dependencies, CI jobs,
quality gates, and native filesystem certification remain unchanged.

One PR will partially address
https://github.com/complytime/complyctl/issues/1033.
It MUST NOT close that issue or implement #1030, #1034, or #1035.
