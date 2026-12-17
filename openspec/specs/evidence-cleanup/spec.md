# evidence-cleanup Specification

## Purpose

Let users expire workspace-local reports and their supporting evidence
as preflighted groups, coordinated with supported complyctl activity.

## Requirements

### Requirement: FR-001 Explicit workspace-scoped command

The CLI MUST provide `clean --older-than <duration>` with optional
`--dry-run`, `--verbose`, and `--format text|json`. It MUST accept no
positional arguments and MUST NOT have an implicit age default.
It MUST honor the existing workspace flag, environment variable, and
default precedence. It MUST NOT require registry access, credentials,
provider installation, or policy resolution to clean existing evidence.

#### Scenario: Select another workspace
- **GIVEN** two workspaces contain eligible evidence
- **WHEN** the user selects one workspace and requests cleanup
- **THEN** only managed reports and evidence there are considered
- **AND** no provider executable or registry connection is needed

#### Scenario: Invalid invocation
- **GIVEN** a missing threshold, extra argument, or missing workspace
- **WHEN** cleanup is invoked
- **THEN** it returns nonzero before changing the workspace

### Requirement: FR-002 Positive single-unit duration threshold

The threshold MUST match `[1-9][0-9]*[dhm]`: a positive decimal integer
and exactly one lowercase day, hour, or minute unit. It MUST reject
integer parse overflow and apply the selected unit's bound before
multiplication. One captured UTC time MUST determine one exclusive
cutoff for the invocation.

#### Scenario: Duration grammar and unit conversion
- **GIVEN** an explicit cleanup threshold
- **WHEN** the parser validates and converts it
- **THEN** a day MUST mean 24 hours, an hour 60 minutes, and a minute
  60 seconds, not calendar subtraction
- **AND** missing, zero, leading-zero, signed, fractional, compound,
  whitespace-containing, unsupported-unit, and overflowing values
  MUST fail before mutation
- **AND** integer parsing MUST reject overflow
- **AND** before multiplication, the count MUST be bounded by
  `floor(MaxInt64 / unitNanoseconds)` for the selected unit

#### Scenario: Valid threshold
- **GIVEN** the invocation time is 2026-11-18T12:00:00Z
- **WHEN** the threshold is `30d`
- **THEN** the cutoff is 2026-10-19T12:00:00Z for every candidate

#### Scenario: Invalid threshold
- **WHEN** input is `0d`, `01h`, `+1m`, `-1d`, `1.5d`, or `1h30m`
- **OR** it contains whitespace, lacks a unit, uses `D` or `s`,
  or exceeds the unit's bound
- **THEN** cleanup fails without deleting evidence

#### Scenario: Equivalent units and exclusive boundaries
- **GIVEN** one fixed UTC invocation time
- **WHEN** thresholds are `1d`, `24h`, and `1440m`
- **THEN** they produce identical cutoffs and group decisions
- **AND** evaluations exactly at the cutoff remain retained
- **AND** `1h` and `60m` also produce identical decisions
- **AND** daylight saving and calendar boundaries do not affect age

#### Scenario: Maximum safe multiplication by unit
- **GIVEN** the duration representation is signed 64-bit nanoseconds
- **WHEN** parsing `106751d`, `2562047h`, or `153722867m`
- **THEN** each is accepted without arithmetic overflow
- **AND** increasing any count by one fails before multiplication
- **AND** an integer too large to parse also fails without mutation

### Requirement: FR-003 Collection-start age selection

Cleanup MUST age recognized evaluations by directory UTC collection
start, not mtime. Every linked start MUST precede cutoff; invalid,
future, equal, or newer starts MUST retain the group. Reports MUST
follow connected evaluation ages, except FR-024's validated zero-log
publication case. Nonzero reports MUST NOT gain a manifest fallback.

#### Scenario: Boundary timestamps
- **GIVEN** evaluations before, at, and after the cutoff
- **WHEN** cleanup selects candidates using a fixed invocation time
- **THEN** only groups containing exclusively older evaluations qualify
- **AND** changing modification times does not change that result

#### Scenario: Invalid or future timestamp
- **GIVEN** a directory has an impossible date or starts in the future
- **WHEN** cleanup encounters it
- **THEN** it preserves that evaluation's entire group with a reason

### Requirement: FR-004 Recognized managed evaluation units

Cleanup MUST recognize evaluation directories beneath only
`.complytime/{ampel,opa,openscap}/results/`, through valid label
components. The recognized name MUST use `evaluation-`, UTC format
`20060102T150405Z`, a hyphen, and a 32-character lowercase hex token.
Each evaluation and its contained outputs MUST remain an indivisible
member of its cleanup group. Discovery MUST NOT split its files into
independent deletion candidates.

#### Scenario: All provider layouts
- **GIVEN** each provider has old evaluations under nested labels
- **AND** their report groups pass complete preflight
- **WHEN** cleanup executes
- **THEN** selected evaluations and their contained outputs are removed
- **AND** their labels and managed roots are not pruned

#### Scenario: Unrecognized layout
- **GIVEN** old flat files or unrecognized directory names exist
- **WHEN** cleanup discovers provider results
- **THEN** it leaves those entries untouched and reports exclusions

### Requirement: FR-005 Existing and incomplete retained evaluations

Existing evaluations MUST follow the same grouping and safety rules
as new evaluations, without new markers. Metadata presence MUST NOT
prove completion or inactivity. An incomplete or unreferenced
evaluation MUST qualify as a standalone group only when complete
managed-report discovery establishes no report references it and all
other preflight checks pass.

#### Scenario: Previously accumulated evidence
- **GIVEN** old recognized directories lack any cleanup-specific marker
- **AND** some are incomplete or have no metadata or report reference
- **WHEN** complete report discovery establishes their relationships
- **THEN** otherwise eligible groups can be deleted without migration

#### Scenario: Metadata does not establish inactivity
- **GIVEN** a supported scan is active in an old evaluation directory
- **WHEN** cleanup encounters metadata that appears complete
- **THEN** metadata does not permit deletion during the scan

### Requirement: FR-006 Reports and evidence expire together

