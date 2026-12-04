# Design

## Context

See `proposal.md` for motivation and the user-approved scope.
`specs/evidence-cleanup/spec.md` defines observable behavior.

The provider storage implementation creates private evaluation units
with atomic directory allocation, timestamps, and random tokens. It
keeps descriptors open and validates artifact identity at finalization.
Neither descriptors nor finalization prevent concurrent deletion.
Metadata is optional supporting context, not an inactivity signal.

The host owns provider processes through go-plugin and writes reports
after provider results return. Provider shutdown is currently deferred
in `cmd/complyctl/cli/scan.go`. A safe host coordination interval must
extend through both report publication and confirmed provider shutdown.

The host release matrix in `.goreleaser.yaml` targets Linux and macOS,
each on amd64 and arm64. `docs/INSTALLATION.md` documents Homebrew for
both. Repository CI runs on Linux; there is no Windows release target.
The user requires cleanup on both release operating systems and both
architectures. macOS support is required in this increment.

The user reports team-lead confirmation of report-and-evidence expiry
as a group. The confirmed guarantee is whole-group preflight, not
transactional rollback after an unexpected filesystem failure. This
replaces the earlier report-preserving policy and the issue's proposed
exclusion of host reports; see proposal provenance.

PR #991 items 2 and 3 amend duration input and output contracts. The
user subsequently AUTHOR-ACCEPTED Marcus's item 1 as the bounded
filesystem test and Packit addition in decision 7a. This supersedes
the former hold, not existing platform obligations or quality gates.
Historical task completions remain intact. This specification
amendment MUST be validated, committed, and published before
implementation.

Sources inspected during specification:

- Provider `internal/evidence/storage_linux.go`: allocation, `Close`,
  and `Finalize`; `metadata.go`: optional supporting metadata.
- Provider retention handlers in the AMPEL, OPA, and OpenSCAP servers.
- Host `cmd/complyctl/cli/scan.go`, `generate.go`, and `get.go`.
- Host `pkg/provider/initialization.go` and `manager.go`.
- Host `internal/complytime/workspace.go` and CLI `options.go`.
- Host `internal/output/evaluator.go`, `filename.go`, `markdown.go`,
  `oscal.go`, and `sarif.go`: report identity and evidence projection.
- Existing `policy-generation` and `cross-repo-integration-test`
  OpenSpec capabilities; neither needs a requirement change here.

## Goals / Non-Goals

**Goals:**

- Make existing retained-layout evaluations eligible without provider
  migration or changes to their contents.
- Establish one workspace identity and coordination boundary across
  updated host commands, including failure paths.
- Preserve complete report-and-evidence groups when any member is
  ineligible or fails preflight, including shared evidence links.
- Separate command presentation, selection policy, coordination, and
  confined filesystem operations so each can be tested independently.

**Non-Goals:**

- Detect or stop older hosts, direct provider callers, or arbitrary
  external writers. These are outside the accepted support boundary.
- Infer safe crash recovery from process lists, age, or metadata.
- Add a provider protocol, provider marker, or cross-repository change.
- Discover external or renamed report copies, delete remote evidence,
  clean generation state, or promise transactional rollback.

## Decisions

### 1. Keep the CLI thin

Add `cmd/complyctl/cli/clean.go` for argument validation, workspace
resolution, service invocation, and human/text/JSON output. Put
candidate policy and deletion orchestration in
`internal/evidencecleanup/`.
Put shared workspace protection in `internal/workspacecoord/` for scan,
generate, get, and init where their lifetimes overlap managed storage.
The names describe responsibilities rather than provider types.

Use an injected clock and a narrow filesystem/coordination boundary.
Keep provider names, naming grammar, and statuses centralized within
the owning package. Reuse vendored platform libraries and applicable
Go rooted filesystem facilities; do not import a sibling `internal`
package. A common service owns policy and results, with build-tagged
Linux and Darwin backends owning locking and filesystem primitives.
Do not assume `os.Root` alone rejects symlinks or mount crossings.

### 2. Build complete groups before applying age

Accept only `[1-9][0-9]*[dhm]`: one positive decimal integer and one
lowercase unit. Reject leading zeroes, fractions, signs, compounds,
whitespace, missing units, and other units. Before multiplication,
bound the count by `floor(MaxInt64 / unitNanoseconds)` and reject
integer parse overflow. The inclusive maxima are `106751d`,
`2562047h`, and `153722867m`; each maximum plus one MUST fail.
Capture invocation time once in UTC and subtract the duration once.
Days mean exactly 24 hours, hours 60 minutes, and minutes 60 seconds;
calendar boundaries and daylight saving MUST NOT alter the cutoff.
The exclusive cutoff and all collection-start selection rules remain
unchanged. Equivalent durations MUST give identical fixed-clock plans.

Traverse the three approved provider results roots and the managed
report directory, `.complytime/scan/`. Provider intermediate labels
must match the existing provider label grammar, `[A-Za-z0-9_-]`,
with lengths from 1 through 80 characters. Recognize the current
32-lowercase-hex evaluation token; unknown future formats are skipped.
Do not descend into an evaluation to discover smaller cleanup units.
An evaluation directory and all its contained supporting outputs form
one evidence member. Two reports citing different files inside the
same evaluation are therefore connected.

Inventory reports before selecting any evaluation for deletion:

- Parse managed YAML and JSON EvaluationLogs with their serialized
  kebab-case fields, policy/target identities, assessments, evidence
  coordinates, and mapping references.
- Associate Markdown through its embedded EvaluationLog. Recognize
  OSCAL and SARIF companions only where validated content/provenance
  establishes their relationship to the inventoried EvaluationLogs.
- Never treat a timestamp or filename match alone as ownership proof.
  Each formatter computes its filename timestamp independently, so
  companion files can cross a second boundary. Concurrent outputs can
  also share policy, target, and timestamp fragments.
- SARIF omits the full evidence mappings. If its originating log and
  complete group cannot be established unambiguously, preserve its
  possible groups. Refuse workspace cleanup when the affected scope
  cannot be bounded. Do not silently ignore the variant.

Use report content and typed format adapters for these relationships;
do not parse a rendered summary table as an ownership index. Existing
data with provable evaluation ages must work without a new manifest
or a provider change. Decision 8 adds only first-party publication
bindings and the zero-evaluation age exception. An
unprovable relationship is an explicit retained/blocked result, not
permission to guess. Parse reports as untrusted local input, using
bounded reads and existing YAML/JSON libraries.

Resolve local evidence coordinates relative to the selected workspace,
or validate absolute coordinates against it. A coordinate may add an
edge only to an existing recognized evaluation unit; it never grants
new deletion authority. Mapping-reference URLs are metadata, not a
reason to fetch a location or expand the managed roots. Missing files,
ambiguous or unsupported references, and references outside the managed
scope prevent complete group preflight. Inline evidence that has no
external file is not an extra filesystem deletion target.

