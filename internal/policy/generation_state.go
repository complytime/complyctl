// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/complytime"
)

const maxGenerationStateBytes = 8 << 20

// GenerationState tracks the resolved Gemara tree at generation time for
// freshness detection. Persisted per policy at
// {workspace}/{WorkspaceDir}/generation/{policy-id}.json
// See R37: specs/001-gemara-native-workflow/research.md
type GenerationState struct {
	ResolvedTreeDigest string            `json:"resolved_tree_digest,omitempty"`
	RequirementScope   string            `json:"requirement_scope,omitempty"`
	PolicyID           string            `json:"policy_id"`
	PolicyDigest       string            `json:"policy_digest"`
	ComplypackDigests  map[string]string `json:"complypack_digests,omitempty"`
	GeneratedAt        string            `json:"generated_at"`
	EvaluatorIDs       []string          `json:"evaluator_ids"`
}

// SaveGenerationState persists a GenerationState to the generation directory.
// Creates the full directory path, including any subdirectories from nested
// policy IDs (e.g. "policies/cis-fedora-l1-workstation").
func SaveGenerationState(baseDir, policyID string, state *GenerationState) error {
	path := filepath.Join(baseDir, complytime.WorkspaceDir, "generation", policyID+".json")
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0750); err != nil {
		return fmt.Errorf("failed to create generation state directory: %w", err)
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal generation state: %w", err)
	}
	if len(data) > maxGenerationStateBytes {
		return fmt.Errorf("generation state exceeds %d bytes", maxGenerationStateBytes)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write generation state: %w", err)
	}
	return nil
}

// LoadGenerationState reads a persisted GenerationState for the given policy.
// Returns nil (no error) when no state file exists.
func LoadGenerationState(baseDir, policyID string) (state *GenerationState, err error) {
	root, err := openGenerationStateRoot(baseDir)
	if err != nil || root == nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	data, err := readGenerationStateFile(root, policyID+".json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read generation state: %w", err)
	}

	state = new(GenerationState)
	if err := json.Unmarshal(data, state); err != nil {
		return nil, fmt.Errorf("failed to parse generation state: %w", err)
	}
	return state, nil
}

func readGenerationStateFile(root *os.Root, name string) (data []byte, err error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("generation state %q is not a regular file", name)
	}
	file, err := root.OpenFile(name, generationStateReadFlags, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("generation state %q changed or is not a regular file", name)
	}
	data, err = io.ReadAll(io.LimitReader(file, maxGenerationStateBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxGenerationStateBytes {
		return nil, fmt.Errorf("generation state %q exceeds %d bytes", name, maxGenerationStateBytes)
	}
	return data, nil
}

// IsFresh compares resolved Gemara content and complypack digests. Legacy state
// without a resolved tree identifier is stale; the OCI policy digest is provenance.
func (s *GenerationState) IsFresh(currentTreeDigest string, currentComplypackDigests map[string]string) bool {
	if s.ResolvedTreeDigest == "" || s.ResolvedTreeDigest != currentTreeDigest {
		return false
	}
	return maps.Equal(normalizeNilMap(s.ComplypackDigests), normalizeNilMap(currentComplypackDigests))
}

func normalizeNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// NewGenerationState records the tree identifier and provenance after successful generation.
func NewGenerationState(policyID, digest, treeDigest string, evaluatorIDs []string, complypackDigests map[string]string) *GenerationState {
	return &GenerationState{
		ResolvedTreeDigest: treeDigest,
		PolicyID:           policyID,
		PolicyDigest:       digest,
		ComplypackDigests:  complypackDigests,
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339),
		EvaluatorIDs:       evaluatorIDs,
	}
}