Cleanup MUST delete an eligible group's managed reports and supporting
evaluations together in scope, after whole-group preflight. It MUST
finish evidence removal before starting report removal. If preflight
fails, every group member MUST remain unchanged. Retained reports
MUST NOT have their references rewritten to newer evidence.

#### Scenario: Explain irreversible expiry without routine noise
- **WHEN** the user reads help or evidence documentation
- **THEN** it MUST explain irreversible report/evidence deletion and
  the non-transactional limit
- **AND** preview MUST label planned removals and state no deletion
  occurred, without repeating reference warnings on successful runs

#### Scenario: Expire a fully eligible report group
- **GIVEN** all reports and evidence in a group pass preflight
- **WHEN** cleanup executes successfully
- **THEN** all group evidence and managed report variants are deleted
- **AND** reports are removed only after all group evidence is removed

#### Scenario: One member must be retained
- **GIVEN** a report references both old and newer evaluations
- **WHEN** preflight finds the newer evaluation is not eligible
- **THEN** the report and both evaluations remain byte-identical

#### Scenario: Known evidence access failure
- **GIVEN** one evidence member has a detectable access problem
- **WHEN** cleanup preflights the group
- **THEN** the report and all evidence remain unchanged
- **AND** it reports which member prevented group cleanup

### Requirement: FR-007 Non-mutating preview

`--dry-run` MUST use the same cutoff, grouping, whole-group preflight,
and coordination checks as execution, with concise default output
and full group/member detail in verbose text and JSON. It MUST NOT
change workspace files or create a lock file,
activity record, configuration, debug log, or report. A preview MUST
NOT authorize or freeze candidates for a later cleanup invocation.

#### Scenario: Preview a workspace with accumulated evidence
- **GIVEN** eligible evidence and no coordination files exist
- **WHEN** the user requests a preview, including with debug enabled
- **THEN** the default summary clearly states no deletion occurred
- **AND** verbose text and JSON expose paths and reasons
- **AND** workspace bytes remain unchanged
- **AND** diagnostics use streams rather than new log files

#### Scenario: State changes after preview
- **GIVEN** a preview completed successfully
- **WHEN** a later execution starts
- **THEN** it independently reacquires access and discovers candidates

### Requirement: FR-008 Supported concurrent operations

Updated complyctl MUST coordinate provider-starting scan and generation
operations, relevant parent-artifact removal, and cleanup in the same
workspace. Cleanup MUST acquire exclusive access before discovery and
hold it through deletion. Provider-starting activity MUST remain
protected through provider shutdown and report publication. Conflicting
operations MUST fail promptly before starting conflicting work.

#### Scenario: Scan starts first
- **GIVEN** a supported scan holds workspace access
- **AND** its evaluation start predates the cleanup cutoff
- **WHEN** cleanup or preview starts
- **THEN** it returns a busy error without deleting anything

#### Scenario: Cleanup starts first
- **GIVEN** cleanup holds exclusive workspace access
- **WHEN** another updated complyctl starts a scan or generation
- **THEN** the conflicting operation fails before starting a provider

#### Scenario: Provider returns before reports are published
- **GIVEN** a supported scan is writing its reports
- **WHEN** cleanup requests access
- **THEN** it cannot delete evidence before publication finishes

### Requirement: FR-009 Interrupted operations fail closed

If an updated complyctl operation ends without establishing provider
shutdown, cleanup MUST refuse deletion even if its ordinary workspace
lock has been released. A missing host process, elapsed time, or absent
provider metadata MUST NOT automatically clear that uncertainty.
The first increment MUST NOT offer a force-clean or automatic stale
activity override.

#### Scenario: Host exits while a provider could remain active
- **GIVEN** provider work started under the updated complyctl
- **WHEN** the host is killed before recording safe shutdown
- **THEN** a later cleanup returns nonzero without deleting evidence
- **AND** it identifies unresolved interrupted activity

#### Scenario: Normal completion or handled failure
- **GIVEN** all started providers have been confirmed stopped
- **WHEN** the host finishes normally or returns a handled scan error
- **THEN** its activity protection is released without a stale record

### Requirement: FR-010 Compatibility and platform boundary

Cleanup MUST work with unchanged existing provider binaries. Help and
evidence documentation MUST state that older hosts and direct provider
calls during cleanup are unsupported and are not stopped by host locks.
Cleanup MUST support Linux and macOS on amd64 and arm64, with matching
selection, preview, deletion, and recovery behavior. Unsupported
filesystems or failed coordination MUST cause refusal before deletion.

#### Scenario: Unchanged provider runs under updated host
- **WHEN** an existing provider is launched by updated complyctl
- **THEN** host-side coordination protects its supported operation
- **AND** no new provider RPC or provider marker is required

#### Scenario: Cleanup on each supported operating system
- **GIVEN** an ordinary supported local workspace on Linux or macOS
- **WHEN** cleanup previews and removes eligible accumulated evidence
- **THEN** both operating systems provide the specified behavior
- **AND** macOS does not fail merely because Linux APIs are unavailable

#### Scenario: Native runtime verification
- **GIVEN** the cleanup implementation targets amd64 and arm64
- **WHEN** platform support is verified
- **THEN** runtime tests cover both architectures on Linux and macOS
- **AND** cross-compilation alone is not runtime verification

#### Scenario: Platform or locking is unsupported
- **WHEN** cleanup cannot establish supported filesystem coordination
- **THEN** it returns an actionable error and deletes nothing
- **AND** existing non-cleanup commands retain platform compatibility

### Requirement: FR-011 Confined filesystem deletion

Cleanup MUST stay within approved provider results roots and managed
report files under `.complytime/scan/` and exact publication metadata
under FR-025 in the selected workspace. It MUST NOT follow symlinks,
cross mount boundaries, or remove replaced
candidates without identity revalidation. A detected unsafe member
MUST block its entire group. Path checks alone MUST NOT authorize
unconfined deletion.

#### Scenario: Symlink or mounted content
- **GIVEN** a root, label, evaluation, or contained entry is a symlink
- **OR** a descendant crosses a mount boundary
- **WHEN** cleanup evaluates the affected path
- **THEN** it retains the entire affected group before deletion starts
- **AND** the link target or mounted content remains unchanged

