// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !darwin

package workspacecoord

import (
	"fmt"
	"os"

	"github.com/complytime/complyctl/internal/reportpublication"
)

// ReadPublicationReport is unavailable without workspace coordination.
func (a *Access) ReadPublicationReport(string) ([]byte, os.FileInfo, error) {
	return nil, nil, fmt.Errorf("report publication requires workspace coordination")
}

// PublishReportManifest is unavailable without workspace coordination.
func (a *Access) PublishReportManifest(reportpublication.Manifest) error {
	return fmt.Errorf("report publication requires workspace coordination")
}
