// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package e2e

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/complytime/complypack/pkg/complypack"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"oras.land/oras-go/v2"
	ocistore "oras.land/oras-go/v2/content/oci"
)

// Complypack OCI media types — must match the constants in
// vendor/github.com/complytime/complypack/pkg/complypack/mediatype.go
// and cmd/mock-oci-registry/main.go.
const (
	complypackArtifactType = "application/vnd.complypack.artifact.v1"
	complypackConfigType   = "application/vnd.complypack.config.v1+json"
	complypackContentType  = "application/vnd.complypack.content.v1.tar+gzip"
)

// buildDummyTarGz creates a minimal in-memory tar.gz archive containing a
// single file. Used to produce valid complypack content blobs for E2E tests.
func buildDummyTarGz(name string, content []byte) []byte {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	_ = tw.WriteHeader(&tar.Header{
		Name: name,
		Size: int64(len(content)),
		Mode: 0o644,
	})
	_, _ = tw.Write(content)

	_ = tw.Close()
	_ = gw.Close()
	return buf.Bytes()
}

// testPolicyYAML is a valid Gemara Policy with two assessment-plans bound to
// the "test" evaluator.  Used by all mock registry seeds.
var testPolicyYAML = []byte(`title: Test Policy
metadata:
  id: test-policy-definition
  type: Policy
  version: "1.0.0"
contacts:
  responsible:
    - id: test-team
      name: Test Team
  accountable:
    - id: test-lead
      name: Test Lead
scope:
  in:
    technologies:
      - linux
imports:
  catalogs:
    - reference-id: nist-800-53-r5
adherence:
  evaluation-methods:
    - type: Behavioral
      executor:
        id: test
        name: test-evaluator
        type: Software
  assessment-plans:
    - id: AC-1-impl
      requirement-id: AC-1-req
      frequency: continuous
      evaluation-methods:
        - type: Behavioral
          executor:
            id: test
            name: test-evaluator
            type: Software
    - id: AC-2-impl
      requirement-id: AC-2-req
      frequency: continuous
      evaluation-methods:
        - type: Behavioral
          executor:
            id: test
            name: test-evaluator
            type: Software
`)

// --- Mock OCI Registry ---

type ociBlob struct {
	data      []byte
	mediaType string
}

type ociArtifact struct {
	manifestBytes  []byte
	manifestDigest string
}

type ociRepo struct {
	tags  map[string]*ociArtifact
	blobs map[string]*ociBlob
}

type ociDescriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

func ociDigest(data []byte) string {
	hash := sha256.Sum256(data)
	return fmt.Sprintf("sha256:%x", hash)
}

