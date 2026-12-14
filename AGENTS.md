# complyctl Development Guidelines

## Overview

complyctl is a lightweight compliance runtime CLI that pulls
[Gemara](https://gemara.openssf.org/) policies from an OCI
registry and executes scans via providers, producing compliance
reports in multiple formats (EvaluationLog, OSCAL, SARIF,
Markdown).

- **Type**: CLI tool (Cobra-based)
- **Language**: Go 1.26.11 (`github.com/complytime/complyctl`)
- **License**: Apache-2.0
- **Mission**: Automate compliance policy evaluation through
  a provider-extensible, OCI-native workflow

## Build & Test Commands

### Build

```bash
make build                # compile complyctl to ./bin/
make build-test-provider  # build test provider for E2E tests
make clean                # remove build artifacts
make vendor               # go mod tidy + verify + vendor
make man                  # regenerate docs/man/complyctl.1 (requires pandoc)
```

### Test

```bash
# Unit tests (race detector + coverage)
make test-unit
# → go test -race -v -coverprofile=coverage.out ./...

# Opt-in real Linux mount tests (distro Go, namespaces, mount facilities required)
make test-filesystem
# → race/CGO=1 then CGO=0; exact parent/12-child evidence, logs and manifest retained
make test-filesystem-runner # offline Python stdlib runner regressions
# See docs/TESTING_FARM.md for build/fixture temp separation and native evidence obligations

# E2E tests (requires build + test provider)
make test-e2e
# → go test -tags=e2e -mod=vendor ./tests/e2e/... -v -count=1 -timeout 120s

# Integration tests (shell-based, requires build + test provider)
make test-integration
# → ./tests/integration_test.sh

# Cross-repo integration tests (requires PROVIDERS_BIN_DIR and GITHUB_TOKEN)
make test-cross-repo PROVIDERS_BIN_DIR=/path/to/providers/bin
# → timeout 120 ./tests/cross-repo/cross_repo_integration_test.sh

# Offline mapped-evidence, host-selection, and generation-index regressions
make test-cross-repo-evidence
# → Bash/jq/GNU coreutils/cmp fixtures; no token, providers, or network required

# Behavioral assessment (EvaluationLog + SARIF reports)
make test-behavioral

# Devcontainer smoke test (verifies Containerfile builds)
make test-devcontainer
# → podman build -t complyctl-devcontainer-test .devcontainer/

# Schema validation (EvaluationLog JSON/YAML against Gemara CUE schema, requires cue)
make test-schema-validation
# → ./tests/schema-validation/validate.sh .complytime/scan

# Schema discovery/failure regressions (requires Go, cue, jq, and schema access/cache)
make test-schema-validation-regression

# Acceptance tests (container-based, requires podman-compose or docker compose)
make test-acceptance
# → compose up --profile lifecycle (zot + seed + SUT containers)

# Homebrew formula smoke test (requires brew, macOS/Linux)
make test-homebrew
# → ./tests/homebrew_test.sh

# Offline Homebrew publishing regression (requires bash, python3, git, gh)
make test-homebrew-publish
# → bash ./tests/homebrew_publish_test.sh

# Offline release notes preview regression tests (requires Python 3.9+ and PyYAML)
make test-release-notes-preview
# → python3 -m unittest discover -s tests -p 'release_notes_preview_test.py' -v

# Offline SPDX hook safety regressions (Python 3.10+, pytest, POSIX; no network or Go)
make test-spdx
# → python3 -m pytest tests/spdx_test.py

# Real hook-scope regressions (requires pytest, pre-commit, Go from go.mod)
make test-pre-commit-scope
# → python3 -m pytest tests/pre_commit_scope_test.py

# Verification acceptance tests (requires Sigstore infrastructure)
make test-acceptance-verify
# → compose up --profile verification (zot + Sigstore + sign-seed + verify-sut)

# All acceptance tests (lifecycle + verification, sequential)
make test-acceptance-all
# → compose up --profile lifecycle + verification (sequential)

# Devcontainer bundle registration offline suite (no Docker/registry/network)
make test-post-create-registration
# → bash offline suite; no Docker/registry/network
```

### Provider API Compatibility

```bash
make api-compatibility        # regression suites plus protobuf and Go API comparison
make api-compatibility-proto  # protobuf comparison only
make api-compatibility-go     # Go API comparison only
make test-api-compatibility   # compatibility regression suites only
```

See [contributor guidance](docs/CONTRIBUTING.md#provider-api-compatibility)
for tool versions, baseline selection, and analysis limits.

### Release Notes Preview

For a local release notes preview, run `make release-notes-preview`.
See [release process](docs/RELEASE_PROCESS.md#previewing-release-notes)
for prerequisites and committed-candidate limits.

### Lint & Format

```bash
make lint       # golangci-lint run ./... + goimports check
make format     # go fmt ./...
make vet        # go vet ./...
make sanity     # vendor + format + vet + git diff --exit-code
make proto      # buf generate (protobuf codegen)
```

### CRAP Load Monitoring

```bash
make crapload           # run CRAP/GazeCRAP analysis (human-readable)
make crapload-baseline  # generate baseline thresholds in .gaze/baseline.json
make crapload-check     # check for CRAP regressions against baseline
```

### CI Workflow Structure

| Workflow               | File                            | Purpose                                                                                           |
| ----------             | ------                          | ---------                                                                                         |
| CI                     | `ci_checks.yml`                 | Standardized CI via org-infra reusable workflow                                                   |
| Local CI               | `ci_local.yml`                  | Consolidated jobs: buf-lint, api-compatibility, unit-test, e2e-test, integration-test, post-create-registration                |
| Cross-Repo Integration | `ci_cross_repo_integration.yml` | Cross-repo integration tests with complytime-providers + EvaluationLog schema validation          |
| CRAP Load              | `ci_crapload.yml`               | CRAP analysis on PRs (reusable from org-infra)                                                    |
| Security               | `ci_security.yml`               | Security scanning                                                                                 |
| Compliance             | `ci_compliance.yml`             | Compliance checks                                                                                 |
| Dependencies           | `ci_dependencies.yml`           | Dependency management                                                                             |
| SonarCloud             | `ci_sonarcloud.yml`             | Code quality analysis                                                                             |
| Behavioral             | `behavioral_assessment.yml`     | Behavioral assessment reports                                                                     |
| Scheduled              | `ci_scheduled.yml`              | Daily OSV-Scanner and Scorecards                                                                  |
| Acceptance Test        | `acceptance_test.yml`           | Container-based acceptance tests with real OCI registry                                           |
| Acceptance Verify Test | `acceptance_verify_test.yml`    | Container-based verification acceptance tests with Sigstore infrastructure                        |
| Release                | `release.yml`                   | Release automation (reusable preflight + GoReleaser from org-infra) + Homebrew formula publishing |

## Project Structure

```text
.devcontainer/       # devcontainer config for testing environment
├── Containerfile    # Fedora base image definition
├── devcontainer.json # devcontainer standard configuration
└── scripts/
    ├── post-create.sh # setup automation script
    └── register-bundle-policy.sh # policies-anchored bundle registration helper
api/                 # protobuf definitions (provider gRPC API)
cmd/
├── complyctl/       # CLI entrypoint (main.go)
├── behavioral-report/ # behavioral assessment report generator
├── mock-oci-registry/ # mock OCI registry for testing
└── test-provider/   # test provider for E2E tests
docs/                # user documentation (install, quick start, style guide)
governance/          # compliance governance artifacts
├── capabilities/    # capability definitions
├── controls/        # control catalogs (complytime-controls.yaml)
├── policies/        # policy definitions
└── threats/         # threat models
internal/
├── cache/           # OCI caches and coordinated latest-state updates
├── complytime/      # workspace config and export logic
├── doctor/          # pre-flight diagnostics
├── evidencecleanup/ # report/evaluation grouping, preview, confined expiry
├── output/          # report formatters (OSCAL, SARIF, Markdown)
├── policy/          # policy resolution and assessment
├── registry/        # OCI registry client
├── reportpublication/ # pure first-party report manifest types and validation
├── terminal/        # TUI components (spinner, bubbles)
├── version/         # version info (injected via ldflags)
└── workspacecoord/  # directory locks and workspace provider activity records
openspec/            # OpenSpec tactical specification schemas
pkg/
├── log/             # structured logging
└── provider/        # provider discovery and gRPC lifecycle
plans/               # feature planning artifacts
scripts/             # maintenance scripts (SPDX, API checks, release preview)
specs/               # Speckit strategic specifications (NNN-*/  format)
tests/
├── acceptance/      # Container-based acceptance tests (compose + zot)
│   └── testdata/
│       └── sigstore/    # PKI README (keys generated at runtime into pki-material volume)
├── behavioral/      # behavioral test scenarios
├── cross-repo/      # cross-repo integration tests (complyctl + ampel + opa providers)
├── e2e/             # E2E tests (build-tag gated: -tags=e2e)
├── schema-validation/  # CUE schema validation of EvaluationLog output (validate.sh)
├── homebrew_test.sh     # Homebrew formula smoke test (requires brew)
├── homebrew_publish_test.sh  # offline Homebrew publishing regression (no network)
├── integration_test.sh  # shell-based integration test
├── post_create_registration_test.sh # offline devcontainer bundle registration suite (no Docker/registry/network)
├── spdx_test.py         # offline SPDX hook safety regressions
└── release_notes_preview_test.py # offline release preview regression tests
vendor/              # vendored dependencies
```

## Coding Conventions

### Go Standards

- **Formatting**: `gofmt` and `goimports` enforced via
  golangci-lint (`formatters.enable: [goimports]`)
- **Linters**: golangci-lint v2 with `default: standard` plus
  `gosec` for security checks (see `.golangci.yml`)
- **Import grouping**: stdlib, then external, then internal
  (enforced by goimports)
- **Error handling**: Always check and handle errors; return
  to caller when unresolvable. Wrap with `fmt.Errorf("context: %w", err)`
- **File naming**: lowercase with underscores (`my_file.go`)
- **Package names**: short, concise, lowercase, no underscores
- **File headers**: Every `.go` file MUST start with
  `// SPDX-License-Identifier: Apache-2.0`
- **Line length**: 99 characters max unless exceeding improves
  readability

### Container Image Conventions

- **Base images**: Red Hat UBI (`ubi10/ubi-minimal`) MUST
  NOT be pinned by digest hash. Use `:latest` to track
  current errata and security patches. Dismiss Scorecard
  `Pinned-Dependencies` alerts for UBI images — this is
  an intentional tradeoff favoring automatic errata
  coverage over reproducibility.
- **Trivy suppressions**: Use `# trivy:ignore:DSXXX`
  comments inline above the `FROM` line for accepted
  findings on test/ephemeral containers.

### Spec Writing Conventions

- Use RFC 2119 language (MUST/SHOULD/MAY) for requirements
- Given/When/Then format for scenarios
- FR-NNN numbering for functional requirements
- Line length < 72 for spec prose

## Testing Conventions

- **Framework**: stdlib `testing` + `testify` (assert/require)
- **Test naming**: `TestFunctionName_Description` for unit tests
- **Assertion style**: `require` for fatal preconditions,
  `assert` for non-fatal checks
- **Mocking**: Interface-based mock structs defined alongside
  tests (no codegen mocking framework)
- **Filesystem isolation**: `t.TempDir()` for tests that touch
  the filesystem
- **Real Linux mounts**: Only `TestRemovalLinux_NestedMounts` and
  its helper use `linux && filesystem`. Default Linux tests retain
  unavailable-facility checks. `make test-filesystem` fails, not skips,
  when required facilities are missing. The independent Packit
  `filesystem` job selects the PR-source TMT plan on Fedora
  44/45/rawhide x86_64; RPM smoke jobs retain their own exact
  selector on Fedora and CentOS Stream 9/10. Native four-target
  results and maintainer verification remain required; local results
  do not certify task 5.4's broader native matrix.
- **E2E gating**: E2E tests use build tag `//go:build e2e` and
  run via `make test-e2e` (not included in `make test-unit`)
- **Coverage**: Generated by `make test-unit` into `coverage.out`
- **CRAP monitoring**: Functions tracked via gaze; new functions
  MUST NOT exceed CRAP threshold of 30

## Behavioral Rules

These rules are non-negotiable. Violations are CRITICAL severity.

- **Gatekeeping**: MUST NOT modify quality/governance gates
  (coverage thresholds, CRAP scores, severity definitions,
  CI flags, agent settings, constitution MUST rules, review
  limits, workflow markers). Stop and report instead.
- **Phase boundaries**: MUST NOT cross workflow phase boundaries.
  Spec phases: spec artifacts only. Implement: source code.
  Review: fixes only. Violation = process error, stop immediately.
- **CI parity**: MUST replicate CI checks locally before marking
  tasks complete. Derive commands from `.github/workflows/`.
- **Review council**: MUST run `/uf.review-council` before PR
  submission. Resolve all REQUEST CHANGES. No code changes
  between APPROVE and PR. Exempt: constitution amendments,
  docs-only, emergency hotfixes.
- **Branch protection**: MUST NOT commit directly to `main`.
  All changes via feature branches and PRs.
- **Documentation gate**: Before marking a task complete,
  assess documentation impact: `CHANGELOG.md` for change
  entries, `AGENTS.md` for structural updates (project
  structure, conventions, build commands), `README.md` for
  description changes.
- **Zero-waste**: No orphaned specs, unused standards, or
  aspirational documents that do not map to actionable work.

### PR Review Commands

| Command              | When             | Scope                     |
|----------------------|------------------|---------------------------|
| `/uf.review-council` | Pre-PR (local)   | 5+ Divisor agents         |
| `/uf.review-pr [N]`  | Post-PR (GitHub) | Single agent, CI analysis |

## Specification Workflow

All non-trivial changes MUST be preceded by a spec workflow.

| Tier       | Tool     | When                      | Artifacts              |
|------------|----------|---------------------------|------------------------|
| Strategic  | Speckit  | >= 3 stories, cross-repo  | `specs/NNN-*/`         |
| Tactical   | OpenSpec | < 3 stories, single-repo  | `openspec/changes/*/`  |

Pipeline: `constitution → specify → clarify → plan → tasks →
analyze → checklist → implement`

**Ordering**: Constitution before specs. Spec before plan. Plan
before tasks. Tasks before implementation. Local spec artifacts
are sufficient to begin implementation; committing or pushing
them is not a prerequisite.

**Branches**: Speckit: `NNN-<name>`. OpenSpec: `opsx/<name>`.

**Task bookkeeping**: Mark checkboxes `[x]` immediately on
completion. `[P]` marks parallel-eligible tasks.

**When in doubt**: Start with OpenSpec. Escalate to Speckit if
scope grows beyond 3 stories or crosses repo boundaries.

**What requires a spec**: New features, refactoring that changes
signatures, test additions across multiple functions, agent
changes, CI changes, data model changes.

**Exempt**: Constitution amendments, typo fixes, emergency
hotfixes (retroactively documented).

## Convention Packs

This repository uses convention packs scaffolded by
unbound-force. Agents MUST read the applicable pack(s)
before writing or reviewing code.

- `.opencode/uf/packs/default.md`
- `.opencode/uf/packs/default-custom.md`
- `.opencode/uf/packs/severity.md`
- `.opencode/uf/packs/content.md`
- `.opencode/uf/packs/content-custom.md`
- `.opencode/uf/packs/go.md`
- `.opencode/uf/packs/go-custom.md`

## Architecture

complyctl follows a **Cobra CLI delegation** pattern where each
subcommand (`init`, `get`, `scan`, etc.) is a standalone Cobra
command wired in `cmd/complyctl/`. Core logic lives in `internal/`
packages organized by domain responsibility.

- **Provider model**: Providers are standalone executables
  discovered by naming convention (`complyctl-provider-*`) and
  accessed via **HashiCorp go-plugin** over **gRPC** (protobuf
  definitions in `api/plugin/`). Providers implement `Describe`,
  `Generate`, and `Scan` RPCs.
- **OCI-native caching**: Policies are fetched from OCI registries
  using `oras-go` and stored as local OCI Layouts under
  `~/.cache/complytime/policies/` (XDG cache) with digest-based
  incremental sync. Persistent data (`state.json`, providers) lives
  under `~/.local/share/complytime/` (XDG data).
- **Policy resolution**: The `internal/policy/` package resolves
  Gemara policy dependency graphs, extracts assessment configs,
  and applies parameter overrides from `complytime.yaml`.
- **Output formatters**: `internal/output/` produces EvaluationLog,
  OSCAL assessment-results, SARIF, and Markdown reports via
  strategy-pattern formatters.
- **TUI**: Interactive elements use `charmbracelet/bubbletea`
  and `lipgloss` for terminal rendering.

<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->

## Recent Changes
- retry-safe-complypack-invalidation (006 US3): complypack state updates
  persist `PolicyState.InvalidationGeneration`; `InvalidationCompleted`
  acknowledges that generation per canonical workspace and repository.
  `UpdateState` serializes targeted latest-state writes across policy sync,
  complypack sync, metadata updates, and invalidation completion.
  Linux/macOS state writers use nonblocking exclusive data-directory locks;
  other platforms retain existing uncoordinated non-cleanup behavior.
  `complyctl get` retries even when the cached digest matches; one workspace
  cannot consume another's retry or acknowledge a newer generation.
  Legacy `invalidation_pending` markers remain readable.
  Coordination failures fail closed with retry guidance.
  Filesystem-removal failures remain warnings backed by scan-time digest
  checks. Durability follow-up: #1030. See
  `specs/006-cleanup-coordination-hardening/`.
- report-publication-robustness (006 US2): report bodies have a bounded
  64 MiB read limit (`reportpublication.MaxReportBytes`); publication
  manifests retain the 8 MiB `MaxBytes` bound. Cleanup refuses inventory
  globally when a failed read hides a report's evaluation references.
  Bounded failures with complete trustworthy membership retain only the
  connected group. Markdown embedding uses a collision-free backtick fence
  and cleanup requires its matching closing suffix. Aggregate 256 MiB and
  10,000-entry caps remain global refusals. See
  `specs/006-cleanup-coordination-hardening/`.
- provider-discovery-recovery (006 US1): a completed discovery-only
  `Describe` RPC error may recover only with the exact single versioned
  SDK completion trailer and normal shutdown with exit 0. Interrupted or
  unattested errors remain uncertain; older providers need rebuilding
  to enable RPC-error recovery, while successful responses are unchanged.
  A discovery-only `Describe` blocked past the
  production 30s deadline (local context cancellation/deadline or gRPC
  `Canceled`/`DeadlineExceeded`) is retained as `discovery-only` uncertain even
  if the provider later exits 0. Force-kill, non-zero self-exit,
  startup/handshake failure, and uncertain `Generate`/`Scan` remain fail-closed.
  `CleanupNormal` errors name `discovery-only` vs `operation`; a status-0
  self-exit in the pre-shutdown sample window is a documented bounded
  limitation. See `specs/006-cleanup-coordination-hardening/`.
- scan-control-exclusion: `scan --exclude-control` accepts repeated or
  comma-separated catalog IDs through the shared inclusion selection
  pipeline; conflicting flags and unknown IDs fail. Excluded controls
  with real requirements appear as Not Run with a Not executed step;
  controls without requirements are omitted. No plans means no report.
  Lock-file creation uses brief shared workspace access before waiting;
  generation locks remain held through provider teardown. On Linux and
  macOS, unresolved activity blocks new provider operations and
  complypack updates acquire workspace access before cache mutation.
- fix-post-create-policy-anchor: devcontainer bundle registration anchored to `policies:` via `.devcontainer/scripts/register-bundle-policy.sh` regardless of section order (`policies:` -> `complypacks:` -> `targets:`, reordered, or `policies:` last); exact-line `grep -qxF` idempotency avoids `foo` vs `foo-bar` substring collisions; warning-only baseline for entries misfiled under `complypacks:` (on success, stdout tokens `inserted|present|misfiled`, warning names misfiled line number and enclosing block `line N under '<block>:'`, no automatic self-heal; error paths print no token); atomic same-directory `mktemp` rewrite with `trap` cleanup and mode preservation; LF/two-space/column-0 convention documented; offline suite `tests/post_create_registration_test.sh` as `make test-post-create-registration` (no Docker/registry/network) and CI wiring in `ci_local.yml` (#749)
- correct-evallog-definition-references: `internal/policy/` retains declaring
  Policy documents and plan owners; `internal/output/` binds controls and
  requirements to their actual catalog and plans to their declaring Policy.
  New canonical mappings use source metadata without URL repair. Unknown or
  conflicting ownership and newly claimed evidence tokens refuse the affected
  target while valid targets retain their reports. `NewEvaluator` requires
  bindings for nonempty results; `NewLegacyEvaluator` is explicit historical
  replay/fixture support, not a scan path. `Err()` and report writers guard
  sticky assembly failures. Evidence/routing/filenames/cleanup remain unchanged.
- target-name-evallog: `complyctl scan` accepts optional `targets[].name`
  in workspace config and writes it to `target.name` in YAML and JSON
  EvaluationLogs. `TargetConfig` gains `Name` and `EffectiveName()`;
  names are trimmed and omitted/empty/whitespace names fall back to `id`.
  `NewEvaluator` gains a `targetName` parameter and `TargetName()` accessor.
  The `id` remains the sole routing, aggregation, provider, and filename
  key; duplicate names are allowed. Provider proto and `pkg/provider.Target`
  remain unchanged. The man page was hand-synced; regenerate with
  `make man` when pandoc is available. Fixes #1010.
- missing-bound-report-inventory-refusal: a publication manifest binding
  a missing report now refuses inventory globally (`CodeDiscovery`) for
  both `clean` preview and execution before grouping or mutation, so an
  evaluation referenced only by the missing report is never treated as an
  independent orphan. Bounded hash/format/claim failures still localize.
  Manual recovery is to remove only the stale
  `.complytime/coordination/report-publications/<scan_id>.json` after
  confirming its reports are permanently gone, then rerun.
- clean-human-output: `clean --format human|text|json` shares doctor's
  explicit-format and nonempty `NO_COLOR` precedence. Human uses one shared
  status glyph and grammatical prose counters; explicit text remains plain,
  version 1 JSON is unchanged, and early human errors are stderr-owned.
  Formatting does not change cleanup eligibility or metadata lifecycles.
- zero-evaluation report lifecycle: `internal/reportpublication/` defines strict
  version 1 bindings for successful report paths/hashes and the existing activity
  ID/start. `workspacecoord.Access` publishes metadata under
  `.complytime/coordination/report-publications/`; shared scan access and secondary
  formatter warning exits remain unchanged. Cleanup uses publication start only
  for strictly empty-evaluation logs/embedded Markdown. Metadata is a separate
  outcome member, excluded from artifact counts and removed after reports.
  Concise diagnostics list paths/causes once; successful rendering owns cleanup
  errors through the real entrypoint. No native matrix completion is implied.
- evidence-cleanup PR #991 duration/output follow-up: `clean --older-than <duration>` accepts strict positive integer `d`/`h`/`m` units (maxima `106751d`, `2562047h`, `153722867m`). Default text summarizes unique report/evaluation outcomes; `--verbose` exposes details and `--format text|json` selects the version 1 service-owned outcome envelope. JSON covers readable-format early errors, unknown context as null, and exact ordered partial removals. Output errors preserve service causes and send available progress/recovery to stderr without retries. Grouping, removal safety, platform obligations, and gates remain unchanged.
- evidence-cleanup: `complyctl clean --older-than <days>d [--dry-run]` delegates to `internal/evidencecleanup/` (`Preview` or `Run`); `internal/workspacecoord/` coordinates scan/generate, relevant get artifact removal, init, and cleanup with locks and activity records. Cleanup expires managed report/evaluation groups, removes evidence first, and reports partial failures without rollback. Diagnostics are stream-only, including debug; age is required and workspace selection uses flag, environment, then current directory. Linux cleanup allows local ext4/XFS/Btrfs/tmpfs; Darwin allows APFS, with amd64/arm64 backends. Current SARIF lacks provenance and blocks planning. See `docs/EVIDENCE.md` for managed scope, normal-completion versus forced/interrupted activity, and manual recovery; platform targets do not certify completed native runtime or live cross-repository validation.
- resolve-cross-repo-evidence-mappings: Cross-repo harness follows invocation-specific JSON logs and mapped Ampel/Snappy evidence; `COMPLYCTL_BIN_DIR` selects both prebuilt hosts with harness-owned fixtures; `make test-cross-repo-evidence` runs offline regressions; export and CUE validation include JSON/YAML; live retained acceptance remains required before merge
- fix-homebrew-publish-auth: Homebrew publishing exports step-scoped `GH_TOKEN` for API and Git credential-helper authentication; `make test-homebrew-publish` exercises the actual workflow offline, including the legacy-token regression; release recovery remains PR-based without moving tags
- release-notes-preview: `make release-notes-preview` uses `scripts/release-notes-preview.py` to preview the latest canonical release to committed HEAD without publishing; `make test-release-notes-preview` runs offline regression tests; prerequisites and usage are in `docs/RELEASE_PROCESS.md`
- local-oci-layout-import: `complyctl get --from-oci-layout <path>` imports configured policies and complypacks from a validated local OCI image layout without registry or credential initialization; configured URLs select artifacts by digest only, while registry/repository remain cache and state identity; entries with effective verification fail closed before cache or state changes unless `--skip-verify` is explicitly supplied, and permitted local imports record `Verified: false`
- provider-mapping-references: Proto `MappingReference` message with `id`, `title`, `version`, `description`, `url` fields and `mapping_references` repeated field on `ScanResponse` (field 3); `provider.MappingReference` struct and `ScanResponse.MappingReferences` field in `pkg/provider/client.go`; `internalMappingRefsToProto()` in `server.go` and `protoMappingRefsToInternal()` in `client.go` map references through gRPC boundary; `ScanResult.MappingReferences` in `pkg/provider/manager.go` with `RouteScanResult()` populating from proto response; `MergeMappingReferences()` in `internal/output/scan_summary.go` merges provider-sourced references into policy-sourced map with policy-wins collision semantics; `FormatMappingCollisions()` formats collision warnings; `scanSingleTarget()` gains 4th return value `[]provider.MappingReference`, sorted evaluator IDs for deterministic merge, `scanOutput.mappingReferences` field aggregates across targets; `reportMappingCollisions()` in `cmd/complyctl/cli/scan.go` emits three-channel warnings (stderr, debug log, Description annotation on retained MappingReference in EvaluationLog); backward-compatible (providers without mapping references unaffected)
- evidence-source: Proto `Evidence` message gains `EvidenceMapping source` field (field 6) with `reference_id`, `coordinate`, `entry_id`, `digest`, `remarks` subfields mirroring go-gemara `EvidenceMapping`; `EvidenceSource` struct and `Source *EvidenceSource` field added to `pkg/provider/client.go`; `internalEvidenceSourceToProto()` in `server.go` and `protoEvidenceMappingToInternal()` in `client.go` map source through gRPC boundary; evaluator in `internal/output/evaluator.go` maps `provider.EvidenceSource` to `gemara.EvidenceMapping` when non-nil; `formatEvidenceMeta()` in `internal/output/markdown.go` renders source provenance as `source: <ref> @ <coord>`; stale ADR 0023 proto comment removed; backward-compatible (providers without source unaffected); fixes #841
- rpm-spec-modernization: `complyctl.spec` rewritten for Fedora Go packaging guidelines; `%global debug_package %{nil}` removed in favor of `%gobuild` macro (proper build-id, DWARF, external linkmode); `go-vendor-tools` adopted for vendored license verification (`Source1` vendor archive, `Source2` `go-vendor-tools.toml`, `%go_vendor_license_*` macros); `%gocheck2` replaces manual `go test` with `-t` exclusions for `tests/`, `cmd/test-provider/`, `cmd/mock-oci-registry/`, `cmd/behavioral-report/`; `%autorelease` replaces manual release numbering; `%goprep -A` + `%setup -a1` replaces `%goprep -k` for separate vendor archive; F43 `vendor/modules.txt` sed generalized to match any Go version; `.packit.yaml` gains `srpm_build_deps`, `post-modifications` action for vendor archive generation, `files_to_sync` for `go-vendor-tools.toml`; CentOS Stream targets temporarily removed (`go-vendor-tools` unavailable)
- json-evallog: `complyctl scan --log-format yaml|json` flag and `COMPLYTIME_LOG_FORMAT` env var select EvaluationLog serialization format; `EvalLogFormatEnvVar` constant in `internal/complytime/consts.go`; shadow structs in `internal/output/evaluator.go` gain `json:` tags (kebab-case matching go-gemara); `Write(outDir, logFormat string)` branches on format using `json.MarshalIndent` for JSON path; `scanOptions.logFormat` field, flag registration with shell completion, env var override (flag precedence), and `validateLogFormat()` in `cmd/complyctl/cli/scan.go`; YAML remains default (#795)
- ctfe-keyless-verify: The verification acceptance stack now provisions a real RFC6962 CT log so keyless signatures carry a genuine SCT that the production sigstore-go verifier (requires >=1 SCT + >=1 transparency-log entry) accepts. Fulcio switched from `--ca=ephemeralca` to `--ca=fileca` with PKI keys generated at runtime by the `generate-pki` service into the `pki-material` volume (superseding the earlier ephemeral-CA/committed-PKI designs). New `ctfe` service (`gcr.io/trillian-opensource-ci/ctfe`, reuses the existing mysql+trillian backend) plus a `createtree-init` service (built from `Dockerfile.createtree`, `createtree@v1.6.1`) that provisions the Trillian tree and renders `ct_server.cfg`; `sign-seed.sh` sets `SIGSTORE_CT_LOG_PUBLIC_KEY_FILE` for cosign SCT self-verify and builds `trusted_root.json` from the runtime-generated CA+CTFE keys plus the runtime Rekor key. `internal/cache/verify.go` fixed to honor the `http://` plain-HTTP registry scheme, emit PublicKey verification material for keyed bundles, hex-decode the Rekor bundle logID, and use the signature-layer (simplesigning payload) digest as the message-signature/artifact digest; `make test-acceptance-verify` dumps all verification-profile service logs on failure (#678)
- custom-trusted-root: `VerificationConfig` gains `TrustedRoot string` field with `yaml:"trusted_root,omitempty"` tag in `internal/complytime/config.go`; `ValidateVerificationConfig()` enforces mutual exclusivity with `key` (error: "trusted_root cannot be used with key-based verification"), requires `issuer` + `identity` (error: "trusted_root requires issuer and identity for keyless verification"), and validates file existence via `filepath.Clean` + `os.Stat`; `NewKeylessVerifier()` in `internal/cache/verify.go` gains `trustedRootPath string` parameter — when non-empty, calls `root.NewTrustedRootFromPath(trustedRootPath)` instead of TUF fetch, wrapping errors with `"failed to load trusted root from %s: %w"`; `buildVerifierFromConfig()` in `cmd/complyctl/cli/get.go` passes `cfg.TrustedRoot` to `NewKeylessVerifier()`; THR02.MIT05 added to threat model for user-supplied trust anchor without TUF integrity protection; fixes #768
- multi-target-report-filenames: `BuildReportFilename(prefix, policyID, targetID, ext string) string` in `internal/output/filename.go` centralizes report filename construction for all four formatters (EvaluationLog, OSCAL, SARIF, Markdown); sanitizes via `complytime.FilenameSafe`, timestamps via `time.Now().Format("20060102-150405")`, omits targetID segment when empty; OSCAL/SARIF/Markdown formatters migrated from inline `fmt.Sprintf` to shared helper, adding targetID to filenames; fixes #773 (multi-target scans overwrote report files)
- homebrew-formula-and-go-install: macOS binary releases (darwin/amd64, darwin/arm64) added to GoReleaser build matrix; source-build Homebrew Formula auto-published to `complytime/homebrew-tap` on release via GitHub App token; `go install` documented in `docs/INSTALLATION.md`; `make test-homebrew` target and `tests/homebrew_test.sh` for formula validation; shell completions (Bash, Zsh, Fish) installed by Formula (#713)
- fix-doctor-target-variable-oneofs: `DescribeResponse` proto gains `optional_target_variable_groups` field 7 (pipe-delimited one-of groups, e.g. `"url|input_path"`); `ProviderHealth` struct gains `OptionalTargetVariableGroups []string`; `CheckVariables()` validates optional groups as at-least-one-present per target instead of requiring all; resolves contradiction where `doctor` required both `url` and `input_path` while `scan` rejected configs with both set; OPA provider update tracked in complytime-providers#145; fixes #759
- registry-host-verification-fix: **BREAKING** -- `BuildLookupRef()` gains `registryHost` parameter prepended to OCI references for signature verification; `Sync`/`ComplypackSync` structs gain `registryHost` field populated from `ref.Registry` at construction; `NewSync`/`NewComplypackSync` constructors gain `registryHost string` parameter; all `VerifyFunc` invocations now receive host-qualified `registryRef` resolving against the configured registry instead of Docker Hub; fail-closed when `registryHost` is empty with verifier configured (returns error containing "registry host"); defense-in-depth with `ValidateOCIRef` config-time check; THR02 mitigations updated (MIT02 refined, MIT04 added for fail-closed); fixes #767
- digest-format-validation: `ValidateDigest()` in `internal/cache/state.go` validates OCI digest format (`algorithm:hex`) using `opencontainers/go-digest`; `UpdatePolicyStateWithVerification` and `UpdateComplypackStateWithVerification` now return `error`, rejecting malformed digests at write time; `LoadState` warns and excludes entries with malformed digests while preserving valid and empty-digest entries; `internal/cache/cachetest/digests.go` provides canonical test digest constants; defense-in-depth per NIST 800-53 SI-10 (#677)
- xdg-base-directory: **BREAKING** — User-scoped paths now follow the XDG Base Directory Specification; cache (policies, complypacks) moves from `~/.complytime/` to `~/.cache/complytime/` (`$XDG_CACHE_HOME`); data (providers, `state.json`) moves to `~/.local/share/complytime/` (`$XDG_DATA_HOME`); `ResolveCacheDir()`/`ResolveDataDir()`/`ResolveProviderDir()` in `internal/complytime/consts.go` provide cross-platform resolution with env var overrides; `CheckLegacyDir()` in `internal/complytime/legacy.go` prints deprecation warning with manual migration guidance when legacy `~/.complytime/` exists; workspace-local `.complytime/` unchanged; implements ADR-0016 and aligns with complypack#127 (#734)
- adopt-org-infra-release-workflows: `release.yml` replaced inline preflight + GoReleaser jobs (~184 lines) with two org-infra reusable workflow calls (`reusable_release_preflight.yml` + `reusable_release_goreleaser.yml`); smart re-run detection replaces tag uniqueness check that blocked re-runs; semver-aware Python comparator replaces `sort -V` pre-release ordering inversion; file-based CI check discovery via `ci_checks` override (`["unit-test", "e2e-test", "integration-test"]`); `docs/RELEASE_PROCESS.md` restructured to reference org-wide release process and document automated tag creation; fixes #654 (re-run blocking + sort -V), #655 (docs, hardening, recovery follow-ups) (#699)
- doctor-grouped-output: `complyctl doctor` output redesigned with grouped sections and nested sub-results; `CheckResult` gains `Children []CheckResult` field, `Label string` field, and `CheckGroup` type with `GroupOrder()` function for section ordering; `Run()` assembles result tree via `attachByEvaluatorID()` and `attachByPolicyID()` helpers; `CheckPolicyVersions` emits per-policy `policy/<eid>` warnings for unreachable registries instead of `registry/<reg>` with silent skip; `CheckComplypacks` lists each complypack individually by evaluator-id; `printDiagnostics` in `cmd/complyctl/cli/doctor.go` rewritten as nested tree walk with summary counts at depth 0–1 (excludes verbose detail grandchildren); string-parsing helpers (`partitionVariables`, `buildChildMap`, `filterParents`, `extractEvaluatorID`) removed (#692)
- doctor-machine-readable-output: `complyctl doctor` gains `--format text|json` flag; `resolveFormat()` auto-selects `text` when `NO_COLOR` is set; three renderers: `printDiagnosticsHuman` (emoji), `printDiagnosticsText` (plain label), `printDiagnosticsJSON` (structured JSON with `checks`, `summary`, `blocking_failure`); `statusLabel()` maps `CheckStatus` to grep-stable `[PASS]`/`[FAIL]`/`[WARN]`; `OutputFormatText`/`OutputFormatJSON` constants in `internal/complytime/consts.go` (#611)
- doctor-human-format-refactor: `complyctl doctor --format` gains explicit `human` option (three-value set: `human|text|json`); `OutputFormatHuman` constant in `internal/complytime/consts.go`; `summarizeResults()` extracts shared counting logic across renderers into `resultSummary` struct; `statusEmoji()` centralises emoji mapping; `printDiagnosticsTo()` rejects unrecognised format values instead of falling back to human; flag help text and shell completion updated (#744)
- acceptance-verify-tests: Container-based verification acceptance test stack (`tests/acceptance/` verification profile, `make test-acceptance-verify`, `acceptance_verify_test.yml`); private Sigstore infrastructure (dex-idp, fulcio with runtime-generated `--ca=fileca` keys, rekor-server backed by mysql + trillian-log-server + trillian-log-signer, plus a Trillian CTFE CT log — see the ctfe-keyless-verify entry above) + sign-seed compose service that signs OCI artifacts (keyed and keyless) and generates `trusted_root.json` at runtime; test scenarios cover keyed verification (happy path, wrong key), keyless verification (happy path, wrong identity), and configuration behavior; keyless verification is active (not skip-gated) via the runtime-generated trust root; `test-acceptance-verify-clean` teardown target; `test-acceptance-all` runs lifecycle + verification sequentially; test PKI is generated at runtime by the `generate-pki` Compose service into the `pki-material` volume, trusted_root.json assembled at runtime (#678)
- ci-step-summary-report: Emoji status indicators added to `--format pretty` markdown report; `resultEmoji()` helper maps `gemara.Result` to `complytime.Status*` constants; `writeControlsTable()` prefixes Result column with emoji for control and requirement rows; `writeSummary()` prefixes counts table headers with emoji; `writeFindings()` prefixes group headers with emoji; report now directly usable as GitHub Actions Step Summary via `cat report-*.md >> $GITHUB_STEP_SUMMARY` (#697)
- complypack-cache-versioning: `COMPLYTIME_CACHE_VERSIONS` env var configures retention count (default 1) for complypack cache versions per evaluator-id; `NewComplypackCache()` gains `*State` parameter for state-driven lookup and timestamp-based eviction ordering; `evictOldVersions()` becomes retention-count-aware (orphaned dirs first, then oldest by `LastUpdated`); `LookupByEvaluatorID()` resolves from state.json with directory-scan fallback; `SyncComplypack()` checks local cache before remote fetch with re-verification when verifier is configured, returns `(true, nil)` for cache hits to trigger generation invalidation; `EvaluatorIDToVersion()` reverse lookup on `*State`; `CacheRetentionCount()` in `internal/cache/retention.go`; `CheckComplypacks()` extended with `walkCacheSize()` and `findOrphanedVersions()` for cache health reporting; `complyctl doctor` reports cache size and orphaned/untracked versions (#676)
- bundle-metadata-cli: `complyctl list` gains EVALUATOR and CONTROLS columns sourced from `PolicyState` metadata in `state.json`; `complyctl get` prints post-sync summary to stderr after fresh fetch showing policy title, evaluator, control count, and assessment count; `PolicyState` gains `PolicyTitle`/`PolicyEvaluator`/`ControlCount`/`AssessmentCount` fields populated at sync time via `SetPolicyMetadata()`; `policy.Resolver.ExtractPolicyMetadata()` extracts display metadata without building full `DependencyGraph`; `policyLayerResult.Title` added to `parsePolicyLayer()` output; upgrade backfill for pre-existing caches without metadata; `formatPolicySummary()` helper for testable stderr output (#506)
- per-entry-verification: Per-entry `verification:` and `skip_verify:` fields on `PolicyEntry` in `internal/complytime/config.go` for policy-level signature verification overrides; `resolveVerifier()` in `cmd/complyctl/cli/get.go` with verifier cache and resolution priority chain (entry → workspace → none); error collection in `syncAllPolicies()`/`syncAllComplypacks()` via `errors.Join()` for partial-failure resilience; cross-group error collection in `syncAll()` so policy failures do not block complypack sync; per-entry WARNING to stderr on sync failure for real-time feedback; `validateEntries()` extended for per-entry verification validation and mutual exclusivity of `verification:` and `skip_verify:` (#680)
- acceptance-tests: Container-based acceptance test stack (`tests/acceptance/`, `make test-acceptance`, `acceptance_test.yml`); zot + seed + sut compose architecture validates real OCI registry interop; `build-acceptance-test` target compiles acceptance binary; `test-acceptance-clean` tears down containers and volumes; `SaveState` atomic write refactor in `internal/cache/state.go`
- debug-visible-output: `--debug` flag now tees all log messages to stderr via `teeWriter` in `pkg/log/log.go`; `enableDebug()` in `cmd/complyctl/cli/root.go` reconstructs logger with `NewTeeWriter(stderr, logFile)` and forces `termenv.ANSI256` color profile when stderr is a TTY (respects `NO_COLOR`); `Debug log: <path>` hint printed to stderr after workspace resolution; flag description updated to `"output debug logs to stderr and log file"`; `SetColorProfile()` method added to `CharmHclog` adapter (#614)
- sigstore-verification: `complyctl get` verifies OCI artifact signatures via `sigstore-go` when `verification:` configured in `complytime.yaml`; keyless (OIDC issuer + identity) and keyed (public key) modes; pre-copy verification via registry API before `oras.Copy()`; `--skip-verify` flag; `VerificationConfig` in `WorkspaceConfig`; `VerifyFunc`/`NewKeylessVerifier`/`NewKeyedVerifier` in `internal/cache/verify.go`; `PolicyState` gains `Verified`/`SignerIdentity`/`Issuer`/`VerifiedAt` fields; `SyncOption`/`WithVerifier()` functional options on `Sync`/`ComplypackSync`; `complyctl list` VERIFIED column; `complyctl doctor` `CheckVerification` diagnostic; `sigstore-go` v1.2.1 + `go-containerregistry` dependencies added
- markdown-report-redesign: `--format pretty` markdown report redesigned with summary metadata table, pass rate, grouped controls table (control + requirement rows with message column), findings section grouped by result type with recommendation and collapsible evidence per finding, evaluation log in collapsible `<details>`; `Evidence` message and `recommendation` field added to proto `AssessmentLog`; `provider.Evidence` type added to `pkg/provider/client.go`; evaluator populates `gemara.Evidence` and `Recommendation` on assessment logs; `internal/output/markdown.go` rewritten with `writeSummary`/`writeControlsTable`/`writeFindings`/`writeEvaluationLog` methods
- scan-show-passing: `complyctl scan --show-passing` flag (default `true`) and `COMPLYTIME_SHOW_PASSING` env var to include passing controls in terminal summary table; `FormatScanSummary()` gains `showPassing bool` parameter; `nonPassingEntry` renamed to `summaryEntry`; `nonPassingSortPriority()` renamed to `sortPriority()` with `gemara.Passed` at priority 6; supersedes FR-037 non-passing-only principle per user feedback (#438)
- workspace-configuration: `--workspace` flag and `COMPLYTIME_WORKSPACE` env var for workspace directory resolution; config file moved to `.complytime/complytime.yaml` with legacy fallback; `NewWorkspace(baseDir string)` signature change; all output paths relative to resolved workspace
- fix-resolve-plan-ids: `complyctl scan` resolves assessment plan IDs to requirement and control IDs in scan reports via `extractPlanToReqMap()`/`resolveAssessmentIDs()` in `cmd/complyctl/cli/scan.go`
- complypack-pull: `complyctl get` fetches complypack OCI artifacts when `complypacks:` configured in `complytime.yaml`; `complyctl providers` gains COMPLYPACK column; `complyctl doctor` gains complypack cache check; `GenerateRequest.complypack_content_path` proto field added; `internal/cache/complypack*.go` cache/sync/source modules; `internal/cache/state.go` extended with complypack state tracking
- scan-target-arg: `complyctl scan [target]` positional argument for scoping scans to a single target with automatic policy-id inference
- cross-repo-integration-tests: Cross-repo integration test infrastructure (`tests/cross-repo/`, `make test-cross-repo`, `ci_cross_repo_integration.yml`) validating complyctl + Ampel provider pipeline
- opa-devcontainer-content: Added OPA provider test content to devcontainer; OPA Gemara testdata (catalog + policy with `executor.id: opa`) seeded in mock registry; Rego policies + `complytime-mapping.json` for complypack; `test-opa-bp` policy-id and `test-k8s-deployment` target in `complytime.yaml`; `docs/TESTING_ENVIRONMENT.md` OPA command reference
- devcontainer-bundle-cache: Mock OCI registry gains `seedFromDirectory()` to serve mounted Gemara YAML policies from `/bundles/` (or `COMPLYCTL_BUNDLES_DIR`); post-create script adds policy entries to `complytime.yaml`; `docs/TESTING_ENVIRONMENT.md` Private Bundles section added
- dev-testing-environment: Added `.devcontainer/` with Fedora-based devcontainer for interactive CLI testing; `docs/TESTING_ENVIRONMENT.md` documentation; `make test-devcontainer` CI smoke target; post-create script with GITHUB_TOKEN least-privilege handling
- devcontainer-registry-reseed: Auto-restart mock-oci-registry when new bundles detected during post-create.sh runs (eliminates manual pkill requirement); preserve complytime.yaml across runs to prevent false "new bundle" detection; smart conditional restart maintains fast path when no changes; fixes #762 part 2
- scan-error-exit-codes: `complyctl scan` exits non-zero on operational errors; `ScanResponse.errors` proto field added; `ScanResult`/`RouteScanResult()` in `pkg/provider/manager.go`; `FormatOperationalWarnings` in `internal/output/scan_summary.go`; `processScanOutput`/`checkOperationalErrors`/`reportOperationalWarnings` in `cmd/complyctl/cli/scan.go`
- 005-bundle-resolver-alignment: Policy resolver supports both split-layer and Gemara bundle-format OCI artifacts; `internal/policy/loader.go` gained `LoadBundleFiles()`, `DetectManifestShape()`, `resolveManifest()`; `PolicyLoader` interface extended with bundle methods; `MockBundlePolicySource` added to `internal/cache/cachetest/`
- 005-rpm-packaging-ci: Added Go 1.25 + go-rpm-macros, Packit, Testing Farm (TMT/FMF)

- 004-providers-repository-split: Providers (openscap, ampel) migrated to `complytime-providers`; `pkg/plugin/` renamed to `pkg/provider/`; all "plugin" terminology updated to "provider"

- remove-exporter-infrastructure: **BREAKING** — Removed collector export infrastructure (`COMPLYTIME_EXPORT_ENABLED`, `collector:` config block, Export RPC). This was speculative infrastructure added before backend design was finalized. Export functionality will be redesigned and reintroduced when the backend shape is known. (#606)

- policy-verification-pipeline: `complyctl get` emits NOTE for unverified policies and complypacks on fresh fetches; `complyctl list` gains DIGEST column; `SyncPolicy` returns `(bool, error)` for fresh-fetch gating; THR02 mitigations MIT01 (warning) and MIT03 (digest visibility) added to threat model