#### Scenario: Candidate identity changes
- **GIVEN** discovery recorded an eligible evaluation
- **WHEN** that entry is replaced before deletion
- **THEN** cleanup does not delete the replacement as the original unit
- **AND** it reports a failure for the changed candidate

### Requirement: FR-012 Excluded workspace content

Cleanup MUST leave CLI logs, configuration, scan inputs, OPA working
clones, generation state, caches, unrelated files, unrecognized
layouts, and other workspaces untouched. External or renamed report
copies are outside the managed inventory. Evidence coordinates MUST
only establish relationships to recognized local evaluation units;
they MUST NOT authorize extra deletion roots or remote access.

#### Scenario: Mixed workspace content
- **GIVEN** eligible evidence coexists with excluded workspace content
- **WHEN** cleanup executes
- **THEN** excluded content and another workspace remain byte-identical

### Requirement: FR-013 Results and exit status

No matches and normal age exclusions MUST return zero. Busy, unsafe
or incomplete discovery, preflight access failures, and deletion
errors MUST return nonzero. Independent safe groups MUST remain
independently actionable. Text MUST be concise by default and keep
actionable failures visible; verbose text and JSON MUST expose full
outcome detail.

#### Scenario: Default summary and detailed outcome presentation
- **GIVEN** cleanup has service outcomes to render
- **WHEN** the user selects text output
- **THEN** human/text MUST follow these shared prose contracts
- **AND** FR-028 MUST select the default presentation

Default output MUST identify the
workspace and summarize unique report-file/evaluation-directory
deleted and retained
counts, using would-delete counts for preview. It MUST explain
ordinary age retention without calling it a `Blocker`. Fully deleted
counts MUST NOT include partial members; partial/failed outcomes MUST
be identified separately. Verbose text MUST add exact UTC captured
time/cutoff, paths, stable group/member reasons, exclusions, and
removal progress without repeating distinct failures across levels.
Retained MUST explicitly include blocked members; failure totals are
overlapping diagnostics, not independent disjoint outcomes. JSON MUST
retain full detail regardless of verbose, subject to FR-023's shared
global-error representation.

Actionable safety, access, discovery, coordination, and partial-failure
diagnostics MUST remain visible in nonverbose text and JSON error/group
fields. A failed preflight MUST name the affected member and retained
group even alongside normal age reasons. Generic platform and safety
reference text MUST reside in help/documentation rather than repeated
successful output.

#### Scenario: No matches or repeated cleanup
- **WHEN** no eligible evaluation remains
- **THEN** cleanup succeeds with zero deleted items

#### Scenario: Concise ordinary age retention
- **GIVEN** one report references one evaluation newer than `30d`
- **WHEN** execution uses explicit `--format text`
- **THEN** stdout shows the resolved workspace first
- **AND** it says no report/evaluation groups qualify for deletion
- **AND** it summarizes one kept report and one kept evaluation
- **AND** it explains the newer-than-30-day-cutoff reason
- **AND** it omits member paths, `Blocker`, and routine safety warnings

#### Scenario: Mixed age and safety retention
- **GIVEN** results contain an ordinary age reason and a safety failure
- **WHEN** rendered without verbose in text or JSON
- **THEN** the safety failure remains actionable with affected paths
- **AND** age retention does not hide the failure or nonzero exit

#### Scenario: Verbose preview stays read-only
- **GIVEN** a synthetic workspace with eligible and excluded entries
- **WHEN** preview runs in default, verbose, or JSON mode with debug
- **THEN** summaries distinguish would-delete from actual deletion
- **AND** verbose text and JSON include members and exclusions
- **AND** no workspace bytes, logs, or coordination files change

#### Scenario: Blocked group and independent eligible group
- **GIVEN** one group has a preflight access failure
- **AND** another group independently passes complete preflight
- **WHEN** cleanup executes
- **THEN** it retains every member of the blocked group
- **AND** it can delete the independently eligible group
- **AND** it returns nonzero and names the blocked group and member

### Requirement: FR-014 Actionable interrupted-scan recovery

On unresolved activity, cleanup MUST identify the workspace and exact
record paths, state that no evidence was deleted, and provide manual
recovery steps and a documentation reference. Recovery MUST require
stopping all writers and pausing new scans before removing only the
identified records and retrying preview. Process identifiers MUST be
diagnostic only, not authorization to kill or clear activity.

#### Scenario: Recovery instructions after interruption
- **GIVEN** an unresolved activity record blocks cleanup
- **WHEN** cleanup reports the error
- **THEN** it gives the affected record's exact path and recovery steps
- **AND** guidance explains restarting the complete writer environment
  when shutdown is uncertain, not merely restarting a terminal
- **AND** it warns against proceeding if independent writers may remain

#### Scenario: Operator recovers a stopped operation
- **GIVEN** all relevant writers have stopped and new scans are paused
- **WHEN** the operator removes only the identified unresolved record
- **THEN** a subsequent preview can proceed if all other checks pass
- **AND** unrelated records and workspace content remain unchanged

#### Scenario: Manual record removal does not override live access
- **GIVEN** an updated host still holds workspace access
- **WHEN** its activity record is manually removed
- **THEN** cleanup refuses exclusive access while the host is active

### Requirement: FR-015 Complete report and evidence groups

Cleanup MUST inventory managed YAML/JSON EvaluationLogs and Markdown,
OSCAL, and SARIF variants before deleting evidence. It MUST establish
relationships from validated report content and provenance, not
timestamps or filenames alone. Reports sharing any evaluation MUST
belong to one transitive group, even when citing different files in
that evaluation. Unresolved relationships MUST preserve affected
groups; unknown scope MUST refuse workspace cleanup.

#### Scenario: Shared evidence across reports
- **GIVEN** two reports cite different files in the same evaluation
- **AND** one report also cites a newer evaluation
- **WHEN** cleanup forms connected groups and checks eligibility
- **THEN** both reports and all linked evaluations are retained

#### Scenario: Recognize existing report variants
- **GIVEN** existing report variants have validated relationships
- **WHEN** cleanup inventories managed reports without new sidecars
- **THEN** all associated variants join their evidence group
- **AND** matching timestamps alone do not establish a relationship