Build connected components of report variants and evaluation members,
merging transitively through shared evaluations. Establish the complete
managed inventory before deleting any group: a later-discovered report
must not reveal an already-deleted evaluation was still protected.
Malformed reports or unresolved variants block their possible groups;
if their possible relationships cannot be bounded, refuse the whole
workspace before mutation. Report-like unknown files under the managed
report root must not be silently classified as harmless. Ordinary
unrelated files remain excluded and untouched.

The managed inventory covers host outputs in `.complytime/scan/` using
recognized formats and conventions. Moved, renamed, or externally
copied reports are outside this contract and must be documented as
such; cleanup cannot find every copy or protect its references.

Ignore report/evidence modification times and optional metadata for
age. Every evaluation in a group must have a valid collection-start
timestamp strictly before the cutoff. One newer, future, or malformed
timestamp keeps the entire group. Reports follow their connected
evaluation ages rather than a separately inferred filename age. A
report with no establishable evaluation age is retained unless its
strictly parsed zero-evaluation content satisfies decision 8.

Incomplete or unreferenced evaluations can form standalone groups only
after the complete managed inventory proves no report references them.
All activity, age, confinement, and access checks still apply. Do not
prune empty labels, results roots, or the report root. The evaluation
member includes supporting files without declaring every file evidence.

### 3. Lock the existing workspace directory

On Linux and macOS, open the existing workspace directory and use a
nonblocking kernel `flock` on that directory descriptor through the
platform backend. Vendored `golang.org/x/sys/unix` supplies this API
for both release architectures on each operating system. Validate
directory-lock behavior with real subprocess tests on both platforms.
This avoids creating a lock file during preview or before cleaning old
workspaces. Resolve aliases and pin directory identity consistently;
different path spellings of the same directory must contend.

Use shared access for provider-starting scan/generate operations and
exclusive access for cleanup. Use exclusive access for get's parent
artifact invalidation/removal and init's configuration initialization,
with acquisition before their workspace mutations. Acquire each
command's access once; nested generation during scan reuses access
instead of reacquiring it. Never upgrade a shared lock in place.

Hold scan protection from before provider startup through all report
writes and confirmed provider shutdown. Arrange defer ordering so
provider cleanup runs before access is released. A busy command fails
promptly with the workspace and conflicting-operation explanation.
Different workspaces continue operating independently.

Support local ext4, XFS, Btrfs, and tmpfs on Linux and APFS on macOS
as the baseline filesystem matrix. Reject other filesystem types for
cleanup, including network, FUSE, overlay, and HFS+, until equivalent
semantics are explicitly validated. Distinguish an unsupported
filesystem or unsafe mount layout from an unsupported OS: a normal
APFS workspace on macOS must support cleanup in this increment.
Refuse cleanup if locking or confined traversal is unavailable,
without making Linux-only syscalls a prerequisite on macOS. Existing
commands on other platforms retain their existing behavior. Within
either supported environment, scan/generate coordination failures must
stop provider startup rather than silently run unprotected.

Alternatives rejected: modification-age grace periods, process-list
checks, metadata checks, and renaming evaluations alone do not exclude
writers. Provider-side coordination would broaden repository scope.
Creating a conventional lock file during preview violates its
non-mutating behavior.

### 4. Preserve uncertainty after host interruption

A kernel lock owned only by the host can disappear before an orphaned
provider stops. Before starting any provider, write a private,
uniquely named host activity record under
`.complytime/coordination/operations/` while holding shared access.
Persist the record before provider startup. Remove only this
invocation's record after all its providers are confirmed stopped;
handled failures can remove it after the same confirmation.

Include the operation type, start time, canonical workspace identity,
and available host/provider process identifiers for diagnosis. Avoid
secrets, credentials, and full process environments. Recorded process
identifiers are diagnostic hints, never authority to kill a process or
declare an operation inactive.

Cleanup takes exclusive access, then checks for unresolved records.
Because live supported invocations retain shared access, a remaining
record is sufficient reason to refuse deletion. Malformed, unreadable,
or unsafe coordination state also causes refusal. Do not use PIDs,
timeouts, or provider metadata to discard records automatically.

Legacy workspaces have no such records and need no migration. These
records track activity by the updated host, not eligibility of old
evaluation directories. They do not certify that independent callers
are absent; that remains the accepted compatibility limitation.

The first increment has no force override or automatic process-killing
recovery command. It must provide the following manual recovery path
in the error message and in `docs/EVIDENCE.md`:

1. Identify the workspace and exact unresolved record paths. State that
   cleanup deleted no evidence and leave the records intact.
2. Pause scheduled jobs and prevent new scans against that workspace.
   Stop the affected hosts, providers, and provider-launched tools.
   The process details in the record can help diagnosis but do not
   prove that all writers have stopped.
3. If stopping all writers cannot be established confidently, restart
   the machine or VM that owns them, or stop the complete isolated
   container environment containing them. Restarting a terminal, the
   complyctl command alone, or an unrelated container is insufficient.
   Prevent automatic job restarts. If other machines or environments
   can write the workspace, stop those writers too or do not proceed.
4. After establishing that writers are stopped and new scans remain
   paused, manually remove only the exact unresolved activity records
   identified by the error. Do not remove the coordination directory,
   evidence, configuration, or unrelated files. This is an operator
   assertion of exclusive control, not proof supplied by complyctl.
5. Rerun cleanup preview, then explicit cleanup after reviewing it.
   Normal workspace locking still applies; record removal is not an
   override for a live updated host's lock.

For malformed or unreadable records, identify the affected path without
trusting its content, retain the same recovery conditions, and do not
generate shell commands from untrusted record fields. A successful
recovery of one record must not remove records of other operations.

Error output must name the recovery documentation section, not end at
"workspace busy". For example, its meaning should be:

> Cleanup is blocked by an interrupted scan. No evidence was deleted.
> Unresolved activity record: [the exact validated record path].
> Stop all writers and pause new scans before removing that record.
> If writer shutdown is uncertain, restart the complete writer
> environment first. Restarting a terminal is not sufficient.
> See the interrupted-scan recovery section of the evidence guide,
> then rerun cleanup preview.

Do not automatically kill processes from recorded PIDs: they may have
been reused, and terminating one provider does not prove that all its
external tools have exited. Preserve the record whenever provider
shutdown cannot be confirmed.

An inherited provider lock descriptor was considered, but an unchanged
provider has no obligation to retain unknown descriptors. A persistent
host record avoids making that assumption. It favors refusal after a
crash over risking deletion of active evidence.

### 5. Preview follows the deletion path without writes

Validation, workspace resolution, directory locking, activity checks,
complete report discovery, grouping, age decisions, and whole-group
preflight are shared with execution. Only the final removal action
differs. Preview never initializes
coordination files, provider state, or workspace configuration.

Root command hooks must not initialize file logging for clean preview;
debug diagnostics go to stderr. Cleanup does not load providers,
resolve policies, contact registries, or require a valid policy config
to remove otherwise recognized accumulated evidence.

