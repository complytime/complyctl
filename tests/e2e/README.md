# E2E Testing

## Automated

```bash
make test-e2e
```

Builds `complyctl` + `complyctl-provider-test`, then runs the E2E suite.
Tests use in-process mock OCI registries or local OCI layouts; no external
services are required.

Build tag: `e2e`. The cleanup and scan release-coverage files additionally
require Linux or macOS.

| Test | Validates |
| :--- | :--- |
| `FullWorkflow` | get → list → generate → scan (oscal, pretty, sarif) |
| `PolicyCache` | OCI layout structure, state.json tracking |
| `MultiplePolicies` | Multi-policy fetch + list |
| `ScanDefaultFormat` | No --format = EvaluationLog only |
| `ScanTargetArg` | Positional target argument with policy inference |
| `InvalidFormat` | `--format pdf` rejected |
| `MissingPolicy` | Uncached policy fails with clear message |
| `MockRegistryOCICompliance` | v2 endpoint, catalog, tags, manifests, 404s |
| `MockPluginDescribe` | Provider discovery + Describe + Generate RPC |
| `NestedPolicyID` | Slashed policy IDs (`policies/nist-800-53-r5`) handled correctly |
| `Help` | CLI help output structure |
| `Version` | Version command output |
| `ListFilterByPolicyID` | `--policy-id` filter on list |
| `GetSkipVerify` | `--skip-verify` flag accepted, no verification warnings |
| `ListVerifiedColumn` | VERIFIED column present in list output |
| `DuplicateComplypackEvaluatorID` | Two complypacks with same evaluator-id → non-zero exit with actionable error |
| `CleanReleaseEligibleGroup` | Read-only preview, exact JSON envelope/counts, evidence → report → manifest removal order |
| `CleanReleaseZeroEvaluationLifecycle` | Published empty logs/Markdown expire; unbound reports without establishable age remain protected |
| `CleanReleaseMissingReportRecovery` | Missing bound report globally refuses cleanup; exact stale-manifest recovery |
| `CleanReleaseActivityRecovery` | Unresolved activity refuses cleanup; exact activity-record recovery |
| `CleanReleaseSARIFRefusal` | SARIF provenance uncertainty refuses preview/execution without deletion |
| `CleanReleaseFilesystemContract` | Unsupported storage asserts refusal; supported storage asserts actual cleanup, never skips |
| `ScanReleaseDefinitionBindings` | Binary JSON/YAML definition references identify actual catalog and declaring Policy |
| `ScanReleaseDefinitionRefusal` | Missing/ambiguous owners fail without publishing affected reports or manifests |
| `ScanReleaseValidTargetSurvivesRefusal` | Valid target publishes despite another target's binding refusal, in either target order |
| `ScanReleaseDuplicateTargetNames` | JSON/YAML reports preserve distinct IDs/filenames for shared names; selection uses ID, not name |

### Cleanup release fixtures

Cleanup release tests invoke the built binary against isolated temporary
workspaces. They check artifact paths and bytes before and after preview.
Execution checks the reported removal order and resulting filesystem;
lower-level tests independently verify removal sequencing.

Successful deletion tests require cleanup-supported temporary storage and
fail rather than skip when it is unavailable. On Linux, set `TMPDIR` to a
writable tmpfs or local ext4/XFS/Btrfs directory before running the suite.
On macOS, use local APFS storage. There is no automatic tmpfs fallback:
select supported `TMPDIR` storage before starting the suite.
Do not point fixtures at a real workspace. Unlike older presentation tests,
the new deletion tests fail rather than skip unsupported success fixtures.
This suite does not certify the separate native filesystem matrix.

The standalone test provider accepts the opt-in target variable
`e2e_unknown_plan: "true"` to replace the first generated plan ID when the
request contains exactly one target and at least one generated plan.
Definition-refusal tests use this fixture to exercise mixed-target outcomes.
Default provider responses are unchanged; no production provider implements
this variable.

## Mock Registry

The in-process mock registry (`helpers_test.go`) implements OCI Distribution Spec v2 endpoints with these seeded policies:

**Policies:**

| Repository | Layers | Tags |
| :--- | :--- | :--- |
| `nist-800-53-r5` | catalog + policy | v1.0.0, latest |
| `policies/nist-800-53-r5` | catalog + policy | v1.0.0, latest |
| `cis-benchmark` | catalog | v2.0.0, latest |

The policy layer uses evaluator ID `test`, which routes to the `complyctl-provider-test` binary.

**Complypacks:**