#### Scenario: Malformed or unresolvable report
- **GIVEN** a managed report is malformed or has unresolved evidence
- **WHEN** cleanup cannot bound its possible evidence relationships
- **THEN** it refuses workspace cleanup before deleting anything
- **AND** it identifies the report preventing complete discovery

### Requirement: FR-016 Whole-group preflight and runtime failures

Cleanup MUST complete eligibility, completeness, identity, confinement,
and detectable access checks for every group member before its first
deletion. Any failed check MUST preserve the whole group. Preflight
MUST NOT claim to guarantee future I/O success. An unexpected removal
failure MUST stop that group, retain its remaining files, identify
partial progress, and return nonzero. Rollback of already-deleted
files MUST NOT be required or promised.

#### Scenario: One newer or unsafe member blocks old evidence
- **GIVEN** a group has eligible old evidence and a blocked member
- **WHEN** whole-group preflight fails
- **THEN** none of its reports or evidence are modified

#### Scenario: Unexpected evidence error after successful preflight
- **GIVEN** all group members passed preflight
- **AND** one evidence member was successfully deleted
- **WHEN** an unexpected I/O error occurs on another evidence member
- **THEN** cleanup stops removing members of that group
- **AND** all group reports remain and partial loss is reported
- **AND** already-deleted files are not promised to be restored

#### Scenario: Unexpected report removal error
- **GIVEN** all group evidence was successfully removed
- **WHEN** an unexpected error interrupts report removal
- **THEN** cleanup stops the group and reports exact partial progress
- **AND** it does not report the group as fully deleted

### Requirement: FR-017 Versioned structured cleanup output

`--format` MUST accept `human`, `text`, or `json`, using FR-028's
doctor-compatible default resolution.
JSON MUST emit one stdout document and newline on success or failure
when stdout is writable. Diagnostics MUST go to stderr only. JSON
MUST NOT contain progress documents, banners, usage, or debug text.
`--verbose` MUST NOT filter JSON data or change its schema.

#### Scenario: Complete versioned result envelope
- **GIVEN** a cleanup result or error with known or unknown context
- **WHEN** the command renders JSON
- **THEN** it MUST use the following complete envelope contract

Schema version 1 MUST include `schema_version`, `mode`, `workspace`,
`captured_time`, `cutoff`, `totals`, `groups`, `exclusions`,
`removed_paths`, `error`, and `path_bytes`, as defined in design
decisions 5a and 5b. `path_bytes` is an additive version 1 field.
Mode MUST be `preview` or `execution`, or null if intent is unreadable.
Workspace MUST be the resolved absolute path when known. Times MUST
be exact captured UTC RFC 3339 values when known. Unknown fields and
totals MUST be null, not invented values or zeroes. Unknown inventory
MUST be null, distinct from known-empty arrays. Partial inventories
MUST preserve known entries and mark incomplete totals unknown.

Groups and members MUST expose typed statuses, stable reason codes,
affected paths, and exact removal progress from service-owned data.
Member kind MAY additionally be `metadata` under FR-025, excluded from
report/evaluation totals. This is additive within schema version 1.
Exclusions MUST expose structured outcomes. Renderers MUST NOT parse
English messages to infer status, reason codes, or error categories.
Structured errors MUST include code, message, paths, recovery steps,
and causes where applicable. Shared discovery errors MUST follow
FR-023 instead of repeating the global graph per member.
Exact removed paths MUST include actual
contained-path removals before a member fails. JSON MUST NOT claim
planned, remaining, or failed removals succeeded. The original output
additions MUST NOT themselves change grouping, eligibility, deletion
order, coordination, or existing exit decisions. FR-024 through FR-027
explicitly permit only the later narrow publication-binding,
zero-evaluation age, and metadata-removal changes. Existing safety and
native-verification gates MUST remain unchanged.

#### Scenario: One JSON document on success and service failure
- **GIVEN** preview, successful execution, or partial deletion failure
- **WHEN** output uses JSON with or without verbose and debug
- **THEN** stdout decodes once and the next decode reaches EOF
- **AND** schema and complete outcome detail do not depend on verbose
- **AND** diagnostics appear only on stderr without file logging
- **AND** partial failures retain exact removed paths and group errors
- **AND** incomplete members do not count as fully deleted or kept

#### Scenario: Lossless filesystem path bytes
- **GIVEN** a known filesystem path contains invalid UTF-8 bytes
- **WHEN** the service constructs its structured output
- **THEN** `path_bytes` MUST map every such path occurrence's exact
  RFC 6901 JSON Pointer to its standard RFC 4648 base64-encoded bytes
- **AND** the original bytes MUST be authoritative if and only if an
  entry exists for that occurrence
- **AND** otherwise the existing JSON string MUST remain authoritative
- **AND** valid UTF-8 path strings MUST remain unchanged, without
  metadata entries, including strings containing literal U+FFFD

`path_bytes` MUST always be a known object, `{}` when empty, never
null or absent, including early errors and unknown inventories. It
MUST cover all path-valued occurrences: `workspace`, path-derived
group `id`, member and exclusion `path`, every reason/error `paths`
element, and top-level/group/member `removed_paths` elements. Error
coverage MUST include top-level, group, and member errors and every
recursive `causes` level. Ordinary messages, recovery text, status
codes, and identifiers that are not paths MUST NOT be encoded.

Pointers MUST address existing string values in the final document;
they MUST NOT point to nulls, containers, or `path_bytes` itself.
RFC 6901 token escaping MUST use `~0` for `~` and `~1` for `/`;
array indexes MUST be zero-based decimal indexes. Filename bytes
MUST remain values, not pointer tokens. Metadata MUST be owned by
the service, use unmodified bytes before JSON string conversion,
and encode deterministically as specified in design decision 5b.
This addition MUST NOT reject previously eligible filenames or
change grouping, eligibility, deletion order, coordination, or exit
decisions.

#### Scenario: Distinct byte paths and exact partial progress
- **GIVEN** eligible files named `proof\xfe` and `proof\xff` contain
  distinct raw filename bytes, not literal backslash escape text