Human/plain text MUST show workspace and concise report/evaluation
totals: deleted and kept for execution, would-delete and kept for
preview. Preview MUST clearly say no deletion occurred. Ordinary age
retention MUST use a plain age reason, never a `Blocker` label. Full
paths, stable group/member detail, exclusion detail, and removal
progress belong in `--verbose` text. Exact UTC cutoff and capture time
MUST remain available in verbose text and JSON. Generic safety and
platform reference text belongs in help and evidence documentation,
not repeated on successful runs. Help MUST retain irreversible
report/evidence deletion and non-transactional failure warnings.
Every invocation discovers its own candidates under exclusive access.

Explicit plain-text example for one too-new evaluation and report:

```text
Workspace: /home/analyst/workspace
Nothing to clean: no report/evaluation groups qualify for deletion.
Retained (includes blocked): 1 report file, 1 evaluation directory.
Reason: evaluation newer than the 30-day cutoff.
```

The displayed reason MUST distinguish newer, equal-cutoff, and future
timestamps. Summary counts MUST count unique report files and
evaluation units, not groups or contained evidence files. Partial
evaluations MUST NOT count as fully deleted or wholly kept; summaries
MUST identify partial/failed members separately. Preview MUST NOT
count planned removals as actual deletions.

Safety, access, discovery, and partial-removal failures MUST remain
actionable in default text and JSON, even alongside ordinary age
retention. Rendering MUST NOT stop after the first age reason and
hide an already-known safety failure. Name affected paths/members,
retained groups, actual partial loss, and recovery steps where needed.
This is presentation of service findings, not a new preflight policy.

### 5a. Versioned output and command-local validation errors

`--format` MUST accept `human`, `text`, and `json`, with decision 9's
doctor-compatible default resolution. `--verbose` affects human/text
detail only; it MUST NOT filter JSON
fields or change the schema or outcomes. The service MUST own typed
statuses, reason codes, exclusions, and removal progress. Renderers
MUST NOT infer outcomes by parsing English errors or reason strings.
This follows separation of concerns; presentation changes MUST NOT
change service selection, deletion ordering, or exit decisions.

JSON schema version 1 MUST contain these top-level fields on success
and failure, with UTC timestamps serialized as RFC 3339 strings:

- `schema_version`: integer `1`.
- `mode`: `preview` or `execution`, null only if intent is unreadable.
- `workspace`: resolved absolute path, or null if unresolved.
- `captured_time` and `cutoff`: exact service times, null if unknown.
- `totals`: null before inventory, otherwise an object with `reports`
  and `evaluations` objects, each containing `deleted`, `kept`,
  `would_delete`, `partial`, and `failed` counts. Unknown counts MUST
  be null, not fabricated zeroes. Partial/failed counts MAY overlap;
  deleted and kept MUST count only complete member outcomes.
- `groups`: stable ordered group objects with `id`, `status`,
  `reasons`, `members`, `removed_paths`, and `error`.
- `exclusions`: ordered objects with `path`, `status`, and `reasons`.
- `removed_paths`: exact workspace-relative paths actually removed,
  in removal order, including contained paths removed before failure.
- `error`: null or an object with `code`, `message`, `paths`,
  `recovery_steps`, and `causes` for combined underlying errors.
- `path_bytes`: always an object, `{}` when empty, carrying lossless
  path metadata under decision 5b; this is additive in version 1.

Members MUST have `path`, `kind` (`report`, `evaluation`, or
`metadata` under decision 8), `status`,
`reasons`, `removed_paths`, and `error`. Group/member errors MUST use
the top-level error shape, or null when no error applies.
Group/member status values MUST be
`would_delete`, `deleted`, `kept`, `blocked`, `partial`, or `failed`;
exclusions MUST use `excluded`. Each reason MUST carry a stable
`code`, human `message`, and affected `paths`. Centralized codes MUST
distinguish ordinary age outcomes from safety, access, discovery,
coordination, and removal failures. A group MAY have multiple reasons.
Messages MAY evolve without changing code meaning. Group membership
MUST remain available after partial execution. Group and top-level
errors MUST expose known failures without requiring English parsing.

Unknown inventory arrays MUST be null; known-empty arrays MUST be
empty arrays. Known partial inventories MUST retain discovered
entries, with unknown totals null and a discovery error explaining
incompleteness. Known no-removal progress MUST be an empty array even
on validation failure. Unknown workspace, times, or totals MUST NOT
be fabricated by reading workspace state merely to render an error.

JSON MUST be exactly one stdout document, followed by a newline,
without banners, progress lines, usage text, or debug diagnostics.
Diagnostics MUST use stderr only, without creating files. Buffering
the final result before encoding avoids progress document streams.
`--verbose --format json` MUST retain the same complete schema.

Missing required age, bad arguments, invalid age/format, and flag
parse errors MUST use this envelope when JSON intent is readable.
Use clean-local argument validation and a clean-local flag-error
handler, plus narrowly scoped error-output suppression if required.
A broad root-command rewrite or changes to other commands are out
of scope. Normal Cobra parsing MUST remain authoritative for errors.

For error rendering only, inspect clean's raw argument tokens before
the first literal `--`, including tokens after an invalid argument
or flag. Recognize exact `--format=json` and `--format json` forms;
for repeats, the last explicit format occurrence wins. A missing
value or value beginning with `--` is unreadable, not JSON intent.
An invalid or unreadable final format MUST fall back to stderr text
errors. Tokens after `--` MUST NOT select format. This narrow lexical
rule MUST NOT repair invalid arguments or allow service execution.
Requested mode follows readable `--dry-run` Boolean intent; invalid
Boolean intent MUST yield null. Early parse errors MUST NOT enter
workspace hooks or initialize logging. Root error/usage printing MUST
NOT append another stdout document or replace the structured result.

On stdout write failure, return nonzero and preserve both the write
error and any underlying service error. Do not retry with a second
JSON document or turn partial cleanup into apparent success. Emit
available recovery instructions and exact partial progress to stderr,
even without verbose, when stderr remains writable. Output failure
MUST NOT trigger rollback, retries of deletion, or new exit semantics.

### 5b. Preserve Unix path bytes without changing eligibility

The user approved an additive `path_bytes` field in schema version 1
after a Linux partial-removal probe confirmed that distinct filenames
`proof\xfe` and `proof\xff` become the same display string when JSON
replaces invalid UTF-8. These denote raw bytes, not backslash text.
Rejecting those otherwise eligible files would change selection and
is not an accepted alternative. Changing all path strings to objects
or base64 would break existing consumers. Keep the existing strings
and add one lossless metadata object (Composability and separation of
concerns).

