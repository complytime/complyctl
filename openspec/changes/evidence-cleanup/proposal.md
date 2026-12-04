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
- Measure evaluation age from its UTC collection-start timestamp.
  Only strictly parsed zero-evaluation first-party reports MAY use
  a validated publication manifest's captured UTC scan start instead.
  Accept a strict positive integer with one lowercase `d`, `h`, or `m`.
  Days remain exact 24-hour periods; preserve entries at the cutoff
  or newer, using one captured UTC time per invocation.
- Default to concise report/evaluation deleted and kept summaries.
  Add `--verbose` for paths, membership, reasons, and removal progress,
  and `--format human|text|json`. Match doctor's default resolution:
  human unless `NO_COLOR` is nonempty; explicit format wins. Human
  adds success/failure indicators; explicit text stays emoji-free.
  Both prose formats use correct singular/plural counts. JSON retains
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

The duration/output and filesystem amendments above MUST NOT change
eligibility, grouping, deletion, coordination, or CLI exit semantics.
The following confirmed follow-up narrowly extends that earlier scope.

### Confirmed clean-output and zero-evaluation follow-up

This approved amendment MUST be reviewed, strictly validated,
committed, and published before implementation. Source changes MUST
pass the required review council; implementation push requires
separate confirmation. No GitHub writes are included.

- Make default text genuinely concise: grouped `[FAIL]` diagnostics,
  each actionable path and distinct cause once, unique report-file
  and evaluation-directory totals, and explicit retained/blocked
  overlap. Verbose adds membership and progress, not repeated errors.
- Fix duplicate service reasons and repeated global discovery errors.
  Keep JSON version 1 semantics, nulls, and exact partial progress.
- Give successfully emitted cleanup diagnostics one process-level
  owner; preserve raw causes, writer failures, and nonzero exits.
- Publish versioned first-party metadata outside Gemara, under
  `.complytime/coordination/report-publications/`. Bind only the
  operation's successfully closed, explicitly returned report paths
  and hashes to its activity ID and single captured UTC start.
  Metadata asserts report publication, not provider-file ownership.
- Commit the manifest last for that successful report set while
  existing shared scan access remains held through provider shutdown,
  report/manifest publication, and activity completion. Preserve
  concurrent scans and existing secondary-format warning/exit policy.
  Failed secondary outputs remain unclaimed and subject to ordinary
  fail-closed inventory checks; metadata cannot hide partial files.
- Admit only validated zero-evaluation reports to scan-start aging.
  Preserve all nonzero-evaluation age and reference checks, legacy
  fail-closed behavior, SARIF refusal, and confinement safeguards.
  Remove auxiliary metadata only after all group evidence/reports.
- Keep evaluation relationships content-derived exactly as before.
  Unreferenced recognized units remain independent under existing
  inventory/collection-start rules. Do not infer operation ownership
  by directory differences, census, filenames, or modification times.

Design decision 8 and FR-022 through FR-027 define this follow-up.
Website issue #987 already exists; no missing-issue claim or new issue
is needed. Blog #988 and SARIF #992 remain separate work. Historical
native verification tasks and all quality gates remain unchanged.

### Human status and grammatical summaries

The user requested a green success tick, red failure cross, and
correct singular/plural summaries after manual acceptance testing.
Decision 9 and FR-028 through FR-030 add only this presentation scope.
Human output reuses doctor's shared status glyphs and format/default
conventions without inventing ANSI styling, flags, or environment
variables. It adds one brief aggregate heading, not repeated icons
or another error graph. Plain text and JSON remain explicit choices.

Success means a completed preview/execution, including an empty or
age-only retained result; it does not assert that deletion occurred.
Errors, refusal, partial loss, and output failure MUST NOT become
successful because report/evaluation counts are zero. Existing count
semantics, labels, progress, error ownership, and metadata stay intact.

This amendment MUST be reviewed, strictly validated, committed, and
published before its implementation. When local implementation is
unpublished, spec-only publication MUST use an isolated origin-based
worktree with only the approved artifacts, without publishing local
implementation commits. Integrate the published amendment before
source work; implementation push requires separate confirmation.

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