// startMockRegistry creates an in-process mock OCI registry implementing
// the OCI Distribution Spec v2 endpoints. Serves proper manifests with
// computed SHA256 digests so oras-go works directly.
//
// Seeded policies:
//   - nist-800-53-r5 (catalog + policy layers, evaluator_id: test)
//   - cis-benchmark  (catalog layer only)
func startMockRegistry(t *testing.T) *httptest.Server {
	t.Helper()

	repos := make(map[string]*ociRepo)

	addArtifact := func(repoName string, tags []string, layers []struct {
		mt   string
		data []byte
	}) {
		repo := &ociRepo{
			tags:  make(map[string]*ociArtifact),
			blobs: make(map[string]*ociBlob),
		}

		emptyConfig := []byte("{}")
		emptyDigest := ociDigest(emptyConfig)
		repo.blobs[emptyDigest] = &ociBlob{
			data:      emptyConfig,
			mediaType: "application/vnd.oci.empty.v1+json",
		}

		layerDescs := make([]ociDescriptor, 0, len(layers))
		for _, l := range layers {
			d := ociDigest(l.data)
			repo.blobs[d] = &ociBlob{data: l.data, mediaType: l.mt}
			layerDescs = append(layerDescs, ociDescriptor{
				MediaType: l.mt,
				Digest:    d,
				Size:      int64(len(l.data)),
			})
		}

		manifest := map[string]interface{}{
			"schemaVersion": 2,
			"mediaType":     "application/vnd.oci.image.manifest.v1+json",
			"config": ociDescriptor{
				MediaType: "application/vnd.oci.empty.v1+json",
				Digest:    emptyDigest,
				Size:      int64(len(emptyConfig)),
			},
			"layers": layerDescs,
		}
		manifestData, _ := json.Marshal(manifest)
		art := &ociArtifact{
			manifestBytes:  manifestData,
			manifestDigest: ociDigest(manifestData),
		}

		for _, tag := range tags {
			repo.tags[tag] = art
		}
		repos[repoName] = repo
	}

	// addComplypackArtifact seeds a ComplyPack OCI artifact with proper
	// config and artifactType so complypack.Unpack() succeeds after sync.
	addComplypackArtifact := func(repoName string, tags []string, evaluatorID, version string, content []byte) {
		repo := &ociRepo{
			tags:  make(map[string]*ociArtifact),
			blobs: make(map[string]*ociBlob),
		}

		configJSON, _ := json.Marshal(map[string]string{
			"evaluator-id": evaluatorID,
			"version":      version,
		})
		configDigest := ociDigest(configJSON)
		repo.blobs[configDigest] = &ociBlob{data: configJSON, mediaType: complypackConfigType}

		contentDigest := ociDigest(content)
		repo.blobs[contentDigest] = &ociBlob{data: content, mediaType: complypackContentType}

		manifest := map[string]interface{}{
			"schemaVersion": 2,
			"mediaType":     "application/vnd.oci.image.manifest.v1+json",
			"artifactType":  complypackArtifactType,
			"annotations": map[string]string{
				"complypack.evaluator-id": evaluatorID,
			},
			"config": ociDescriptor{
				MediaType: complypackConfigType,
				Digest:    configDigest,
				Size:      int64(len(configJSON)),
			},
			"layers": []ociDescriptor{
				{
					MediaType: complypackContentType,
					Digest:    contentDigest,
					Size:      int64(len(content)),
				},
			},
		}
		manifestData, _ := json.Marshal(manifest)
		art := &ociArtifact{
			manifestBytes:  manifestData,
			manifestDigest: ociDigest(manifestData),
		}

		for _, tag := range tags {
			repo.tags[tag] = art
		}
		repos[repoName] = repo
	}

	// Seed: nist-800-53-r5 with catalog + policy layers
	addArtifact("nist-800-53-r5", []string{"v1.0.0", "latest"}, []struct {
		mt   string
		data []byte
	}{
		{
			mt: "application/vnd.gemara.catalog.v1+yaml",
			data: []byte(`metadata:
  id: nist-800-53-r5
  type: ControlCatalog
title: NIST SP 800-53 Rev 5
controls:
  - id: AC-1
    title: Access Control Policy
    assessment-requirements:
      - id: AC-1-req
        text: Access control policy is defined
        applicability: [all]
  - id: AC-2
    title: Account Management
    assessment-requirements:
      - id: AC-2-req
        text: Accounts are managed
        applicability: [all]
  - id: AC-3
    title: Access Enforcement
`),
		},
		{
			mt:   "application/vnd.gemara.policy.v1+yaml",
			data: testPolicyYAML,
		},
	})

	// Seed: policies/nist-800-53-r5 — nested (slashed) policy ID matching
	// the standalone mock-oci-registry format
	addArtifact("policies/nist-800-53-r5", []string{"v1.0.0", "latest"}, []struct {
		mt   string
		data []byte
	}{
		{
			mt: "application/vnd.gemara.catalog.v1+yaml",
			data: []byte(`metadata:
  id: nist-800-53-r5
  type: ControlCatalog
title: NIST SP 800-53 Rev 5
controls:
  - id: AC-1
    title: Access Control Policy
    assessment-requirements:
      - id: AC-1-req
  - id: AC-2
    title: Account Management
    assessment-requirements:
      - id: AC-2-req
`),
		},
		{
			mt:   "application/vnd.gemara.policy.v1+yaml",
			data: testPolicyYAML,
		},
	})

	// Seed: cis-benchmark with catalog layer only
	addArtifact("cis-benchmark", []string{"v2.0.0", "latest"}, []struct {
		mt   string
		data []byte
	}{
		{
			mt: "application/vnd.gemara.catalog.v1+yaml",
			data: []byte(`metadata:
  id: cis-benchmark
  type: ControlCatalog
title: CIS Benchmark
controls:
  - id: CIS-1.1
    title: Filesystem Configuration
`),
		},
	})

	// Seed: two complypacks with the SAME evaluator-id ("opa") for
	// duplicate evaluator-id validation E2E testing.
	addComplypackArtifact("complypacks/opa-a", []string{"v1.0.0", "latest"},
		"opa", "1.0.0", buildDummyTarGz("policy_a.rego", []byte("package test_a")))
	addComplypackArtifact("complypacks/opa-b", []string{"v1.0.0", "latest"},
		"opa", "1.0.0", buildDummyTarGz("policy_b.rego", []byte("package test_b")))

	mux := http.NewServeMux()
	mux.HandleFunc("/v2/", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/v2/")
		path = strings.TrimSuffix(path, "/")

		// GET /v2/ — API version check
		if path == "" {
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}

		// GET /v2/_catalog
		if path == "_catalog" {
			names := make([]string, 0, len(repos))
			for n := range repos {
				names = append(names, n)
			}
			sort.Strings(names)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"repositories": names})
			return
		}

		// /v2/{name}/tags/list
		if idx := strings.LastIndex(path, "/tags/list"); idx > 0 {
			repoName := path[:idx]
			repo, ok := repos[repoName]
			if !ok {
				writeRegistryError(w, http.StatusNotFound, "NAME_UNKNOWN", "not found")
				return
			}
			tags := make([]string, 0, len(repo.tags))
			for tag := range repo.tags {
				tags = append(tags, tag)
			}
			sort.Strings(tags)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"name": repoName, "tags": tags})
			return
		}

		// /v2/{name}/manifests/{reference}
		if idx := strings.LastIndex(path, "/manifests/"); idx > 0 {
			repoName := path[:idx]
			ref := path[idx+len("/manifests/"):]

			repo, ok := repos[repoName]
			if !ok {
				writeRegistryError(w, http.StatusNotFound, "NAME_UNKNOWN", "not found")
				return
			}

			art, ok := repo.tags[ref]
			if !ok {
				for _, a := range repo.tags {
					if a.manifestDigest == ref {
						art = a
						ok = true
						break
					}
				}
			}
			if !ok {
				writeRegistryError(w, http.StatusNotFound, "MANIFEST_UNKNOWN", "manifest not found")
				return
			}

			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			w.Header().Set("Docker-Content-Digest", art.manifestDigest)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(art.manifestBytes)))
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")

			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(art.manifestBytes)
			return
		}

		// /v2/{name}/blobs/{digest}
		if idx := strings.LastIndex(path, "/blobs/"); idx > 0 {
			repoName := path[:idx]
			digest := path[idx+len("/blobs/"):]

			repo, ok := repos[repoName]
			if !ok {
				writeRegistryError(w, http.StatusNotFound, "NAME_UNKNOWN", "not found")
				return
			}

			for _, art := range repo.tags {
				if b, found := repo.blobs[digest]; found {
					_ = art // suppress unused
					w.Header().Set("Content-Type", "application/octet-stream")
					w.Header().Set("Content-Length", fmt.Sprintf("%d", len(b.data)))
					w.Header().Set("Docker-Content-Digest", digest)
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(b.data)
					return
				}
			}
			writeRegistryError(w, http.StatusNotFound, "BLOB_UNKNOWN", "blob not found")
			return
		}

		writeRegistryError(w, http.StatusBadRequest, "NAME_UNKNOWN", "invalid path")
	})

	return httptest.NewServer(mux)
}