The service MUST own `path_bytes` as a map from RFC 6901 JSON Pointer
strings to standard RFC 4648 base64 strings. Encode the exact original
path bytes, including separators and absolute/relative spelling already
owned by the outcome, with the standard `+/` alphabet, required `=`
padding, and no line breaks. Do not use URL-safe or unpadded base64.
An entry MUST exist if and only if that known path occurrence contains
invalid UTF-8. An entry's decoded bytes MUST be authoritative for its
referenced occurrence; without an entry, the existing JSON string is
authoritative. Valid UTF-8 strings, including literal U+FFFD, MUST
remain unchanged and MUST NOT receive entries. Invalid UTF-8 display
strings retain the existing JSON replacement behavior and MUST NOT
be used as filesystem identity when metadata is present.

The complete path-field coverage is:

- `/workspace`, when known.
- `/groups/<g>/id`, because the current group ID is a member path.
- `/groups/<g>/members/<m>/path` and `/exclusions/<e>/path`.
- Each reason's `/paths/<p>` element beneath group, member, and
  exclusion `/reasons/<r>` arrays.
- Each error's `/paths/<p>` element beneath `/error`,
  `/groups/<g>/error`, and `/groups/<g>/members/<m>/error`, including
  every descendant reached through repeated `/causes/<c>` segments.
- Each `/removed_paths/<p>` element at the top level, within every
  group, and within every member, in actual successful unlink order.

Angle-bracket symbols above stand for zero-based decimal array indexes,
not literal pointer text. Record every occurrence independently, even
when several fields contain the same bytes. For example,
`/groups/0/members/1/removed_paths/0` identifies the first removal of
the second member in the first group. Do not encode ordinary messages,
recovery instructions, reason/status codes, or non-path identifiers.
Never extract paths from those strings or infer paths from key names.

Pointers MUST use RFC 6901 string form, not URI fragments. Encode each
object-member token by replacing `~` with `~0`, then `/` with `~1`;
join tokens with `/`. Use zero-based decimal array indexes without
leading zeroes or `-`. Filename bytes belong only in values, never in
pointer tokens. Every entry MUST resolve to an existing path string
in the final document, not a null, container, missing field, or entry
inside `path_bytes`. Tests MUST cover nested pointers, recursive
causes, and token escaping with synthetic object keys containing
`~` and `/`; current fixed path-field keys need no escapes. Filename
characters MUST NOT alter the pointer structure.

The service MUST construct metadata from its raw path values after
finalizing outcome membership and array order, before lossy JSON string
conversion. Refresh metadata for the final envelope, including known
error paths on early failures. Renderers MUST serialize service-owned
metadata without path classification, message parsing, filesystem I/O,
or new discovery. Unknown context stays null; known-empty inventory
and removal arrays stay empty. `path_bytes` MUST always be a known
object, never null or omitted, including validation failures. Unknown
or entirely valid UTF-8 paths therefore yield `{}`. Serialize entries
in lexical pointer-key order for deterministic metadata encoding.
The service MUST NOT reorder outcome or removal arrays for this map.

Independent wire tests MUST lock this additive field, `{}` versus null
or absence, exact pointer targets, standard base64, repeated/nested
paths, unchanged valid UTF-8 strings, early-error nulls, and distinct
invalid UTF-8 paths removed before an injected later failure. Metadata
MUST preserve original bytes and exact partial-removal order without
claiming failed removals succeeded. This path-byte addition MUST NOT
change eligibility, grouping, safety, deletion, coordination, exit,
or native-verification gates. This specification MUST be reviewed,
validated, committed, and published before implementation.

### 6. Confine removal and revalidate candidate identity

Anchor operations to the opened workspace, approved provider roots,
and recognized report files under `.complytime/scan/`.
Use descriptor-relative, no-follow traversal and deletion, with
candidate identity recorded during discovery and rechecked immediately
before removal. Do not rely on string-prefix checks or validation
followed by an unconstrained `RemoveAll` of a user-derived pathname.

Both backends must implement beneath-root, no-follow traversal and
mount-boundary exclusion. Linux uses `openat2` resolution constraints
and mount-instance identity checks, including bind mounts, rather
than relying only on device IDs. If required Linux facilities are
unavailable, refuse rather than use unconstrained path traversal.

Darwin uses component-by-component `openat` with `O_NOFOLLOW` and
`O_DIRECTORY`, no-follow `fstatat`, and `unlinkat` relative to retained
directory descriptors. Check `fstatfs` identities and the platform
mount table to exclude nested mounts, including mounts that report
the same filesystem identity. Device or filesystem identity equality
alone is not proof that no nested mount exists. Validate the mount
table against the opened canonical workspace and recheck for changes
before removal. Refuse when mount identity or layout is ambiguous.
Darwin must not call a Linux-only helper or silently skip confinement.

The supported operating mode holds exclusive complyctl access and
requires a stable filesystem namespace during deletion. Independent
external writes, administrative mount changes, or moving managed
directories while cleanup runs are outside that operating mode on
both platforms. Neither OS supplies an inode-conditional unlink through
these APIs. Do not claim atomic protection against an arbitrary writer
between the final identity check and unlink. Detect observed namespace
changes and refuse further affected removal; do not treat a sequence
of pathname checks as equivalent to descriptor-relative confinement.

Preflight every member of a complete group before its first deletion:
all reports, complete evaluation contents, age, ownership/identity,
safe traversal, and detectable access restrictions. Check parent
directory permissions and platform ACL, sticky-bit, immutable, and
read-only restrictions where applicable; file readability alone does
not determine unlink permission. None of these checks guarantees a
future filesystem operation will succeed.

A known inaccessible member, symlink, mount, special file, or other
failed safety check retains the entire group, byte-for-byte. Do not
delete the group's eligible old members while skipping a blocked
member. A missing required evidence file is an incomplete group, not
a reason to delete the surviving report. Unexpected device, socket,
or FIFO entries block the group. Revalidate identities while removing
through confined handles; do not expand authority through coordinates.

Once a group passes preflight, delete evaluation members first, then
its managed report variants. Start report deletion only after all
group evidence removals have succeeded. On the first unexpected
removal error, stop that group and retain its remaining members.
If evidence deletion fails, no report deletion for that group starts.
An error during report removal may leave only some reports present;
report exactly which members were removed and which remain.

Deletion is not transactional. An unexpected I/O or permission change
after preflight can leave partial progress. Report the group as failed
with a partial-deletion warning, return nonzero, and continue only
independent fully preflighted groups. Do not promise rollback, attempt
to invent replacement evidence, or claim all-or-nothing disk mutation.
Normal age exclusions, no matches, and repeated successful cleanup
return zero; unsafe discovery, access failures, and removal errors do
not. An unresolved partially removed group remains protected on later
invocations rather than becoming an excuse to delete its reports.

### 7. Test the behavior and retain existing gates

Use temporary synthetic workspaces and a fixed clock for eligibility
and deletion tests. Include AMPEL, OPA, and OpenSCAP names and labels;
existing evaluations; missing metadata; incomplete outputs; symlinks;
replaced entries; permission failures; and excluded workspace content.
Cover existing YAML/JSON logs and Markdown/OSCAL/SARIF associations,
shared evaluations, transitive groups, cross-second filenames, naming
collisions, malformed reports, unresolved variants, missing evidence,
and references outside approved roots. Verify blocked groups remain
byte-identical, including old evidence that individually qualifies.
Verify fully eligible groups lose both evidence and reports. Inject
an unexpected failure after the first removal to distinguish preflight
retention from accepted partial runtime failure. Check report removal
never starts after evidence removal fails.