| Repository | Evaluator ID | Tags |
| :--- | :--- | :--- |
| `complypacks/opa-a` | `opa` | v1.0.0, latest |
| `complypacks/opa-b` | `opa` | v1.0.0, latest |

Both complypack repositories use evaluator ID `opa` (intentional duplicate for `DuplicateComplypackEvaluatorID` testing). Complypack artifacts include a config blob with `evaluator-id` and `version`, a content blob (tar.gz), and the `application/vnd.complypack.artifact.v1` artifact type.

## Manual Walkthrough

### Prerequisites

```bash
make build build-test-provider
```

### Step 1: Start mock OCI registry

```bash
make mock-registry
```

### Step 2: Install test provider

```bash
mkdir -p ~/.local/share/complytime/providers
cp bin/complyctl-provider-test ~/.local/share/complytime/providers/
```

The test provider responds to all RPCs (Describe, Generate, Scan) with predefined pass results. Evaluator ID: `test`.

### Step 3: Create workspace config

```bash
cat > complytime.yaml << 'EOF'
policies:
  - url: http://localhost:8765/nist-800-53-r5
    id: nist-800-53-r5
variables:
  workspace: /tmp/manual-test
targets:
  - id: local
    policies:
      - nist-800-53-r5
    variables:
      env: manual-test
EOF
```

### Step 4: Fetch policies

```bash
bin/complyctl get
```

**Verify:**

```bash
ls ~/.cache/complytime/policies/nist-800-53-r5/
cat ~/.local/share/complytime/state.json | jq .
```

Expected: `oci-layout` file exists, state.json contains policy digest and version.

### Step 5: List cached policies

```bash
bin/complyctl list
```

Expected: `nist-800-53-r5` appears with cached version.

### Step 6: Generate

```bash
bin/complyctl generate --policy-id nist-800-53-r5
```

Expected: `Generation completed.` output. Provider receives Generate RPC with assessment configurations extracted from the policy layer.

### Step 7: Scan — EvaluationLog only (default)

```bash
bin/complyctl scan --policy-id nist-800-53-r5
```

**Verify:**

```bash
ls .complytime/scan/
cat .complytime/scan/evaluation-log-*.yaml
```

Expected: Single `evaluation-log-*.yaml` file. No OSCAL, SARIF, or Markdown files.

### Step 8: Scan — OSCAL format

```bash
rm -rf .complytime/scan
bin/complyctl scan --policy-id nist-800-53-r5 --format oscal
```

**Verify:**

```bash
cat assessment-results-*.json | jq '.["assessment-results"].metadata'
```

Expected: `oscal-version: "1.1.3"`, results array with findings.

### Step 9: Scan — Markdown format

```bash
rm -rf .complytime/scan
bin/complyctl scan --policy-id nist-800-53-r5 --format pretty
```

**Verify:**

```bash
cat report-*.md
```

Expected: Markdown with `# Compliance Scan Report` header, target sections, step results.

### Step 10: Scan — SARIF format

```bash
rm -rf .complytime/scan
bin/complyctl scan --policy-id nist-800-53-r5 --format sarif
```

**Verify:**

```bash
cat scan-*.json | jq '.version'
```

Expected: SARIF version `"2.1.0"`.

### Step 11: Negative tests

```bash
# Invalid format
bin/complyctl scan --policy-id nist-800-53-r5 --format pdf
# Expected: error containing "invalid format"

# Missing policy (without running get)
rm -rf ~/.cache/complytime/policies
bin/complyctl scan --policy-id nonexistent
# Expected: error containing "not in cache"
```

### Cleanup

```bash
rm -rf .complytime/scan complytime.yaml
rm -rf ~/.cache/complytime/policies ~/.local/share/complytime/state.json
rm ~/.local/share/complytime/providers/complyctl-provider-test
```

## Adding New Tests

1. Add a `TestE2E_*` function in a feature-specific `*_test.go` file,
   reusing `helpers_test.go` and the relevant feature helpers.
2. Use `startMockRegistry(t)` for an isolated in-process registry, or a
   temporary local OCI layout for offline imports.
3. Use `installTestPlugin(t, homeDir)` to deploy the test provider.
4. Use `runComplytime` for existing success-only scenarios. Release tests
   use bounded `runReleaseBinary` for scan output or `runCleanup` for
   stdout-only JSON contracts. The latter also checks destructive-test
   path confinement; neither helper replaces the other's assertions.
5. To seed complypack artifacts, use the `addComplypackArtifact` closure inside `startMockRegistry`. See `DuplicateComplypackEvaluatorID` for an example.
6. Run: `make test-e2e`
