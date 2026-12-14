# Specification analysis

## Alignment

- FR-001 maps to selection and CLI tests in plan task 1.
- FR-002 maps to selection and execution tests in tasks 1
  and 3, including no-plan and unfiltered cases.
- FR-003 maps to evaluator and integration tests in tasks 2
  and 3, including schema validation and zero requirements.
- The design reuses the inclusion branch's shared pipeline
  and does not add workspace or provider API configuration.

## Dependencies

The inclusion implementation is not present on the current
`main`. It supplies selection, scoped generation, provider
safety, and filtered-result handling. This change must
integrate that implementation before execution work begins.
Its remaining live cross-repository verification does not
become complete merely because this change reuses it.

The Gemara v1.6.0 schema requires nonempty assessment logs,
applicability, and steps. Excluded controls with real
requirements use real catalog applicability and a
non-executed step placeholder; those with no requirements
are omitted. Missing required catalog data fails closed.

## Constitution check

The design reuses existing interfaces, preserves unchanged
full scans, and introduces no dependencies or source-policy
mutation. Its new branch was created from `main`. Integration
of the inclusion branch replays its commits onto `main` without
modifying the inclusion branch or weakening quality gates.