Use separate processes and barriers for real kernel-lock assertions,
not sleep-based timing or goroutines alone. Cover both command orders,
workspace aliases, independent workspaces, late report publication,
normal error paths, and a killed host with unresolved activity.
Verify the recovery error identifies exact records and gives the
required steps. Simulate operator recovery only after test-controlled
writers have exited; assert that other records remain blocking and
that removing a record never bypasses a live host lock.
Exercise the unchanged-provider path without modifying the provider
repository. Use stored-layout fixtures to test macOS cleanup even when
a particular provider executable is unavailable there; provider
availability must not prevent cleaning existing evidence. Run shared
behavioral tests and platform-backend tests on real Linux and macOS
kernels, including APFS on macOS. Cover both amd64 and arm64 release
targets. Cross-compilation checks do not replace runtime verification.
Tests must distinguish unsupported facilities from passing assertions,
and destructive tests must never target a developer's accumulated
evidence.

Required implementation checks come from the current CI workflows:
unit, E2E, integration, and cross-repository evidence checks. Add local
build, lint, and vet. Preserve API compatibility and existing mapping,
schema, and released-host assertions when running live cross-repository
tests. Do not change gates to accommodate this feature.

Current CI provides Linux validation only. Require recorded macOS
runtime results from a macOS runner or development machine before
marking the implementation complete. Unavailable macOS infrastructure
is missing validation, not a passing check or permission to ship a
Linux-only cleaner. CI changes remain outside scope except for the
feature-specific Packit/TMT addition and explicit RPM smoke-plan
selection in decision 7a. Existing gates MUST remain unchanged.

### 7a. Isolate real Linux mount tests and require native evidence

This decision implements the user-approved PR #991 item 1 without
changing removal behavior. Comparison with `upstream/main...HEAD`
shows the entire `internal/evidencecleanup/removal_linux_test.go`
file is new in this PR. Selecting an initial home for these new
tests is not weakening an established gate. No existing threshold,
quality gate, CI gate flag, or agent setting MAY change.

Move only `TestRemovalLinux_NestedMounts`, `runRemovalMountHelper`,
and their exclusive constant/imports into
`internal/evidencecleanup/removal_filesystem_linux_test.go`, with
`//go:build linux && filesystem`. Keep
`TestRemovalLinux_UnavailableFacilities` in the default Linux suite.
Shared fixtures MUST remain usable without the opt-in tag. Do not
reclassify other tests or replace real mounts with simulated results.

Retain all 12 combinations: `bind`/`tmpfs`, `prepare`/`held`, and
`root`/`unit`/`nested`. Each child MUST create its own synthetic
fixtures in private user and mount namespaces, with private mount
propagation. Pass only bounded scenario selectors, never deletion
paths, across the process boundary. Preserve assertions that prepare
or held removal refuses the mount, mounted bytes remain unchanged,
the outside sentinel survives, and the workspace matches its prior
snapshot after unmount. Setup, namespace, mount, assertion, and
cleanup failures MUST fail the test; no facility-based skip is allowed.

Add Linux-only `make test-filesystem`, backed by a focused runner.
It MUST reject non-Linux execution and test the source checkout's
`./internal/evidencecleanup` package with the `filesystem` tag and
exact top-level test selection. Each invocation MUST attempt both
modes in order: `CGO_ENABLED=1` with `-race`, then `CGO_ENABLED=0`
without `-race`. Both MUST use `-count=1` and `-mod=vendor`. Preserve
both exit statuses even if the first run fails; any failure MUST
make the overall target fail.

The runner MUST retain test and child output for both modes. Verify
the expected top-level test and all 12 named leaf scenarios actually
ran and passed in each mode, including each private child's expected
test. Missing or skipped execution and zero-work children MUST NOT
produce success. A generic `PASS` substring or package success is
insufficient. Use the existing test tooling; a new test framework
is not required.

Retain logs and a manifest containing each command, mode, exit
status, scenario result, source revision and dirty state, distro,
Go version and relevant Go environment, kernel, architecture,
SELinux state, and relevant namespace limits/availability. Record
unreadable environment probes as such; do not infer availability
from root identity. Capture only relevant values, not full process
environments or secrets. Test output MUST survive failed runs.

Add `plans/test-filesystem.fmf` with source-checkout execution of
`make test-filesystem`, prerequisites `make`, `golang`, `gcc`, and
`glibc-devel`, and retained test artifacts. It MUST NOT run the
installed RPM as a substitute. Use distro Go with `GOTOOLCHAIN=local`:
`go.mod` currently requires Go 1.26.11. The user confirms Fedora
43/44 provide 1.26.11 and Fedora 45 provides 1.27.4; detect and record
rawhide's version rather than assuming it. Record actual versions on
every target and fail on incompatibility; do not lower `go.mod` or
silently download a replacement toolchain.

In `.packit.yaml`, add an independent `job: tests` with
`trigger: pull_request`, `identifier: filesystem`, `skip_build: true`,
and `tmt_plan: ^/plans/test-filesystem$`. Limit it to the existing
Fedora 43, 44, 45, and rawhide x86_64 targets. It MUST run
automatically, not require a comment or manual trigger. Preserve
existing RPM build and smoke-test jobs, target sets, and CentOS
Stream 9/10 configuration. Give test jobs distinct identifiers and
set the existing smoke job's selector to
`^/plans/test-RPM-provide-content$`. Verify each job selects exactly
its intended plan, without duplicate filesystem execution on Fedora
or any filesystem execution on CentOS.

The official [Packit Testing Farm configuration][packit-tests]
documents `identifier`, `tmt_plan`, and `skip_build`; it supports this
separation without a new Copr build dependency. Do not alter global
root logging, privilege policy, SELinux enforcement, namespace
settings, or unrelated CI to manufacture a pass. A target lacking
required facilities is a failed run requiring diagnosis.

Implementation validation MUST include default-suite inclusion and
exclusion checks, false-green checks, strict spec validation, FMF/TMT
and Packit configuration validation, and unchanged RPM smoke-plan
selection for Fedora and CentOS. Assess documentation impact on the
existing testing guidance, AGENTS, README, and changelog during
implementation, not by adding aspirational pages in this spec phase.

External verification MUST retain actual native Testing Farm results
for all four Fedora x86_64 targets, each with all 12 scenarios in
both modes. Configuration validation or a submitted job is not a
native pass. Failures and missing runs MUST remain failures or
missing evidence. The maintainer requires these actual new checks
before merge. Maintainers MUST verify that the checks run and retain
their results through the existing review process; this work MUST
NOT change GitHub settings or create issues, comments, or PRs.
This requirement is separate from task 5.4's Linux/Darwin, amd64/arm64,
and baseline-filesystem runtime matrix, which remains open.