// InvalidateForEvaluator removes generation state files that reference the
// given evaluator-id. This forces the next scan to trigger a fresh Generate
// cycle for any policy that used that evaluator. Returns nil if the generation
// directory does not exist. Walks subdirectories since policy IDs may contain
// path separators (e.g. "policies/cis-fedora-l1-workstation").
//
// Files that cannot be read or contain malformed JSON are skipped and reported
// in the returned warnings slice so the caller can log them for diagnostics.
func InvalidateForEvaluator(baseDir, evaluatorID string) (warnings []string, err error) {
	genDir := filepath.Join(baseDir, complytime.WorkspaceDir, "generation")

	root, err := openGenerationStateRoot(baseDir)
	if err != nil || root == nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("inspect generation state %q: %w", path, generationPathCause(walkErr))
		}
		fullPath := filepath.Join(genDir, filepath.FromSlash(path))
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("generation state path %q is a symlink", fullPath)
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		if d.Type() != 0 {
			return fmt.Errorf("generation state path %q is not a regular file", fullPath)
		}
		relPath := filepath.FromSlash(path)
		data, readErr := readGenerationStateFile(root, relPath)
		if readErr != nil {
			warnings = append(warnings, fmt.Sprintf("skipped unreadable file %q: %q",
				fullPath, readErr.Error()))
			return nil
		}
		var state GenerationState
		if jsonErr := json.Unmarshal(data, &state); jsonErr != nil {
			warnings = append(warnings, fmt.Sprintf("skipped malformed JSON %q: %q",
				fullPath, jsonErr.Error()))
			return nil
		}
		if len(state.EvaluatorIDs) == 0 {
			warnings = append(warnings, fmt.Sprintf("skipped state %q: evaluator ownership is unknown", fullPath))
			return nil
		}
		// An empty evaluator routes generation to every registered provider.
		if slices.Contains(state.EvaluatorIDs, evaluatorID) || slices.Contains(state.EvaluatorIDs, "") {
			if rmErr := root.Remove(relPath); rmErr != nil && !os.IsNotExist(rmErr) {
				return fmt.Errorf("failed to remove generation state %q: %w",
					fullPath, generationPathCause(rmErr))
			}
		}
		return nil
	})
	return warnings, err
}

func generationPathCause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

func openGenerationStateRoot(baseDir string) (generation *os.Root, err error) {
	workspace, err := os.OpenRoot(baseDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open workspace for generation state: %w", err)
	}
	defer func() {
		err = errors.Join(err, workspace.Close())
		if err != nil && generation != nil {
			err = errors.Join(err, generation.Close())
			generation = nil
		}
	}()
	app, err := openRealGenerationDirectory(workspace, complytime.WorkspaceDir)
	if err != nil || app == nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, app.Close()) }()
	return openRealGenerationDirectory(app, "generation")
}

func openRealGenerationDirectory(parent *os.Root, name string) (*os.Root, error) {
	before, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspect generation directory %q: %w", name, err)
	}
	if !before.IsDir() {
		return nil, fmt.Errorf("generation directory %q is not a real directory", name)
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("open generation directory %q: %w", name, err)
	}
	if err := verifyGenerationDirectory(parent, dir, name, before); err != nil {
		return nil, errors.Join(err, dir.Close())
	}
	return dir, nil
}

func verifyGenerationDirectory(parent, dir *os.Root, name string, before os.FileInfo) error {
	opened, err := dir.Stat(".")
	if err != nil {
		return fmt.Errorf("inspect opened generation directory %q: %w", name, err)
	}
	current, err := parent.Lstat(name)
	if err != nil {
		return fmt.Errorf("reinspect generation directory %q: %w", name, err)
	}
	if !current.IsDir() || !os.SameFile(before, opened) || !os.SameFile(current, opened) {
		return fmt.Errorf("generation directory %q changed", name)
	}
	return nil
}

// RemoveEvaluatorArtifacts removes the workspace evaluator artifact directory
// ({baseDir}/.complytime/{evaluatorID}/). Returns nil if the directory does
// not exist. Validates evaluatorID as a safe path component before constructing
// the target path.
func RemoveEvaluatorArtifacts(baseDir, evaluatorID string) error {
	if err := cache.ValidatePathComponent(evaluatorID); err != nil {
		return fmt.Errorf("invalid evaluator ID: %w", err)
	}
	dir := filepath.Join(baseDir, complytime.WorkspaceDir, evaluatorID)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("failed to remove evaluator artifacts %s: %w", dir, err)
	}
	return nil
}
