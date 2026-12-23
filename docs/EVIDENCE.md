# Evidence Source Provenance

When `complyctl scan` evaluates a target, each compliance finding
includes evidence -- the raw data a provider collected to support
its assessment. Evidence source provenance tells auditors, CI
pipeline authors, and SREs exactly *where* that evidence came from:
which API endpoint was queried, which configuration file was read,
and what cryptographic digest anchored the observation at collection
time.

This document walks through a representative EvaluationLog excerpt to show how
evidence source provenance works, how to interpret it in each
report format, and how to use it in your own workflows.

## Anatomy of an EvaluationLog

The following illustrative EvaluationLog excerpt uses evidence from
an Ampel provider scan evaluating branch protection settings on the
`complytime/complytime-demos` repository. It shows one control
(`force-push-restriction`) with two evidence entries -- an Ampel
policy attestation and a Snappy data-collection observation, both
stored as in-toto attestations.

The definition bindings illustrate a catalog whose `metadata.id` is
`repo-branch-protection` and which declares control
`force-push-restriction` with requirement `block-force-push`.
The declaring Policy has `metadata.id: branch-policy` and declares
plan `check-force-push` with `requirement-id: block-force-push`.
These definition identities differ from the configured routing
selector; the evidence fields retain their original structure.
Other controls are omitted for readability.

```yaml
metadata:
  id: complytime/policies-ampel-branch-protection
  type: EvaluationLog
  gemara-version: v1.5.0
  description: Compliance scan evaluation log
  author:
    id: complytime
    name: complytime
    type: Software
    uri: https://github.com/complytime/complyctl
  mapping-references:
  - id: repo-branch-protection
    title: Branch Protection Controls
    version: 1.0.0
    description: Control catalog for branch protection rules
    url: file://../catalogs/ampel-branch-protection-catalog.yaml
  - id: branch-policy
    title: Branch protection policy
    version: ""
  - id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
    title: Ampel policy attestation for complytime/complytime-demos@main
    version: ""
    description: In-toto attestation from ampel policy evaluation
    url: file:///home/user/workspace/.complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-ampel.intoto.json
  - id: snappy_github-com--complytime--complytime-demos_main_github--branch-rules
    title: Snappy observation for complytime/complytime-demos@main
    version: ""
    description: In-toto attestation from snappy data collection
    url: file:///home/user/workspace/.complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-snappy.intoto.json
result: Passed
evaluations:
- name: force-push-restriction
  result: Passed
  message: Force pushing is disabled in protected branch.
  control:
    reference-id: repo-branch-protection
    entry-id: force-push-restriction
  assessment-logs:
  - requirement:
      reference-id: repo-branch-protection
      entry-id: block-force-push
    plan:
      reference-id: branch-policy
      entry-id: check-force-push
    description: Force pushing is disabled in protected branch.
    result: Passed
    message: Force pushing is disabled in protected branch.
    applicability:
    - default
    steps:
    - complytime/complytime-demos@main
    steps-executed: 1
    start: "2026-10-20T09:58:24Z"
    confidence-level: High
    evidence:
    - id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
      type: IntotoAttestation
      collected-at: "2026-10-20T09:58:24Z"
      payload: ""
      source:
        reference-id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
        coordinate: .complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-ampel.intoto.json
        digest: sha256:1db6fe3e86de51726867d8c85dbffa20f564ad1b388d4a0b42cbcb68338814b7
        remarks: "Collected on host \"scan-host\" (machine-id: a1b2c3d4e5f67890a1b2c3d4e5f67890)"
    - id: snappy_github-com--complytime--complytime-demos_main_github--branch-rules
      type: IntotoAttestation
      collected-at: "2026-10-20T09:58:24Z"
      payload: ""
      source:
        reference-id: snappy_github-com--complytime--complytime-demos_main_github--branch-rules
        coordinate: .complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-snappy.intoto.json
        digest: sha256:7bfca9fdf961ccb23aa4b67949a278c09c36d8d05b1f7af6bbf383d9f7e2a805
        remarks: "Collected on host \"scan-host\" (machine-id: a1b2c3d4e5f67890a1b2c3d4e5f67890)"
target:
  id: complytime-demos
  name: complytime-demos
  type: Software
```

### Resolve Definition References

For each control, requirement, and optional plan, find the one
`metadata.mapping-references` entry whose `id` equals its
`reference-id`. Then locate `entry-id` in that owning document:

- Controls and requirements reference their owning control catalog.
- Plans reference the Policy that declares them, including imported
  Policies, rather than the configured selector or root Policy.
- A requirement-only result includes a plan only when exactly one
  resolved plan assesses that requirement. Ambiguous plans are omitted.

The host reuses compatible authored mappings and preserves unrelated
aliases. Missing canonical mappings use the document's real metadata
ID, title, and available version. Unknown versions remain `""`; unknown
URLs remain absent. This establishes identity joins, not retrieval:
the host does not repair relative or unusable authored URLs or create
portable definition packages.

Missing or ambiguous ownership, unknown returned requirements, and new
definition mappings that conflict with provider evidence mappings
cause an error before the affected report is published. Evidence
tokens, source coordinates and digests, target IDs and display names,
routing selectors, filenames, and cleanup rules do not change.
Valid targets still publish their reports when another target's bindings
are refused; the scan exits non-zero and identifies each refused target.

New definition IDs must not claim undeclared evidence `source.reference-id`
tokens. If a provider declares the same ID, its title, version, URL, and
description must exactly match the new definition mapping. A matching title
alone cannot prove that a provider URL names the owning document; unproven
overlaps are refused rather than dropping the provider locator. Authored
mappings reused for definitions retain their existing merge semantics:
the host does not apply this new-ID guard to those pre-existing entries.

Before upgrading, give each owning catalog an authored `metadata.id`.
Each Policy's `assessment-plans[].requirement-id` must name an
`assessment-requirements[].id` in that catalog, not merely a control ID.
For example, these catalog and Policy fragments establish distinct IDs:

```yaml
# ControlCatalog fragment
metadata:
  id: branch-controls
  type: ControlCatalog
controls:
  - id: force-push-protection
    assessment-requirements:
      - id: block-force-push
---
# Policy fragment
metadata:
  id: branch-policy
  type: Policy
adherence:
  assessment-plans:
    - id: check-force-push
      requirement-id: block-force-push
```

An `unknown requirement "..." in resolved catalogs` error means the
returned requirement needs a real declaration, or the provider's match ID
needs to resolve to the correct plan/requirement. When both an authored
mapping version and its resolved document version are supplied, their strings
must agree; align the authored mapping with the actual document rather than
substituting an OCI tag. Duplicate Policy metadata IDs are refused during
resolution because they cannot identify distinct declaring documents.

