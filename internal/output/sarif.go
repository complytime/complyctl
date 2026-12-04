// SPDX-License-Identifier: Apache-2.0

package output

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gemaraproj/go-gemara"
	"github.com/gemaraproj/go-gemara/gemaraconv"

	"github.com/complytime/complyctl/pkg/provider"
)

// ToSARIF converts a gemara.EvaluationLog to SARIF using go-gemara gemaraconv.
// Passed evaluations are excluded to avoid noise in GitHub Code Scanning;
// only actionable alerts (Failed, Unknown, NeedsReview) are emitted.
// NotRun and NotApplicable are always skipped by gemaraconv.ToSARIF.
func ToSARIF(log *gemara.EvaluationLog, artifactURI, outDir string) (string, error) {
	sarifBytes, err := gemaraconv.ToSARIF(*log, gemaraconv.WithArtifactURI(artifactURI), gemaraconv.WithExcludedStatuses(gemara.Passed))
	if err != nil {
		return "", fmt.Errorf("SARIF conversion failed: %w", err)
	}

	if outDir == "" {
		outDir = "."
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}

	policyID := log.Metadata.Id
	filename := BuildReportFilename("scan", policyID, log.Target.Id, "sarif.json")
	path := filepath.Join(outDir, filename)
	if err := writeReportFile(path, sarifBytes); err != nil {
		return "", fmt.Errorf("failed to write SARIF file: %w", err)
	}
	return path, nil
}

func providerResultToGemara(r provider.Result) gemara.Result {
	switch r {
	case provider.ResultPassed:
		return gemara.Passed
	case provider.ResultFailed:
		return gemara.Failed
	case provider.ResultSkipped:
		return gemara.NotApplicable
	case provider.ResultError:
		return gemara.Unknown
	default:
		return gemara.NotRun
	}
}

func aggregateResultFromSteps(steps []provider.Step) gemara.Result {
	agg := gemara.NotRun
	for _, s := range steps {
		g := providerResultToGemara(s.Result)
		agg = gemara.UpdateAggregateResult(agg, g)
	}
	return agg
}
