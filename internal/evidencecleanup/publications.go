// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/complytime/complyctl/internal/reportpublication"
)

// ManagedPublication is auxiliary metadata, never provider ownership authority.
// Only validated explicit report paths may join an existing report graph.
type ManagedPublication struct {
	Path     string
	Manifest reportpublication.Manifest
	Identity os.FileInfo
	Digest   string
	Blockers []GroupBlocker
}

func inventoryPublications(workspace *os.File, inventory *ReportInventory) (err error) {
	dir, err := openDiscoveryDirectory(workspace, filepath.FromSlash(reportpublication.Directory))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	reports := make(map[string]*ManagedReport, len(inventory.Reports))
	for i := range inventory.Reports {
		reports[inventory.Reports[i].Path] = &inventory.Reports[i]
	}
	claimed := make(map[string]bool)
	for {
		names, readErr := dir.Readdirnames(readDirectoryBatch)
		for _, name := range names {
			inventory.entries++
			if inventory.entries > maxReportEntries {
				return fmt.Errorf("publication/report entry limit exceeded")
			}
			if publicationTemporary(name) {
				inventory.Exclusions = append(inventory.Exclusions, DiscoveryExclusion{
					Path: filepath.Join(reportpublication.Directory, name), Reason: "uncommitted publication temporary"})
				continue
			}
			if err := inventoryPublication(dir, name, inventory, reports, claimed); err != nil {
				return &failureContext{cause: err, code: CodeDiscovery,
					paths: []string{filepath.Join(reportpublication.Directory, name)}}
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read publication directory: %w", readErr)
		}
	}
	slices.SortFunc(inventory.Publications, func(a, b ManagedPublication) int {
		return strings.Compare(a.Path, b.Path)
	})
	return nil
}

func publicationTemporary(name string) bool {
	return strings.HasPrefix(name, ".publication-") && strings.HasSuffix(name, ".tmp") &&
		reportpublication.ValidID(strings.TrimSuffix(strings.TrimPrefix(name, ".publication-"), ".tmp"))
}

func inventoryPublication(dir *os.File, name string, inventory *ReportInventory,
	reports map[string]*ManagedReport, claimed map[string]bool) error {
	id := strings.TrimSuffix(name, ".json")
	if !strings.HasSuffix(name, ".json") || !reportpublication.ValidID(id) {
		return fmt.Errorf("unknown publication entry %q; relationships are unbounded", name)
	}
	data, identity, err := readBoundedInventoryFile(dir, name, reportpublication.MaxBytes)
	if err != nil {
		return err
	}
	inventory.bytes += int64(len(data))
	if inventory.bytes > maxInventoryBytes {
		return fmt.Errorf("publication/report aggregate byte limit exceeded")
	}
	manifest, err := reportpublication.Parse(data)
	if err != nil {
		return fmt.Errorf("publication %q: %w", name, err)
	}
	if manifest.ScanID != id {
		return fmt.Errorf("publication filename/scan ID mismatch: %q", name)
	}
	publication := ManagedPublication{Path: filepath.Join(reportpublication.Directory, name),
		Manifest: *manifest, Identity: identity, Digest: reportpublication.Digest(data)}
	for _, binding := range manifest.Reports {
		report := reports[binding.Path]
		switch {
		case report == nil:
			// A missing bound report severs the only path to its evaluation
			// links. Refuse inventory rather than emitting a bounded group
			// blocker that would leave apparently unreferenced evaluations
			// independently eligible for deletion.
			return fmt.Errorf("publication %q binds missing report %q; relationships are unbounded",
				name, binding.Path)
		case claimed[binding.Path]:
			publication.Blockers = append(publication.Blockers, GroupBlocker{Path: binding.Path,
				Code: CodeDiscovery, Reason: "conflicting publication report claims"})
		case report.publicationFormat != binding.Format:
			publication.Blockers = append(publication.Blockers, GroupBlocker{Path: binding.Path,
				Code: CodeDiscovery, Reason: "publication format does not match report content"})
		case report.Digest != binding.SHA256:
			publication.Blockers = append(publication.Blockers, GroupBlocker{Path: binding.Path,
				Code: CodeDiscovery, Reason: "publication report hash changed"})
		default:
			report.BoundDigest = binding.SHA256
			if report.ZeroEvaluations {
				report.PublicationStart = manifest.StartedAt
			}
		}
		claimed[binding.Path] = true
	}
	inventory.Publications = append(inventory.Publications, publication)
	return nil
}
