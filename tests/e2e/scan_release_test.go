// SPDX-License-Identifier: Apache-2.0

//go:build e2e && (linux || darwin)

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2"
	ocistore "oras.land/oras-go/v2/content/oci"
)

const (
	releaseSelector = "release-selector"
	releaseCatalog  = `metadata:
  id: owning-catalog
  type: ControlCatalog
title: Release catalog
controls:
  - id: AC-1
    assessment-requirements:
      - id: AC-1-req
  - id: AC-2
    assessment-requirements:
      - id: AC-2-req
`
)

type releaseEntry struct {
	ReferenceID string `json:"reference-id"`
	EntryID     string `json:"entry-id"`
}

type releaseLog struct {
	Metadata struct {
		References []struct {
			ID string `json:"id"`
		} `json:"mapping-references"`
	} `json:"metadata"`
	Target struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"target"`
	Evaluations []struct {
		Control     releaseEntry `json:"control"`
		Assessments []struct {
			Requirement releaseEntry `json:"requirement"`
			Plan        releaseEntry `json:"plan"`
		} `json:"assessment-logs"`
	} `json:"evaluations"`
}

func runReleaseBinary(t *testing.T, workspace string, env []string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), binaryTimeout)
	defer cancel()
	binary := locateBinary(t)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir, cmd.Env = workspace, env
	output, err := cmd.CombinedOutput()
	require.NoError(t, ctx.Err(), "binary timed out: %s", output)
	if err != nil {
		var exit *exec.ExitError
		require.ErrorAs(t, err, &exit, string(output))
		assert.Equal(t, 1, exit.ExitCode())
	}
	return string(output), err
}

func releaseScanWorkspace(t *testing.T, catalog, targets string) (string, []string) {
	t.Helper()
	home, workspace := t.TempDir(), t.TempDir()
	installTestPlugin(t, home)
	layout := t.TempDir()
	store, err := ocistore.New(layout)
	require.NoError(t, err)
	policy := strings.NewReplacer("test-policy-definition", "declaring-policy",
		"nist-800-53-r5", "owning-catalog").Replace(string(testPolicyYAML))
	layers := []ocispec.Descriptor{
		pushOCIContent(t, t.Context(), store,
			"application/vnd.gemara.catalog.v1+yaml", []byte(catalog)),
		pushOCIContent(t, t.Context(), store,
			"application/vnd.gemara.policy.v1+yaml", []byte(policy)),
	}
	manifest, err := oras.PackManifest(t.Context(), store, oras.PackManifestVersion1_1,
		"application/vnd.complytime.policy.v1", oras.PackManifestOptions{Layers: layers})
	require.NoError(t, err)
	config := fmt.Sprintf(`policies:
  - url: registry.invalid/policies/release@%s
    id: %s
variables:
  workspace: %s
targets:
%s`, manifest.Digest, releaseSelector, workspace, targets)
	require.NoError(t, os.MkdirAll(filepath.Join(workspace, ".complytime"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(workspace, ".complytime", "complytime.yaml"),
		[]byte(config), 0o600))
	env := buildEnv(home)
	out, err := runReleaseBinary(t, workspace, env, "get", "--from-oci-layout", layout)
	require.NoError(t, err, out)
	return workspace, env
}

func releaseTarget(id, name string, unknownPlan bool) string {
	return fmt.Sprintf(`  - id: %s
    name: %s
    policies: [%s]
    variables:
      e2e_unknown_plan: "%t"
`, id, name, releaseSelector, unknownPlan)
}

func readReleaseLogs(t *testing.T, workspace, format string) map[string]releaseLog {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan",
		"evaluation-log-*."+format))
	require.NoError(t, err)
	logs := make(map[string]releaseLog, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		if format == "yaml" {
			data, err = yaml.YAMLToJSON(data)
			require.NoError(t, err)
		}
		var log releaseLog
		require.NoError(t, json.Unmarshal(data, &log), string(data))
		require.NotEmpty(t, log.Target.ID, string(data))
		require.NotContains(t, logs, log.Target.ID, "duplicate report for one target")
		assert.Contains(t, filepath.Base(path), "-"+log.Target.ID+"-")
		logs[log.Target.ID] = log
	}
	return logs
}

func assertReleaseBindings(t *testing.T, log releaseLog) {
	t.Helper()
	require.Len(t, log.Evaluations, 2)
	var references []string
	for _, reference := range log.Metadata.References {
		references = append(references, reference.ID)
	}
	for _, owner := range []string{"owning-catalog", "declaring-policy"} {
		assert.Equal(t, 1, countString(references, owner), "each owner has one metadata mapping")
	}
	controls := make(map[string]bool)
	for _, control := range log.Evaluations {
		controls[control.Control.EntryID] = true
		assert.Equal(t, "owning-catalog", control.Control.ReferenceID)
		require.Len(t, control.Assessments, 1)
		assessment := control.Assessments[0]
		assert.Equal(t, releaseEntry{ReferenceID: "owning-catalog",
			EntryID: control.Control.EntryID + "-req"}, assessment.Requirement)
		assert.Equal(t, releaseEntry{ReferenceID: "declaring-policy",
			EntryID: control.Control.EntryID + "-impl"}, assessment.Plan)
	}
	assert.Equal(t, map[string]bool{"AC-1": true, "AC-2": true}, controls)
}

func countString(values []string, want string) int {
	count := 0
	for _, value := range values {
		if value == want {
			count++
		}
	}
	return count
}

func TestE2E_ScanReleaseDefinitionBindings(t *testing.T) {
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			workspace, env := releaseScanWorkspace(t, releaseCatalog,
				releaseTarget("healthy", "Healthy system", false))
			out, err := runReleaseBinary(t, workspace, env, "scan",
				"--policy-id", releaseSelector, "--log-format", format)
			require.NoError(t, err, out)
			logs := readReleaseLogs(t, workspace, format)
			require.Len(t, logs, 1)
			assertReleaseBindings(t, logs["healthy"])
		})
	}
}

func TestE2E_ScanReleaseDefinitionRefusal(t *testing.T) {
	for _, fixture := range []struct {
		name       string
		catalog    string
		diagnostic string
	}{
		{"missing-owner", strings.Replace(releaseCatalog, "  id: owning-catalog\n", "", 1),
			"no authored metadata.id"},
		{"ambiguous-owner", strings.Replace(releaseCatalog, "owning-catalog", "declaring-policy", 1),
			"ambiguous document owners"},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			workspace, env := releaseScanWorkspace(t, fixture.catalog,
				releaseTarget("refused", "Refused system", false))
			out, err := runReleaseBinary(t, workspace, env, "scan",
				"--policy-id", releaseSelector, "--log-format", "json")
			require.Error(t, err, out)
			assert.Contains(t, out, fixture.diagnostic)
			assert.Empty(t, readReleaseLogs(t, workspace, "json"))
			manifests, err := filepath.Glob(filepath.Join(workspace,
				".complytime", "coordination", "report-publications", "*.json"))
			require.NoError(t, err)
			assert.Empty(t, manifests, "a refused report must not acquire publication authority")
		})
	}
}

func TestE2E_ScanReleaseValidTargetSurvivesRefusal(t *testing.T) {
	for _, refusedFirst := range []bool{true, false} {
		t.Run(fmt.Sprintf("refused-first=%t", refusedFirst), func(t *testing.T) {
			targets := releaseTarget("healthy", "Healthy system", false)
			refused := releaseTarget("refused", "Refused system", true)
			if refusedFirst {
				targets = refused + targets
			} else {
				targets += refused
			}
			workspace, env := releaseScanWorkspace(t, releaseCatalog, targets)
			out, err := runReleaseBinary(t, workspace, env, "scan",
				"--policy-id", releaseSelector, "--log-format", "json")
			require.Error(t, err, out)
			assert.Contains(t, out, `target "refused"`)
			assert.Contains(t, out, "e2e-unknown-plan")
			logs := readReleaseLogs(t, workspace, "json")
			require.Len(t, logs, 1)
			require.Contains(t, logs, "healthy")
			assertReleaseBindings(t, logs["healthy"])
		})
	}
}

func TestE2E_ScanReleaseDuplicateTargetNames(t *testing.T) {
	const sharedName = "Shared system"
	for _, format := range []string{"json", "yaml"} {
		for _, selection := range []struct {
			name string
			id   string
			want []string
		}{
			{"all", "", []string{"target-a", "target-b"}},
			{"by-id", "target-b", []string{"target-b"}},
			{"not-by-display-name", sharedName, nil},
		} {
			t.Run(format+"/"+selection.name, func(t *testing.T) {
				workspace, env := releaseScanWorkspace(t, releaseCatalog,
					releaseTarget("target-a", sharedName, false)+
						releaseTarget("target-b", sharedName, false))
				args := []string{"scan", "--policy-id", releaseSelector, "--log-format", format}
				if selection.id != "" {
					args = append(args, selection.id)
				}
				out, err := runReleaseBinary(t, workspace, env, args...)
				if selection.want == nil {
					require.Error(t, err, out)
					assert.Contains(t, out, `target "Shared system" not found`)
				} else {
					require.NoError(t, err, out)
				}
				logs := readReleaseLogs(t, workspace, format)
				assert.ElementsMatch(t, selection.want, mapKeys(logs))
				for _, id := range selection.want {
					log := logs[id]
					assert.Equal(t, id, log.Target.ID)
					assert.Equal(t, sharedName, log.Target.Name)
					assertReleaseBindings(t, log)
				}
			})
		}
	}
}