- **AND** both are removed before an injected later removal failure
- **WHEN** one JSON result is decoded with `path_bytes`
- **THEN** both original byte paths MUST round-trip distinctly
- **AND** their exact successful removal order MUST remain available
  at top-level, group, and member progress locations
- **AND** failed or unattempted removals MUST NOT appear as removed
- **AND** metadata MUST cover repeated and nested path occurrences
  without requiring consumers to parse display strings or messages

#### Scenario: Empty metadata and pointer escaping
- **GIVEN** all known path values are valid UTF-8, or no paths are known
- **WHEN** JSON is rendered, including validation failures
- **THEN** `path_bytes` MUST be `{}` and existing nulls/arrays MUST
  retain their unknown-versus-known-empty meanings
- **AND** existing valid UTF-8 path values MUST remain unchanged
- **AND** independent nested wire tests MUST verify exact pointer
  targets, zero-based indexes, base64 bytes, and RFC 6901 escaping
  of pointer tokens containing `~` or `/`
- **AND** paths containing `~` or `/` separators MUST NOT
  be mistaken for object keys or used to construct pointer tokens

### Requirement: FR-018 Early errors and output failures

Readable JSON intent MUST cover validation and flag-parse failures,
even after bad arguments/flags, using decision 5a's clean-local token
rule. Normal Cobra validation MUST remain authoritative. Output
failure MUST preserve nonzero and any underlying service error.

#### Scenario: Error rendering without broad command changes
- **GIVEN** clean validation fails before service invocation
- **WHEN** the command selects the error format
- **THEN** clean-local handling MUST follow decision 5a before `--`,
  with the last explicit format occurrence winning
- **AND** invalid or unreadable final format MUST use stderr text
- **AND** the probe MUST NOT repair input, execute cleanup, initialize
  workspace hooks, or create logs
- **AND** unrelated command changes and broad root rewrites remain
  outside scope

#### Scenario: Preserve available context on early and write errors
- **GIVEN** early validation or output writing fails
- **WHEN** cleanup reports the failure
- **THEN** it MUST follow these context and error preservation rules

Early JSON errors MUST preserve known request data, set unknown
workspace/times/totals/inventory null, and include a structured error.
They MUST include `path_bytes: {}` unless known invalid UTF-8 path
occurrences require entries; metadata MUST NOT trigger discovery or
invent missing context. Known error paths MUST follow decision 5b.
Known no-removal progress MUST be empty, not unknown. Output write
failure MUST return nonzero and preserve any underlying service error
alongside the write error. Available recovery and partial-progress
details MUST fall back to stderr when writable, even without verbose.
It MUST NOT emit a replacement JSON document or retry deletion.

#### Scenario: JSON validation envelope before service invocation
- **GIVEN** missing age, extra arguments, or a malformed/unknown flag
- **AND** readable `--format json` or `--format=json` precedes `--`
- **WHEN** cleanup validates the invocation, in either token order
- **THEN** it returns nonzero with exactly one JSON error document
- **AND** unknown fields/totals are null and removed paths are empty
- **AND** no service, workspace hooks, or file logging are started

#### Scenario: Deterministic format recovery boundaries
- **WHEN** repeated formats, a missing value, or `--` occur
- **THEN** the last explicit format before `--` selects error rendering
- **AND** unreadable or invalid final format uses stderr text errors
- **AND** tokens after `--` do not select JSON or repair invalid input

#### Scenario: Stdout fails after partial cleanup
- **GIVEN** cleanup has a service error with known partial removals
- **WHEN** text or JSON output encounters a failing stdout writer
- **THEN** the command remains nonzero and preserves both errors
- **AND** writable stderr receives exact progress and recovery details
- **AND** no deletion retries, rollback, or success claims occur

### Requirement: FR-019 Opt-in real Linux mount verification

Only `TestRemovalLinux_NestedMounts` and its exclusive helper and
declarations MUST move from `removal_linux_test.go` into the separate
Linux `filesystem`-tagged file in design decision 7a. Deterministic
unavailable-facility tests MUST remain in the default Linux suite.
All 12 real mount scenarios and existing safety assertions MUST
remain intact. Missing facilities MUST fail selected runs, not skip.
No established quality gate or removal behavior MAY change.

#### Scenario: Default and filesystem test membership
- **GIVEN** the Linux removal tests are new in PR #991
- **WHEN** the default Linux suite runs without `filesystem`
- **THEN** unavailable-facility tests MUST remain selected
- **AND** only the real nested-mount test/helper MUST be opt-in
- **AND** tagged selection MUST include all 12 real mount scenarios

#### Scenario: Real mount refusal preserves bytes
- **GIVEN** each combination of `bind`/`tmpfs`, `prepare`/`held`,
  and `root`/`unit`/`nested` runs in private user/mount namespaces
- **WHEN** the helper creates the real mount with private propagation
- **THEN** prepare or held removal MUST refuse the mounted layout
- **AND** mounted content and the outside sentinel MUST be unchanged
- **AND** the workspace MUST match its prior snapshot after unmount
- **AND** setup, namespace, mount, or cleanup failure MUST fail the
  test without a facility-based skip

### Requirement: FR-020 Complete filesystem execution evidence

Linux-only `make test-filesystem` MUST attempt all 12 scenarios with
CGO enabled and race detection, then with CGO disabled. Both modes
MUST use vendored dependencies and `-count=1`. It MUST retain both
statuses and logs and prove actual expected test/scenario execution
under design decision 7a. Any failed or incomplete mode MUST make
the target fail. It MUST NOT report unavailable facilities as passes.

#### Scenario: Complete execution in both modes
- **GIVEN** a Linux source checkout with required facilities
- **WHEN** the filesystem target runs
- **THEN** it MUST attempt race/CGO=1 followed by CGO=0
- **AND** each mode MUST prove the expected parent and child test ran
- **AND** each MUST prove all 12 distinct leaf scenarios passed
- **AND** it MUST retain commands, statuses, test and child
  output, revision/dirty state, distro/Go version, Go environment,
  kernel/architecture, SELinux state, and namespace context
- **AND** unavailable context probes MUST be recorded explicitly

#### Scenario: Reject false-green execution
- **GIVEN** either mode fails, skips, selects no tests, omits an
  expected scenario, or has a zero-work private child
