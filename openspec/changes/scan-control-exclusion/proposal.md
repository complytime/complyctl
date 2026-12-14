# Proposal: runtime control exclusion

## Why

Operators need to omit controls that do not require
reassessment while verifying remediations.

## What changes

- Accept and validate `scan --exclude-control` requests.
- Reuse the inclusion feature's selection and scan pipeline.
- Record explicitly excluded controls as `Not Run` in
  successful EvaluationLogs.
- Keep unfiltered scans unchanged.

## Dependencies and boundaries

This change builds on `feat/adds-control-scan-filter`.
GRCAUTO-301 owns orchestration and GRCAUTO-302 owns
freshness and restoration guarantees. GRCAUTO-628 owns
environment precedence and GRCAUTO-305 owns completion.
See [design.md](design.md) for the schema constraint and
the approved scope.

Source: https://github.com/complytime/complyctl/issues/889
