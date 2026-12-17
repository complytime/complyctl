# Requirements Quality Checklist: Cleanup and Coordination Hardening

**Purpose**: Reviewer-owned requirements-quality review for the epic spec.
**Created**: 2026-12-11
**Feature**: [spec.md](../spec.md)

**Note**: `[x]` means the requirements-quality criterion has been reviewed and
satisfied. It does not mean implementation is complete.

## Completeness

- [ ] CHK001 Every finding from #991 (1 MEDIUM + 5 LOW) maps to a functional requirement or is explicitly out of scope.
- [ ] CHK002 Every finding from #1009 (2 HIGH + 1 MEDIUM) maps to a functional requirement or is explicitly out of scope.
- [ ] CHK003 Each user story has an independent test and at least one acceptance scenario.
- [ ] CHK004 Edge cases cover force-kill, self-exit, handshake failure, concurrency, legacy reports, and delimiter injection.

## Clarity & Testability

- [ ] CHK005 Fail-closed boundaries are stated precisely enough to write assertions (graceful vs forced vs self-exit vs startup).
- [ ] CHK006 Severity is stated per finding, with the invalidations downgraded to MEDIUM and report-size kept HIGH.
- [ ] CHK007 Success criteria are measurable and verifiable without implementation detail.
- [ ] CHK008 "Localize per-report failure" specifies observable behavior (group retained with reason; independent groups plannable).

## Consistency

- [ ] CHK009 No requirement contradicts the existing coordination invariant or fail-closed design.
- [ ] CHK010 Markdown framing requirements forbid escaping/mutating the embedded YAML.
- [ ] CHK011 Aggregate inventory caps are explicitly preserved as global refusals.
- [ ] CHK012 Bookkeeping requirement forbids checking tasks from pre-head verdicts and cites the correct evidence lines.

## Scope & Traceability

- [ ] CHK013 The spec records the one-epic/multi-PR delivery decision and the umbrella issue (`#1008`).
- [ ] CHK014 Out-of-scope items (proto changes, unrelated CLI behavior, new dependencies) are absent or explicitly excluded.
- [ ] CHK015 Each FR is traceable to a user story and a task phase in `tasks.md`.
- [ ] CHK016 Documentation-gate expectations (CHANGELOG, AGENTS, docs/EVIDENCE, man) are identified.

## Notes

- Mark items `[x]` only after review confirms the criterion is satisfied.
- Leave unchecked while clarification or correction is pending.
