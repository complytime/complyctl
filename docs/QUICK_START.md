# Quick Start

## Step 1: Install complyctl

See [INSTALLATION.md](INSTALLATION.md).

## Step 2: Install a provider

Scanning providers are standalone executables that integrate
complyctl with policy engines. At least one provider must be
installed before `complyctl scan` can run.

### Available providers

| Provider | Binary | What it evaluates | Prerequisites |
| ---------- | -------- | ------------------- | --------------- |
| [openscap](https://github.com/complytime/complytime-providers/blob/main/cmd/openscap-provider/docs/configuration.md) | `complyctl-provider-openscap` | SCAP policies (CIS, STIG, HIPAA, OSPP, etc.) | `openscap-scanner`, `scap-security-guide` |
| [ampel](https://github.com/complytime/complytime-providers/tree/main/cmd/ampel-provider) | `complyctl-provider-ampel` | GitHub / GitLab branch protection | `snappy`, `ampel`, `GITHUB_TOKEN` or `GITLAB_TOKEN` |
| [opa](https://github.com/complytime/complytime-providers/tree/main/cmd/opa-provider) | `complyctl-provider-opa` | OPA/Rego policies via conftest | `conftest`, `git` |

Pre-built Linux binaries are available from the
[complytime-providers releases](https://github.com/complytime/complytime-providers/releases/latest)
page. To build from source, see the
[complytime-providers README](https://github.com/complytime/complytime-providers#install).
Provider binaries go in `~/.local/share/complytime/providers/`.

See the [Provider Guide](https://github.com/complytime/complytime-providers/blob/main/docs/provider-guide.md) for authoring new providers.

### Install provider prerequisites

Each provider requires external tools on `PATH`. Install the
prerequisites for the provider(s) you plan to use.

**Ampel:**

```bash
go install github.com/carabiner-dev/snappy@v0.2.6
go install github.com/policylabs/ampel/cmd/ampel@v1.4.2
```

**OPA:**

```bash
go install github.com/open-policy-agent/conftest@v0.68.2
```

`git` is also required and is typically already installed.

**OpenSCAP** (Fedora / RHEL / CentOS):

```bash
sudo dnf install openscap-scanner scap-security-guide
```

### Verify the installation

```bash
complyctl doctor
```

`doctor` checks whether provider binaries are discovered and
whether each provider's prerequisites are met. It also reports
complypack cache health: total disk usage, orphaned versions
(on disk but not tracked in state.json), and untracked versions
(no state.json exists), with a suggestion to run `complyctl get`
to rebuild state.

Use `--format text` for grep-friendly output in CI logs, or
`--format json` for structured output that scripts can parse.
The default format is `human` (emoji + labels); you can request
it explicitly with `--format human`:

```bash
# Human-readable with emoji (default)
complyctl doctor --format human

# JSON: {"checks": [...], "summary": {...}, "blocking_failure": bool}
complyctl doctor --format json

# Plain labels ([PASS]/[FAIL]/[WARN]) — also auto-selected when NO_COLOR is set
complyctl doctor --format text
```

You can also list discovered providers directly:

```bash
complyctl providers
```

## Step 3: Create workspace config

Create `complytime.yaml` in your working directory. This is the runtime configuration — it declares policies, targets, and variables.

```yaml
policies:
  # OCI reference to a Gemara policy bundle (required, at least one)
  - url: ghcr.io/myorg/policies/nist-800-53-r5:v1.0.0
    # Short alias used by targets to reference this policy.
    # Optional — if omitted, derived from the last URL path segment
    # (e.g., "nist-800-53-r5" from the URL above).
    id: nist

complypacks:  # optional — provider-specific content bundles
  # OCI reference to a complypack artifact. Matched to a provider
  # by its evaluator-id. Run `complyctl providers` to see evaluator
  # IDs and which providers have complypacks.
  - url: ghcr.io/myorg/complypacks/ampel-bp:v1.0.0
    id: ampel-bp-pack

variables:  # optional — workspace-scoped constants
  output_dir: /tmp/scan-results

targets:
  - id: my-repo              # unique scan target identifier
    name: my-repo-cmdb-id    # optional display name written to EvaluationLog
    policies:
      - nist                  # references the effective ID from policies above
    variables:                # provider-specific key-value pairs
      url: https://github.com/myorg/myrepo
      access_token: ${GITHUB_TOKEN}   # ${VAR} expanded from environment
```

| Section | Purpose |
| ------------- | --------- |
| `policies` | OCI references to Gemara policy bundles. `id` is a short alias used by targets and for provider routing. If omitted, derived from the last path segment of the URL. |
| `complypacks` | Optional OCI references to provider-specific content bundles (Rego policies, XCCDF profiles, mapping files). Fetched alongside policies during `complyctl get`. Each complypack is matched to a provider by its evaluator-id. |
| `variables` | Workspace-scoped constants passed to all providers (e.g., custom policy directories). Not expanded for `${VAR}` — see note below. |
| `targets` | Systems to evaluate. Each target selects one or more policies by effective ID and provides provider-specific variables. |
| `targets[].name` | Optional display name written to the EvaluationLog `target.name`. Defaults to `id` when omitted; need not be unique. |
| `verification` | Optional OCI signature verification. Supports keyless (Sigstore OIDC) and keyed (cosign public key) modes. See [Verification](#verification) below. |

**Variable expansion**: Only `targets[].variables` supports `${VAR}` environment variable substitution. Use this for secrets and per-target credentials (e.g., `${GITHUB_TOKEN}`). If a referenced variable is not set in the environment, complyctl reports a configuration error. Top-level `variables` are workspace constants passed to providers as-is — `${...}` references there are **not** expanded.

### Example: ampel branch protection

```yaml
policies:
  - url: quay.io/complytime/policies-ampel-branch-protection:latest
    id: ampel-bp
complypacks:
  - url: ghcr.io/complytime/complypacks/ampel-bp:v1.0.0
    id: ampel-bp-pack

targets:
  - id: my-repo
    policies:
      - ampel-bp
    variables:
      url: https://github.com/myorg/myrepo
      specs: builtin:github/branch-rules.yaml
```

### Example: CIS Fedora L1 (OpenSCAP)

```yaml
policies:
  - url: quay.io/complytime/policies-cis-fedora-l1-workstation:latest
    id: cis-fedora-l1

targets:
  - id: my-system
    policies:
      - cis-fedora-l1
    variables:
      profile: xccdf_org.ssgproject.content_profile_cis_workstation_l1
```

### Discovering target variables

Target variables are provider-specific — each provider defines which
variables it requires. To see the required and optional variables for
your configured targets, run:

```bash
complyctl doctor --verbose
```

Some providers define one-of variable groups (e.g., `url|input_path`)
where at least one variable in the group must be provided. `doctor`
reports these groups and flags missing variables.

For provider-specific variable reference, see:
- [ampel provider configuration](https://github.com/complytime/complytime-providers/blob/main/cmd/ampel-provider/docs/configuration.md) — `url`, `specs`, `access_token`
- [opa provider](https://github.com/complytime/complytime-providers/tree/main/cmd/opa-provider) — `input_path`
- [openscap provider](https://github.com/complytime/complytime-providers/tree/main/cmd/openscap-provider) — `profile`

### Verification

When OCI artifacts are signed, complyctl can verify signatures during
`complyctl get`. Add a `verification` block to `complytime.yaml` with
one of two mutually exclusive modes.

**Keyless verification** (Sigstore OIDC, e.g., GitHub Actions):

```yaml
verification:
  issuer: https://token.actions.githubusercontent.com
  identity: https://github.com/complytime/complyctl/.github/workflows/release.yml@refs/tags/*
```

**Keyed verification** (cosign public key):

```yaml
verification:
  key: /path/to/cosign.pub
```

For private Sigstore instances, add `trusted_root` pointing to a
`trusted_root.json` file (requires `issuer` and `identity`; mutually
exclusive with `key`).

**Per-entry overrides**: individual policies or complypacks can override
the workspace-level verification or opt out entirely:

```yaml
policies:
  - url: ghcr.io/myorg/policies/internal-policy:v1.0
    verification:
      key: /path/to/internal.pub
  - url: ghcr.io/thirdparty/policy:v2.0
    skip_verify: true
```

Use `--skip-verify` with `complyctl get` to bypass all verification
for a single invocation without changing the config file.

### Interactive setup

Or use interactive setup:

```bash
complyctl init
```

`init` prompts for policy URLs, IDs, and targets when no `complytime.yaml` exists.

Available policy bundles are listed in the [complytime-policies usage guide](https://github.com/complytime/complytime-policies/blob/main/docs/usage.md).

For the full configuration schema reference, see `man complyctl`
(CONFIGURATION section).

## Step 4: Fetch policies and complypacks

```bash
complyctl get
```

Downloads Gemara policies from the OCI registry into the local cache (`~/.cache/complytime/policies/`). If `complypacks:` entries are configured in `complytime.yaml`, their artifacts are also fetched into `~/.cache/complytime/complypacks/`. Incremental — only fetches new or modified content.

### Complypack cache versioning

By default, complyctl retains one complypack version per evaluator-id. When you switch versions in `complytime.yaml` (e.g., from `:v2.0.0` to `:v1.0.0`), complyctl checks the local cache first and serves the previously cached version without a network fetch. This avoids re-downloads when switching between known versions.

To retain multiple versions simultaneously, set the `COMPLYTIME_CACHE_VERSIONS` environment variable:

```bash
export COMPLYTIME_CACHE_VERSIONS=3
complyctl get
```

| Value | Behavior |
|-------|----------|
| Unset or `1` | Default. One version per evaluator-id (current behavior). |
| `N` (> 1) | Retains up to N versions per evaluator-id. Oldest versions are evicted first. |
| `0` or negative | Clamped to `1`. |
| Non-integer | Warning logged, falls back to `1`. |

When a verifier is configured in `complytime.yaml`, local cache hits are re-verified via the registry API before being accepted.

### Import policies and complypacks from an OCI layout

Use `complyctl get --from-oci-layout` to provision a disconnected system from a
local OCI image layout. This is the primary offline provisioning path: it imports
configured policies and complypacks into their normal caches and records their
state, so subsequent `generate` and `scan` commands use them normally.

The layout must contain an `oci-layout` marker and a readable `index.json`. Each
configured policy or complypack URL must be pinned to the digest of its manifest
in that layout; tags cannot select local content. The registry and repository in
the URL identify the cached entry, but complyctl selects the local artifact only
by digest and does not contact that registry.

```yaml
policies:
  - id: baseline
    url: ghcr.io/acme/policies/baseline@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
complypacks:
  - id: baseline-pack
    url: ghcr.io/acme/complypacks/baseline@sha256:fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210
```

Run the import with the path to the transferred layout:

```bash
complyctl get --from-oci-layout /path/to/oci-layout
```

Local imports do not perform offline signature verification. If effective
workspace- or entry-level verification applies to an entry, complyctl rejects
that entry before it initializes verification, registry credentials, or cache
state. To import such entries, explicitly bypass verification for this command:

```bash
complyctl get --from-oci-layout /path/to/oci-layout --skip-verify
```

`--skip-verify` applies to every entry in the invocation and prints a warning.
Permitted local imports are recorded as unverified. Confirm the imported policy
and its `VERIFIED` value with:

```bash
complyctl list
```

Entries import independently. complyctl reports each failed policy or complypack
but continues importing other entries, then exits non-zero if any entry failed.
Rerun the same command after fixing a layout or configuration problem: unchanged
digests are skipped, while failed or changed entries are imported safely.

> **Note:** You can still manually pre-seed a policy cache with `oras push
> --oci-layout` when needed. That workaround is no longer the only offline
> option, does not populate `state.json`, and does not import complypacks.

## Step 5: Verify cache

```bash
complyctl list
```

Displays cached policies and their versions.

## Step 6: Generate

```bash
complyctl generate --policy-id ampel-bp
```

Resolves the policy dependency graph, extracts assessment configurations, and dispatches to the matching provider via Generate RPC.

## Step 7: Scan

Scan all targets for a policy:

```bash
# EvaluationLog (default)
complyctl scan --policy-id ampel-bp

# Markdown report
complyctl scan --policy-id ampel-bp --format pretty

# OSCAL assessment-results
complyctl scan --policy-id ampel-bp --format oscal

# SARIF
complyctl scan --policy-id ampel-bp --format sarif

# Multiple formats in one invocation
complyctl scan --policy-id ampel-bp --format oscal,sarif

# All formats at once
complyctl scan --policy-id ampel-bp --format all
```

Or scan a single target (policy is inferred when the target has exactly one):

```bash
complyctl scan my-repo
```

`complyctl scan` automatically calls `generate` if generated artifacts are
missing, the resolved Gemara content changes, or a referenced complypack
digest changes. An OCI policy digest change alone does not trigger
regeneration when the resolved content is unchanged. Existing generation
state without a resolved-tree identifier is regenerated once on upgrade.

Output written to `./.complytime/scan/`.

### Scan selected controls

With a provider build verified to support control filtering, pass exact
Gemara catalog IDs as a comma-separated list or repeat the flag. These
examples use the `my-repo` target from Step 3; replace the `AC-*` IDs
with controls from your resolved policy:

```bash
complyctl scan my-repo --include-control AC-2,AC-3
complyctl scan my-repo --include-control AC-2 --include-control AC-3 --log-format json
complyctl scan my-repo --exclude-control AC-4,AC-5
```

Use either `--include-control` or `--exclude-control`, not both.
IDs are case-sensitive; unknown and empty IDs are errors.

For inclusion, the EvaluationLog contains only selected controls with
assessment results. For exclusion, explicitly excluded controls with
assessment requirements appear as `Not Run`, with a `Not executed` step
and an exclusion message. Excluded controls without requirements are
omitted. OSCAL reports keep the excluded control finding without inventing
an observation or assessment-log entry for it. Missing required catalog
applicability prevents report publication rather than inventing it.

Targets with no matching results do not get a new report. If no
assessment plans remain, the command exits nonzero. Omit both flags
to run the full policy again; changing the effective scope
causes generation to refresh. Invalid provider results refuse the affected
target even when they fall outside the selected controls. Unverified provider
builds are rejected before evaluation. The verified development builds are Ampel
`0.3.0-dev.g7ff0a37` and OPA `0.3.0-89-g6d934f8`.

On Linux, build those versions from their corresponding provider source
revisions:

```bash
git clone https://github.com/complytime/complytime-providers.git
cd complytime-providers
git switch --detach 7ff0a379fd8d91536dd11744a7e8505d0dcd396f
make build-ampel-provider VERSION=0.3.0-dev.g7ff0a37
git switch --detach 6d934f8c18adf80600b10a631d61ad30156b23cd
make build-opa-provider VERSION=0.3.0-89-g6d934f8
mkdir -p "${XDG_DATA_HOME:-$HOME/.local/share}/complytime/providers"
install -m 755 bin/complyctl-provider-{ampel,opa} "${XDG_DATA_HOME:-$HOME/.local/share}/complytime/providers/"
```

Use `complyctl providers` to check the reported versions. The exact
source revisions matter: the version string alone does not establish
that a different build supports filtering.

Future provider releases can replace the build-specific allowlist only
after a provider capability contract and real-engine tests establish
safe scoped generation. A version range alone does not prove that
behavior; until then, other builds remain rejected.

### Understanding Scan Output

Each scan report includes **evidence** collected by the provider to
support its findings. When the provider supplies source provenance,
evidence entries include a `source:` block identifying where the
data was collected from:

```yaml
evidence:
- id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
  type: IntotoAttestation
  collected-at: "2026-10-20T09:58:24Z"
  payload: ""
  source:
    reference-id: ampel_github-com--complytime--complytime-demos_main_github--branch-rules
    coordinate: .complytime/ampel/results/...ampel.intoto.json
    digest: sha256:1db6fe3e86de5172...
    remarks: "Collected on host \"scan-host\" (machine-id: a1b2c3d4...)"
```

In the Markdown report (`--format pretty`), evidence source appears
as a compact line:

```
source: ampel_github-com--complytime--complytime-demos_main_github--branch-rules @ .complytime/ampel/results/...ampel.intoto.json
```

Evidence source provenance requires provider support. When a
provider does not populate the `source` field, it is omitted from
the output. See [Evidence Source Provenance](EVIDENCE.md) for the
full field reference and a walkthrough of how to trace findings back
to their origin.

> **Exit codes:** `scan` exits 0 on completion regardless of whether controls
> passed or failed — policy findings are data, not errors. The command exits
> non-zero only for operational errors (provider failures, bad configuration,
> or zero requirements assessed). To gate a pipeline on compliance results,
> parse the `--format` output (SARIF, OSCAL) with your policy engine.

## Authentication

**OCI registry:** complyctl uses Docker credential helpers via `oras-credentials-go`. No custom configuration needed — if `docker login` works, `complyctl get` works.

Supported sources:
- `~/.docker/config.json` (credHelpers, credsStore, inline auths)
- Credential helpers: `docker-credential-desktop`, `docker-credential-gcloud`, `docker-credential-ecr-login`, etc.

**GitHub / GitLab API (ampel provider):** Set the appropriate token before scanning:

```bash
export GITHUB_TOKEN=ghp_your_token_here   # GitHub
export GITLAB_TOKEN=glpat-your_token_here  # GitLab
```

Per-repository tokens can also be configured via the `access_token` target variable. See the [ampel provider configuration](https://github.com/complytime/complytime-providers/blob/main/cmd/ampel-provider/docs/configuration.md) for details.
