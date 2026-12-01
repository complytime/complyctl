# Proposal

## Why

Provider evidence accumulates across scans, and users currently have
to locate and delete it by hand. GRCAUTO-286 needs an explicit way to
reclaim that space, including evidence collected before this feature.

Story: <https://redhat.atlassian.net/browse/GRCAUTO-286>.
Epic: <https://redhat.atlassian.net/browse/GRCAUTO-283>.

## What Changes

- Add `complyctl clean --older-than <duration>` and `--dry-run` for
  workspace-scoped cleanup of reports and their supporting evidence.
- Group managed EvaluationLog, OSCAL, SARIF, and Markdown reports with
  their referenced AMPEL, OPA, and OpenSCAP evaluation directories.
  Reports sharing an evaluation belong to the same cleanup group.
- Preflight every member before deleting anything in a group. If any
  member is too new, in use, inaccessible, unsafe, or unresolved, keep
  every report and all evidence in that group.
- Include existing accumulated evaluations and reports when ownership
  and relationships can be established safely, without migration or
  a new provider marker. Preserve ambiguous groups with a reason.
- Measure age from the directory's UTC collection-start timestamp.
  Accept a strict positive integer with one lowercase `d`, `h`, or `m`.
  Days remain exact 24-hour periods; preserve entries at the cutoff
  or newer, using one captured UTC time per invocation.
- Default to concise report/evaluation deleted and kept summaries.
  Add `--verbose` for paths, membership, reasons, and removal progress,
  and `--format text|json` with text as the default. JSON MUST provide
  one versioned stdout document, including readable-format validation
  errors, structured service outcomes, and exact partial progress.
  Actionable failures MUST remain visible without verbose output.
- Delete a fully eligible group's evidence first, then its reports.
  An unexpected deletion failure stops that group, retains any reports
  not yet deleted, reports partial progress, and returns nonzero.
  Restoring already-deleted files is not required.
- Coordinate updated complyctl invocations through workspace locking,
  covering provider work, report publication, and cleanup. Refuse
  deletion when the workspace is busy or coordination fails.
- Give interrupted-scan errors an actionable manual recovery procedure:
  stop all writers, remove only the identified leftover activity
  record, and retry preview. Do not automatically kill recorded PIDs
  or discard unresolved activity records.
- Limit concurrent-operation support to participating complyctl
  invocations. Older hosts and direct provider calls against the same
  workspace during cleanup are unsupported.
- Keep changes in complyctl. Do not require provider source changes,
  an RPC addition, or a paired provider release.
- Support cleanup on both Linux and macOS, on amd64 and arm64,
  matching the host's release targets. The first increment MUST NOT
  treat macOS as an unsupported cleanup platform.

The user reports that the team lead who created GRCAUTO-286 confirmed
deleting reports and evidence together, with whole-group preflight.
This supersedes the issue's proposed exclusion of complyctl reports
and the earlier draft's report-preserving expiry policy. The user
also confirmed that rollback after an unexpected deletion failure is
not required. Record this as team-lead confirmation relayed by the
user, not as independently verified Jira approval or a Jira update.

Earlier user decisions retain collection-start age, cleanup of existing
accumulation, Linux/macOS support, manual interrupted-scan recovery,
and the complyctl-only concurrency boundary. Independent older hosts
and direct provider callers remain outside that boundary.

For PR #991, the user accepted feedback item 2 (duration units) and
item 3 (output), and confirmed proceeding through the question tool.
These amendments supersede day-only input and always-detailed output.
The user subsequently AUTHOR-ACCEPTED Marcus's item 1: place only the
real Linux nested-mount test and its helper behind an opt-in
`filesystem` build tag, with a dedicated source-checkout Testing Farm
job. Keep deterministic unavailable-facility tests in the default
suite. The 12 scenarios and safety assertions MUST remain intact;
missing facilities MUST fail, not skip, the selected filesystem run.
The entire Linux test file is new in this PR, verified against
`upstream/main...HEAD`. Choosing its initial test home does not weaken
an established gate. Existing thresholds, gates, and agent settings
MUST NOT change.

Add Linux-only `make test-filesystem` and an independent Packit tests
job for Fedora 43, 44, 45, and rawhide on x86_64. Run all 12 scenarios
with race detection and CGO enabled, then with CGO disabled. Preserve
existing Fedora and CentOS Stream 9/10 RPM builds and smoke checks;
use explicit TMT plan selection to keep the two test paths separate.
Retain actual native evidence for all four Fedora targets before
merge. This does not complete task 5.4's broader native platform and
filesystem matrix.

This amendment MUST NOT change eligibility, grouping, deletion,
coordination, or CLI exit semantics. These specification updates MUST
be validated, committed, and published before implementation.

Automatic cleanup, persistent retention settings, CLI-log expiry,
external or renamed report-copy discovery, archival, compression,
remote storage, cache eviction, generation cleanup, transactional
rollback, and deletion of unrecognized legacy layouts are excluded.

## Capabilities

### New Capabilities

- `evidence-cleanup`: Group-based expiry of workspace-local reports
  and provider evidence, preview, preflight, confined deletion, failure
  reporting, and coordination with complyctl-managed activity.

### Modified Capabilities

None. Existing generation and cross-repository mapping requirements
remain intact; ordinary scans continue preserving historical evidence.

## Impact

- CLI: command registration and help under `cmd/complyctl/cli/`.
- Services: focused cleanup and workspace-coordination packages under
  `internal/`, including managed-report parsing and relationship
  reconstruction, integrated with relevant command lifetimes.
- Compatibility: unchanged provider API and provider binaries.
- Existing host distributions: Linux and macOS, on amd64 and arm64;
  repository CI exercises Linux. Windows has no release target.
- Platform: Linux and macOS cleanup use platform-specific coordination
  and confined deletion with the same user-visible behavior. Baseline
  filesystems are Linux ext4, XFS, Btrfs, tmpfs, and macOS APFS.
  Unsupported filesystems and unsafe mount layouts must cause refusal,
  not an OS-wide exclusion of macOS. Windows remains outside scope.
- Documentation: evidence guidance, command reference, release notes,
  and structural guidance where required by repository conventions.
- Verification: isolated deletion fixtures, subprocess coordination
  and interrupted-operation tests on both operating systems, plus
  existing CI checks. Cross-compilation alone does not validate macOS
  behavior. No test may delete the user's accumulated evidence.
- Feature-specific CI addition: an automatic `pull_request` Packit
  job with `identifier: filesystem`, `skip_build: true`, and an
  explicit filesystem TMT plan selector. No broader CI redesign or
  repository settings changes are included.
