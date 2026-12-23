# complyctl

[![OpenSSF Best Practices status](https://www.bestpractices.dev/projects/9761/badge)](https://www.bestpractices.dev/projects/9761)
[![GoDoc](https://img.shields.io/static/v1?label=godoc&message=reference&color=blue)](https://pkg.go.dev/github.com/complytime/complyctl)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/complytime/complyctl/badge)](https://scorecard.dev/viewer/?uri=github.com/complytime/complyctl)

A lightweight compliance runtime that pulls [Gemara](https://gemara.openssf.org/) policies from an OCI registry and executes scans via providers, producing compliance reports in multiple formats (EvaluationLog, OSCAL, SARIF, Markdown).

Providers are standalone executables that integrate complyctl with policy engines such as OpenSCAP, Ampel, and OPA. They are distributed separately (e.g., via the [complytime-providers](https://github.com/complytime/complytime-providers) package) and discovered automatically by naming convention (`complyctl-provider-*`). Run `complyctl providers` to list discovered providers on your system.

## Architecture

```text
┌──────────────────────────────────────────────────────────────────┐
│  Host                                                            │
│                                                                  │
│  ┌──────────────┐      complyctl get   ┌───────────────────────┐ │
│  │ OCI Registry │ ◄──────────────────  │                       │ │
│  │              │  ───────────────────►│    complyctl CLI      │ │
│  │  Gemara      │   catalog + policy   │                       │ │
│  │  policies    │   layers (YAML)      │ init / get / list     │ │
│  └──────────────┘                      │ generate / scan       │ │
│                                        │ doctor / providers    │ │
│                                        │ clean / version       │ │
│                                        └─────┬────────┬────────┘ │
│                                              │        │          │
│                                 ┌────────────┘        │          │
│                                 │                     │          │
│                                 ▼                     ▼          │
│                       ┌──────────────┐    ┌────────────────┐     │
│                       │    Cache     │    │     Data       │     │
│                       │              │    │                │     │
│                       │ ~/.cache/    │    │ ~/.local/share │     │
│                       │  complytime/ │    │  /complytime/  │     │
│                       │  policies/   │    │  providers/    │     │
│                       │              │    │  state.json    │     │
│                       │ OCI Layout   │    │                │     │
│                       │ per policy   │    │ complyctl-     │     │
│                       └──────────────┘    │  provider-*    │     │
│                                           │                │     │
│                                           │ gRPC: Describe │     │
│                                           │ Generate, Scan │     │
│  ┌──────────────┐                         └────────────────┘     │
│  │  Workspace   │                                                │
│  │              │  .complytime/complytime.yaml defines:           │
│  │ .complytime/ │   - registry URL                               │
│  │  complytime  │   - policy IDs + versions                      │
│  │   .yaml      │   - targets + variables                        │
│  │  scan/       │                                                │
│  │  (output)    │  Scan output (EvaluationLog, OSCAL,            │
│  └──────────────┘   SARIF, Markdown) written to workspace        │
└──────────────────────────────────────────────────────────────────┘
```

**Components:**

| Component | Description |
| :--- | :--- |
| **OCI Registry** | Remote store for Gemara policies. Supports two OCI manifest layouts: split-layer (distinct media types per artifact) and Gemara bundle format (single artifact media type with annotation-based differentiation). Both formats are auto-detected and resolved transparently. |
| **Workspace** | Resolved workspace directory containing `.complytime/complytime.yaml` (or legacy `complytime.yaml` at root). Configurable via `--workspace` flag or `COMPLYTIME_WORKSPACE` env var. Defines which registry, policies, and targets to use. Scan output lands in `.complytime/scan/`. |
| **Cache** | Local OCI Layout stores under `~/.cache/complytime/policies/`. One store per policy ID. Follows the [XDG Base Directory Specification](https://specifications.freedesktop.org/basedir/latest/) (`$XDG_CACHE_HOME`). |
| **Data** | Persistent data under `~/.local/share/complytime/` (`$XDG_DATA_HOME`). Includes `state.json` (digest tracking for incremental sync) and `providers/` (provider binaries). |
| **Providers** | Standalone executables in `~/.local/share/complytime/providers/` matching the `complyctl-provider-*` naming convention. Communicate via gRPC (`Describe`, `Generate`, `Scan`). Evaluator ID derived from filename. |
| **CLI** | Orchestrates the workflow: fetch policies, resolve dependency graphs, dispatch to providers, produce compliance reports. |

## Documentation

- [Installation](./docs/INSTALLATION.md)
- [Quick Start](./docs/QUICK_START.md)
- [Evidence provenance and cleanup](./docs/EVIDENCE.md)
- [Provider Guide](https://github.com/complytime/complytime-providers/blob/main/docs/provider-guide.md)
- [E2E Testing](./tests/e2e/README.md)
- [Testing Environment](./docs/TESTING_ENVIRONMENT.md)

## CLI Commands

| Command | Description |
| :--- | :--- |
| `init` | Create a workspace configuration file |
| `get` | Fetch policies and complypacks from OCI registries |
| `list` | List cached Gemara policies |
| `generate` | Generate policy graph and invoke providers |
| `scan` | Scan targets and produce compliance reports |
| `clean --older-than <duration> [--dry-run]` | Expire managed reports and supporting evaluations; integer `d`/`h`/`m`, `--verbose`, and `--format human\|text\|json`; preview first ([formats, defaults, and safety](./docs/EVIDENCE.md#cleanup-grouping-and-preview)) |
| `doctor` | Run pre-flight diagnostics on the workspace |
| `providers` | List discovered scanning providers and their health status |
| `version` | Print version |

Global flags:
- `--debug` / `-d` — output debug logs to stderr and log file (`clean` uses stderr only)
- `--workspace` / `-w` — workspace directory (project root containing `.complytime/`, defaults to current directory)

### Run Commands from Any Directory

Use the `--workspace` flag to run commands from any directory:

```bash
# Run from a different directory
complyctl scan --workspace ~/projects/myapp

# Using relative path
complyctl scan --workspace ../myapp

# Using environment variable
export COMPLYTIME_WORKSPACE=~/projects/myapp
complyctl scan
```

### Config File Location

complyctl organizes all workspace-specific files under `.complytime/` to keep your repository root clean and avoid configuration conflicts.

- `.complytime/complytime.yaml` - Configuration file (policies, targets, variables)
- `.complytime/scan/` - Scan output reports
- `.complytime/complyctl.log` - Debug log file
- `.complytime/generation/` - Generation state (per-policy freshness tracking)

**Note:** For backward compatibility, complyctl still supports `complytime.yaml` at the repository root, but this location is deprecated. Move your config to `.complytime/complytime.yaml`:

```bash
mkdir -p .complytime
mv complytime.yaml .complytime/complytime.yaml
```

### `init`

```bash
complyctl init
```

Creates a workspace configuration file (`.complytime/complytime.yaml`). Errors if one already exists.

### `get`

```bash
complyctl get
complyctl get --skip-verify
complyctl get --from-oci-layout /path/to/oci-layout
```

Performs incremental sync from the OCI registry defined in `complytime.yaml`.
Only downloads new or modified content. Uses Docker credential helpers for
authentication — if `docker login` works, `complyctl get` works. For
disconnected provisioning, `--from-oci-layout` imports digest-pinned configured
policies and complypacks without contacting the registry.

| Flag | Short | Description |
| :--- | :--- | :--- |
| `--timeout` | `-t` | Maximum time for the get operation (default: 5m) |
| `--skip-verify` | | Skip signature verification for fetched artifacts |
| `--from-oci-layout` | | Import configured artifacts from a local OCI image layout |

### `list`

```bash
complyctl list
complyctl list --policy-id nist-800-53-r5
```

| Flag          | Description                       |
|---------------|-----------------------------------|
| `--policy-id` | Filter output to a single policy  |

### `generate`

```bash
complyctl generate --policy-id nist-800-53-r5
```

| Flag | Short | Description |
| :--- | :--- | :--- |
| `--policy-id` | `-p` | Policy ID to generate (required) |
| `--timeout` | `-t` | Maximum time for the generate operation (default: 5m) |

Resolves the policy dependency graph from cache, extracts assessment configurations, applies parameter overrides from `complytime.yaml`, and dispatches to the matching provider via Generate RPC.

### `scan`

```bash
# Scan a specific target (policy inferred if target has exactly one)
complyctl scan prod

# Scan a specific target for a specific policy
complyctl scan prod --policy-id nist-800-53-r5

# Scan all targets for a policy
complyctl scan --policy-id nist-800-53-r5

# With output format
complyctl scan prod --format oscal
complyctl scan --policy-id nist-800-53-r5 --format pretty
complyctl scan --policy-id nist-800-53-r5 --format sarif
```

| Argument / Flag | Short | Description |
| :--- | :--- | :--- |
| `[target]` | | Optional target ID to scope the scan (from `complytime.yaml`) |
| `--policy-id` | `-p` | Policy ID to scan (required when no target is given, or target has multiple policies) |
| `--include-control` | | Control IDs to scan, comma-separated or repeated; see [provider requirements](docs/QUICK_START.md#scan-selected-controls) |
| `--exclude-control` | | Control IDs to omit; cannot combine with `--include-control` |
| `--format` | `-f` | Additional output format: `oscal`, `pretty` (Markdown), `sarif` |
| `--timeout` | `-t` | Maximum time for the scan operation (default: 5m) |
| `--show-passing` | | Include passing controls in summary table (default: true) |
| `--log-format` | | EvaluationLog format: `yaml`, `json` (default: yaml) |

When a target is specified and references exactly one policy, `--policy-id` is inferred.
At least one of `[target]` or `--policy-id` is required.

Output written to `./.complytime/scan/`.

#### Exit codes

| Exit Code | Meaning |
| :--- | :--- |
| `0` | Scan completed without operational errors and at least one requirement was assessed |
| non-zero | Operational error, EvaluationLog write failure, or zero requirements assessed (partial results may be written) |

Policy violations (failed requirements) do **not** cause a non-zero exit.
Operational errors (missing tools, clone failures, auth errors, zero
requirements assessed) do.
Secondary formatter failures produce warnings and do not change the exit code.

For a filtered multi-target scan, a target without selected assessments
receives no report and produces a warning. The scan can still exit `0`
if another target has assessed results and no operational errors occur.

### `doctor`

```bash
complyctl doctor
complyctl doctor --verbose
complyctl doctor --format text
complyctl doctor --format json
```

Validates workspace configuration, provider health, cache integrity, complypack availability, and cache health. Use `--verbose` for per-provider variable detail.

| Flag | Short | Description |
| :--- | :--- | :--- |
| `--verbose` | | Expand per-provider variable detail |
| `--format` | `-f` | Output format: `human` (emoji, default), `text` (plain labels), `json` (structured) |

When `NO_COLOR` is set, `text` format is selected automatically.

### `providers`

```bash
complyctl providers
```

Lists discovered scanning providers with their evaluator ID, path, health status, and version.

## Environment Variables

| Variable | Description |
| :--- | :--- |
| `COMPLYTIME_WORKSPACE` | Override workspace directory (`--workspace` takes precedence) |
| `COMPLYTIME_SHOW_PASSING` | Set to `false` to exclude passing controls from scan summary (default: `true`) |
| `COMPLYTIME_LOG_FORMAT` | EvaluationLog format: `yaml` or `json` (default: `yaml`) |
| `COMPLYTIME_CACHE_VERSIONS` | Complypack versions to retain per evaluator-id (default: `1`) |
| `COMPLYTIME_SYSTEM_PROVIDER_DIR` | Override the system-wide provider directory scanned after the user provider directory; must be an absolute path (default: `/usr/libexec/complytime/providers`) |
| `NO_COLOR` | Disables emoji output in `complyctl doctor` (selects `text` format) |

## Workspace Configuration

```yaml
# .complytime/complytime.yaml
policies:
  - url: registry.example.com/policies/nist-800-53-r5:v1.0.0
    id: nist
  - url: registry.example.com/policies/cis-benchmark
complypacks:
  - url: registry.example.com/complypacks/ampel-bp:v1.0.0
    id: ampel-bp-pack
variables:
  output_dir: /tmp/scan-results
verification:
  issuer: https://token.actions.githubusercontent.com
  identity: https://github.com/myorg/myrepo/.github/workflows/release.yml@refs/tags/*
targets:
  - id: production-cluster
    name: prod-cmdb-001
    policies:
      - nist
    variables:
      kubeconfig: /path/to/kubeconfig
      api_token: ${MY_API_TOKEN}
```

| Field | Description |
| :--- | :--- |
| `policies[].url` | Full OCI reference (registry + repository + optional `:tag` or `@digest`) |
| `policies[].id` | Optional shortname; if omitted, derived from last path segment of URL |
| `policies[].verification` | Per-entry verification override (same fields as workspace `verification`) |
| `policies[].skip_verify` | Set to `true` to skip verification for this entry |
| `complypacks[].url` | OCI reference to a provider-specific content bundle |
| `complypacks[].id` | Optional shortname; matched to a provider by evaluator-id |
| `variables` | Workspace-scoped constants passed to providers (no `${VAR}` expansion) |
| `verification.issuer` | OIDC issuer URL for keyless verification (requires `identity`) |
| `verification.identity` | Expected SAN identity in the signing certificate |
| `verification.key` | Path to PEM public key for keyed verification (mutually exclusive with `issuer`) |
| `verification.trusted_root` | Path to `trusted_root.json` for private Sigstore instances (requires `issuer` and `identity`; mutually exclusive with `key`) |
| `targets[].id` | Scan target identifier (must be unique) |
| `targets[].name` | Optional display name written to the EvaluationLog `target.name` (defaults to `id`; need not be unique) |
| `targets[].policies` | List of effective policy IDs to evaluate against this target |
| `targets[].variables` | Provider-specific key-value pairs; supports `${VAR}` env substitution |

See [Quick Start](./docs/QUICK_START.md) for concrete examples with
all providers, or `man complyctl` (CONFIGURATION section) for the full
schema reference. Run `complyctl doctor --verbose` to discover the
target variables required by each provider.

## Contributing

- [Contributing Guidelines](./docs/CONTRIBUTING.md)
- [Style Guide](./docs/STYLE_GUIDE.md)
- [Code of Conduct](./docs/CODE_OF_CONDUCT.md)

*Interested in writing a provider?* See the [Provider Guide](https://github.com/complytime/complytime-providers/blob/main/docs/provider-guide.md).
