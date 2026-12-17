// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package evidencecleanup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/reportpublication"
)

func TestMarkdownMembership_QuotedYAMLExamplesRemainPublishable(t *testing.T) {
	workspace := t.TempDir()
	requirePreviewSupport(t, workspace)
	evaluation := addGroupEvaluation(t, workspace, "opa", "linked", groupOldStart)
	eval := fixtureEvaluator("policy", "target", filepath.Join(evaluation, "first.json"))
	logPath, err := eval.Write(t.TempDir(), "json")
	require.NoError(t, err)
	log, err := os.ReadFile(logPath)
	require.NoError(t, err)

	// Both examples use the same fence; each opener must pair with its own closer.
	firstExample := markdownLogStart + "example: true" + markdownLogEnd
	secondExample := markdownLogStart + "metadata:\n  name: sample" + markdownLogEnd
	incomplete := markdownLogStart + "unfinished quoted findings\n"
	content := []byte(incomplete + "\n" + firstExample + "\n" + secondExample + "\n" +
		markdownLogStart + string(log) + markdownLogEnd)
	require.NoError(t, ValidatePublicationReport(reportpublication.FormatMarkdown, content))
	got, err := extractInventoryMarkdownLog(content)
	require.NoError(t, err)
	assert.Equal(t, log, got)

	report := filepath.Join(reportDirectory, "report-examples.md")
	root, err := os.OpenRoot(workspace)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, root.Close()) })
	require.NoError(t, root.MkdirAll(reportDirectory, 0o700))
	require.NoError(t, root.WriteFile(report, content, 0o600))
	inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
	require.NoError(t, err)
	require.Len(t, inventory.Reports, 1)
	assert.Equal(t, report, inventory.Reports[0].Path)
}

func TestMarkdownMembership_MultipleCompleteLogsRefuseBeforeMutation(t *testing.T) {
	for _, fence := range []string{"```", "`````"} {
		t.Run(fence, func(t *testing.T) {
			workspace := t.TempDir()
			requirePreviewSupport(t, workspace)
			first := addGroupEvaluation(t, workspace, "opa", "hidden", groupOldStart)
			last := addGroupEvaluation(t, workspace, "ampel", "visible", groupOldStart)
			orphan := addGroupEvaluation(t, workspace, "openscap", "orphan", groupOldStart)
			var sections []string
			for i, evaluation := range []string{first, last} {
				dir := t.TempDir()
				eval := fixtureEvaluator("policy", "target", filepath.Join(evaluation, "first.json"))
				path, err := eval.Write(dir, "json")
				require.NoError(t, err)
				log, err := os.ReadFile(path)
				require.NoError(t, err)
				sectionFence := fence
				if i == 1 {
					sectionFence = "````"
				}
				sections = append(sections, markdownLogPrefix+sectionFence+"yaml\n"+
					string(log)+"\n"+sectionFence+markdownLogSuffix)
			}
			report := filepath.Join(reportDirectory, "report-ambiguous.md")
			root, err := os.OpenRoot(workspace)
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, root.Close()) })
			require.NoError(t, root.MkdirAll(reportDirectory, 0o700))
			quoted := markdownLogPrefix + fence + "yaml\nexample: true\n" +
				fence + markdownLogSuffix
			content := strings.Join(sections, "\n"+quoted+"\n")
			require.NoError(t, root.WriteFile(report, []byte(content), 0o600))
			before := groupSnapshot(t, workspace)

			_, err = parseInventoryMarkdown([]byte(content))
			require.ErrorContains(t, err, "ambiguous")
			inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
			require.Error(t, err)
			assert.Nil(t, inventory)
			preview, err := Preview(previewOptions(t, workspace))
			require.Error(t, err)
			assert.Nil(t, preview)
			assert.Equal(t, CodeDiscovery, PreviewOutcome(preview, err).Error.Code)
			result, err := Run(executionOptions(t, workspace))
			require.Error(t, err)
			assert.Nil(t, result)
			outcome := ExecutionOutcome(result, err)
			assert.Equal(t, CodeDiscovery, outcome.Error.Code)
			assert.Empty(t, outcome.RemovedPaths)
			for _, evaluation := range []string{first, last, orphan} {
				assert.DirExists(t, filepath.Join(workspace, evaluation))
			}
			assert.Equal(t, before, groupSnapshot(t, workspace))
		})
	}
}

func TestExtractInventoryMarkdownLog_IncompleteLookalikesRemainAllowed(t *testing.T) {
	log := "unchanged: true\n"
	final := markdownLogStart + log + markdownLogEnd
	for _, lookalike := range []string{
		markdownLogPrefix + "not a fence\n",
		markdownLogStart + "unfinished findings\n",
		markdownLogPrefix + "`````yaml\nfindings\n````" + markdownLogSuffix,
		"`````" + markdownLogSuffix + markdownLogPrefix + "`````yaml\nunfinished\n",
	} {
		t.Run(lookalike, func(t *testing.T) {
			got, err := extractInventoryMarkdownLog([]byte(lookalike + "\n" + final))
			require.NoError(t, err)
			assert.Equal(t, log, string(got))
		})
	}
	extracted, err := extractInventoryMarkdownLog([]byte(markdownLogStart +
		"unfinished findings\n" + reportpublication.MarkdownLogSeparator + final))
	require.NoError(t, err, "the host section separator is not part of a quoted finding")
	assert.Equal(t, log, string(extracted))
	extracted, err = extractInventoryMarkdownLog([]byte(markdownLogStart + final))
	require.NoError(t, err, "an empty adjacent opener is only a delimiter lookalike")
	assert.Equal(t, log, string(extracted))
	extracted, err = extractInventoryMarkdownLog([]byte(markdownLogStart + "\n" + final))
	require.NoError(t, err, "an empty incomplete finding cannot carry membership")
	assert.Equal(t, log, string(extracted))
}