**Compatibility:** JSON and YAML field shapes remain unchanged, but
definition reference values intentionally change. Consumers MUST join
through mapping references rather than assume every reference equals
the configured policy selector. Existing logs and retained evidence
are not rewritten; older logs may still contain incorrect joins.
The ownership projection changes generation freshness once, so the first
scan after upgrading may automatically regenerate provider artifacts.

## Step Source Qualification

In both JSON and YAML EvaluationLogs, `assessment-logs[].steps`
contains one entry per provider step. When a selected complypack
reference is available, the host qualifies each nonempty name as
`<repository>@<digest>#<step-name>`. This identifies the selected
source without renaming the provider's check.

Source lookup uses the assessment's resolved plan ID when nonempty;
only assessments without a resolved plan use their exact requirement
ID. A unique plan fallback counts as a resolved plan. Two plans
sharing a requirement retain their own selected references. An
ambiguous requirement-only result does not select an arbitrary plan.

If the selected key has no reference (including a missing complypack
or cached digest), or its reference is empty, the provider name stays
bare. A resolved plan never borrows a requirement-keyed reference.
Empty step names remain empty. Qualification does not invent digests
or repair registry URLs, change evidence provenance, or rewrite
historical reports such as the excerpt above.

## Tracing the Evidence Trail

Follow these five steps to trace any compliance finding back to its
origin.

### Step 1: Control Evaluation

Start at the `evaluations` array. Each entry represents one control
assessed by the provider. In the example above, the
`force-push-restriction` control has `result: Passed` with a
human-readable `message`: "Force pushing is disabled in protected
branch."

The `control` field links this evaluation to the control catalog
via `reference-id` and `entry-id`, connecting the runtime result to
the catalog's static control. The nested requirement references the
same catalog; the optional plan references its declaring Policy.

### Step 2: Assessment Evidence

Inside each `assessment-logs` entry, the `evidence` array lists
every piece of data the provider collected for that requirement.
Each evidence entry has an `id`, `type`, `collected-at` timestamp,
and optionally a raw `payload` and `source` block.

In this example, both evidence entries are `IntotoAttestation` type
-- in-toto attestations produced by the Ampel policy evaluator and
the Snappy data collector respectively. The Ampel attestation
records the policy evaluation result, while the Snappy attestation
records the raw branch protection settings observed from the GitHub
API.

### Step 3: Source Provenance

The `source` block on each evidence entry identifies *where* the
data was collected from. Two fields establish the location:

- **`reference-id`**: Names the external system or artifact. This
  value ties the evidence to a `mapping-references` entry in the
  EvaluationLog metadata (see Step 5).
- **`coordinate`**: The precise location within that system -- an
  API path, file path, or JSON path expression.

In the first evidence entry,
`reference-id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules`
and `coordinate: .complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-ampel.intoto.json`
together tell you: "This attestation was collected from the Ampel
results directory, specifically the in-toto attestation file for the
complytime-demos repository's main branch."

> **CI pipeline tip**: Extract the `coordinate` value to locate the
> source artifact on disk or construct direct links in your CI
> reports.

When `reference-id` points to a Gemara artifact rather than an
external system, `entry-id` replaces `coordinate` to identify a
specific entry within that artifact. The `coordinate` and `entry-id`
fields are mutually exclusive per the Gemara schema -- set one or
the other, never both.

### Step 4: Integrity and Host Identification

Two additional fields help verify evidence integrity:

- **`digest`**: A cryptographic hash (`algorithm:hex`, e.g.,
  `sha256:1db6fe3e86de5172...`) pinning the observed content at
  collection time. Compare this digest against the current state of
  the source to detect drift since the scan.
- **`remarks`**: Prose from the provider about the collection
  context -- which host performed the scan, any caveats about the
  data's freshness, or environmental conditions. In the example,
  `Collected on host "scan-host" (machine-id: a1b2c3d4e5f67890...)`
  identifies both the hostname and the unique hardware identity
  of the machine that ran the scan.

  The machine-id is read from `/etc/machine-id` by default. To
  override the file path (e.g., in containers or CI environments
  where `/etc/machine-id` is not available), set the
  `COMPLYTIME_MACHINE_ID_FILE` environment variable. The file must
  contain a non-empty hexadecimal string no larger than 1 KB. When
  the file is unreadable or contains invalid content, the
  machine-id is silently omitted from the remarks.

> **SRE tip**: Use the `digest` field to build drift-detection
> pipelines. If a re-scan produces a different digest for the same
> `reference-id` and `coordinate`, the underlying configuration has
> changed since the last assessment.

### Step 5: Mapping References Cross-Reference

