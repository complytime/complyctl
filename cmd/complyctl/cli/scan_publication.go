// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/internal/reportpublication"
	"github.com/complytime/complyctl/internal/workspacecoord"
)

type scanPublication struct {
	access    *workspacecoord.Access
	workspace string
	manifest  reportpublication.Manifest
	paths     []string
	// Keep the storage boundary injectable so tests can observe the protected
	// interval around a real commit without sleeps or a second lock protocol.
	commitManifest func(reportpublication.Manifest) error
}

func newScanPublication(access *workspacecoord.Access, workspace, id string, start time.Time) *scanPublication {
	return &scanPublication{access: access, workspace: workspace,
		commitManifest: access.PublishReportManifest, manifest: reportpublication.Manifest{
			SchemaVersion: reportpublication.SchemaVersion, ScanID: id, StartedAt: start,
		}}
}

func recordScanReport(publications []*scanPublication, path string) {
	if len(publications) > 0 && publications[0] != nil {
		publications[0].paths = append(publications[0].paths, path)
	}
}

func (p *scanPublication) publish() error {
	if len(p.paths) == 0 {
		return nil
	}
	if len(p.paths) > reportpublication.MaxEntries {
		return fmt.Errorf("publication report entry limit exceeded")
	}
	remaining := reportpublication.MaxInventoryBytes
	identities := make(map[string]os.FileInfo, len(p.paths))
	for _, absolute := range p.paths {
		path, err := filepath.Rel(p.workspace, absolute)
		if err != nil {
			return fmt.Errorf("publication report path: %w", err)
		}
		format, err := reportpublication.ReportFormat(filepath.ToSlash(path))
		if err != nil {
			return err
		}
		data, info, err := p.access.ReadPublicationReport(path)
		if err != nil {
			return fmt.Errorf("bind report %q: %w", path, err)
		}
		remaining -= len(data)
		if remaining < 0 {
			return fmt.Errorf("publication aggregate byte limit exceeded")
		}
		if err := evidencecleanup.ValidatePublicationReport(format, data); err != nil {
			return fmt.Errorf("validate published report %q: %w", path, err)
		}
		identities[path] = info
		p.manifest.Reports = append(p.manifest.Reports, reportpublication.Report{
			Path: filepath.ToSlash(path), Format: format, SHA256: reportpublication.Digest(data),
		})
	}
	for _, report := range p.manifest.Reports {
		data, info, err := p.access.ReadPublicationReport(report.Path)
		if err != nil {
			return fmt.Errorf("revalidate report %q: %w", report.Path, err)
		}
		if !os.SameFile(identities[report.Path], info) || reportpublication.Digest(data) != report.SHA256 {
			return fmt.Errorf("publication report changed: %q", report.Path)
		}
	}
	if err := p.commitManifest(p.manifest); err != nil {
		return fmt.Errorf("publish report metadata: %w", err)
	}
	return nil
}
