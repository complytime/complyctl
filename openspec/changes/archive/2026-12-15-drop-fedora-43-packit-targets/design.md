# Design

## Context

See `proposal.md` for motivation. Packit explicitly lists Fedora
versions in six jobs. Builds and RPM smoke tests also use CentOS
Stream 9/10 with EPEL repositories; filesystem tests are Fedora-only.

## Goals / Non-Goals

**Goals:** Retire only Fedora 43 scheduling and correct current
matrix descriptions.

**Non-Goals:** Change TMT selectors, test implementations, job
identifiers, triggers, `skip_build`, repositories, architectures,
quality thresholds, or historical/native evidence obligations.

## Decisions

Keep explicit lists instead of switching to aliases, avoiding
unrequested automatic coverage changes. Remove the Fedora 43
target from all three build/test jobs and `f43` from all three
downstream jobs. All other configuration MUST remain identical.

Update current matrix prose in `docs/TESTING_FARM.md` and
`AGENTS.md`, leaving historical four-target evidence and
maintainer verification requirements intact. Record the retirement
in `CHANGELOG.md`; no README change is needed because CLI usage
and runtime behavior do not change.

## Risks / Trade-offs

- Explicit lists still need maintenance; alias migration is
  intentionally outside this bounded change.
- Local checks do not certify remote execution. Require the
  retained Packit/Testing Farm jobs before merge, without claiming
  new native evidence from local runs.

## Validation

Run YAML lint and Packit offline validation. Compare parsed YAML
against the immutable base: deleting only Fedora 43 entries MUST
produce the new configuration exactly. Assert retained matrices,
exact TMT selectors, job settings, and historical evidence prose.
Run local CI's build, unit, E2E, and integration targets, plus
offline filesystem-runner regressions.

## Migration Plan

Commit and push planning artifacts before implementation. Submit
a draft PR as requested, keeping review-council approval pending
before ready-for-review. No data migration is needed; reverting
the change restores previous scheduling.