func writeRegistryError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"errors": []map[string]string{{"code": code, "message": message}},
	})
}

// --- Binary & Environment Helpers ---

// locateBinary finds the built complyctl binary under bin/.
func locateBinary(t *testing.T) string {
	t.Helper()
	root := findRepoRoot(t)
	binary := filepath.Join(root, "bin", "complyctl")
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("complyctl binary not found at %s — run 'make build' first", binary)
	}
	return binary
}

// findRepoRoot walks up from CWD to find the directory containing go.mod.
func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for dir != "/" {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	t.Fatal("could not find repo root (no go.mod found)")
	return ""
}

// installTestPlugin copies the test provider binary into the provider directory
// for the given home directory, matching the complyctl-provider-* naming convention.
// Provider dir follows XDG: ~/.local/share/complytime/providers
func installTestPlugin(t *testing.T, homeDir string) {
	t.Helper()
	root := findRepoRoot(t)
	srcBinary := filepath.Join(root, "bin", "complyctl-provider-test")
	if _, err := os.Stat(srcBinary); err != nil {
		t.Fatalf("test provider binary not found at %s — run 'make build-test-provider' first", srcBinary)
	}

	providerDir := filepath.Join(dataDir(homeDir), "providers")
	require.NoError(t, os.MkdirAll(providerDir, 0700))

	dstBinary := filepath.Join(providerDir, "complyctl-provider-test")
	data, err := os.ReadFile(srcBinary)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(dstBinary, data, 0755))
}

