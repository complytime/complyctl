// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/reportpublication"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestWriteFormatReports_EmbeddingFailureWarnsAndContinues(t *testing.T) {
	for _, failure := range []string{"missing", "oversized input", "oversized output"} {
		t.Run(failure, func(t *testing.T) {
			root := t.TempDir()
			logPath := filepath.Join(root, "log.yaml")
			if failure != "missing" {
				size := int64(reportpublication.MaxReportBytes)
				if failure == "oversized input" {
					size++
				}
				file, err := os.Create(logPath)
				require.NoError(t, err)
				require.NoError(t, file.Truncate(size))
				require.NoError(t, file.Close())
			}
			eval := output.NewLegacyEvaluator("policy", "target", "", nil, nil, nil, nil)
			eval.AddTarget([]provider.AssessmentLog{{
				RequirementID: "requirement",
				Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed}},
			}})
			outDir := filepath.Join(root, "reports")
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, reader.Close()) })
			original := os.Stderr
			os.Stderr = writer
			t.Cleanup(func() { os.Stderr = original })

			writeFormatReports([]string{complytime.OutputFormatPretty,
				complytime.OutputFormatOSCAL}, eval, logPath, outDir, "policy")

			os.Stderr = original
			require.NoError(t, writer.Close())
			warnings, err := io.ReadAll(reader)
			require.NoError(t, err)
			assert.Contains(t, string(warnings), "warning: pretty formatter failed:")
			if failure != "missing" {
				assert.Contains(t, string(warnings), "byte limit exceeded")
			}
			assert.NotContains(t, string(warnings), "warning: oscal formatter failed:")
			markdown, err := filepath.Glob(filepath.Join(outDir, "report-*.md"))
			require.NoError(t, err)
			assert.Empty(t, markdown)
			oscal, err := filepath.Glob(filepath.Join(outDir, "assessment-results-*.json"))
			require.NoError(t, err)
			require.Len(t, oscal, 1, "later formatters must still run")
		})
	}
}