- **WHEN** the runner evaluates its retained execution evidence
- **THEN** the target MUST fail even if package status says success
- **AND** it MUST retain both statuses and attempt the second mode
  even after the first fails
- **AND** verification MUST cover successful and false-green outcomes
  using existing tooling, without requiring a new test framework

#### Scenario: Unsupported invocation environment
- **GIVEN** a non-Linux host or missing required Linux facilities
- **WHEN** the filesystem target is invoked
- **THEN** it MUST fail with diagnostic evidence, not pass or skip
- **AND** it MUST NOT alter global root logging, SELinux enforcement,
  namespace settings, privilege policy, or unrelated CI

### Requirement: FR-021 Independent Fedora Testing Farm checks

Packit MUST add the independent automatic source-checkout filesystem
job defined in design decision 7a, targeting only Fedora 43, 44, 45,
and rawhide x86_64. Existing Fedora and CentOS Stream 9/10 RPM builds
and smoke tests MUST remain intact and select only their smoke plan.

#### Scenario: Independent automatic plan selection
- **GIVEN** the existing RPM jobs and added filesystem job
- **WHEN** Packit processes a pull request
- **THEN** the filesystem job MUST run without a manual trigger or
  waiting for an RPM build
- **AND** it MUST use `trigger: pull_request`, unique
  `identifier: filesystem`, `skip_build: true`, and decision 7a's
  exact `tmt_plan` selector
- **AND** its plan MUST run `make test-filesystem` from the source
  checkout, not the RPM, with `make`, `golang`, `gcc`, and
  `glibc-devel` prerequisites
- **AND** distinct test-job identifiers and exact plan selectors MUST
  prevent accidental CentOS or duplicate Fedora filesystem execution
- **AND** existing RPM builds and smoke assertions MUST be preserved

#### Scenario: Use and record distro Go
- **GIVEN** `go.mod` currently requires Go 1.26.11
- **AND** the user confirms Fedora 43/44 Go 1.26.11 and 45 Go 1.27.4
- **WHEN** each native target runs with `GOTOOLCHAIN=local`
- **THEN** it MUST record its actual distro Go version
- **AND** rawhide's version MUST be detected, not assumed
- **AND** incompatible Go MUST fail without lowering `go.mod` or
  downloading a replacement toolchain

#### Scenario: Actual checks required before merge
- **GIVEN** the maintainer requires the actual new checks before merge
- **WHEN** maintainers verify completion through existing review
- **THEN** retained native results MUST cover all four Fedora targets
  and all 12 scenarios in both race/CGO=1 and CGO=0 modes on each
- **AND** failed, missing, or merely submitted runs MUST NOT count
  as passing evidence
- **AND** GitHub settings changes, issues, comments, and PR creation
  MUST NOT be part of this work
- **AND** this narrower evidence MUST NOT complete task 5.4's broader
  Linux/Darwin, amd64/arm64, and baseline-filesystem runtime matrix

### Requirement: FR-022 Concise single-owner cleanup diagnostics

Prose and process-level error ownership MUST follow decisions 8/9,
preserving FR-013 totals and FR-018 failure behavior. Default text
MUST be concise and actionable; verbose MUST add distinct information.
No filename heuristic MAY invent scan counts.

#### Scenario: Complete diagnostics have one process owner
- **GIVEN** cleanup has a typed service outcome to emit
- **WHEN** any output format renders through the real entrypoint
- **THEN** the following single-owner contract MUST hold

Clean MUST mark an error already reported only after its selected
output fully writes. The actual entrypoint MUST suppress both logger
and stderr duplication only for this clean-scoped marker. It MUST
preserve nonzero exit and underlying `errors.Is/As` causes. Unrendered
errors and writer failures MUST remain unsuppressed; other commands
MUST remain unchanged. JSON MUST remain one stdout document, with
only necessary stream diagnostics on stderr, not the graph again.

#### Scenario: Two failed zero-evaluation report files
- **GIVEN** a JSON log and Markdown report lack an establishable age
- **WHEN** the binary uses nonverbose/verbose human or explicit text
- **THEN** default diagnostics list both full paths once and one
  shared no-age cause without repeated group/member/top failures
- **AND** verbose adds meaningful detail with each distinct cause once
- **AND** both invocations return nonzero without entrypoint duplicates

#### Scenario: Writer failure does not claim successful reporting
- **GIVEN** cleanup failed with known removals and recovery steps
- **WHEN** human, text, or JSON output fails or short-writes
- **THEN** both raw service and writer causes remain inspectable
- **AND** available exact progress/recovery goes to writable stderr
- **AND** exit stays nonzero without a second JSON or deletion retry

### Requirement: FR-023 Typed bounded discovery observations

Preflight MUST own the no-age decision once per affected report.
Deduplication MUST use typed codes and path identity, not English
error parsing. A global discovery failure MUST have one complete
envelope error with all distinct path causes. Observed groups/members
MUST have bounded typed reasons referencing `/error` as specified in
decision 8, not copies of that global graph. Distinct local failures
MUST remain available. JSON rendering MUST NOT eagerly render text.

#### Scenario: Large global error with many observed reports
- **GIVEN** many valid reports precede one large discovery error
- **WHEN** preview or execution constructs text or JSON outcomes
- **THEN** no deletion is authorized from the partial inventory
- **AND** observed entries remain visible with unknown totals null
- **AND** serialized/memory growth is linear in inventory plus distinct
  error detail, not their product, without losing path causes

### Requirement: FR-024 Narrow zero-evaluation age authority

Only strictly parsed first-party zero-evaluation EvaluationLogs and
their embedded-log Markdown reports MAY derive age from a valid
FR-025 manifest's UTC scan start, subject to decision 8. Nonzero
reports MUST retain existing evaluation-age and reference checks;
metadata MUST NOT replace missing/unresolved evidence ages.

#### Scenario: Select the complete group's age sources
- **GIVEN** all report-set bindings validate
- **WHEN** whole-group preflight selects age sources
- **THEN** zero logs MUST have an explicitly empty evaluations array
- **AND** every unit connected by existing strict report references
  and each applicable zero-report scan start MUST precede cutoff
