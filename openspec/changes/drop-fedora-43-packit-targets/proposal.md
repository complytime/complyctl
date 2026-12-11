# Proposal

## Why

Fedora 43 reached end of life in December 2026. Packit still
requests builds, tests, and downstream updates for that release,
which can fail after infrastructure retires it.

## What Changes

- Remove Fedora 43 from all six Packit jobs.
- Retain Fedora 44/45 and Rawhide in builds and tests, and
  existing CentOS Stream 9/10 builds and RPM smoke tests.
- Align current matrix descriptions without rewriting historical
  native test evidence or reducing evidence requirements.

## Capabilities

### New Capabilities

None. This tooling-only change sets `skip_specs: true`.

### Modified Capabilities

None. CLI, provider APIs, and test behavior remain unchanged.

## Impact

Update `.packit.yaml`, `docs/TESTING_FARM.md`, the current matrix
description in `AGENTS.md`, and `CHANGELOG.md`. Keep RPM specs,
TMT plans, devcontainers, historical evidence, test commands,
quality gates, and other repositories unchanged.