// writeWorkspaceConfig creates .complytime/complytime.yaml in dir with the given registry URL.
func writeWorkspaceConfig(t *testing.T, dir, registryURL, policyID string) {
	t.Helper()
	yaml := fmt.Sprintf(`policies:
  - url: %s/%s
    id: %s
variables:
  workspace: /tmp/e2e-workspace
targets:
  - id: e2e-target
    policies:
      - %s
    variables:
      env: test
`, registryURL, policyID, policyID, policyID)
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(yaml), 0644))
}

// createLocalOCIImportLayout creates a local OCI layout containing a complete
// policy and complypack suitable for exercising an offline get followed by scan.
func createLocalOCIImportLayout(t *testing.T) (string, string, string) {
	t.Helper()

	layoutPath := t.TempDir()
	store, err := ocistore.New(layoutPath)
	require.NoError(t, err)

	ctx := context.Background()
	catalog := []byte(`metadata:
  id: local-policy
  type: ControlCatalog
title: Local Policy Catalog
controls:
  - id: AC-1
    title: Access Control Policy
    assessment-requirements:
      - id: AC-1-req
  - id: AC-2
    title: Account Management
    assessment-requirements:
      - id: AC-2-req
`)
	catalogDescriptor := pushOCIContent(t, ctx, store, "application/vnd.gemara.catalog.v1+yaml", catalog)
	policyDescriptor := pushOCIContent(t, ctx, store, "application/vnd.gemara.policy.v1+yaml", testPolicyYAML)
	policyManifest, err := oras.PackManifest(
		ctx,
		store,
		oras.PackManifestVersion1_1,
		"application/vnd.complytime.policy.v1",
		oras.PackManifestOptions{Layers: []ocispec.Descriptor{catalogDescriptor, policyDescriptor}},
	)
	require.NoError(t, err)

	complypackManifest, err := complypack.Pack(
		ctx,
		store,
		complypack.Config{
			ID:          "io.complytime.local-import",
			EvaluatorID: "io.complytime.test",
			Version:     "1.0.0",
		},
		bytes.NewReader(buildDummyTarGz("local-policy.yaml", []byte("package local"))),
	)
	require.NoError(t, err)

	return layoutPath, policyManifest.Digest.String(), complypackManifest.Digest.String()
}