- **AND** ownership, identity, reference, safety and access checks hold
- **AND** Gemara date, report filenames, and mtime MUST NOT supply age

#### Scenario: Expire a completed failed scan publication
- **GIVEN** a provider operational failure produced zero evaluations
- **AND** requested JSON/Markdown outputs and manifest completed
- **AND** captured scan start and any reference-linked units are old
- **WHEN** cleanup previews and then independently executes
- **THEN** the entire validated publication can expire together
- **AND** the scan's original operational exit remains nonzero

#### Scenario: Zero-evaluation reports need no evaluation directory
- **GIVEN** a strict zero-log/Markdown set has a valid manifest
- **AND** its scan start predates cutoff and no evaluation units exist
- **WHEN** all other group preflight checks pass
- **THEN** the reports and metadata qualify without a unit-count gate

#### Scenario: Zero resolved paths is not zero evaluations
- **GIVEN** a log has assessment/evidence entries but no resolved units
- **WHEN** references are ambiguous, missing, invalid, or unsafe
- **THEN** a valid manifest MUST NOT supply a zero-evaluation fallback
- **AND** all existing reference checks and refusal scope remain intact

#### Scenario: Orphan evaluations remain independent
- **GIVEN** a zero-log publication and unreferenced recognized units
- **WHEN** complete managed inventory establishes their relationships
- **THEN** metadata MUST NOT associate those units with the reports
- **AND** each orphan follows existing independent grouping and age
- **AND** a newer orphan does not age-block unrelated zero reports
- **AND** unknown reference scope still refuses cleanup as before

#### Scenario: Legacy, boundary, or invalid evidence stays protected
- **GIVEN** a zero log has no manifest or malformed/null evaluations
- **OR** a bound start is future, newer, or exactly at cutoff
- **OR** any member has invalid mappings, missing files, or SARIF
- **WHEN** cleanup previews or executes
- **THEN** the affected group remains unchanged with its typed reason
- **AND** no backfill, retagging, or manifest bypass makes it eligible

### Requirement: FR-025 Strict auxiliary publication manifest

The host MUST use decision 8's exact version 1 schema, storage path,
parser bounds, and confinement rules. Metadata MUST remain separate
from activity and Gemara reports and bind only the proven successful
report set, without any evaluation-unit field or ownership assertion.
It MUST NOT authorize arbitrary files, new roots, remote access, or
filename-based relationships.

#### Scenario: Read metadata and bound report bytes safely
- **GIVEN** publication metadata exists in the selected workspace
- **WHEN** cleanup validates its bindings
- **THEN** bounded reads, strict schema/key/path validation, descriptor
  identity, no-symlink/hardlink/alias rules, native mount checks, and
  content hashes MUST cover metadata and bound reports
- **AND** hashes MUST NOT be described as authentication against a
  malicious workspace owner

#### Scenario: Invalid publication binding
- **GIVEN** missing, malformed, conflicting, overlapping, duplicate,
  unknown-schema, stale-hash, or unsafe-path metadata or bindings
- **WHEN** preview or execution inventories publications
- **THEN** it preserves the independently bounded affected closure
- **AND** unbounded uncertainty refuses all mutation as before
- **AND** a localized failure does not poison unrelated known groups

#### Scenario: Metadata has its own outcome category
- **GIVEN** a validated manifest joins a report/evaluation group
- **WHEN** the service emits version 1 outcomes
- **THEN** its member kind is `metadata`, not `report` or `evaluation`
- **AND** it is excluded from report/evaluation and scan counts
- **AND** its paths/errors/progress retain normal `path_bytes` coverage

### Requirement: FR-026 Crash-safe successful report publication

Scan MUST preserve existing shared access, concurrent scans, startup
preconditions and secondary-format exit policy. It MUST follow
decision 8's single activity identity/start, direct successful writer
paths and crash-safe metadata commit. No provider allocation census,
directory diff, Gemara/provider API or dependency change is allowed.

#### Scenario: Publish proven reports, not guessed operation ownership
- **GIVEN** the host runs one protected scan operation
- **WHEN** it collects and commits publication metadata
- **THEN** the following publication contract MUST hold

The manifest MUST commit last by atomic no-replace publication after
all listed report bytes close, validate and hash and provider shutdown
is confirmed. Report destinations MUST NOT overwrite earlier outputs.
Report paths MUST come directly from successful writer returns, never
directory diffs or timestamps. Partial/failed outputs MUST NOT be
listed, nor may metadata claim all requested formats/targets succeeded
or that no other provider files were created. One typed activity ID
and captured UTC start MUST serve the whole protected interval.
Existing shared access MUST cover report/manifest publication and
provider shutdown through activity completion, without lock upgrade
or new unresolved-activity startup checks. Validation/hash failures
for listed candidates and metadata persistence failures MUST return
nonzero without committing an invalid manifest, preserving raw causes.

#### Scenario: Successful reports despite provider error
- **GIVEN** unchanged providers return operational errors and orphans
- **WHEN** reports close successfully and shutdown is confirmed
- **THEN** one manifest binds only the successful report set
- **AND** normal activity completion preserves that manifest
- **AND** the original operational failure remains nonzero
- **AND** orphan units retain existing independent inventory rules

#### Scenario: Secondary formatter failure remains best effort
- **GIVEN** an EvaluationLog successfully closes
- **AND** a secondary formatter fails, including zero-evaluation OSCAL
- **WHEN** remaining requested formats are attempted
- **THEN** existing warning/exit behavior MUST remain unchanged
- **AND** a manifest MAY commit the nonempty successful report set
- **AND** failed/partial files MUST remain unclaimed, not certified
- **AND** ordinary inventory MUST still reject any malformed partial
  report, even when another report has a valid manifest

#### Scenario: Warning alone does not change a successful scan exit
- **GIVEN** an otherwise successful nonzero-evaluation scan
- **WHEN** a secondary writer fails but its EvaluationLog closes
- **THEN** the formatter warning alone MUST NOT cause nonzero exit
- **AND** metadata MAY bind the successful reports, not the failed one