The `mapping-references` array in the EvaluationLog metadata identifies
both evidence sources and owning definition documents. See
[docs/EVIDENCE.md#resolve-definition-references](#resolve-definition-references)
for catalog and Policy joins. Each mapping reference includes:

- **`id`**: The identifier that control, requirement, plan, or evidence
  `reference-id` fields point to.
- **`title`**: A human-readable name for the document or external system.
- **`version`**: The version of the referenced system or artifact.
- **`url`** (optional): Where the referenced artifact can be
  retrieved.

The following diagram shows how `reference-id` values in evidence
source blocks resolve to `mapping-references` entries:

```text
Evidence Source                                 Mapping References
+-------------------------------------------+  +-------------------------------------------+
| evidence[0].source                        |  | mapping-references[2]                     |
|   reference-id:                           |  |   id:                                     |
|     ampel_github-com--complytime--      +---->|     ampel_github-com--complytime--       |
|     complytime-demos_main_              |  |     complytime-demos_main_                |
|     github--branch-rules                  |  |     github--branch-rules                  |
|   coordinate: .complytime/ampel/         |  |   title: Ampel policy attestation for     |
|     results/...ampel.intoto.json          |  |     complytime/complytime-demos@main      |
|   digest: sha256:1db6fe3e...             |  +-------------------------------------------+
+-------------------------------------------+
                                               +-------------------------------------------+
+-------------------------------------------+  | mapping-references[3]                     |
| evidence[1].source                        |  |   id:                                     |
|   reference-id:                           |  |     snappy_github-com--complytime--      |
|     snappy_github-com--complytime--     +---->|     complytime-demos_main_                |
|     complytime-demos_main_              |  |     github--branch-rules                  |
|     github--branch-rules                  |  |   title: Snappy observation for            |
|   coordinate: .complytime/ampel/         |  |     complytime/complytime-demos@main      |
|     results/...snappy.intoto.json         |  +-------------------------------------------+
|   digest: sha256:7bfca9fd...             |
+-------------------------------------------+
```

When both an authored policy mapping and a provider mapping use the
same `id`, the authored entry takes precedence. complyctl logs a
collision warning and annotates the retained entry's `description`
field with the discarded provider reference. Newly synthesized definition
mappings follow the stricter refusal rule described above: they must not
reinterpret evidence tokens or discard an unproven provider locator.

## Field Reference

The five `source` fields on each evidence entry, with their
serialized YAML/JSON names from the Gemara `EvidenceMapping` type:

| Field | YAML/JSON Key | Purpose | Example |
|-------|--------------|---------|---------|
| Reference ID | `reference-id` | Names the external system or Gemara artifact this evidence was collected from. Ties the evidence to a `mapping-references` entry. | `ampel_github-com--complytime--complytime-demos_main_github--branch-rules` |
| Coordinate | `coordinate` | Precise location within the referenced system (API path, file path, JSON path). Mutually exclusive with `entry-id`. | `.complytime/ampel/results/...ampel.intoto.json` |
| Entry ID | `entry-id` | Specific entry within a referenced Gemara artifact. Mutually exclusive with `coordinate`. | `block-force-push` |
| Digest | `digest` | Cryptographic hash of the observed content at collection time. Format: `algorithm:hex`. | `sha256:bfd7b62e770beb96d3ff...` |
| Remarks | `remarks` | Provider prose about collection context, host identification, or caveats. | `Collected on host "scan-host" (machine-id: a1b2c3d4...)` |

> **Note**: `coordinate` and `entry-id` are mutually exclusive per
> the Gemara schema. Use `coordinate` for locations within external
> systems (APIs, files). Use `entry-id` for entries within Gemara
> artifacts.

Field names are verified against the `gemara.EvidenceMapping` struct
YAML tags and the `EvidenceSource` struct in
`pkg/provider/client.go`.

## Report Formats

Evidence source provenance appears in different levels of detail
depending on the output format.

### EvaluationLog (YAML and JSON)

All five `source` fields are serialized when present. Fields with
empty values are omitted via `omitempty` in YAML. In JSON output
(`--log-format json`), evidence entries without source provenance
emit `"source": {"reference-id": ""}` because Go's `encoding/json`
does not omit zero-value struct fields and `reference-id` lacks an
`omitempty` tag. YAML output omits the `source:` key entirely in
this case (`goccy/go-yaml` treats zero-value structs as empty for
`omitempty`).

### Markdown (`--format pretty`)

The Markdown report renders only `reference-id` and `coordinate`
from the source, formatted as:

```
source: ampel_github-com--complytime--complytime-demos_main_github--branch-rules @ .complytime/ampel/results/github-com-complytime-complytime-demos-main-github--branch-rules-ampel.intoto.json
```

When only `reference-id` is present (no `coordinate`), the format
is:

```
source: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
```

This rendering is produced by `formatEvidenceMeta()` in
`internal/output/markdown.go`. The remaining three fields (`entry-id`,
`digest`, `remarks`) are available in the full EvaluationLog output
for users who need the complete provenance chain.

### OSCAL

OSCAL assessment-results reports preserve evidence on assessment
observations. Each control evaluation produces one finding, and each
assessment log produces one observation. The finding's
`related-observations` entries identify the observations created for
that control.

Each observation records its requirement and control IDs as Gemara
properties. Evidence is emitted in the observation's
`relevant-evidence` entries. Those entries retain the evidence
description, map available source identifiers and locations to
properties, and link to a matching mapping reference when one exists.

#### Migrating requirement-level finding parsers

This report structure is a breaking change for consumers that treat an
OSCAL finding as a requirement-level result. Update those consumers to:

OSCAL reports using this structure have `metadata.version` `2.0.0`; consumers
MUST select the control-level parser for that version.

1. Treat `results[].findings[]` as control-level findings. The finding
   target ID identifies the control, not an individual requirement.
2. Follow each finding's `related-observations[].observation-uuid` to
   the matching item in `results[].observations[]`.
3. Read the observation property named `requirement-id` to identify the
   requirement and the `result` property to identify its result.
4. Read `relevant-evidence` from that observation instead of expecting
   evidence on the finding.

Do not derive requirement counts from finding counts. A control with
multiple assessment logs has one finding and one linked observation per
assessment log.

#### Interpreting non-passing status

Do not treat every OSCAL `not-satisfied` finding as a failed assessment.
`NotApplicable` uses `not-satisfied` with the `not-applicable` reason, and
`NotRun` uses `not-satisfied` with the `not-run` reason rather than `unknown`.
Read each linked observation's `result` property and the finding status reason
to distinguish failed, not-applicable, and not-run assessments.

### SARIF

Evidence source fields are not currently included in complyctl's
SARIF output. The `go-gemara` SARIF converter does not process
evidence or source fields.

## Provider Support

Evidence source provenance requires provider support. When a
provider does not populate the `source` field on evidence entries,
the `source:` block is omitted from the EvaluationLog YAML output
and the `source:` line does not appear in Markdown reports.

Not all providers support evidence source provenance. Check your
provider's documentation for details on which evidence types include
source information and which fields are populated.

## Cleanup Grouping and Preview

Use `complyctl clean` to expire managed reports and their supporting
evaluations in one workspace. Preview first, then omit `--dry-run`
only after reviewing the groups and saving anything needed for audit:

```bash
complyctl clean --older-than 30d --dry-run --verbose
complyctl clean --older-than 30d
```

`--older-than` is required; there is no default age and no positional
argument. Workspace selection follows `--workspace` (or `-w`), then
`COMPLYTIME_WORKSPACE`, then the current directory. Select the project
root containing `.complytime/`, not `.complytime/` itself. The workspace
must already exist; cleanup does not initialize it or require policy
configuration, credentials, a registry connection, or providers.

The CLI calls `internal/evidencecleanup.Preview` for `--dry-run` and
`internal/evidencecleanup.Run` otherwise. Both share age, inventory,
grouping, coordination, and whole-group preflight rules. Cleanup sends
results to stdout and diagnostics to stderr, including with `--debug`;
neither mode creates or changes the workspace log file. The inherited
global debug help describes other commands' file logging, not cleanup.

### Managed Scope and Group Membership

The inventory considers recognized evaluation directories beneath
only these roots in the selected workspace:

- `.complytime/ampel/results/`
- `.complytime/opa/results/`
- `.complytime/openscap/results/`

An evaluation name contains `evaluation-`, a UTC collection-start
timestamp in `20060102T150405Z` format, a hyphen, and exactly 32
lowercase hexadecimal characters. Intermediate labels may be nested;
each label contains 1–80 ASCII letters, digits, underscores, or
hyphens. For example, the inventory fixtures use
`.complytime/opa/results/policy/target/evaluation-20261001T120000Z-0123456789abcdef0123456789abcdef`.
The evaluation directory and **all** its supporting outputs form one
indivisible evidence member, not separate file-level candidates.

Managed host reports live directly under `.complytime/scan/`. The
inventory selects format adapters using these naming conventions:

- `evaluation-log-` with a `.yaml` or `.json` suffix: EvaluationLog.
- `report-` with a `.md` suffix: Markdown with an embedded EvaluationLog.
- `assessment-results-` with a `.json` suffix: OSCAL assessment-results.
- `scan-` with a `.sarif.json` suffix: SARIF, subject to the provenance
  refusal described below.

Names select an adapter; they never prove a report's relationship to
evidence. The adapters read validated EvaluationLog content, the log
embedded in Markdown, or typed OSCAL evidence properties and mapping
references. Existing nonzero reports need no new provider marker.
Validated first-party publication metadata additionally joins its
explicit report set, as described below. Reports
with links to the same evaluation join one group, even when they cite
different files inside it. Sharing merges groups transitively across
reports and providers.

External or renamed report copies are outside the managed inventory
contract. Cleanup does not search for every copy or guarantee
protection of its references. Renaming is not a cleanup override:
report-like unknown files inside `.complytime/scan/` can instead block
the entire inventory. A changed filename that still follows a managed
convention still selects its adapter; its content determines its
relationships, not its apparent policy, target, or timestamp.

Evidence coordinates resolve relative to the selected workspace, or
as validated absolute local paths, including local `file://` URIs.
They can link only to already recognized evaluation units. They do
not authorize extra roots, access to another workspace, or remote
fetches. Mapping-reference URLs remain metadata, not fetch requests;
inline payloads without a source mapping are not filesystem targets.
CLI logs, configuration, scan inputs, OPA working clones, generation
state, caches, unrelated files, and unrecognized layouts remain
outside the managed groups. The flat evidence paths in the provenance
walkthrough above are not recognized retained-layout evaluations.

### Collection-Start Age and Shared Evidence

Age means elapsed time since the evaluation directory's encoded
collection start, not since report publication or the last filesystem
write. `--older-than` accepts one positive integer followed by lowercase
`d`, `h`, or `m`, such as `30d`, `24h`, or `60m`. A day is exactly 24
hours, an hour 60 minutes, and a minute 60 seconds. `1d`, `24h`, and
`1440m` give identical cutoffs, including across daylight-saving changes.
Missing values, zero, leading zeroes, signs, fractions, compounds
(`1h30m`), whitespace, other units, and integer overflow are invalid.
The inclusive maxima are `106751d`, `2562047h`, and `153722867m`;
larger counts fail before multiplication.

One captured UTC invocation time supplies the cutoff for every group.
With the fixed-clock fixture time `2026-11-18T12:00:00Z` and `30d`,
the cutoff is `2026-10-19T12:00:00Z`:

| Encoded collection start | Age decision                     |
| ------------------------ | -------------------------------- |
| `20261019T115959Z`       | Older; subject to preflight.     |
| `20261019T120000Z`       | Retain group: exact cutoff.      |
| `20261019T120001Z`       | Retain group: newer.             |
| `20261119T120000Z`       | Retain group: future start.      |
| `20260230T120000Z`       | Retain group: invalid date.      |

Every evaluation in a group must start **strictly before** the
cutoff. Reports with evaluations follow all connected evaluation ages;
neither report filename timestamps nor modification times establish
age. Optional provider metadata does not establish age, completion,
or inactivity. Strictly empty-evaluation first-party logs have the
publication-start exception below.

For example, the shared-evidence fixtures have report A cite an old
Ampel evaluation and `first.json` in a shared OPA evaluation. Report B
cites `nested/second.json` in that same OPA evaluation and an old
OpenSCAP evaluation. Both reports and all three evaluations form one
group. If the shared OPA evaluation starts exactly at the cutoff,
every member is retained, including both older evaluations. A
detectable access failure, unsafe member, missing required evidence
file, or unresolved mapping reference likewise blocks the whole
connected group. Preflight leaves every member byte-for-byte unchanged
and identifies the blocking member; it does not rewrite references.

### Reports Without Evaluations and Publication Metadata

New first-party scans can retain useful JSON/YAML EvaluationLogs and
Markdown reports even when an operational failure leaves no evaluation
entries. Cleanup can age those reports from the operation's captured
UTC scan start only when the log strictly parses with an explicitly
empty `evaluations` array and its publication bindings validate.
Missing/null evaluations, nonzero assessments without resolvable
evidence, malformed reports, or SARIF cannot use this fallback.
Older zero-evaluation reports without metadata remain blocked; cleanup
does not backfill metadata or guess age from Gemara metadata dates,
filenames, or filesystem timestamps.

The host writes one version 1 manifest per protected policy operation
under `.complytime/coordination/report-publications/<scan_id>.json`.
It reuses the activity's random ID and single UTC start. These are
durable report-publication records, **not unresolved activity**; normal
activity completion leaves them intact. The four required fields are:

- `schema_version`: `1`.
- `scan_id`: 32 lowercase hex characters matching the filename.
- `started_at`: the captured UTC RFC 3339 start with `Z`.
- `reports`: the ordered successful outputs, each containing exact
  workspace-relative `path`, `format`, and full-file `sha256`.

Formats are `evaluation-log-json`, `evaluation-log-yaml`, `markdown`,
`oscal`, or `sarif`. Paths must name managed reports directly beneath
`.complytime/scan/`; hashes contain 64 lowercase hex characters without
a prefix. Hashes detect changed bytes, not a malicious workspace owner
who can replace both metadata and reports. Strict parsing rejects
unknown/duplicate fields, unsafe paths, and conflicting claims. Reads
are bounded to 64 MiB per report body, 8 MiB per publication manifest,
256 MiB combined inventory, and 10,000 report/publication entries.
Reports above the former 8 MiB limit can establish their evidence links
under the raised bound. Bounded failures with complete, trustworthy
membership retain only the connected group. An unreadable, over-limit,
or otherwise unparseable report whose references are unknown refuses
inventory globally for both preview and execution; another readable
report sharing an evaluation cannot prove the failing report has no
other links. Restore the complete readable report before retrying;
do not delete evidence to bypass this refusal.

Exceeding the former 8 MiB report limit alone does not require retention.
A fully parsed report within the supported bound follows normal cleanup
eligibility; a separate blocker, such as missing evidence, retains its
connected group. Markdown with an earlier fenced section that may be an
EvaluationLog refuses inventory because its membership is ambiguous.
Fenced YAML examples without EvaluationLog membership fields and
incomplete delimiter lookalikes remain supported. Provider/catalog display
values have continuation lines indented, so findings, tables, and metadata
cannot impersonate host log sections; embedded log bytes remain unchanged.
For legacy reports, unclosed inline finding text is not a separate
standalone log section. Markdown bounds both
the input read and the assembled report to 64 MiB. Read or size failures
use the secondary formatter warning path without writing a Markdown report.

If a report cannot be restored within the supported bounds, or the
aggregate byte/entry limits are exceeded, there is no force override.
Quiesce writers or use a consistent filesystem snapshot to preserve the
entire workspace outside the active workspace, including reports,
evidence, configuration, and publication metadata. Keep that archive as
audit/retention material, not as an input to `clean`; the same refusal
still applies there. Resume scans in a fresh workspace, copying only
`.complytime/complytime.yaml` and reviewing its workspace-specific paths.
Do not copy old reports, evidence, or coordination records into it.
The new workspace starts with no managed evidence to clean; this is not
a migration or cleanup of the preserved archive.

Deleting an offending report is not a recovery shortcut: a binding
manifest can then refuse its missing report, and removing reports or
bindings can leave evaluations apparently reportless and age-eligible
for deletion. The metadata-only recovery below applies only when bound
reports are confirmed permanently gone, not to read, size, parse, or
aggregate-limit failures. Unresolved activity is a separate condition
requiring the stronger interrupted-scan recovery checks below.

The manifest commits atomically last after listed bytes close and
normal provider shutdown, while the existing shared scan access is
still held. Scans in the same workspace serialize through provider
shutdown; scans in different workspaces may run concurrently. Reports and metadata
never overwrite an existing publication. Secondary formatter errors
remain best-effort warnings; metadata may list the successful outputs
without claiming every requested format succeeded. Partial failed
files stay unclaimed and subject to ordinary fail-closed inventory.
A metadata failure returns nonzero without certifying an invalid set.
Provider operational errors retain their original nonzero exit but
do not prevent publication of successfully written reports.

An existing primary report filename, including a same-second repeat of
the same policy/target, fails that writer instead of truncating the
earlier report. Secondary report collisions remain formatter warnings.
There is no automatic scan retry to hide a collision.

Metadata joins its exact report set to the existing content-derived
evaluation graph. Every connected evaluation age and applicable
zero-report scan start must precede cutoff. A manifest never creates
evaluation relationships or overrides missing evidence/reference
checks. Unreferenced evaluations remain independent; there is no
provider allocation ledger or inference from directory differences.

### Reportless Evaluations and Conservative Refusal

A reportless (orphan) evaluation is not automatically disposable.
Only a complete managed-report inventory can establish that no
managed report references it. An incomplete evaluation, including one
without metadata or a completion marker, can then form a standalone
group if its age, activity, access, and safety checks pass. A report
with no establishable age is retained unless its strict zero-evaluation
content has validated publication metadata. Labels and results/report
roots are not expiry
members and are not candidates for pruning.

When a problem has a known scope, cleanup retains the affected
group while keeping independent groups' decisions. A missing file
inside a known evaluation, for example, keeps that evaluation linked
to every referring report. When possible relationships cannot be
bounded, it refuses workspace planning with no partial plan, rather
than treating apparently unreferenced evidence as orphaned. Malformed
reports, unsupported report-like variants, ambiguous coordinates,
and Markdown without an unambiguous embedded log can cause this
workspace-wide refusal.

Case-variant duplicate report fields are ambiguous and block planning
before typed decoding can overwrite evidence references. An evidence
coordinate rejected for unsafe or inaccessible traversal also blocks
workspace planning: cleanup does not follow a symlink to discover its
target or assume that target is an unreferenced evaluation.
An unmatched local evidence coordinate also blocks planning, even if
its final file is missing. Successful file access alone cannot
prove independence: case-insensitive filesystems can resolve different
spellings to the same evidence. Cleanup neither lowercases paths nor
assumes unmatched evidence is unrelated.
Absolute paths and file URIs outside the established workspace boundary
also block planning. An external alias can point directly into a managed
evaluation without passing through the workspace root; cleanup does not
treat that spelling as proof that the evaluation is unreferenced.

Current SARIF output lacks originating EvaluationLog and evidence
provenance. The adapter therefore refuses workspace planning whenever
a managed SARIF report is present, including an empty all-passing
report. Even a single apparently matching log, policy/target-like
filename, matching alert, or timestamp cannot prove ownership.
Formatters can publish across second boundaries, and names can
collide. Cleanup does not infer SARIF relationships from filenames
or silently omit SARIF to make other groups eligible.

### Read-Only Preview Decisions

`complyctl clean --older-than 30d --dry-run` calls the `Preview`
library API, which takes an existing workspace,
an explicit `OlderThan` threshold, and an injected clock. It captures
one age window, acquires exclusive workspace access, checks filesystem
support and unresolved activity, then inventories and preflights
complete groups. It needs no policy configuration, provider
installation, credentials, or registry connection. It does not create
or modify configuration, lock files, activity records, debug logs,
reports, or evidence.

For each otherwise eligible group, preview also prepares the same
descriptor-relative removal handles and platform checks as execution,
then closes them without unlinking anything. Insufficient file
descriptors or unavailable confinement facilities retain the group
rather than reporting `would-delete`.

Cleanup accepts `--format human|text|json`. With format omitted or empty,
the default is human unless `NO_COLOR` has a nonempty value. Explicit
format wins, including `--format human` with `NO_COLOR` set. Redirection
does not change that selection. Human output uses the same green tick
and red cross as doctor, without added ANSI styling; explicit text is
emoji-free, and JSON keeps its existing version 1 envelope.

Human adds one brief `✅ Cleanup completed.` or `❌ Cleanup failed.`
heading (with `preview` for a known preview). Success means the operation
completed, not that it deleted anything: no matches, repeat cleanup, and
ordinary age retention still succeed. Refusal, partial loss, and metadata
failure remain nonzero, even when artifact failure counts are zero.
Existing `[FAIL]`/`[KEEP]` detail labels do not gain additional emojis.

Both prose modes print the resolved workspace and concise report/evaluation
totals: deleted and retained for execution, would-delete and retained
for preview. Retained explicitly includes blocked members; failure
counts overlap rather than describing another disjoint outcome.
Preview explicitly says no deletion occurred. Ordinary age retention has
a plain reason distinguishing newer, exact-cutoff, future, and invalid
timestamps, without a `Blocker` label. Safety, access, discovery, and
partial-removal failures use grouped `[FAIL]` diagnostics with each
affected full path and distinct cause once, including when age
retention also applies. Local `p1`, `p2` references avoid repeating
paths across reasons, membership, and ordered removal progress.
Every summary uses singular nouns for exactly one (`1 report file`,
`1 evaluation directory`) and plurals for zero/many, including partial
and overlapping failed counts. This changes no service or JSON totals.
Human validation errors before cleanup render once on stderr, without
inventing workspace/times/counts. Readable early JSON intent still emits
one stdout document. Failed writers preserve available progress/recovery
on stderr; human fallback shows output failure, never a green heading.

Use `--verbose` for exact UTC capture time and exclusive cutoff, stable
group/member paths and reasons, exclusions, and exact removal progress.
Groups sort by their first member path; members sort by path. Counts
represent unique report files and evaluation units, not contained files
or group counts. Partial members never count as fully deleted or kept.
Exclusions are discovered out-of-scope entries, not a census of unrelated
workspace files. Successful runs do not repeat the safety reference text.

In the preview fixture with the fixed clock above:

- An old reportless Ampel evaluation is one `would-delete` member.
- An old OPA evaluation plus YAML/JSON EvaluationLogs, embedded-log
  Markdown, and OSCAL variants form another group: five
  `would-delete` members.
- An exact-cutoff OpenSCAP evaluation and its report form a retained
  group: two members, with the evaluation named as the age blocker.

The totals are two would-delete groups (six members) and one retained
group (two members); no member is actually deleted. Normal age
exclusions and no matches return no error. Bounded safety/access
failures return the full snapshot plus `ErrPreflightBlocked`, with
every member of each blocked group retained. Busy access, unresolved
activity, unsupported filesystems, or incomplete inventory return an
error without a partial plan. The CLI prints a returned snapshot even
when preflight reports blocked groups, then exits nonzero. No matches
and normal age exclusions exit zero.

Preview releases access when it returns. It does not reserve groups
or authorize later removal; a later execution must reacquire access
and repeat discovery and preflight. Passing preflight is not a
guarantee of future I/O success or transactional deletion. See
[Workspace Coordination and Cleanup Limitations](#workspace-coordination-and-cleanup-limitations)
for activity refusal, recovery, and the supported operating boundary.

### Irreversible Expiry and Partial Failures

Review `--dry-run` before running explicit cleanup, and retain
any reports and evidence needed for audit or recovery elsewhere.
Successful expiry permanently removes **both** the group's managed
reports and every supporting evaluation directory with its contents.
Cleanup provides no undo or transactional rollback. Preview is a
read-only snapshot, not a reservation of future groups; `Run` takes
fresh options, reacquires exclusive access, and repeats inventory and
whole-group preflight rather than accepting a saved preview.

Whole-group preflight checks every member before the first deletion,
including preparing access to every report and evaluation. A failed
check leaves the entire affected group unchanged and identifies the
blocking member. This zero-change guarantee for blocked preflight
does **not** guarantee future I/O success once removal begins.

`Run` removes group evidence, then reports, then exact publication
manifests. An unexpected removal error stops that group immediately:

- If evidence removal fails, all group reports remain unchanged.
  Earlier evaluations may already be gone, and the failing evaluation
  may have lost some files or directories. Remaining reports can
  therefore reference evidence that no longer exists; cleanup does
  not rewrite those references or restore deleted evidence.
- If report removal fails, all group evidence is already gone.
  Earlier reports may also be gone; the failing and unattempted
  reports remain. The group is not reported as fully deleted.
- If only metadata removal fails, reports/evidence may all be gone,
  but cleanup still returns nonzero with actual ordered progress.
  Remaining manifests stay in place; a later missing bound report
  refuses inventory for preview and execution instead of triggering
  automatic metadata garbage collection.

A publication that binds a report which is already gone is unbounded:
the missing report's evaluation links cannot be recovered. Cleanup
refuses the whole workspace at inventory time for both preview and
execution, with no partial plan and no deletion. To recover, confirm
the bound reports are permanently gone and remove only the stale
metadata file
`$WORKSPACE/.complytime/coordination/report-publications/<scan_id>.json`;
rerunning cleanup then classifies any remaining evaluations by the
normal age and group rules. Removing the manifest is an operator
recovery action, not authorization to delete evidence.

Inspect cleanup output even when it exits nonzero. Prose output identifies
actionable failures and partial loss; verbose text and JSON retain full
membership and progress. `deleted` means the complete member was removed;
`partial` means some contained entries were removed but the member remains.
`failed` identifies an attempted member with an error and no successful
unlink. Unattempted members remain `kept`; failed preflight groups remain
`blocked`. Counts distinguish these outcomes; partial and failed counts
may overlap. Exact removed paths include directories and contained paths
removed before failure, in actual removal order. These observations describe
this invocation, not subsequent external changes.

Independent safe groups continue after a bounded preflight or removal
failure, but the invocation still returns an error. Workspace-wide
refusals such as busy access, unresolved activity, or unbounded report
relationships stop execution before any deletion; a later workspace
revalidation failure stops further groups without undoing progress.
No matches, normal age exclusions, and repeated successful cleanup
return no error and exit zero. Invalid arguments, missing workspaces,
coordination or inventory refusal, safety/access failures, removal
errors, and result-output failures exit nonzero. If stdout fails, cleanup
preserves the write error and service error, and sends available exact
progress and recovery guidance to writable stderr. It does not retry
deletion, roll back, or emit a replacement JSON document.

### Structured Cleanup Output

Use `complyctl clean --older-than 24h --dry-run --format json` to consume
one JSON stdout document followed by a newline. `--verbose` does not filter
JSON. Debug and other diagnostics stay on stderr without file logging.

Schema version 1 always includes `schema_version`, `mode` (`preview` or
`execution`), `workspace`, `captured_time`, `cutoff`, `totals`, `groups`,
`exclusions`, `removed_paths`, `error`, and `path_bytes`.
Times are exact UTC RFC 3339
values. Unknown context and inventory are `null`; known-empty arrays are
`[]`. Incomplete discovery preserves observed entries with unknown totals,
never a deletion-authorizing partial plan. Known no-removal progress is
always `[]`, including on validation errors.

For byte-exact filesystem paths, check the additive `path_bytes` object.
It is always present, `{}` when empty, including on early errors. Each key
is an RFC 6901 JSON Pointer to a path string in the final document; each
value is the original path bytes in standard padded RFC 4648 base64
(`+/` alphabet, no line breaks). If an entry exists, decode it and use
those bytes as the authoritative path. Otherwise use the existing string.
Valid UTF-8 paths, including literal U+FFFD, remain unchanged and have no
entries. Invalid UTF-8 display strings may contain replacement characters;
distinct filenames can therefore have identical display strings.

Metadata covers `workspace`, path-derived group `id`, member/exclusion
`path`, all reason/error `paths` (including recursive error `causes`), and
top-level/group/member `removed_paths`. Every occurrence is indexed
separately. For example, `/groups/0/members/1/removed_paths/0` addresses the
first successful removal of the second member in the first group. Pointer
tokens escape `~` as `~0` and `/` as `~1`; array indexes are zero-based.
Filename characters are values, not pointer tokens. Metadata keys are
encoded in lexical order; removal arrays retain actual unlink order,
including partial progress before failure. Messages, recovery text, and
non-path identifiers are not encoded. This representation does not change
filename eligibility or authorize additional deletion roots.

`totals.reports` and `totals.evaluations` each contain `deleted`, `kept`,
`would_delete`, `partial`, and `failed` counts. Groups have `id`, `status`,
`reasons`, `members`, `removed_paths`, and `error`. Members have `path`,
`kind` (`report`, `evaluation`, or additive `metadata`), `status`,
`reasons`, `removed_paths`, and
`error`. Group/member statuses are `would_delete`, `deleted`, `kept`,
`blocked`, `partial`, or `failed`. Exclusions have `path`, status `excluded`,
and `reasons`. Removed paths are workspace-relative and ordered by actual
removal, not display order.

Metadata members never count as reports, evaluations, or scans. Their
errors, removal paths, and `path_bytes` retain the normal member shape.
An incomplete inventory keeps the complete global error once at
`error`; observed members use bounded `discovery_failure` reasons
referencing `/error`, without copying that graph into each member.
Successfully emitted cleanup diagnostics have one process-level owner;
the entrypoint does not log and print the returned graph again.

Each reason has a stable `code`, human `message`, and affected `paths`.
Codes distinguish `age_newer`, `age_at_cutoff`, `age_future`, `age_invalid`,
`safety_failure`, `access_failure`, `discovery_failure`,
`coordination_failure`, and `removal_failure`; exclusions use
`outside_managed_scope`. Errors have `code`, `message`, `paths`,
`recovery_steps`, and nested `causes`. Match codes rather than English
messages. Validation and workspace resolution use `validation_failure`
and `workspace_failure`; combined errors can use `combined_failure`.

Missing age, bad arguments, invalid values, and flag-parse failures also
produce this envelope when JSON intent is readable. For error rendering
only, clean inspects tokens before the first literal `--`, even after a
bad argument/flag. The last explicit `--format=json` or `--format json`
occurrence wins. An invalid final format, missing value, or value beginning
with `--` falls back to stderr text errors. Tokens after `--` cannot select
JSON. Readable `--dry-run` Boolean intent sets mode; invalid Boolean intent
sets it to `null`. Early errors start no workspace hooks or cleanup service.

## Workspace Coordination and Cleanup Limitations

Use updated complyctl hosts for operations that share a workspace.
Host-side coordination protects provider work and report publication
from conflicting participating operations. This coordination is in
place for scan, generation, relevant `get` artifact removal, `init`,
and `clean`, including cleanup preview.

### Coordinated Operations

On Linux and macOS, scan and generation use shared workspace access
when creating a missing generation lock file, then release that access
before waiting for the generation lock. Once held, they briefly acquire
exclusive workspace access to check for unresolved provider activity.
They hold shared workspace access while providers run and shut down.
Unresolved activity prevents new scans or generation until the recovery
steps below are complete. `init` and cleanup require exclusive workspace
access. Conflicting workspace access fails promptly. Workspace aliases
contend on the same directory, while separate workspaces remain independent.

Complypack synchronization requires exclusive workspace access and no
unresolved provider activity before it updates the cache. If the workspace
is busy, let the active operation finish and rerun `complyctl get`.
An earlier update may still leave an invalidation pending, including
updates made by older hosts or updates used by another workspace.
While the complypack remains configured, its persisted
`invalidation_generation` in `state.json` requests invalidation
even when the cached digest already matches. Completion is recorded for
the canonical (absolute, symlink-resolved) workspace and repository;
`invalidation_completed` records each workspace's acknowledged generation;
another workspace cannot consume this workspace's retry. Do not delete
invalidation metadata to silence the error. Legacy `invalidation_pending`
markers remain readable and each workspace completes them independently.
Completion checks also compare the selected directory with recorded completion
paths by filesystem identity. Case aliases on case-insensitive filesystems
therefore reuse a completed generation without removing newly generated
artifacts again; distinct case-sensitive directories remain independent.
Completion records remain keyed by workspace path; no inode-based identity
format is stored. A deleted or inaccessible
completion path cannot prove completion for another spelling, so it does not
suppress that selection's pending invalidation.
Unresolved activity still requires the recovery checks below before retrying.

On Linux and macOS, state updates take a nonblocking exclusive lock on the
data directory, shared by all current state writers, and apply only their
intended changes to the latest `state.json`. Concurrent `get` operations
using the same state store can therefore fail with a state-store busy
error even in different workspaces; rerun after the writer finishes.
Policy verification, downloading, and staging run before the lock.
Complypack fetching and unpacking also run before the lock. Policy
installation and complypack publication and eviction run under the lock,
before state is saved. If the lock cannot be acquired, the active policy
and complypack stores and `state.json` stay unchanged, including on a
first install or a refresh. This does not roll back a published store if
saving state fails or the process is interrupted after publication.
A retry acknowledges only the generation it invalidated. If a concurrent
mutation changes that generation during invalidation, completion is refused
and asks you to rerun. A lock-close error after a successful save does not roll back
the saved state; retry remains safe.

If locking is unavailable rather than busy, check the named data directory's
permissions and filesystem directory-locking support. For a filesystem
without that support, move the state and providers to a supported local
filesystem and set `XDG_DATA_HOME` to its parent data directory
(`complytime` is appended). Do not delete the state to work around locking.
Older binaries and external writers do not participate in this state lock;
do not run them concurrently with current writers. Outside Linux/macOS,
existing non-cleanup commands retain their uncoordinated platform behavior.

This retry covers coordination failures. Filesystem removal failures
remain warnings, and scan-time digest checks remain the regeneration
backstop. Filesystem-failure retry policy and crash consistency between
cache writes and state persistence are tracked separately in
https://github.com/complytime/complyctl/issues/1030.

Separately, scan and generation hold a workspace generation lock while
using provider artifacts. Scans in the same workspace currently wait
for one another, even when unfiltered; waiting counts against the
command timeout. Complypack synchronization also waits for this lock.
The lock file is `.complytime/generation.lock`.
On AIX, generation locks use process-scoped file locking; operations
within one process serialize even across different workspaces.

The command reports when it waits for that lock.

Generation refuses provider writes if a generation-state path is a
symlink or a state file is non-regular, unreadable, malformed, larger
than 8 MiB, or lacks evaluator ownership. Pause workspace activity and
inspect the named path. Back up any needed metadata, then repair the
path or remove only the affected
rebuildable generation-state file after confirming it is safe. Rerun
generation; do not remove reports or evaluation evidence.

Before starting providers, the host persists a uniquely owned activity
record under `.complytime/coordination/operations/`. If locking or
record persistence fails, provider startup stops. Generation nested
inside a scan reuses the scan's access and activity record.

The scan holds access through report publication and normal provider
shutdown, not merely until a scan response arrives. After provider
RPCs complete normally and report writes finish, the host completes
normal provider teardown, removes only its own unchanged activity
record, and releases access. Handled application errors returned in a
successful provider response do not imply uncertain completion. A
handled scan or report-writing error can also release protection
without a leftover record after normal provider shutdown; this does
not mean that the scan succeeded or every report was published.

### Interrupted Activity and Cleanup Refusal

Treat a remaining activity record as unresolved activity, not as an
expired lock. A killed host can lose its kernel lock while a provider
or provider-launched tool still runs. Host interruption, abnormal or
forced provider termination, operation-bearing RPC failure, or
cancellation with uncertain completion leaves the record in place.
A discovery-only error occurs before the provider serves any `Generate`
or `Scan` request. A `Describe` RPC error may recover only when the SDK
adapter's completion trailer confirms that the provider implementation
returned, the call was not cancelled or deadline-expired, and the
provider then shuts down normally with exit 0. A status code or
ordinary response trailers alone do not establish handler completion.
Interrupted responses and errors with missing, malformed, duplicate,
or unsupported completion evidence retain activity even after exit 0.
Older provider binaries remain compatible, but must adopt the
`pkg/provider` SDK adapter from the complyctl release containing this
change and be rebuilt to recover from discovery RPC errors. Custom
provider protocol implementations need compatible completion evidence
as well. Successful responses, including an unhealthy-provider response,
keep their existing behavior. This trailer is a convention between
trusted provider peers, not cryptographic verification of a hostile
binary or proof that descendant tools exited.

Local context cancellation/deadline or gRPC
`Canceled`/`DeadlineExceeded` always retains uncertainty, even with the
completion trailer. This includes a handler blocked past the production
30s deadline. When completion is otherwise established, a status-0
self-exit that races the pre-shutdown process-exit check is also
treated as normal shutdown and the record is released
(bounded limitation; a race-free check remains follow-up work). Closing
workspace access alone does not remove a retained record.

The coordination checks reject unresolved activity even after the
kernel lock becomes available. Cleanup uses these checks before
deletion and refuses malformed, unreadable, or unsafe
coordination state as well. Elapsed time, a missing PID, and provider
metadata do not establish inactivity or automatically clear records.
Process identifiers in a record are diagnostic hints, not authority
to kill processes. There is no automatic stale-record or force-clean
override; unresolved records block cleanup until manual recovery.

Normal provider completion is the supported host-operation boundary,
not proof that every arbitrary descendant process has exited. Do not
clear records merely to bypass refusal: manual recovery requires
stopping all writers and preventing new scans. Absence of a record
does not establish that independent writers are absent.

### Interrupted-Scan Recovery

Use this procedure when an unresolved activity error blocks workspace
access. The error identifies the canonical workspace and exact
filesystem-discovered paths; the check leaves records intact and
deletes no reports or evidence. Cleanup preview uses this same
coordination check and cannot bypass unresolved activity.

1. Pause scheduled jobs and prevent new scans against this workspace.
   Keep them paused throughout recovery and the subsequent preview.
2. Stop all writers: affected complyctl hosts, providers, and
   provider-launched child tools, as well as independent callers.
   Record contents, elapsed time, and missing or reused PIDs cannot
   establish that all writers have stopped. Do not kill processes
   based on recorded PIDs or execute commands from record contents.
3. If you cannot confidently establish writer shutdown, restart the
   machine or VM that owns the writers, or stop the complete isolated
   container environment containing them. Restarting a terminal,
   complyctl alone, or an unrelated container is insufficient.
   Prevent automatic job restarts. If other machines or environments
   can write the workspace, stop those writers too or do not proceed.
4. Only after all writers have stopped and new scans remain paused,
   manually remove **only the exact unresolved activity records**
   identified by the error. This is your assertion of exclusive
   control, not proof supplied by complyctl. Do not use wildcards or
   remove the coordination directory, reports, evidence, configuration,
   or unrelated files. Recover each operation separately; other
   unresolved records continue blocking access.
5. Rerun `complyctl clean --older-than 30d --dry-run` with your chosen
   workspace and age, and review it before explicit cleanup. Removing a
   record never overrides a live updated host's kernel lock. Preview must
   still pass all other safety checks; recovery does not authorize deletion.

Malformed and unreadable records require the same precautions. Paths
come from filesystem discovery, not fields inside the records, and
diagnostics quote them to escape control characters. Quoted diagnostic
paths are not shell commands or shell-escaped arguments. Do not
construct executable shell commands from untrusted record contents.

An error may instead identify an unsafe or inaccessible coordination
directory. Inspect and repair that specific problem under the same
stopped-writer conditions; do not recursively delete the directory or
follow a symlink to clear the error. There is no automatic stale-record
expiry, PID-killing recovery, or force-clean override. See
[Interrupted Activity and Cleanup Refusal](#interrupted-activity-and-cleanup-refusal)
for the normal-completion boundary and why interruption retains records.

### Operating Systems and Filesystems

For exact devcontainer, native macOS, and Docker/Podman verification steps,
see [Cleanup native-platform testing](EVIDENCE_NATIVE_TESTING.md). The runbook
separates native matrix evidence from emulated runs and container filesystem
refusal checks.

The host release matrix targets Linux and macOS (`darwin`), each on
amd64 and arm64. Cleanup has Linux and Darwin backends for these
targets; macOS is not an excluded cleanup platform. This support
boundary is not a claim that all native runtime matrix checks or live
cross-repository checks are complete. Cross-compilation alone does
not verify runtime behavior. Operating system support does not imply
support for every filesystem:

- Linux cleanup requires a local ext4, XFS, Btrfs, or tmpfs workspace.
- macOS cleanup requires a local APFS workspace.
- The cleanup support check refuses unknown, network, FUSE, overlay,
  and HFS+ filesystems. This includes container workspaces on overlay
  filesystems, even when the host runs Linux.

macOS preflight inspects ACL metadata on the opened file descriptor through
libSystem, using the vendored PureGo binding on amd64 and arm64. Builds still
support `CGO_ENABLED=0`; no additional library installation is needed. An ACL,
unavailable binding, or failed metadata query blocks the affected group rather
than falling back to a pathname check or assuming that no ACL exists.

The cleanup filesystem allowlist does not apply to ordinary scan or
generation coordination. Those operations still require working
locking and activity-record persistence on Linux and macOS; they do
not silently proceed unprotected on failure. Passing the workspace
filesystem check alone does not validate descendant mounts or
authorize deletion. Cleanup also refuses unavailable
confinement facilities and unsafe or ambiguous mount layouts.

Host-side locking and activity-record protection work with unchanged
provider binaries launched by an updated host, without a new provider
RPC. Recovery from discovery-only `Describe` RPC errors additionally
requires the SDK completion trailer described above; unchanged older
providers remain protected but do not gain that recovery behavior.
Older hosts, direct provider calls, and independent external writers
do not participate in these host locks. Running them against the same
workspace during cleanup is unsupported. Keep the workspace namespace
stable: external directory moves and administrative mount changes are
outside the supported operating mode. Windows is not a host release
target or part of the cleanup support boundary; existing non-cleanup
commands retain their platform behavior outside Linux and macOS.

## See Also

- [Quick Start](QUICK_START.md) -- getting started with complyctl
- [Man page](man/complyctl.md) -- full CLI reference including
  OUTPUT and FILES sections
