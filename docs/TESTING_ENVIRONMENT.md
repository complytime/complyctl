# Dev Testing Environment

complyctl includes a Fedora-based devcontainer that provides a
one-command path to interactive CLI testing during PR reviews.
The environment comes pre-built with all binaries, a mock OCI
registry loaded with test content, and a ready-to-use workspace
so reviewers can immediately exercise `complyctl` commands
against realistic policy data.

## Prerequisites

You need one of the following tools installed to open the
devcontainer. If none are installed, pick the one that fits
your workflow:

- **GitHub Codespaces** -- no local setup required; works
  directly from a PR on GitHub. Best for quick PR review
  testing.
- **DevPod** -- open-source, runs locally or on remote
  providers. Install from
  [devpod.sh/docs/getting-started/install](https://devpod.sh/docs/getting-started/install).
  Requires a container runtime (`podman` or `docker`).
- **VS Code** with the
  [Dev Containers](https://marketplace.visualstudio.com/items?itemName=ms-vscode-remote.remote-containers)
  extension. Requires a container runtime (`podman` or
  `docker`).

The devcontainer builds a Fedora image and runs a post-create
script that sets up all binaries and test content. This takes
2-5 minutes on first launch. The `~/test-workspace/` directory
and mock OCI registry are only available **inside** the running
devcontainer, not on your host machine.

## GitHub Codespaces

1. Navigate to the PR you want to test on GitHub.
2. Click **Code** > **Codespaces** > **Create codespace on
   \<branch\>**.
3. Codespaces auto-detects `.devcontainer/devcontainer.json`
   and builds the environment.

**GITHUB_TOKEN**: Set via **Settings > Codespaces > Secrets**
in your GitHub user settings, or configure it at the repository
level under **Settings > Secrets and variables > Codespaces**.

**Note**: Codespace suspend/resume kills background processes.
The mock OCI registry will need to be restarted manually after
resuming -- see the Troubleshooting section below.

## DevPod

### First-time setup

Configure the provider to auto-stop containers after 30
minutes of inactivity. This only needs to be done once and
applies to all workspaces:

```bash
# For podman (default on Fedora/RHEL)
devpod provider set-options podman \
  -o INACTIVITY_TIMEOUT=30m

# For docker
devpod provider set-options docker \
  -o INACTIVITY_TIMEOUT=30m
```

To change the timeout later, re-run with a different value
(e.g., `1h`, `10m`).

### CLI

Create the workspace and connect:

```bash
# From a remote repository (e.g., testing a PR)
devpod up github.com/complytime/complyctl --ide none \
  && devpod ssh complyctl

# From a local branch (e.g., testing your own changes)
devpod up . --ide none && devpod ssh complyctl
```

### Testing a different branch or PR

If you already have a workspace and check out a different
branch (e.g., a contributor's PR), the source code inside
the container updates automatically because DevPod
bind-mounts your local directory.

The environment **auto-rebuilds** `complyctl` when it
detects the source has changed (different commit). Start
the workspace and connect -- the rebuild happens on login:

```bash
git checkout pr-branch
devpod up . --ide none && devpod ssh complyctl
```

To skip the auto-rebuild (e.g., for a docs-only change):

```bash
COMPLYCTL_SKIP_REBUILD=1 devpod ssh complyctl
```

To fully recreate the workspace from scratch:

```bash
devpod up . --ide none --recreate && devpod ssh complyctl
```

### Resuming a stopped container

If the container was stopped (by inactivity timeout or
`devpod stop`), use `devpod up` to restart it. Do **not**
use `devpod ssh` directly on a stopped workspace -- it may
fail to reconnect:

```bash
devpod up . --ide none && devpod ssh complyctl
```

When done, exit the SSH session (`exit`). The container
stops automatically after the inactivity timeout, or stop
it immediately:

```bash
devpod stop complyctl
```

### Desktop

Open DevPod Desktop and add a new workspace from the GitHub
URL `https://github.com/complytime/complyctl`.

**GITHUB_TOKEN**: Export the token before starting DevPod:

```bash
export GITHUB_TOKEN=<your-token>
devpod up github.com/complytime/complyctl --ide none
```

Alternatively, configure the environment variable through
DevPod's environment configuration settings.

## VS Code Dev Containers

1. Clone the repository locally.
2. Open the repository folder in VS Code.
3. When prompted, click **Reopen in Container**.

You can also open the Command Palette (`Ctrl+Shift+P` /
`Cmd+Shift+P`) and select **Dev Containers: Reopen in
Container**.

**GITHUB_TOKEN**: Either export the token before starting
VS Code:

```bash
export GITHUB_TOKEN=<your-token>
code /path/to/complyctl
```

Or set it in the integrated terminal after the container opens:

```bash
export GITHUB_TOKEN=<your-token>
```

## What the Environment Provides

### Binaries

| Binary                        | Location                               |
|-------------------------------|----------------------------------------|
| `complyctl`                   | `./bin/`                               |
| `mock-oci-registry`           | `./bin/`                               |
| `snappy`                      | `$GOPATH/bin`                          |
| `ampel`                       | `$GOPATH/bin`                          |
| `conftest`                    | `$GOPATH/bin`                          |
| `complyctl-provider-ampel`    | `~/.local/share/complytime/providers/` |
| `complyctl-provider-openscap` | `~/.local/share/complytime/providers/` |
| `complyctl-provider-opa`      | `~/.local/share/complytime/providers/` |

### Test Content

- A mock OCI registry running on `localhost:8765`, loaded with
  Gemara test catalogs and policies.
- A test workspace at `~/test-workspace/` with
  `.complytime/complytime.yaml` pre-configured to point at
  the mock registry.

### System Packages

- `openscap-scanner`
- `scap-security-guide`

**Note**: OpenSCAP has limited functionality in containers.
See [Troubleshooting > OpenSCAP limitations](#openscap-limitations)
for details and the recommended testing path.

## Command Reference

These are the primary commands for testing `complyctl` inside
the devcontainer:

### Ampel Provider (branch protection)

```bash
cd ~/test-workspace

# Fetch policies from the mock registry
complyctl get
# Expected: "Synchronization completed."

# Generate a policy bundle for the ampel provider
complyctl generate --policy-id test-ampel-bp
# Expected: "Generation completed."

# Run a scan (requires GITHUB_TOKEN)
GITHUB_TOKEN=<your-token> complyctl scan \
  --policy-id test-ampel-bp
# Expected: Scan results with requirement status
```

### OPA Provider (container security)

```bash
cd ~/test-workspace

# Fetch policies and complypacks from the mock registry
complyctl get
# Expected: "Synchronization completed."

# Generate for the OPA provider
complyctl generate --policy-id test-opa-k8s
# Expected: "Generation completed."

# Run a scan against the test deployment
complyctl scan --policy-id test-opa-k8s
# Expected: Scan results for container security requirements
```

Note: The OPA provider requires the `complyctl-provider-opa`
binary in `~/.local/share/complytime/providers/` (installed by the
post-create script from `complytime-providers`).

For OPA complypacks, `complytime-mapping.json` entries use the
Gemara assessment plan `id` in `requirement_id`. This is the ID
sent to providers during generation. It is different from the
assessment plan's `requirement-id`, which complyctl resolves later
when writing scan results.

## Private Bundles

The devcontainer can serve private Gemara policies through
the mock OCI registry without pushing them to an external
registry or committing them to the repository. Mounted
policies are served alongside the built-in test content,
so the standard `complyctl get` -> `generate` -> `scan`
workflow works for all policies.

### Setup

Place raw Gemara YAML files in a directory and mount it
into the devcontainer at `/bundles/` (or set
`COMPLYCTL_BUNDLES_DIR` to a custom path):

```text
/bundles/
└── my-private-policy/
    ├── catalog.yaml
    └── policy.yaml
```

Each subdirectory under `/bundles/` containing both
`catalog.yaml` and `policy.yaml` is automatically
discovered and served by the mock registry during
container setup.

### Mounting bundles with DevPod

Use the `--workspace-env` flag to set the bundles path, and
configure a volume mount in `devcontainer.json`:

```bash
devpod up github.com/complytime/complyctl \
    --ide none \
    --dotfiles none
```

Or add a `mounts` entry to `.devcontainer/devcontainer.json`:

```json
"mounts": [
    "source=/path/to/local/bundles,target=/bundles,type=bind,readonly"
]
```

### Using bundles

After the devcontainer starts, mounted policies are served
by the mock registry. Use the standard workflow:

```bash
cd ~/test-workspace

# Fetch policies from the mock registry (including mounted ones)
complyctl get

# Generate and scan as usual
complyctl generate --policy-id my-private-policy
complyctl scan --policy-id my-private-policy
```

### How it works

The mock OCI registry's `seedFromDirectory()` reads Gemara
catalog and policy YAML files from the mounted bundles
directory and serves them as OCI artifacts, exactly like
the embedded test content. The post-create script registers
mounted bundles inside the `policies:` list in
`~/test-workspace/.complytime/complytime.yaml` (pointing at the mock
registry `http://localhost:8765/policies/{name}`) via the helper
`.devcontainer/scripts/register-bundle-policy.sh`, so `complyctl
get` populates the cache through normal code paths. Registration
is anchored to `policies:` regardless of section order
(`policies:` -> `complypacks:` -> `targets:`, `complypacks:` before
`policies:`, or `policies:` as the final block) and follows the
shipped LF line endings with column-0 top-level keys and two-space
list items convention. On success, the helper prints exactly one of
`inserted`, `present`, or `misfiled` on stdout; warnings and errors
go to stderr and error paths print no token. An offline regression
covers this via `make test-post-create-registration` (runs
`tests/post_create_registration_test.sh` with no
Docker/registry/network).

### Adding bundles to a running devcontainer

If you want to add new policy bundles after the devcontainer is already
running, you can add them to the `/bundles/` directory and re-run the
`post-create.sh` script to register them.

**Steps:**

1. **Create bundle directory:**
```bash
mkdir -p /bundles/my-new-policy
```
2. **Add required Gemara files:**
```bash
# Create /bundles/my-new-policy/catalog.yaml
# Create /bundles/my-new-policy/policy.yaml
```

3. **Re-run the post-create script:**
```bash
bash .devcontainer/scripts/post-create.sh
```

#### What happens automatically

The `post-create.sh` script detects new bundles in `/bundles/` and automatically:

- Adds them to `~/test-workspace/.complytime/complytime.yaml`
- Restarts the mock OCI registry to re-seed
- Makes them available via `complyctl get`

No manual `pkill` command is needed.

**Note:** On subsequent runs without new bundles, the registry remains running and
existing registrations are preserved. The script only restarts the registry when
it detects new bundles.

## Troubleshooting

### Mock registry not running

If `complyctl get` fails to connect, the mock registry may not
be running. Start it manually and verify:

```bash
./bin/mock-oci-registry &
curl -sf http://localhost:8765/v2/
```

A successful response confirms the registry is available.

### GITHUB_TOKEN not set

`complyctl scan` will fail if `GITHUB_TOKEN` is not set.
Export it in your shell:

```bash
export GITHUB_TOKEN=<your-token>
```

### OpenSCAP limitations

OpenSCAP system scans are limited inside containers due to
missing host-level access. Use the Ampel provider with the mock
registry for CLI testing. Full OpenSCAP testing is available via
[complytime-demos](https://github.com/complytime/complytime-demos).

### File ownership changed after using DevPod (podman)

When using DevPod with podman rootless, the container's user
namespace remaps your host UID to a different UID inside the
container. This can change file ownership on the host after
the workspace stops, causing git to refuse operations:

```text
fatal: detected dubious ownership in repository at '/path/to/complyctl'
```

Fix by restoring ownership with `podman unshare`:

```bash
podman unshare chown -R 0:0 /path/to/complyctl
```

This is inherent to podman rootless user namespace mapping
and does not affect files inside the running devcontainer.

### After Codespace resume

Background processes are killed when a Codespace is suspended.
After resuming, restart the mock registry manually:

```bash
./bin/mock-oci-registry &
```

### Bundle policy misfiled under complypacks

If the post-create step warns that a bundle is already present under
`complypacks:` (the warning names the misfiled line number and enclosing
block — `line N under '<block>:'`), an earlier run
inserted the bundle under `complypacks:` instead of `policies:`.
On success, the helper reports `misfiled` on stdout and prints the warning
to stderr; error paths print no token. It does not duplicate the entry as
a policy and does not automatically move it (warning-only baseline).

Fix by deleting the two-line item under `complypacks:` in
`~/test-workspace/.complytime/complytime.yaml`:

```yaml
  - url: http://localhost:8765/policies/<name>
    id: <name>
```

Then re-run the registration:

```bash
bash .devcontainer/scripts/post-create.sh
```

The bundle is then inserted inside `policies:` regardless of section
order. The helper assumes LF line endings and the shipped
column-0 top-level keys with two-space list items convention and
uses exact-line `grep -qxF` detection to avoid substring collisions
(for example, `foo` vs `foo-bar`).

## Container-Based Acceptance Tests

The acceptance test suite validates real OCI registry interop using
a three-container compose stack. Unlike the devcontainer environment,
acceptance tests are automated and run in CI on every PR.

### Prerequisites

You need `podman-compose` or `docker compose` (v2) and a container
runtime (`podman` or `docker`).

### Running

```bash
# Build binaries and run the full acceptance suite
make test-acceptance

# Specify a different compose command (default: podman-compose)
make test-acceptance COMPOSE="docker compose"

# Tear down containers and volumes after a failed run
make test-acceptance-clean
```

### Architecture

The compose stack (`tests/acceptance/compose.yaml`) runs three
services under the `lifecycle` profile:

- **zot** -- a real OCI-compliant registry (Project Zot) listening
  on port 5000 inside the compose network.
- **seed** -- a short-lived container that uses the `oras` CLI to
  push Gemara test policies into zot, then exits. The seed service
  must complete successfully before the SUT starts.
- **sut** (system under test) -- runs the acceptance test binary
  (`go test -tags=acceptance ./tests/acceptance/...`) against the
  live registry. The compose stack exits with the SUT's exit code.

### Verification Profile

The verification profile extends the shared zot registry with
Sigstore infrastructure for testing artifact signature verification.
The compose stack (`tests/acceptance/compose.yaml`, `--profile
verification`) runs these additional services:

- **dex-idp** -- OIDC identity provider for keyless signing
- **fulcio** -- certificate authority that issues signing
  certificates from OIDC tokens (runs `--ca=fileca` against the
  runtime-generated test PKI (pki-material volume))
- **ctfe** -- RFC6962 Certificate Transparency log so keyless
  signatures carry a real SCT the verifier requires; reuses the
  mysql+trillian backend and shares Fulcio's committed root
- **createtree-init** -- one-shot init that provisions the
  Trillian tree and renders the CTFE config before `ctfe` starts
- **rekor-server** -- transparency log recording signing events
- **mysql** / **trillian-log-server** / **trillian-log-signer**
  -- storage backend Rekor and the CT log require (neither has
  an in-memory storage path)
- **sign-seed** -- init container that pushes and signs OCI
  artifacts in zot using cosign (keyed and keyless), generates
  `trusted_root.json` at runtime, then exits
- **verify-sut** -- test binary exercising the verification
  scenarios (keyed happy path, wrong key, keyless happy path,
  keyless wrong identity, configuration behavior) against the
  signed artifacts

Test PKI is generated at runtime by the `generate-pki` service
into the `pki-material` Docker volume;
`sign-seed` builds the `trusted_root.json` trust anchor at runtime
from the generated keys plus the live Rekor key. This PKI is
test-only with zero security value.

```bash
# Run verification acceptance tests
make test-acceptance-verify

# Specify a different compose command
make test-acceptance-verify COMPOSE="docker compose"

# Run all acceptance tests (lifecycle first, then verification)
make test-acceptance-all

# Tear down verification containers and volumes
make test-acceptance-verify-clean
```

Prerequisites are the same as the lifecycle profile: `podman-compose`
or `docker compose` (v2) and a container runtime.

### CI

The `acceptance_test.yml` workflow runs `make test-acceptance` on
every push and PR using `docker compose`.

The `acceptance_verify_test.yml` workflow runs
`make test-acceptance-verify` on every push and PR using
`docker compose` with a 20-minute timeout to accommodate the
Sigstore provisioning critical path (MySQL health check,
Trillian/CTFE tree creation, Fulcio/Rekor readiness, artifact
signing, and the 3-minute verification test). The job typically
completes in well under this budget; the margin absorbs cold
runners with no build-layer cache. Superseded runs on the same
ref are cancelled automatically.

## Cross-Repository Evidence Tests

The canonical harness in `tests/cross-repo/` checks the real Ampel/OPA
Get → Generate → Scan pipeline. It selects Ampel's JSON EvaluationLog
from that scan's reported path and verifies the expected repository,
target, and `block-force-push` assessment. It follows the returned
Ampel/Snappy evidence mappings, not filenames or nearby metadata.
Provider evidence IDs use `ampel_` and `snappy_` prefixes to identify
roles; each matching assessment must contain both roles. Log metadata
identifies the resolved policy repository, not its workspace alias.
Control and requirement references identify the owning catalog, while plans
identify their declaring Policy. The checker requires the source fixture's
catalog/control IDs and exactly one catalog mapping reference, independently
of repository identity. Live verification must confirm these producer
contracts and distinct per-instance evidence mapping-reference IDs.

Run deterministic regressions before configuring live providers:

```bash
make test-cross-repo-evidence
```

Prerequisites are Bash, jq, GNU core utilities (`realpath`, `sha256sum`,
`mktemp`, and standard file utilities), and Make. No GitHub token,
provider executables, or network access is required. The aggregate target
runs the evidence-only `test-cross-repo-evidence-mappings` dependency,
host/export fixtures, and generation-index fixtures. The host/export
suite uses GNU `timeout` to bound its injected-failure subprocess; `cmp`
checks exported bytes.
Fixtures cover
legacy and retained layouts, equal-content instances, historical
overwrites/removals, and parent-shell assertion counters. These fixtures
test the checker, not actual provider retention.
The unreadable-file fixture reports an explicit skip (not a pass) if
the current user can read mode-000 files, as root commonly can.

Helpers in `tests/cross-repo/evidence_helpers.sh` return nonzero and
write `evidence:` diagnostics on stderr for missing/ambiguous logs,
wrong policy or target, malformed/missing sources, missing/unreadable
files, workspace escapes, unsupported or mismatched SHA-256 digests,
missing/duplicate references, invalid file URLs, locator disagreement,
and missing Ampel requirement content. Coordinates resolve from the
workspace; absolute legacy paths must remain inside it. Local file URLs
must identify the same canonical file, including percent-escaped spaces,
percent signs, and Unicode. Helpers do not try alternative files.

For the normal live invocation, build the providers and install `snappy`,
`ampel`, `conftest`, jq, curl, and the core utilities. Supply a
`GITHUB_TOKEN` with read access to the repository's branch protection:

```bash
make test-cross-repo PROVIDERS_BIN_DIR=/path/to/complytime-providers/bin
```

This Make target builds this checkout's host binaries and keeps the
existing 120-second timeout. Get, generation-index checks, bad-policy
rejection, and both OPA failing/passing fixtures still run.

To test an unchanged released host with this checkout's assertions,
prebuild **both** `complyctl` and `mock-oci-registry` in the selected host
checkout. Set `COMPLYCTL_BIN_DIR` to their absolute directory and invoke
the script directly (not the building Make target):

```bash
COMPLYCTL_BIN_DIR="/absolute/path/to/released host/bin" \
PROVIDERS_BIN_DIR="/absolute/path/to/complytime-providers/bin" \
timeout 120 bash ./tests/cross-repo/cross_repo_integration_test.sh
```

Without the override, both host binaries come from the harness checkout's
`bin/`. Explicit empty, relative, missing, or incomplete selections fail
without building or falling back. Assertions and `testdata/` always come
from the harness checkout, even with external hosts and paths containing
spaces. The script gives the token only to complyctl subprocesses.

Set `SCAN_OUTPUT_DIR` to export the actual JSON and YAML EvaluationLogs.
Validate both serializations with the existing Gemara CUE schema:

```bash
make test-schema-validation SCAN_OUTPUT_DIR=/path/to/exported-logs
make test-schema-validation-regression
```

These commands require CUE (`v0.17.1` in CI); the regression target also
requires jq. Schema access requires the CUE registry or a populated local
cache. The configured Gemara module, `#EvaluationLog` definition, and
completeness check are unchanged. JSON-only logs are validated directly;
invalid logs fail with exit 1 and absent logs with exit 2. No additional
YAML parser or credentialed scan is involved.

Before claiming live retention acceptance, perform two real evaluations
with the retained provider build in one workspace. Copy each invocation's
reported JSON log immediately into separate snapshot files, because report
filenames can collide within one second. Source `evidence_helpers.sh` and
call `validate_evidence_history` with the workspace, both snapshots,
resolved policy repository, target ID, and requirement ID. It revalidates
both logs' files and recorded digests, and rejects collapsed instance IDs,
references, or coordinates even when bytes match. Record exact host and
provider revisions and actual results separately from offline fixtures.

## See Also

- [Quick Start](./QUICK_START.md)
- [E2E Testing](../tests/e2e/README.md)
- [Cross-Repo Integration Tests](../tests/cross-repo/)
- [complytime-demos](https://github.com/complytime/complytime-demos)
  -- full OpenSCAP testing in a Fedora VM