#### Scenario: Crash, collision, or metadata failure
- **GIVEN** publication crashes, collides, or fails to persist metadata
- **WHEN** no valid manifest commit can be established
- **THEN** no partial/invalid manifest certifies reports
- **AND** existing destinations MUST NOT be overwritten
- **AND** a report collision follows its writer's existing error policy
- **AND** metadata failure returns nonzero, preserving original errors
- **AND** interrupted activity still requires its existing recovery

#### Scenario: Concurrent scans and cleanup exclusion
- **GIVEN** two ordinary scans use the same workspace
- **WHEN** both hold their existing shared protected intervals
- **THEN** both MUST be allowed to run without added serialization
- **AND** each reuses its own captured activity ID/start for metadata
- **AND** collisions MUST NOT clobber reports or another manifest
- **AND** cleanup cannot acquire exclusive access until both finish
  report/manifest publication, provider shutdown and activity
  completion

### Requirement: FR-027 Evidence then reports then metadata

Cleanup MUST follow decision 8's whole-group preflight, identity/hash
revalidation, and evidence/report/metadata removal order. Failures
MUST stop the group with exact progress and nonzero exit, not rollback.
Preview MUST run the same checks read-only with one cleanup clock
capture, no file logs, repair, publication, or timestamp changes.

#### Scenario: Metadata is last and its failure is real
- **GIVEN** a fully preflighted publication group
- **WHEN** evidence or report removal fails
- **THEN** its manifest is not removed and ordered progress is exact
- **WHEN** instead only the final metadata unlink fails
- **THEN** report/evaluation totals describe their actual removals
- **AND** the metadata member/group failure and nonzero exit remain
- **AND** retry does not silently discard now-incomplete metadata

#### Scenario: Hash or mount changes and preview parity
- **GIVEN** a bound member changes after inventory or preflight
- **WHEN** its identity/hash/mount is rechecked before removal
- **THEN** cleanup stops affected removal and reports exact progress
- **AND** default/verbose/JSON/debug previews leave workspace snapshots
  unchanged while applying the same manifest eligibility checks

### Requirement: FR-028 Doctor-compatible human format selection

Clean MUST accept `human|text|json` through its existing format flag.
Omitted/empty format MUST select human unless `NO_COLOR` is nonempty,
then text. Explicit valid values MUST win. There MUST NOT be a TTY
heuristic, new flag/environment setting, or doctor/scan change.
Help/completion MUST list all three formats; JSON MUST retain FR-017.

#### Scenario: Default and explicit precedence
- **GIVEN** format is omitted or empty
- **WHEN** `NO_COLOR` is unset or empty
- **THEN** human output MUST be selected even with redirected stdout
- **WHEN** `NO_COLOR` has any nonempty value, including `0` or `false`
- **THEN** text MUST be selected
- **AND** explicit human/text/JSON MUST override that default
- **AND** text/JSON MUST contain no generated emoji or ANSI styling

#### Scenario: Preserve readable early JSON intent
- **GIVEN** flag/argument/required-age parsing fails
- **WHEN** the raw probe finds readable JSON intent before `--`
- **THEN** one existing-schema stdout document MUST remain available
- **AND** human/default handling MUST NOT prepend a status heading
- **AND** last-format precedence and null unknowns MUST be preserved

### Requirement: FR-029 Accurate single human outcome indicator

Human MUST add one shared green-tick/red-cross aggregate heading
under decision 9. It MUST follow the completed service verdict,
not deletion counts. Text MUST remain emoji-free and retain its
existing labels/layout. Human MUST preserve typed deduplication,
exact progress, raw causes, nonzero exits, and FR-022 ownership.

#### Scenario: Completed cleanup includes no-op and age retention
- **GIVEN** preview or execution completes without error
- **WHEN** human renders deletion, no matches, repeat, or age retention
- **THEN** it MUST show one `✅` completion heading
- **AND** preview MUST still say no deletion occurred
- **AND** counters MUST NOT imply planned removals actually happened
- **AND** verbose MUST add detail without another aggregate icon

#### Scenario: Failure is not inferred from artifact counts
- **GIVEN** refusal, partial loss, or a service/metadata failure
- **WHEN** human renders the known outcome
- **THEN** it MUST show one `❌` failure heading, never a green one
- **AND** existing `[FAIL]` details remain actionable without emojis
- **AND** retained/failed overlap and actual removal order stay intact
- **AND** nonzero exit MUST remain even with zero failed artifacts

#### Scenario: Early human errors have one process-level owner
- **GIVEN** readable human intent or the automatic human default
- **WHEN** validation fails before a service outcome is available
- **THEN** stderr MUST show one red heading and sanitized cause
- **AND** stdout stays empty and unknown context MUST NOT be invented
- **AND** successful emission alone permits the reported-error marker
- **AND** the real entrypoint MUST NOT repeat the rendered diagnostic
- **AND** unreadable/invalid format MUST NOT guess a presentation

#### Scenario: Output failure cannot borrow a green result heading
- **GIVEN** selected output fails, short-writes, or hits a broken pipe
- **WHEN** stderr remains writable
- **THEN** human fallback MUST show a red output-failure heading
- **AND** it MUST retain exact verbose progress/recovery without retry
- **AND** it MUST NOT repeat a green service-completion heading
- **AND** text/JSON fallback is plain and causes remain inspectable
- **AND** failed emission MUST NOT gain the reported-error marker

### Requirement: FR-030 Grammatical prose summary counts

Human/text MUST use singular `report file` and `evaluation directory`
for exactly one, plurals for zero/many, in every summary count.
Deleted/would-delete, retained, partial, and failed counters MUST
keep existing service values, labels and overlap semantics. JSON and
metadata counts MUST remain unchanged; unknown totals stay unknown.

#### Scenario: Independently format mixed singular and plural totals
- **GIVEN** known summary totals containing zero, one, and many
- **WHEN** human/text renders every counter with/without verbose
- **THEN** `1 report file` and `1 evaluation directory` are singular
- **AND** zero/many use `report files` and `evaluation directories`
- **AND** `Retained (includes blocked)` and `failed (overlapping)` stay
- **AND** unknown totals MUST NOT become zeroes or success authority
- **AND** JSON keys, numbers, nulls and member statuses MUST NOT change