func pushOCIContent(
	t *testing.T,
	ctx context.Context,
	store *ocistore.Store,
	mediaType string,
	content []byte,
) ocispec.Descriptor {
	t.Helper()

	descriptor := ocispec.Descriptor{
		MediaType: mediaType,
		Digest:    digest.FromBytes(content),
		Size:      int64(len(content)),
	}
	require.NoError(t, store.Push(ctx, descriptor, bytes.NewReader(content)))
	return descriptor
}

// writeLocalOCIImportWorkspaceConfig configures digest-pinned policy and
// complypack entries. The non-routable hostname verifies imports need no registry.
func writeLocalOCIImportWorkspaceConfig(t *testing.T, dir, policyDigest, complypackDigest string) {
	t.Helper()

	yaml := fmt.Sprintf(`policies:
  - url: registry.invalid/policies/local-policy@%s
    id: local-policy
complypacks:
  - url: registry.invalid/complypacks/local-import@%s
    id: local-import
targets:
  - id: local-import-target
    policies:
      - local-policy
    variables:
      env: test
`, policyDigest, complypackDigest)
	configDir := filepath.Join(dir, ".complytime")
	require.NoError(t, os.MkdirAll(configDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "complytime.yaml"), []byte(yaml), 0o644))
}

// copyWorkspaceConfig copies .complytime/complytime.yaml from src to dst directory.
func copyWorkspaceConfig(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(srcDir, ".complytime", "complytime.yaml"))
	require.NoError(t, err)
	dstConfigDir := filepath.Join(dstDir, ".complytime")
	require.NoError(t, os.MkdirAll(dstConfigDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dstConfigDir, "complytime.yaml"), data, 0644))
}

// buildEnv creates an isolated environment with a custom HOME directory.
// XDG env vars are cleared so the CLI falls back to HOME-relative defaults:
// cache → $HOME/.cache/complytime, data → $HOME/.local/share/complytime.
func buildEnv(homeDir string) []string {
	env := os.Environ()
	filtered := make([]string, 0, len(env))
	for _, e := range env {
		if strings.HasPrefix(e, "HOME=") ||
			strings.HasPrefix(e, "XDG_CACHE_HOME=") ||
			strings.HasPrefix(e, "XDG_DATA_HOME=") ||
			strings.HasPrefix(e, "COMPLYTIME_LOG_FORMAT=") {
			continue
		}
		filtered = append(filtered, e)
	}
	return append(filtered, "HOME="+homeDir)
}

// cacheDir returns the XDG cache directory for a given home:
// $HOME/.cache/complytime (Linux default when XDG_CACHE_HOME is unset).
func cacheDir(homeDir string) string {
	return filepath.Join(homeDir, ".cache", "complytime")
}

// dataDir returns the XDG data directory for a given home:
// $HOME/.local/share/complytime (Linux default when XDG_DATA_HOME is unset).
func dataDir(homeDir string) string {
	return filepath.Join(homeDir, ".local", "share", "complytime")
}

// runComplytime executes the complyctl binary with given args and returns combined output.
// Fails the test on non-zero exit code.
func runComplytime(t *testing.T, binary, workDir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = workDir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("complytime %s failed:\n%s\nerror: %v",
			strings.Join(args, " "), string(out), err)
	}
	return string(out)
}

// assertOutputFile finds a file matching prefix+suffix in dir. Returns its path.
// Fails the test if no matching file exists or the file is empty.
func assertOutputFile(t *testing.T, dir, prefix, suffix string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err, "output directory %s must be readable", dir)

	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
			path := filepath.Join(dir, name)
			assert.FileExists(t, path)
			info, statErr := os.Stat(path)
			require.NoError(t, statErr)
			assert.Greater(t, info.Size(), int64(0), "%s must not be empty", name)
			return path
		}
	}
	t.Fatalf("no file matching %s*%s found in %s (contents: %v)", prefix, suffix, dir, entries)
	return ""
}