[packit-tests]: https://packit.dev/docs/configuration/upstream/tests

### 8. Proven report bindings and single-owner diagnostics

This confirmed follow-up addresses the user's two failed scan reports
(JSON and Markdown), successful reports, and orphan evaluations. It
supersedes only the earlier evaluation-only eligibility restriction
for strict zero-evaluation reports and repetitive presentation.
Shared scan locking, startup preconditions, provider-file ownership,
secondary-format exit behavior, native obligations, safety gates,
and historical task states remain unchanged.

#### Source findings and bounded integration

`resolveReportEvidence` appends the no-age reason, and `preflightGroup`
adds it again. Preflight MUST be the sole age-decision authority,
using typed reason codes and path identity, not English comparisons.
Use typed check identity plus exact affected paths to distinguish
independent checks with the same broad code. Do not collapse distinct
causes merely because both are `discovery_failure` for the same file.
`observeInventory` copies a global failure into each group/member;
`writeOutcome` eagerly builds text even for JSON. Both MUST change
within this deduplication work. The separate unsupported-filesystem
scaling-fixture advisory remains open unless a meaningful regression
test requires its repair; no general fixture refactor is authorized.

`main.go` logs then prints returned errors. Clean's renderer MUST mark
an error already reported only after the selected output fully writes.
A clean-scoped wrapper/query MUST retain `Unwrap` and `errors.Is/As`.
The entrypoint MUST skip both duplicate sinks only for that marker,
while still exiting nonzero. Unrendered errors, encoding failures,
short writes, and failed writers MUST NOT gain that marker. Available
progress/recovery MUST fall back to writable stderr without retries.
Other commands MUST retain their current behavior. Cobra suppression
alone cannot fix this entrypoint defect.

Nonverbose human/text MUST use stable `[FAIL]` actionable diagnostics,
not recursive error-graph dumps. Each affected full path MUST appear
once in the diagnostic listing, with concise distinct causes and
recovery once. Assign stable local member/reason labels when several
causes need the same path. Group labels MUST NOT repeat a path-derived
group ID as another failure. Escape controls in all untrusted text.
Workspace and preview notice remain visible. Routine age retention
MUST have no path listing or warning label. Count report files and
evaluation directories, never guessed scans or filename groups.

Text MUST label retained totals as including blocked members; failure
counts are overlapping diagnostics, not another disjoint outcome.
Partially removed members MUST NOT count as wholly retained/deleted.
Verbose MUST add ordered complete membership, cutoff/capture times,
exclusions, exact removal progress, and distinct reasons/recovery at
one owning level. It MUST NOT repeat group/member/top-level failures.
Where membership and progress refer to the same path, local labels
MAY avoid restating it. Default failures MUST preserve actionable
paths and exact partial-removal order even when this needs more lines.

Keep one complete global discovery error at envelope `error` only.
Group/member `error` MUST be null for that shared failure unless a
distinct local failure exists. Their bounded typed reasons MUST use
`discovery_failure`, message `inventory incomplete; see /error`, and
only their own affected paths. This references the existing envelope
without a new wire reference field. Preserve all individual causes
and paths in the global error and raw Go error chain. JSON MUST NOT
render text first. Observation and encoding space MUST be linear in
inventory size plus distinct error detail, not their product.

#### Metadata location and exact version 1 schema

Use `internal/reportpublication/` for pure shared types and validation.
Keep filesystem persistence in narrow `workspacecoord.Access`
capabilities, reusing its rooted coordination handles and identity
checks rather than building a second confinement implementation.
Cleanup retains its existing native mount/preflight/removal guards.
No package cycle or general filesystem framework is needed.
Persist one manifest per existing `withProviderOperation` scan interval
at `.complytime/coordination/report-publications/<scan_id>.json`.
One CLI invocation scanning several policies currently creates several
such intervals; do not mislabel their count as a scan summary.
Reuse the activity's random ID and single UTC `StartedAt` through a
narrow typed accessor, retaining them on `providerOperation`. Do not
parse `Activity.Path` or recapture scan time. The manifest is durable
publication metadata, NOT an activity record. `CompleteNormal` MUST
remove only the activity record, never the publication manifest.

This location separates metadata from Gemara/CUE report discovery.
Existing rooted coordination directory creation can be reused, but
there is no existing publication capability API to reuse instead.
Putting JSON under `.complytime/scan/` would currently classify it as
an unknown managed report. Do not add Gemara extensions or repurpose
`Metadata.Date`; it is not a typed scan-start field.

All keys below are required, exact-case, and non-null:

- `schema_version`: integer `1`, independent of cleanup's version.
- `scan_id`: the activity's 32 lowercase hex random identifier;
  the basename MUST match it exactly, with `.json` suffix.
- `started_at`: nonzero UTC RFC 3339 timestamp with `Z`, preserving
  captured fractional precision; this is scan start, not publish time.
- `reports`: nonempty ordered array of objects, each containing only
  `path`, `format`, and `sha256`.
- Report `path`: exact workspace-relative slash path returned by the
  writer, beneath `.complytime/scan/`, with recognized managed name.
- Report `format`: `evaluation-log-json`, `evaluation-log-yaml`,
  `markdown`, `oscal`, or `sarif`; adapter/name/content MUST agree.
- Report `sha256`: exactly 64 lowercase hex characters for the entire
  closed file's bytes, without an algorithm prefix.

Reports retain actual successful publication order. There is no
evaluation-unit field or assertion that no provider files were created.
No policy/target filename inference, PID, environment, provider error
prose, or secret belongs in metadata.
SHA-256 detects changed bytes; it is NOT cryptographic authentication
against a malicious workspace owner able to replace both files.

#### Capture successful reports and publish last

Keep existing shared scan/generation access and cleanup's exclusive
access, with no new unresolved-activity startup precondition. Ordinary
same-workspace scans MUST remain able to overlap. Hold existing scan
protection through report and manifest publication, confirmed provider
shutdown, and activity completion. Cleanup cannot enter during that
interval. Platforms without workspace coordination retain existing
scan behavior without cleanup-authorizing publication metadata.
Random per-operation IDs and atomic no-clobber publication separate
concurrent report sets without serializing scans. Do not perform a
directory census/diff or claim provider allocation ownership.

Pass one publication collector through report orchestration. Existing
formatters return paths; narrow CLI wrappers MUST retain those paths
instead of discarding them. Collect every successfully closed output
across targets before committing ONE manifest for that actual report
set, not the set of requested formats or targets. Include only exact
successful writer returns; failed or partial outputs MUST NOT be
listed. Every listed output MUST close successfully, validate its
serialization, and hash through a pinned no-follow descriptor.
Publication serialization validation is not cleanup eligibility:
SARIF can publish successfully while its cleanup adapter still refuses.
Report creation MUST refuse existing destinations rather than truncate
an earlier publication, including same-second/concurrent collisions.
Use a narrow no-clobber writer seam, not a formatter architecture
rewrite. A collision follows that writer's existing error policy:
mandatory output failure returns an error; secondary failure warns.

