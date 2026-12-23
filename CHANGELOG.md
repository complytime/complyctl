# Changelog

## Unreleased

### Breaking Changes

- **BREAKING**: OSCAL assessment-results reports now represent each control
  evaluation as one finding and its assessment logs as linked observations.
  Consumers that count or associate findings by requirement ID MUST instead
  follow `related-observations` from each control-level finding and read the
  `requirement-id` property on each observation. Evidence now appears in the
  observation's `relevant-evidence` entries. See `docs/EVIDENCE.md` for the
  migration details. `NotApplicable` now uses `not-satisfied` with the
  `not-applicable` reason, and `NotRun` uses `not-run` rather than `unknown`.
  Consumers MUST NOT treat every `not-satisfied` finding as a failed
  assessment. The report `metadata.version` is now `2.0.0` so automated
  consumers can select the control-level format.
  Spec: `openspec/specs/oscal-assessment-results/spec.md`

- **BREAKING**: EvaluationLog definition references now identify the owning control
  catalog and each plan's declaring Policy, including imports, rather
  than the configured policy selector. Consumers MUST resolve these IDs
  through metadata mapping references; JSON/YAML field shapes and
  provider APIs remain unchanged. Missing or ambiguous ownership and
  conflicting new definition/evidence mappings refuse publication.
  Ambiguity detection includes resolved guidance catalogs, so an authored
  guidance mapping cannot mask a same-ID declaring Policy.
  Evidence tokens, routing selectors, target names, filenames, cleanup
  rules, and historical files remain unchanged. Authored URLs are not
  repaired. See `docs/EVIDENCE.md#resolve-definition-references`.
  Before upgrading, give owning catalogs authored `metadata.id` values and
  bind plan `requirement-id` values to actual catalog assessment requirements,
  not control IDs. Known mapping/document versions must agree, and duplicate
  Policy metadata IDs are refused. New definition IDs that claim undeclared
  evidence tokens or overlap provider mappings with unproven document identity
  now refuse the affected target with a non-zero scan exit; valid targets still
  publish. The first scan may automatically regenerate provider artifacts.
  Spec: `openspec/changes/archive/2026-12-15-correct-evallog-definition-references/`.

### Added

- Release-critical binary tests cover cleanup preview/deletion,
  publication lifecycle, refusal/recovery, definition-reference
  binding, and duplicate target names in JSON/YAML. Test fixtures
  preserve production behavior and existing release gates.
  Partially addresses #1033; broader coverage remains deferred.
  Plan: `openspec/changes/1033-release-functional-coverage/`.
- `complyctl scan --exclude-control` omits named controls from scoped
  provider execution. Excluded controls with requirements appear as Not Run
  in EvaluationLogs and as findings without fabricated observations in OSCAL;
  those without requirements are omitted. The flag
  cannot be combined with `--include-control`. Verified provider builds
  are required. Spec: `openspec/changes/scan-control-exclusion/`.
- `complyctl scan --include-control` scopes evaluation to selected Gemara
  controls for provider builds verified to support it. The EvaluationLog
  contains only selected controls with returned assessment results. AIX
  builds use process-scoped generation locks with in-process serialization.
  Scans in the same workspace serialize through provider shutdown.
  On Linux and macOS, unresolved provider activity blocks new scans
  and generation until recovery; complypack synchronization checks
  workspace access before updating its cache. No-op generation does not
  publish freshness state, and explicit generation requires a matching target.
  Spec: `openspec/changes/scan-control-id-filter/`.
- `complyctl scan` accepts an optional `targets[].name` in the workspace
  configuration and writes it to `target.name` in the EvaluationLog
  (YAML and JSON). The name defaults to the target `id` when omitted;
  duplicate names are allowed because `id` remains the routing and
  filename key. Spec: `openspec/changes/archive/2026-12-15-target-name-evallog/`.
- Cleanup now supports `--format human|text|json`, matching doctor's default
  and `NO_COLOR` precedence. Human output adds one green/red status heading;
  no-op and age-only retention are successful completions. Explicit text
  stays emoji-free, JSON is unchanged, and every prose summary uses correct
  singular/plural nouns. Early human errors have one stderr owner; failed
  output retains progress without borrowing a green completion heading.
- First-party scan publication metadata lets cleanup expire strictly empty
  EvaluationLogs and their embedded-log Markdown reports using the captured
  UTC scan start, without changing Gemara schemas, provider APIs, or secondary
  formatter warning exits. Legacy zero-evaluation reports
  without metadata remain protected. Metadata binds successful paths/hashes,
  counts as neither reports nor evaluations, and is removed only after group
  evidence and reports. Changed bindings and partial failures remain fail-closed.
- Cleanup text now groups actionable `[FAIL]` diagnostics with each full path
  and distinct cause once. Retained counts explicitly include blocked members;
  verbose adds membership/progress without repeating the error graph. The
  executable no longer logs and prints errors already successfully rendered by
  cleanup. Writer failures retain their causes and stderr recovery/progress.
- Linux cleanup mount-refusal tests have an opt-in `make test-filesystem`
  target with all 12 scenarios in race/CGO=1 and CGO=0 modes, retained execution
  evidence, and offline false-green regressions. An independent source-checkout
  Testing Farm plan targets Fedora 44/45/rawhide x86_64; existing Fedora and
  CentOS RPM smoke checks keep their own plan. Historical four-target evidence
  at `b8d6c80f` verifies 96 child transcripts; it is not current-head native
  certification. The broader task 5.4 matrix and human task 10.9 verification
  remain open. See `docs/TESTING_FARM.md` for the retained evidence scope.