func TestExtractInventoryMarkdownLog_RefusesUncertainEarlierSections(t *testing.T) {
	for _, body := range []string{
		"evaluations: incomplete",
		"metadata:\n  type: EvaluationLog",
		"example: [unfinished",
		"evaluations: incomplete\n" + markdownLogStart + "example: true" + markdownLogEnd,
		"evaluations:\n  - name: outer\n" + markdownLogStart + "example: true",
		"example: [unfinished\n" + markdownLogStart + "example: true",
	} {
		t.Run(body, func(t *testing.T) {
			first := markdownLogStart + body + markdownLogEnd
			final := markdownLogStart + "unchanged: true\n" + markdownLogEnd
			log, err := extractInventoryMarkdownLog([]byte(first + "\n" + final))
			require.ErrorContains(t, err, "ambiguous")
			assert.Nil(t, log)
		})
	}
}

func TestMarkdownMembership_UnclosedSectionsRefuseBeforeMutation(t *testing.T) {
	tests := []struct {
		name   string
		inner  string
		inline bool
	}{
		{"borrowed closer", markdownLogStart + "example: true" + markdownLogEnd, false},
		{"single unclosed", "", false},
		{"same-fence unclosed", markdownLogStart + "unfinished\n", false},
		{"different-fence unclosed", markdownLogPrefix + "`````yaml\nunfinished\n", false},
		{"inline membership", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			workspace := t.TempDir()
			requirePreviewSupport(t, workspace)
			hidden := addGroupEvaluation(t, workspace, "opa", "hidden", groupOldStart)
			visible := addGroupEvaluation(t, workspace, "ampel", "visible", groupOldStart)
			orphan := addGroupEvaluation(t, workspace, "openscap", "orphan", groupOldStart)
			var logs []string
			for _, evaluation := range []string{hidden, visible} {
				eval := fixtureEvaluator("policy", "target", filepath.Join(evaluation, "first.json"))
				path, err := eval.Write(t.TempDir(), "json")
				require.NoError(t, err)
				data, err := os.ReadFile(path)
				require.NoError(t, err)
				logs = append(logs, string(data))
			}
			earlier := markdownLogStart + logs[0] + "\n" + tt.inner
			if tt.inline {
				earlier = "finding " + earlier
			}
			final := markdownLogStart + logs[1] + markdownLogEnd
			content := []byte(earlier + reportpublication.MarkdownLogSeparator + final)
			report := filepath.Join(reportDirectory, "report-unclosed.md")
			root, err := os.OpenRoot(workspace)
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, root.Close()) })
			require.NoError(t, root.MkdirAll(reportDirectory, 0o700))
			require.NoError(t, root.WriteFile(report, content, 0o600))
			before := groupSnapshot(t, workspace)

			extracted, err := extractInventoryMarkdownLog(content)
			require.ErrorContains(t, err, "ambiguous")
			assert.Nil(t, extracted)
			inventory, err := InventoryReports(DiscoveryOptions{Workspace: workspace})
			require.ErrorContains(t, err, "ambiguous")
			assert.Nil(t, inventory)
			preview, err := Preview(previewOptions(t, workspace))
			require.Error(t, err)
			assert.Nil(t, preview)
			assert.Equal(t, CodeDiscovery, PreviewOutcome(preview, err).Error.Code)
			result, err := Run(executionOptions(t, workspace))
			require.Error(t, err)
			assert.Nil(t, result)
			outcome := ExecutionOutcome(result, err)
			assert.Equal(t, CodeDiscovery, outcome.Error.Code)
			assert.Empty(t, outcome.RemovedPaths)
			for _, evaluation := range []string{hidden, visible, orphan} {
				assert.DirExists(t, filepath.Join(workspace, evaluation))
			}
			assert.Equal(t, before, groupSnapshot(t, workspace))
		})
	}
}

func TestAmbiguousMarkdownFragment_ClassifiesMembershipAndInlineProse(t *testing.T) {
	tests := []struct {
		name        string
		data        string
		inlineProse bool
		ambiguous   bool
	}{
		{"empty standalone", "\n ", false, false},
		{"harmless mapping", "example: true", false, false},
		{"harmless scalar", "unfinished findings", false, false},
		{"harmless metadata", "metadata:\n  name: sample", false, false},
		{"evaluations", "evaluations: []", false, true},
		{"inline evaluations", "evaluations: []", true, true},
		{"escaped evaluations", `{"\u0065valuations":[]}`, true, true},
		{"artifact type", "metadata:\n  type: EvaluationLog", false, true},
		{"malformed standalone", "example: [unfinished", false, true},
		{"unclosed inline prose", "example: [unfinished", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.ambiguous, ambiguousMarkdownFragment([]byte(tt.data), tt.inlineProse))
		})
	}
}

func TestExtractInventoryMarkdownLog_RefusesOverlappingDecodeBudget(t *testing.T) {
	const paddingBytes = 1024
	inner := markdownLogStart + strings.Repeat("a", paddingBytes) + markdownLogEnd
	earlier := markdownLogStart + "example: true\n" + inner + markdownLogEnd
	final := markdownLogStart + "unchanged: true\n" + markdownLogEnd
	log, err := extractInventoryMarkdownLog([]byte(earlier + "\n" + final))
	require.ErrorContains(t, err, "ambiguous")
	assert.Nil(t, log, "overlapping sections must not multiply report decoding work")
}