Secondary format errors MUST keep existing best-effort warnings,
remaining-format attempts, and exit behavior. This includes OSCAL's
zero-evaluation conversion rejection. A failed secondary output MUST
NOT prevent a manifest for other successfully closed outputs or turn
its warning into a nonzero exit. Publication MUST leave any partial
managed file unclaimed. Ordinary inventory MUST inspect it and fail
closed on malformed/uncertain content as before; do not change legacy
rules for unclaimed but valid content. A manifest MUST NOT suppress
an inventory failure, bound its scope by assertion, or imply all
requested outputs succeeded.
SARIF may be recorded, but remains ineligible for cleanup.

Mandatory report errors and provider operational errors retain their
original nonzero semantics. Neither prevents a manifest for a nonempty
set of already successful outputs after normal provider shutdown.
If no output completed, do not create an empty manifest. Failure to
validate/hash a listed candidate or persist metadata is a distinct
metadata failure: commit no manifest for that set, return nonzero,
and preserve any original error. Do not reclassify a failed secondary
writer as a metadata failure solely because its path is unavailable.

After provider shutdown, revalidate all collected successful
report identities/bytes and publish metadata LAST: private same-dir
temporary file, mode `0600`, directory `0700`, write/sync/close,
atomic no-replace publication, then directory sync. Fail on an
existing scan-ID destination. Do not expose partial JSON as committed
metadata. On failure retain reports safely and return contextual
errors; if directory sync fails after publication, report uncertain
durability without claiming an incomplete set became valid. A crash
before commit leaves zero-evaluation reports retained; nonzero reports
still follow existing complete-inventory/reference checks. Interrupted
activity still blocks cleanup. Uncommitted temp files MUST NOT become
cleanup targets or silently certify completion. Keep access through
manifest publication, activity completion, and teardown errors.

#### Validate bindings before age, grouping, or removal

Inventory MUST bound report plus metadata input together: reuse the
8 MiB per-file, 256 MiB aggregate, 10,000 entry, and 64 nesting limits.
Bound each manifest's reports array to 10,000 entries.
Reject unknown versions/fields, duplicate or case-fold-equivalent
keys, trailing documents, invalid types, null required values,
unpaired JSON surrogate escapes,
duplicate paths, duplicate scan IDs, and overlapping report
claims across manifests. Shared report-derived evidence
references remain legal transitive edges, not duplicate ownership.
Reject invalid UTF-8, NUL, control characters,
backslashes, absolute paths, empty/dot/parent components, repeated
separators, and noncanonical spellings in manifest path values.
Manifest paths are a strict new format; existing evidence filenames
and cleanup `path_bytes` behavior MUST NOT be narrowed. Quote rejected
raw paths safely and preserve byte diagnostics via `path_bytes`.

Use existing reason categories: `discovery_failure` for schema,
binding completeness/conflict, stale hashes, or missing zero-log age;
`safety_failure` for unsafe paths, identities, aliases or mounts;
`access_failure` for permissions; `coordination_failure` for activity;
and `removal_failure` for failed unlinks. Valid newer/equal/future
starts use `age_newer`, `age_at_cutoff`, and `age_future`. Existing
invalid evaluation timestamps retain `age_invalid`; an invalid
manifest timestamp is malformed metadata, not routine age retention.
Keep distinct raw causes and typed check identities within categories.

Validate all parents, metadata, and bound report identities
with existing no-follow, no-hardlink/alias, same-filesystem and native
mount checks. A manifest can bind only recognized managed reports,
never evaluation units, arbitrary files or new deletion roots.
Hash and parse the SAME pinned report bytes.
Keep report semantics authoritative: unresolved/missing mappings,
malformed evidence, missing required files, unsupported SARIF, and
all other blockers remain blockers despite valid hashes.

A validated manifest joins only its proven report set and metadata
into the transitive group. Existing strict report references establish
all evaluation edges exactly as before; union those edges with the
report set, never replace or infer them from metadata. For a strictly
parsed EvaluationLog with an explicitly empty `evaluations` array,
or Markdown embedding that log, use manifest start as its age. A
missing/null array is malformed, not zero evaluations. Zero resolved
unit paths MUST NOT imply zero evaluations: assessments, evidence,
ambiguous/missing/invalid references MUST NOT gain this fallback.
Retain this distinction as typed parsed-report state, not the number
of resolved unit paths. `Group.Eligible` currently requires evaluation
members; permit a report-only group only when every report has this
validated age authority and all other checks pass. Nonzero logs
and their supported companions MUST still derive age from ALL relevant
evaluation collection starts; the manifest supplies no fallback.
All connected report/unit age sources MUST be strictly before cutoff.
Newer, exact-cutoff, future, or invalid
sources keep the entire group. Missing metadata on legacy zero logs
remains an actionable no-age blocker, once; no retagging or backfill.
Unreferenced recognized evaluations, including operational-failure
orphans, remain independent groups under existing complete-inventory
and unit collection-start rules. Never associate them to a manifest
by timestamps, directory differences, naming, or presumed operation.

Missing bound reports, stale hashes, conflicting claims, or malformed
metadata MUST fail closed in preview and execution. Preserve the
complete affected closure when independently validated paths bound
it; an invalid manifest cannot itself prove an exhaustive scope.
When relationships cannot be bounded, use existing global inventory
refusal before mutation, not partial authorization. Absence of the
metadata directory is normal for legacy inventory. No activity record
is required to remain after successful publication.

#### Auxiliary outcome category and removal

Choose `OutcomeMember.kind = metadata` as an explicit additive value
in cleanup schema version 1, retaining all existing member fields.
No new total or scan-count field is needed. Totals MUST switch on
kind explicitly and exclude metadata from reports/evaluations.
`outcomeTotals` currently defaults every non-report kind to evaluation;
replace that fallback with explicit kind dispatch. Metadata MUST NOT
enter any report/evaluation artifact count or invented scan total.
Kept includes wholly retained blocked members; failed MAY overlap
kept for their diagnostics, as it already does. Document this rather
than silently changing totals. Existing unknown/null meanings remain.

Preflight metadata and every group member before any deletion. Pin
metadata identity/content and all binding hashes; recheck identities,
mount layout, and hashes before the first group unlink and each bound
report unlink. Observed change stops affected removal. Retain the
existing stable-namespace limitation; checks are not atomic protection
against an arbitrary malicious writer.
Recheck the manifest's own bytes/identity before its unlink without
requiring already removed bound reports to remain present.
Remove evaluations first, reports second, exact manifests last, in
deterministic path order within each category. Never prune roots or
remove a manifest when any associated evidence/report removal failed.
A metadata unlink failure MUST return nonzero with real partial
progress even if every report/evaluation was removed. Preserve the
manifest on failure where it still exists; later missing bindings
remain blocked, not automatic metadata garbage collection.
Include actual metadata unlinks in member/group/top `removed_paths`
and existing `path_bytes` coverage. Metadata MUST NOT masquerade as a
report or evaluation to make totals look complete. Preview MUST use
the same parsing, hashes, confinement and age checks without writes,
logs, metadata repair, extra clock captures, or timestamp updates.