- `complyctl clean --older-than <duration>` expires workspace-local managed
  reports and supporting evaluations as whole preflighted groups, with
  `--dry-run` preview and host coordination to protect participating
  scans. Cleanup removes evidence before reports; expiry is irreversible
  and unexpected failures can leave partial deletion without rollback.
  Thresholds accept strict positive integer `d`, `h`, or `m` units.
  Default output summarizes report/evaluation counts; `--verbose` adds
  paths and progress. `--format json` supplies a version 1 envelope on
  success and readable-format errors, including exact partial removals.
  Its additive `path_bytes` map preserves non-UTF-8 paths as base64 keyed
  by JSON Pointer, so distinct filename bytes remain distinguishable even
  after partial deletion. Empty metadata is always `{}`; eligibility is
  unchanged. Retained-group details avoid quadratic blocker duplication,
  and detected owner-permission restrictions use `access_failure` codes.
  Linux allows local ext4, XFS, Btrfs, and tmpfs; macOS allows APFS.
  Unresolved activity and unprovable report relationships fail closed;
  current managed SARIF reports block cleanup because provenance is
  missing. See [cleanup guidance](docs/EVIDENCE.md#cleanup-grouping-and-preview)
  for scope, exclusions, and manual recovery.
  Spec: `openspec/specs/evidence-cleanup/spec.md`.
- Cross-repository validation follows the scan's mapped Ampel/Snappy
  evidence instead of filename globs, supports explicit prebuilt hosts via
  `COMPLYCTL_BIN_DIR`, and exports/schema-validates JSON and YAML logs.
  `make test-cross-repo-evidence` exercises evidence and host selection
  offline. Spec: `openspec/specs/cross-repo-integration-test/spec.md`.
- Maintainers can preview generated release notes for committed HEAD with
  `make release-notes-preview` before selecting a tag or publishing. Spec:
  `openspec/specs/release-notes-preview/spec.md`.
- Provider API compatibility guardrail: `api-compatibility` compares the
  protobuf and exported Go contracts with the latest stable release in the
  current major version, failing closed on analysis errors. Default baseline
  remotes must identify the canonical repository; other sources require an
  explicit `API_COMPATIBILITY_REMOTE` selection. `apidiff` detects
  exported API comparability changes; downstream validation remains required
  for unkeyed composite literals and provider interoperability. Spec:
  `openspec/specs/public-api-compatibility/spec.md`.
- `complyctl get --from-oci-layout <path>` imports digest-pinned configured
  policies and complypacks from a local OCI image layout for air-gapped
  provisioning. (#892)
- Evidence source provenance documentation: new `docs/EVIDENCE.md`
  reference document with auditor-narrative walkthrough, field
  reference table, and report format visibility guide. Updated
  `docs/QUICK_START.md` with "Understanding Scan Output" subsection
  and `docs/man/complyctl.md` with OUTPUT section covering evidence
  fields and report filename patterns. (#876)
- Multi-format scan output: `--format` flag now accepts multiple values
  via comma-separated syntax (`--format oscal,sarif`) or repeated flags
  (`--format oscal --format sarif`). New `--format all` convenience
  shorthand expands to all three secondary formats (OSCAL, SARIF,
  Markdown). Duplicate values are rejected. Formatter failures use
  partial-success semantics: warnings printed to stderr, remaining
  formats still produced. (#890)
- Provider-side mapping references: providers can now supply
  `MappingReference` entries (id, title, version, description, url)
  via the new `mapping_references` field on `ScanResponse`. When
  policy and provider sources declare a mapping reference with the
  same ID, the policy-sourced entry is retained and a collision
  warning is emitted to stderr, the debug log, and the
  EvaluationLog Description annotation. Backward-compatible --
  providers that do not send mapping references are unaffected.
- Evidence source provenance via `EvidenceMapping`: providers can now
  report **where** evidence was collected from using the new `source`
  field on the proto `Evidence` message (field 6). New `EvidenceSource`
  SDK type in `pkg/provider/` with `ReferenceID`, `Coordinate`,
  `EntryID`, `Digest`, and `Remarks` fields. Evidence source is mapped
  through the evaluator to `gemara.EvidenceMapping` and rendered in
  Markdown reports. Backward-compatible -- providers that do not send
  `source` are unaffected. (#841)

### Changed

- Retire the legacy `scripts/setup-github-workflows.py` bootstrap utility,
  which predates the organization's shared infrastructure in
  `https://github.com/complytime/org-infra`. Repository workflows now use
  that shared infrastructure rather than this standalone setup script.
  The maintainer also removed its obsolete Gitleaks path exemption.
  Spec: `openspec/changes/retire-workflow-setup-harden-spdx/proposal.md`.
- Local provider API compatibility checks accept stable Buf versions from
  `1.50.0` onward, avoiding a downgrade for contributors with newer tools.
  CI retains Buf `1.50.0`, and `apidiff` retains its exact revision. (#880)
- RPM spec modernized for Fedora Go packaging guidelines: switch to
  `%gobuild` macro for debuginfo generation, adopt `go-vendor-tools`
  for vendored license verification, use `%gocheck2` for unit tests,
  `%autorelease` for release numbering. Generalized Fedora 43 Go
  version compatibility sed. (#rpm-spec-modernization)
- Packit config updated with `post-modifications` action for vendor
  archive generation, `srpm_build_deps` for Copr builds, and
  `go-vendor-tools.toml` sync to dist-git. CentOS Stream targets
  temporarily removed (go-vendor-tools unavailable).

### Fixed

- On Linux and macOS, `complyctl get` now leaves the active policy
  cache and `state.json` unchanged when the shared state lock is busy.
  A retry can no longer mistake a partially published refresh for the
  previously cached policy. (#1036)
- The SPDX hook now confines file access to its own checkout and refuses
  traversal, repository metadata, symlinks, hard links, and special files.
  Read or decode failures never trigger writes, and write failures no longer
  report successful repairs. Existing source bodies, shebangs, and file modes
  are preserved. Header checks count physical lines, and repairs preserve
  control characters inside shebang arguments so executable sources stay
  executable. Run the offline regressions with `make test-spdx`.
  Spec: `openspec/changes/retire-workflow-setup-harden-spdx/specs/source-license-hook/spec.md`.
- SHA-384 policy sync regression tests now use real content-addressed OCI
  manifests, avoiding invalid digest aliases rejected by ORAS 2.7.1.
  The fixture correction addresses the unit-test and RPM-check failures
  observed in PR #1019 without weakening digest validation.
  Spec: _(none — test-only fixture correction, `skip_specs: true`)_.
- Busy-workspace failures no longer silently strand a complypack refresh:
  `complyctl get` records an invalidation generation in `state.json` when a
  complypack cache/state mutation is persisted, retries the generated-artifacts
  invalidation on a later `get` even when the cached digest already matches,
  and fails closed with an actionable busy error stating the invalidation is
  pending. Completion is scoped to the canonical workspace and repository,
  so another workspace cannot consume its retry. Targeted, locked state
  updates preserve concurrent changes, and an older retry cannot acknowledge
  a newer complypack mutation. Legacy pending markers remain readable.
  On Linux/macOS, competing state writers now fail promptly with retry
  guidance rather than silently overwriting updates, including across
  workspaces. Complypack publication takes this lock before replacing active
  cache content or evicting versions, so a refused state lock preserves both
  content and state. Other platforms retain their existing uncoordinated behavior.
  Completion checks recognize directory identity across case aliases without
  conflating distinct directories on case-sensitive filesystems.
  The retry removes stale `.complytime/<evaluator>/` artifacts and
  generation state, and the scan-time digest comparison remains the
  defense-in-depth backstop. Filesystem-removal failures remain warnings;
  crash-window durability is tracked separately in #1030. See
  `docs/EVIDENCE.md`. Spec:
  `specs/006-cleanup-coordination-hardening/`.
- Report publication and cleanup inventory now tolerate large reports: report
  bodies are read with a bounded 64 MiB per-report limit, while the 8 MiB limit
  continues to bound publication manifests. Reports above the former limit
  can now establish their evidence links; bounded failures with complete,
  trustworthy membership retain only their connected group.
  Unreadable or over-limit reports whose full membership
  cannot be established still refuse inventory globally before any deletion.
  Markdown embedding now negotiates a backtick fence
  length that does not collide with the embedded EvaluationLog, so provider
  findings may quote YAML examples without impersonating host log sections:
  continuation lines in display values are indented, while embedded log
  bytes remain unchanged. Earlier
  fenced sections that may carry evidence links refuse inventory before
  deletion. The embedding read and assembled Markdown both use the report
  bound; failures warn without writing Markdown or stopping other formats.
  Publication, inventory, and embedding share bounded byte consumption with
  explicit report/manifest limits. Large reports within the supported bound
  follow normal cleanup eligibility unless a separate blocker applies. The
  256 MiB aggregate and 10,000-entry caps remain global refusals. Spec:
  `specs/006-cleanup-coordination-hardening/`.
- Devcontainer bundle registration now inserts mounted bundles inside the
  `policies:` list via `.devcontainer/scripts/register-bundle-policy.sh`
  instead of before `^targets:`, fixing silent misplacement under
  `complypacks:` that broke the private-bundle workflow. Placement is
  correct for the shipped order (`policies:` -> `complypacks:` ->
  `targets:`), `complypacks:` before `policies:`, `targets:` before
  `policies:`, and `policies:` last. Handles `policies: []` and creates a
  valid `policies:` block when the key is absent without a bare top-level
  sequence. Follows LF line endings, column-0 top-level keys, and
  two-space list items. Idempotency uses exact-line `grep -qxF` to avoid
  `foo`/`foo-bar` substring collisions. A pre-misfiled entry under
  `complypacks:` warns on stderr with `line N under '<block>:'`; on
  success, stdout is one token (`inserted`, `present`, or `misfiled`),
  and error paths print no token. No automatic self-heal. Rewrites use a
  same-directory `mktemp` with `trap` cleanup and preserve the original
  file mode via atomic `mv`. Offline suite
  `tests/post_create_registration_test.sh` runs via
  `make test-post-create-registration` (no Docker/registry/network) and is
  wired into `ci_local.yml`. (#749)
  Spec:
  `openspec/specs/devcontainer-bundle-registration/spec.md`
- EvaluationLog steps now use the resolved plan ID to select their
  complypack source, preserving digest qualifiers when plan and
  requirement IDs differ. Requirement-scoped assessments retain exact
  requirement lookup. Missing or empty plan references keep provider
  step names bare rather than borrowing a requirement's source.
  JSON and YAML share this behavior; provider step names and historical
  reports remain unchanged. See
  [docs/EVIDENCE.md#step-source-qualification](docs/EVIDENCE.md#step-source-qualification).
  Spec: `openspec/changes/archive/2026-12-15-fix-step-complypack-lookup/`.
- **ci**: Stop requesting Packit builds, tests, and downstream updates for
  end-of-life Fedora 43; retain Fedora 44/45, Rawhide, and existing
  CentOS Stream 9/10 build and RPM smoke coverage.

- Provider recovery no longer leaves a workspace activity record that blocks
  `clean`, `get`, or `init` after an ordinary discovery-only `Describe` RPC
  error (e.g., `Unavailable`) when the SDK completion trailer confirms the
  provider implementation returned and the provider then shuts down normally
  with exit 0. Interrupted responses and errors without completion evidence
  retain activity, including from older providers until rebuilt with the
  updated SDK; successful responses are unchanged.
  A discovery-only `Describe` blocked past the production 30s deadline
  (local context cancellation/deadline or gRPC `Canceled`/`DeadlineExceeded`)
  is retained as `discovery-only` uncertain even if the provider later exits 0.
  `CleanupNormal` errors now name `discovery-only` versus `operation` risk,
  while force-kill, non-zero self-exit, startup or handshake failure, and
  uncertain `Generate`/`Scan` outcomes remain fail-closed. A status-0 self-exit
  that races the pre-shutdown sample remains a documented bounded limitation
  (T044). Spec: `specs/006-cleanup-coordination-hardening/`.
- Cleanup now refuses inventory globally, for both preview and execution, when
  a publication manifest binds a report that is already missing. The affected
  evaluation links cannot be bounded, so no evidence is deleted instead of
  treating the evaluation as an independent orphan. Bounded hash, format, and
  conflicting-claim failures still retain their affected group while
  independent safe groups proceed. Recovery is manual: after confirming the
  bound reports are permanently gone, remove only the stale
  `.complytime/coordination/report-publications/<scan_id>.json` and rerun.
  (`missing-bound-report-inventory-refusal`)

- Project hooks preserve upstream bytes and license notices by excluding
  root `vendor/` from `trailing-whitespace`, `end-of-file-fixer`, `go-fmt`,
  and `check-spdx`. Only the whitespace/EOF hooks additionally preserve
  these exact scaffolded paths: `.opencode/commands/uf.review-council.md`,
  `.opencode/commands/uf.review-pr.md`, and
  `.opencode/commands/uf.address-feedback.md`. These exceptions are not
  repairs; other commands and archived specs remain checked. Added
  `make test-pre-commit-scope` for isolated real-hook regression coverage.
  Spec: `openspec/specs/project-hook-scope/spec.md`
  (#972)

- Acceptance-test lint findings resolved with request-local trust
  explanations for test registry access and owner-only configuration
  files. Standalone yamllint excludes vendored files and the generated
  behavioral evaluation log while retaining existing style rules. (#965)

- Homebrew formula publishing now exports the App token as step-scoped
  `GH_TOKEN`, allowing Git's credential helper to authenticate the formula
  branch push as well as GitHub CLI API calls. The protected-branch PR flow
  and App scope are unchanged. Added offline regression coverage and
  existing-release recovery guidance in `docs/RELEASE_PROCESS.md`.
  Spec: `openspec/specs/homebrew-publishing/spec.md`

- Duplicate assessment plan IDs now fail graph resolution before generation
  or scanning, with the plan ID and both declaring artifacts and requirements
  in the error. This includes duplicates within a Policy and across imports,
  even when requirement IDs match; unique authored IDs remain unchanged.
- Generation freshness now uses a deterministic SHA-256 identifier of the
  resolved Gemara dependency tree, including imported assessment plans,
  parameters, catalogs, evaluator routing, timelines, and mapping references.
  Equivalent parsed trees reuse generated artifacts even when YAML formatting
  or the root OCI digest changes. Complypack changes and missing artifacts
  still trigger regeneration independently. Existing generation state without
  a tree identifier regenerates once; only successful generation persists the
  identifier. Workspace variables and targets are outside this identifier.
- Policy streams now require exactly one document; supporting catalogs reject
  mismatched artifact types. Each assessment retains its declaring Policy's
  evaluator binding instead of being routed through the root's evaluator.
- Guidance-only Gemara Policies with zero assessment plans now load as
  bundle roots, split-layer policies, and supporting imports. Metadata
  and graphs retain catalogs, guidance, references, and timelines without
  inventing assessments. Empty or incorrectly typed Policy inputs still
  fail validation.
- Gemara bundles now retain every supporting control and guidance catalog
  and include assessments from imported Policies. Multi-artifact scans no
  longer silently omit later artifacts; policy summaries count controls
  across all bundled catalogs and assessments across all Policies. Cached
  summaries are refreshed during `get`, including previously populated counts.
- Reports preserve provider-returned plan IDs when multiple plans assess one
  requirement; requirement-only results use plan fallback only when unique.
  Typed authored parameter declarations now participate in tree freshness
  without being converted into runtime parameter overrides. Bundles reject
  ambiguous catalog, control, and requirement IDs and conflicting policy
  mapping references with both declaring artifacts in the error; identical
  mapping references are coalesced.
- Scans where all controls are not-applicable now report
  `NotApplicable` aggregate result instead of `Passed`. This
  corrects a semantic error in upstream `go-gemara` result
  aggregation fixed in v0.9.0. (#813)

- Provider discovery and `complyctl doctor` unit tests no longer fail on
  hosts with providers installed in `/usr/libexec/complytime/providers`
  (e.g., from RPM packages). The system-wide provider directory can now
  be overridden with the `COMPLYTIME_SYSTEM_PROVIDER_DIR` environment
  variable (absolute paths only), which the tests use to isolate discovery from the host. (#881)

- **ci**: Pinned the `carabiner-dev/actions` install steps (`snappy`,
  `ampel`) in `ci_cross_repo_integration.yml` to the v1.3.1 release tag.
  The previous pin tracked an untagged post-v1.3.0 commit whose free-form
  version comment pinact v4 `--verify` rejects, which failed the
  `Standardized CI / Verify action versions` job on `main` and on every PR.

### Security

- Bumped transitive `github.com/klauspost/compress` from v1.19.2 to
  v1.20.5, fixing
  [GO-2026-6865](https://pkg.go.dev/vuln/GO-2026-6865)
  (CVE-2026-116591, panic on two-block frames in `fse`/`huff0`).
  Unlike earlier module-level-only advisories, `govulncheck` reported
  the vulnerable symbols as reachable: go-containerregistry's zstd
  layer codec is linked in on `complyctl get`'s fetch and signature
  verification path, so crafted zstd layers could panic the CLI.
  This is a live fix, not dependency hygiene; the panic is remediated
  in the upstream decoder and has no local reproduction test.
- Bumped transitive `golang.org/x/crypto` from v0.58.0 to v0.59.0
  (with the transitively required `x/mod` v0.42.0, `x/sync` v0.25.0,
  `x/sys` v0.50.0, `x/term` v0.48.0, and `x/text` v0.44.0 floors),
  moving the module past the
  [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932) fixed version
  (`v0.58.1-0.20261009181718-2f1f834330b2`; the split `openpgp`
  module itself has no fixed version). The advisory's `openpgp`
  packages no longer ship in `x/crypto`; `go mod tidy` now records
  the standalone `golang.org/x/crypto/openpgp v0.1.0-deprecated`
  module because dependency test closures import `rekor` v1.5.3 PGP
  helper packages (`pkg/pki/pgp`, `pkg/util/e2eutil`) that complyctl
  never imports. No `openpgp` package is vendored or in the build
  graph and `govulncheck` reports no findings; the residual
  module-level flag clears fully once the sigstore stack moves to
  Go 1.27 (rekor >= v1.5.5, sigstore-go >= v1.4.0, already in
  flight as #952).
- Bumped transitive `golang.org/x/net` from v0.61.0 to v0.62.0,
  clearing two advisories in `golang.org/x/net/html`:
  [GO-2026-6866](https://pkg.go.dev/vuln/GO-2026-6866) (missed
  ancestor namespace transitions when rendering raw text) and
  [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860) (quadratic
  complexity when coalescing text nodes). `govulncheck` reports
  neither as reachable from complyctl code (`x/net/html` is not in
  the build graph); this is dependency hygiene, not a live exploit
  path. v0.62.0 requires the same `x/crypto`, `x/sys`, `x/term`,
  and `x/text` pins already in place, so there is no transitive
  drift.
- Transitive `oras-go` bump via `go-gemara` v0.9.1 addresses
  CVE-2026-50163. (#813)

### Changed

- **BREAKING**: User-scoped paths now follow the
  [XDG Base Directory Specification](https://specifications.freedesktop.org/basedir/latest/)
  instead of the previous `~/.complytime/` layout. New default paths on Linux:
  - **Cache** (`$XDG_CACHE_HOME/complytime/`): `~/.cache/complytime/` — policies,
    complypacks
  - **Data** (`$XDG_DATA_HOME/complytime/`): `~/.local/share/complytime/` —
    providers, `state.json`

  Workspace-local `.complytime/` (config, scan output, logs) is **unchanged**.

  **Migration**: If the legacy `~/.complytime/` directory exists, complyctl
  prints a deprecation warning with migration instructions on first run. To
  migrate:
  ```bash
  # Copy data files (state, providers)
  mkdir -p ~/.local/share/complytime
  cp ~/.complytime/state.json ~/.local/share/complytime/
  cp -r ~/.complytime/providers ~/.local/share/complytime/

  # Copy cache files (policies, complypacks)
  mkdir -p ~/.cache/complytime
  cp -r ~/.complytime/policies ~/.cache/complytime/
  cp -r ~/.complytime/complypacks ~/.cache/complytime/

  # Remove legacy directory after verifying migration
  rm -rf ~/.complytime
  ```

  **Downgrade note**: Downgrading to a pre-XDG version requires manually moving
  files back to `~/.complytime/`.

  Implements [ADR-0016](https://github.com/complytime/complytime/pull/41) and
  aligns with [complypack#127](https://github.com/complytime/complypack/pull/127).
  (#734)

- **BREAKING**: `complyctl doctor` default output now includes
  `[PASS]`/`[FAIL]`/`[WARN]` labels alongside emoji status indicators.
  Scripts that parse the previous emoji-only format may need updating.
  The warning emoji changed from `⏭️` to `⚠️`. (#611, #744)

### Added

- `complyctl scan --log-format yaml|json` flag to select the
  EvaluationLog serialization format. Default remains `yaml`.
  `--log-format json` produces a JSON file with 2-space indented
  output using kebab-case field names matching the upstream
  go-gemara schema. The `COMPLYTIME_LOG_FORMAT` environment
  variable provides an alternative to the flag; the flag takes
  precedence when both are set. (#795)
- Container-based acceptance test stack for live keyless signature
  verification. A private Sigstore deployment (Dex OIDC, Fulcio with a
  committed `--ca=fileca` root, Rekor backed by MySQL + Trillian, and a
  Trillian CTFE RFC6962 CT log) signs OCI policy artifacts keyless and
  keyed, so the acceptance tests exercise the production sigstore-go
  verifier end to end (SCT + transparency-log inclusion). Test PKI is
  committed under `tests/acceptance/testdata/sigstore/` and
  `trusted_root.json` is assembled at runtime. Policies are signed by
  their resolved manifest digest (not by tag) so the signature tag
  matches the digest the verifier resolves regardless of the
  non-deterministic `org.opencontainers.image.created` annotation
  `oras push` stamps on each push. Run with
  `make test-acceptance-verify`. (#678)
- `complyctl doctor --format text|json` flag for machine-readable
  output. `--format text` produces grep-stable `[PASS]`/`[FAIL]`/
  `[WARN]` labels without emoji; `--format json` produces structured
  JSON with `checks`, `summary`, and `blocking_failure` fields.
  `--format human` explicitly selects the default emoji output.
  When `NO_COLOR` is set, text format is selected automatically.
  (#611, #744)
- Custom trusted root support for private Sigstore instances.
  `VerificationConfig` gains a `trusted_root` field specifying a
  filesystem path to a `trusted_root.json` file for keyless
  verification against non-public Sigstore deployments.
  `NewKeylessVerifier` loads the custom trusted root via
  `root.NewTrustedRootFromPath` instead of fetching the public TUF
  root. Mutually exclusive with `key`; requires `issuer` and
  `identity`. File existence validated at config time with
  `filepath.Clean` path sanitization. (#768)

- Digest format validation at the state ingestion layer.
  `UpdatePolicyStateWithVerification` and
  `UpdateComplypackStateWithVerification` now return an error when
  the digest is non-empty and not a valid OCI content digest
  (`algorithm:hex` with correct hex length). `LoadState` warns and
  excludes entries with malformed digests while preserving valid and
  empty-digest entries. Defense-in-depth per NIST 800-53 SI-10
  input validation. (#677)

- macOS binary releases: darwin/amd64 and darwin/arm64 archives now
  included in GoReleaser release matrix. (#713)

- Homebrew formula: `brew install complytime/tap/complyctl` installs
  complyctl via source build from the `complytime/homebrew-tap`
  repository. Formula is auto-published by the release workflow. (#713)

- `go install` documented as an installation method in
  `docs/INSTALLATION.md`. (#713)

- Cross-repo integration workflow now validates EvaluationLog YAML
  output against the Gemara CUE schema with `cue vet`. Catches
  schema conformance regressions (e.g. empty `steps` arrays, missing
  required fields) before merge. CUE is also installed in the
  devcontainer for local developer validation. (#577)

- `complyctl list` now displays EVALUATOR and CONTROLS columns
  showing the evaluator type and control count for each cached
  policy. Metadata is sourced from cached state populated during
  `complyctl get`. Pre-existing caches show "-" until re-fetched.
  (#506)

- `complyctl get` now prints a post-sync summary to stderr after
  fetching a policy, showing the policy title, evaluator, control
  count, and assessment count. The summary appears only for freshly
  fetched policies. (#506)

- `PolicyState` in `state.json` gains `policy_title`,
  `policy_evaluator`, `control_count`, and `assessment_count` fields
  populated at sync time. Backward compatible via `omitempty` JSON
  tags. (#506)

### Fixed

- `complyctl get` signature verification now works against plain-HTTP
  (`http://`) registries, verifies keyed cosign signatures signed with
  `--tlog-upload=false`, and correctly matches Rekor transparency-log
  entries. Previously, verification defaulted to HTTPS (failing on
  plain-HTTP registries), rejected keyed signatures with a "missing
  verification material" error, and failed to match Rekor entries
  because the transparency-log ID was not hex-decoded. Verification now
  uses the signature-layer (simple-signing) digest as the artifact
  digest, matching what cosign records in the transparency log. (#678)

- `complyctl scan` no longer overwrites report files when scanning
  multiple targets under the same policy. OSCAL, SARIF, and Markdown
  formatters now include the target ID in output filenames, matching
  the pattern already used by the EvaluationLog formatter. A new
  `BuildReportFilename` helper in `internal/output/` centralizes
  filename construction for all four formatters. (#773)

- `complyctl doctor` no longer requires all target variables declared
  by a provider when those variables are mutually exclusive. Providers
  can now declare one-of variable groups via the
  `optional_target_variable_groups` field in the Describe protocol.
  Doctor validates that at least one member of each group is present
  per target, resolving the contradiction where `doctor` required both
  `url` and `input_path` while `scan` rejected configs with both set.
  (#759)

- **BREAKING**: `complyctl get` signature verification now resolves
  against the configured OCI registry instead of defaulting to Docker
  Hub. Previously, bare OCI references (without a registry host) were
  passed to the sigstore verifier, which resolved them against Docker
  Hub -- a different registry than where the artifact was actually
  fetched from. `BuildLookupRef()` now accepts a `registryHost`
  parameter, and `Sync`/`ComplypackSync` carry the registry host from
  the parsed policy reference. When a verifier is configured but the
  registry host is empty, `complyctl get` fails closed with an
  actionable error instead of silently verifying against the wrong
  registry. (#767)

- `complyctl get` recorded the OCI tag version (e.g., `v1.0.0`) in
  complypack state instead of the embedded `config.Version` (e.g.,
  `1.0.0`), causing a mismatch between state tracking and the on-disk
  cache directory name. (#694)

- `--debug` flag now produces visible output on stderr in addition to
  writing to the log file. Previously, `--debug` only wrote debug
  messages to `.complytime/complyctl.log` with no terminal output.
  A `Debug log: <path>` hint is printed to stderr so users know where
  the full log file lives. The flag description is updated to
  `"output debug logs to stderr and log file"`. (#614)

- `complyctl scan --format` reports (SARIF, OSCAL, Markdown) now written
  to `.complytime/scan/` alongside the evaluation log, matching
  documented behavior. Previously, format reports were written to the
  workspace root. (#615)
- Generation freshness detection now tracks complypack digests alongside
  policy digests. Previously, updating a complypack without changing the
  policy would skip regeneration, causing providers to use stale
  artifacts (#583).
- OCI reference parsing now supports standard `:tag` syntax (e.g.,
  `registry.com/org/image:v0.4.0`) in addition to the existing `@version`
  notation for both policies and complypacks. Digest references
  (`@sha256:...`) are also supported. Invalid OCI references in
  `complytime.yaml` are now detected at config load time with clear
  error messages. (#594)
- `complyctl doctor` now reports invalid policy references in
  `CheckPolicyActivePeriod` and `CheckComplypacks` as explicit
  failures instead of silently skipping them. `CheckVariables`
  now surfaces per-policy resolution errors with specific messages
  instead of a silent counter. (#600)
- Scan reports now resolve assessment plan IDs to requirement IDs,
  ensuring output displays meaningful identifiers instead of internal
  plan references. Affects EvaluationLog, OSCAL, SARIF, and Markdown
  output formats.
- `complyctl get` now detects and rejects duplicate evaluator-ids across
  complypack entries. Previously, multiple complypacks resolving to the
  same evaluator-id caused non-deterministic digest selection during
  scan, leading to unnecessary regeneration or stale artifacts (#647).
- `complyctl get` now re-fetches complypack artifacts when the cache
  directory is missing, even if `state.json` records a matching digest.
  Previously, a deleted cache directory caused the sync to be permanently
  skipped until the user manually cleared state (#649).

- Devcontainer `post-create.sh` now automatically restarts the mock OCI
  registry when new bundles are detected in `/bundles/`, ensuring bundles
  are re-seeded without requiring manual `pkill` commands. The restart
  only occurs when new bundles are found during `post-create.sh` execution,
  maintaining fast re-execution when no changes are present. Additionally,
  `complytime.yaml` is now preserved across runs instead of being overwritten
  from the testdata template, preventing false detection of new bundles.
  Fixes #762 (Part 2: Registry re-seed).

### Changed

- `complyctl doctor` output redesigned with grouped sections, nested
  sub-results, and per-policy registry warnings. Check results are
  organized under labeled section headers (Providers, Policies, Cache,
  Complypacks, Workspace, Verification) following the scan prerequisite
  sequence. Variable checks nest under their parent provider, and
  active-period checks nest under their parent policy. Unreachable
  registries now emit per-policy warnings instead of silently skipping
  affected policies. Complypacks are listed individually by evaluator-id.
  Summary counts top-level results and their direct children;
  verbose detail (grandchildren) is excluded for stable counts
  regardless of `--verbose`. (#692)
- Release workflow gains preflight validation gate: tag format and
  uniqueness check, semver ordering verification, CI status query
  via GitHub Checks API, unreleased commits guard, and idempotent
  annotated tag creation. Concurrency group prevents parallel
  releases. (#560)

- All commands now accept `--workspace` flag to specify workspace directory
- `NewWorkspace()` function signature changed from `NewWorkspace()` to `NewWorkspace(baseDir string)`
- Log file and scan output paths are now relative to resolved workspace directory

### Removed

- **BREAKING**: Removed collector export infrastructure (`COMPLYTIME_EXPORT_ENABLED`, `collector:` config block, Export RPC). This was speculative infrastructure added before backend design was finalized. Export functionality will be redesigned and reintroduced when the backend shape is known. (#606)

  **Migration**: Users who configured `collector:` in `complytime.yaml` or set `COMPLYTIME_EXPORT_ENABLED=true` should remove these configurations. Export functionality is not available in this release. If you require evidence export to a Beacon collector, remain on the previous version until the redesigned export infrastructure is released.

### Added

- Emoji status indicators in markdown report (`--format pretty`): Controls
  table rows, summary counts headers, and findings group headers now display
  emoji prefixes (`✅`, `❌`, `⏭️`, `⚠️`) matching the terminal scan
  summary. Makes the report directly usable as a GitHub Actions Step Summary
  via `cat report-*.md >> $GITHUB_STEP_SUMMARY` (#697)
- Complypack cache version management: `COMPLYTIME_CACHE_VERSIONS`
  environment variable configures how many complypack versions to
  retain per evaluator-id in the local cache (default: 1, preserving
  current single-version behavior). When set to N>1, `complyctl get`
  retains up to N versions, enabling version switching without
  re-downloading from the OCI registry. `complyctl doctor` reports
  complypack cache disk usage and orphaned versions not tracked in
  state.json. (#676)
- Signature verification for OCI artifacts: `complyctl get` verifies
  cosign/sigstore signatures via `sigstore-go` when `verification:`
  is configured in `complytime.yaml`. Supports keyless (OIDC issuer +
  identity) and keyed (public key path) verification. Pre-copy
  verification ensures unverified content never reaches the local
  cache. `--skip-verify` flag bypasses verification. `complyctl list`
  displays a VERIFIED column. `complyctl doctor` reports verification
  status of cached artifacts. (#643)
- Per-policy and per-complypack verification configuration: each entry
  in the `policies` or `complypacks` section of `complytime.yaml` can
  now declare its own `verification:` block or `skip_verify: true` to
  override the workspace-level verification default. Workspace-level
  `verification:` applies to all entries that do not provide their own.
  When multiple entries fail verification, all entries are still
  attempted and errors are collected rather than failing on the first
  error. Verifiers are cached by configuration to avoid redundant
  construction for entries sharing the same verification settings.
  (#680)
- Container-based acceptance tests (`make test-acceptance`): runs
  complyctl against a real zot OCI registry in a compose stack,
  validating OCI artifact interop that in-process mock registries
  cannot catch (#653)
- Redesigned markdown report (`--format pretty`) with summary metadata
  table, pass rate, grouped controls table with messages, findings
  section grouped by result type with recommendation and collapsible
  evidence, and evaluation log wrapped in collapsible `<details>` (#572)
- `Evidence` and `Recommendation` fields added to provider gRPC API
  (`AssessmentLog` proto message). Providers can now return evidence
  collected during assessment and remediation guidance for non-passing
  results. Fields are optional and backward compatible (#572)
- `complyctl scan --show-passing` flag (default: `true`) shows passing
  controls in the terminal summary table alongside non-passing results.
  Set `--show-passing=false` or `COMPLYTIME_SHOW_PASSING=false` to
  restore the previous behavior of only showing non-passing controls.
  If your CI pipeline parses scan stdout, add `--show-passing=false`
  or set `COMPLYTIME_SHOW_PASSING=false` to preserve previous behavior.
  (#438)
- Workspace configuration: `--workspace` / `-w` flag and `COMPLYTIME_WORKSPACE` environment variable for running commands from any directory (#433)
- Config file location: `complytime.yaml` moved to `.complytime/complytime.yaml` with backward compatibility (#527)
- Deprecation warning for legacy config file location at repository root
- Complypack pull support: `complyctl get` fetches complypack OCI
  artifacts declared in the `complypacks` section of `complytime.yaml`.
  Cached complypacks are dispatched to providers by evaluator-id during
  generation. `complyctl providers` shows cached complypack versions.
  `complyctl doctor` checks complypack availability.
- `complyctl scan` accepts a positional `[target]` argument to scope
  scans to a single target. When a target has exactly one policy, the
  `--policy-id` flag is inferred automatically.
- Policy resolver supports both split-layer and Gemara bundle-format OCI
  artifacts. `internal/policy/loader.go` gained `LoadBundleFiles()` and
  `DetectManifestShape()`.
- `complyctl scan` exits non-zero on operational errors from providers.
  `ScanResponse.errors` proto field surfaces provider-side errors.
- Exit code contract documented in `complyctl scan --help`, the man
  page (`docs/man/complyctl.md`), and the quick start guide
  (`docs/QUICK_START.md`). Exit 0 means scan completed; exit 1 means
  operational error or zero assessed requirements (#608).
- Devcontainer configuration for interactive CLI testing during PR
  reviews (`.devcontainer/`, `docs/TESTING_ENVIRONMENT.md`,
  `make test-devcontainer`). Supports GitHub Codespaces, DevPod, and
  VS Code Dev Containers.
- Cross-repo integration test infrastructure validating the complyctl + Ampel
  provider pipeline end-to-end (`tests/cross-repo/`, `make test-cross-repo`).
- CI workflow `ci_cross_repo_integration.yml` that builds complyctl from the PR
  branch and complytime-providers from main, then runs the full get → generate →
  scan pipeline with real snappy and ampel binaries.
- Minimal test Gemara policy (`policies/test-branch-protection`) seeded in the
  mock OCI registry for integration testing.
- OPA provider test content in devcontainer: Gemara testdata (catalog +
  policy with `executor.id: opa`), OPA complypack artifact (Rego policies
  + `complytime-mapping.json`), `test-opa-bp` policy-id and
  `test-k8s-deployment` target in workspace configuration. OPA command
  reference added to `docs/TESTING_ENVIRONMENT.md`.
- `complyctl get` emits a NOTE to stderr when a freshly fetched policy
  or complypack was fetched without signature verification, directing
  users to the planned sigstore-go integration (#643) (#607)
- `complyctl list` displays a DIGEST column showing the abbreviated OCI
  manifest digest for each cached policy. Uncached policies show `-`. (#607)
- `SyncPolicy` returns `(bool, error)` to gate warnings on fresh fetches.
  THR02 mitigations MIT01 (warning) and MIT03 (digest visibility)
  documented in the threat catalog. (#607)

### Deprecated

- The `@version` notation for policy URLs (e.g., `registry.com/repo@v1.0`)
  is deprecated. Use standard OCI `:tag` syntax instead (e.g.,
  `registry.com/repo:v1.0`). In the OCI Distribution Spec, `@` is
  exclusively a digest separator. A deprecation warning is now emitted
  when `@version` syntax is detected. `@version` support will be removed
  in a future release. (#600)