### 9. Doctor-compatible human status and grammatical counters

This amendment changes presentation only. It supersedes the earlier
text-only default and two-value format set, not service selection,
status/count semantics, publication metadata, coordination, age,
progress, validation authority, logging, or exit decisions. Explicit
text retains its labels/layout except count grammar; JSON version 1
remains unchanged. Existing bounded typed-identity deduplication and
single process-level diagnostic ownership MUST remain intact.

#### Source findings and format resolution

`doctor.go:resolveFormat` accepts `human`, `text`, and `json`. Explicit
valid values win; an empty value selects text only when
`os.Getenv("NO_COLOR") != ""`, otherwise human. Doctor does not test
TTY status. Its human renderer uses the shared passed/failed status
constants (`✅`/`❌`) without ANSI color sequences. Clean currently
defaults to text, accepts only text/JSON, and emits static plural nouns
in `cleanOutcomeSummary`, even for one member.

Reuse that format-resolution contract for clean: unset/empty
`NO_COLOR` gives human; any nonempty value, including `0` or `false`,
gives text when format is omitted or empty. Explicit human wins even
with nonempty `NO_COLOR`, just as doctor does. Explicit text/JSON win
regardless of environment or redirection. No TTY-based switch, new
format alias, new flag, new environment setting, ANSI styling, or
doctor/scan behavior change is included. Extend existing format help
and completion to list the three names.

#### One aggregate human indicator

Preserve the known workspace line first and the preview-only notice.
Human then adds exactly one aggregate heading using the shared glyph:

- `✅ Cleanup preview completed.` or `✅ Cleanup completed.`
- `❌ Cleanup preview failed.` or `❌ Cleanup failed.`

Use the generic failure heading when early mode intent is unknown.
The heading MUST follow the completed service verdict, never a test
for positive deletion counts. Successful no-op, repeat cleanup, and
ordinary age retention remain successful. Any refusal, partial loss,
service error, or auxiliary-metadata failure remains nonzero and
selects failure even if artifact failure counts are zero.

Keep `Retained (includes blocked)` and `failed (overlapping)`, existing
`[FAIL]`/`[KEEP]` detail labels, reason codes, paths, and recovery.
Do not add a second emoji to detail rows or repeat an aggregate
`[FAIL]` label in the heading. Plain text adds no aggregate heading,
emoji, or ANSI sequence. Verbose adds existing ordered detail only;
it does not change status, icon multiplicity, counts, or JSON fields.

#### Early errors and failed output

Extend clean's raw intent probe to recognize human and automatic
default selection without changing Cobra/pflag's validation. Preserve
its readable last-format precedence, `--` boundary, and unknown-mode
handling. Readable JSON intent MUST still emit exactly one stdout
document for early errors; human selection MUST NOT intercept it.

For effective human early errors, emit one sanitized failure heading
and actionable cause on stderr, with no stdout result, guessed totals,
workspace, or timestamps. Explicit/default text keeps existing early
stderr routing. An invalid/unreadable format remains an authoritative
validation error on stderr, without guessing a human or JSON choice.
Help/completion are informational and MUST NOT emit outcome headings.

Only a fully written selected diagnostic output may acquire the
clean-scoped already-reported marker. Preserve `errors.Is/As` and
nonzero exit; the real entrypoint MUST NOT repeat successfully emitted
human early errors through both sinks. Writer/encoding failures stay
unreported by that marker. Human stderr fallback MUST use one red
`Cleanup output failed` heading plus the existing verbose body, never
a green heading copied from an otherwise successful service result.
Text/JSON fallback remains emoji-free; exact actual progress/recovery
and the no-retry rule remain unchanged. A stream may partially write
an attempted heading; it cannot promise transactional delivery.

#### Grammar, implementation boundary, and verification

In both prose formats, exactly one uses `report file` and `evaluation
directory`; zero and larger counts use `report files` and `evaluation
directories`. Apply this independently to deleted, would-delete,
retained, partial, and failed counts. Keep unique service totals,
unknown/null handling, metadata exclusion, and overlapping failures;
do not invent a scan count. JSON numeric keys/values do not change.

Share prose-summary/detail construction rather than duplicating the
ownership or counting logic for human output. Test the format/env
matrix, non-TTY behavior, every success/failure class, 0/1/many mixed
counters, raw early intent, real binary stream ownership, and failed
writers/broken pipes. Retain read-only preview snapshots and all
metadata/lifecycle regressions; no new metadata implementation is
part of this amendment.

Spec publication MUST precede this source change. When local
implementation is unpublished, publish only the reviewed spec
artifacts from an isolated origin-based worktree. Do not publish
local implementation commits to deliver a spec amendment. Integrate
the published amendment before code; implementation publication
requires separate confirmation.

## Risks / Trade-offs

- Independent callers ignore host locks → document the accepted support
  boundary in command help and guidance, without routine output noise.
- Host interruption can block later cleanup → retain activity records
  and fail closed, with documented manual recovery after writers stop;
  automatic process-killing recovery is outside this increment.
- Cleanup irreversibly removes reports and supporting files → require
  an explicit threshold, preview complete groups, and retain the whole
  group on preflight failure.
- Platform/filesystem restrictions limit availability → report an
  actionable filesystem error; validate both OS backends and do not
  substitute a blanket macOS refusal for implementation.
- Partial runtime deletion is possible → remove evidence before
  reports, stop the affected group, report exact progress, and return
  nonzero; preflight is not a rollback guarantee.
- Old report relationships can be ambiguous → preserve possible groups
  or refuse the workspace when scope cannot be bounded. Report why
  accumulated data was retained rather than silently omitting it.
- Workspace rename or mount replacement can change identity → pin and
  revalidate identity and refuse if the managed location changes.

## Migration Plan

1. Review the grouped-expiry specification. Preserve provenance that
   team-lead confirmation was relayed by the user; reconcile the Jira
   story's earlier report exclusion through the normal team process.
2. Review, strictly validate, commit, and publish spec artifacts before
   implementation, as required by the repository.
3. Implement and test host coordination before enabling deletion.
4. Introduce report inventory and grouping without requiring changes
   to provider binaries, report formats, or existing evaluations.
   Only explicit cleanup removes selected complete groups.
5. Recommend preview before execution. No migration is needed for
   reconstructible retained-layout groups; preserve ambiguous groups.

Rolling back the host removes the cleanup command and its protection;
older hosts must not run concurrently with cleanup. Rollback cannot
restore deleted evidence. Unrecognized flat legacy layouts remain
outside scope in either version.
