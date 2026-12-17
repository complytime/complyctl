// SPDX-License-Identifier: Apache-2.0

package output

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gemaraproj/go-gemara"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/reportpublication"
)

// Markdown generates a human-readable compliance report in Markdown format.
type Markdown struct {
	policyID      string
	evalLog       *gemara.EvaluationLog
	embedLog      bool
	evaluationLog string
}

// NewMarkdown creates a Markdown report generator for the given policy and evaluation log.
func NewMarkdown(policyID string, evalLog *gemara.EvaluationLog) *Markdown {
	return &Markdown{
		policyID: policyID,
		evalLog:  evalLog,
		embedLog: false,
	}
}

// SetEmbedEvaluationLog enables embedding of the raw evaluation log YAML in the report.
func (m *Markdown) SetEmbedEvaluationLog(path string) {
	m.embedLog = true
	m.evaluationLog = path
}

// resultEmoji maps a gemara.Result to its corresponding status emoji constant.
func resultEmoji(r gemara.Result) string {
	switch r {
	case gemara.Passed:
		return complytime.StatusPassed
	case gemara.Failed:
		return complytime.StatusFailed
	case gemara.NotApplicable, gemara.NotRun:
		return complytime.StatusSkipped
	case gemara.Unknown, gemara.NeedsReview:
		return complytime.StatusError
	default:
		return complytime.StatusError
	}
}

type summaryCounts struct {
	passed        int
	failed        int
	needsReview   int
	notApplicable int
	notRun        int
	unknown       int
}

func (s summaryCounts) total() int {
	return s.passed + s.failed + s.needsReview + s.notApplicable + s.notRun + s.unknown
}

func (s summaryCounts) applicable() int {
	return s.total() - s.notApplicable - s.notRun
}

func computeSummaryCounts(evals []*gemara.ControlEvaluation) summaryCounts {
	var c summaryCounts
	for _, ce := range evals {
		for _, al := range ce.AssessmentLogs {
			switch al.Result {
			case gemara.Passed:
				c.passed++
			case gemara.Failed:
				c.failed++
			case gemara.NeedsReview:
				c.needsReview++
			case gemara.NotApplicable:
				c.notApplicable++
			case gemara.NotRun:
				c.notRun++
			case gemara.Unknown:
				c.unknown++
			}
		}
	}
	return c
}

type finding struct {
	controlID      string
	requirementID  string
	result         gemara.Result
	message        string
	recommendation string
	confidence     gemara.ConfidenceLevel
	evidence       []gemara.Evidence
}

func collectFindings(evals []*gemara.ControlEvaluation) []finding {
	var findings []finding
	for _, ce := range evals {
		for _, al := range ce.AssessmentLogs {
			if al.Result == gemara.Passed {
				continue
			}
			findings = append(findings, finding{
				controlID:      ce.Name,
				requirementID:  al.Requirement.EntryId,
				result:         al.Result,
				message:        al.Message,
				recommendation: al.Recommendation,
				confidence:     al.ConfidenceLevel,
				evidence:       al.Evidence,
			})
		}
	}
	slices.SortStableFunc(findings, func(a, b finding) int {
		return sortPriority(a.result) - sortPriority(b.result)
	})
	return findings
}

// Write generates the markdown report and writes it to outDir.
func (m *Markdown) Write(outDir string) (string, error) {
	now := time.Now()
	var sb strings.Builder

	m.writeSummary(&sb, now)
	m.writeControlsTable(&sb)
	m.writeFindings(&sb)
	if err := m.writeEvaluationLog(&sb); err != nil {
		return "", fmt.Errorf("failed to embed evaluation log: %w", err)
	}
	if sb.Len() > reportpublication.MaxReportBytes {
		return "", fmt.Errorf("rendered Markdown report byte limit exceeded (%d bytes)",
			reportpublication.MaxReportBytes)
	}
	filename := BuildReportFilename("report", m.policyID, m.evalLog.Target.Id, "md")
	return writeMarkdownReport(outDir, filename, []byte(sb.String()))
}

// Keep publication separate from assembly so embedding failures cannot publish
// an incomplete Markdown report or create its output directory.
func writeMarkdownReport(outDir, filename string, data []byte) (string, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}
	path := filepath.Join(outDir, filename)
	if err := writeReportFile(path, data); err != nil {
		return "", fmt.Errorf("failed to write markdown report: %w", err)
	}

	return path, nil
}

// markdownDisplayText keeps continuation lines inside their display context,
// so provider/catalog text cannot impersonate the host's embedded-log section.
// The authoritative embedded log bypasses this helper and remains byte-exact.
func markdownDisplayText(value string) string {
	return strings.ReplaceAll(value, "\n", "\n  ")
}

func (m *Markdown) writeSummary(sb *strings.Builder, now time.Time) {
	fmt.Fprintf(sb, "# Compliance Scan Report: %s\n\n", markdownDisplayText(m.policyID))

	targetID := m.evalLog.Target.Id
	if targetID == "" {
		targetID = "-"
	}

	toolName := m.evalLog.Metadata.Author.Name
	if toolName == "" {
		toolName = "-"
	}
	toolVersion := m.evalLog.Metadata.Author.Version
	if toolVersion != "" {
		toolName = toolName + " " + toolVersion
	}

	fmt.Fprintf(sb, "| Field | Value |\n")
	fmt.Fprintf(sb, "|-------|-------|\n")
	fmt.Fprintf(sb, "| Policy | %s |\n", markdownDisplayText(m.policyID))
	fmt.Fprintf(sb, "| Target | %s |\n", markdownDisplayText(targetID))
	fmt.Fprintf(sb, "| Tool | %s |\n", markdownDisplayText(toolName))
	fmt.Fprintf(sb, "| Result | %s |\n", m.evalLog.Result.String())
	fmt.Fprintf(sb, "| Date | %s |\n\n", now.Format(time.RFC3339))

	counts := computeSummaryCounts(m.evalLog.Evaluations)
	applicable := counts.applicable()
	passRate := 0
	if applicable > 0 {
		passRate = counts.passed * 100 / applicable
	}

	fmt.Fprintf(sb, "**Overall: %s -- %d%% pass rate (%d/%d applicable)**\n\n",
		m.evalLog.Result.String(), passRate, counts.passed, applicable)

	fmt.Fprintf(sb, "| %s Passed | %s Failed | %s Needs Review | %s Unknown | %s N/A | %s Not Run | Total |\n",
		complytime.StatusPassed, complytime.StatusFailed, complytime.StatusError,
		complytime.StatusError, complytime.StatusSkipped, complytime.StatusSkipped)
	fmt.Fprintf(sb, "|--------|--------|--------------|---------|-----|---------|-------|\n")
	fmt.Fprintf(sb, "| %d | %d | %d | %d | %d | %d | %d |\n\n",
		counts.passed, counts.failed, counts.needsReview,
		counts.unknown, counts.notApplicable, counts.notRun, counts.total())
}

func (m *Markdown) writeControlsTable(sb *strings.Builder) {
	fmt.Fprintf(sb, "## Controls\n\n")
	fmt.Fprintf(sb, "| Control / Requirement | Result | Message |\n")
	fmt.Fprintf(sb, "|-----------------------|--------|---------|\n")

	for _, ce := range m.evalLog.Evaluations {
		fmt.Fprintf(sb, "| **%s** | **%s %s** | %s |\n",
			markdownDisplayText(ce.Name), resultEmoji(ce.Result), ce.Result.String(),
			markdownDisplayText(ce.Message))
		for _, al := range ce.AssessmentLogs {
			fmt.Fprintf(sb, "| &nbsp;&nbsp;%s | %s %s | |\n",
				markdownDisplayText(al.Requirement.EntryId), resultEmoji(al.Result), al.Result.String())
		}
	}
	sb.WriteString("\n")
}

func (m *Markdown) writeFindings(sb *strings.Builder) {
	findings := collectFindings(m.evalLog.Evaluations)

	fmt.Fprintf(sb, "## Findings\n\n")

	if len(findings) == 0 {
		sb.WriteString("No findings.\n\n")
		return
	}

	var currentResult gemara.Result
	firstGroup := true
	for _, f := range findings {
		if firstGroup || f.result != currentResult {
			currentResult = f.result
			firstGroup = false
			fmt.Fprintf(sb, "### %s %s\n\n", resultEmoji(currentResult), currentResult.String())
		}

		fmt.Fprintf(sb, "#### %s -- %s\n\n", markdownDisplayText(f.requirementID), f.result.String())
		fmt.Fprintf(sb, "- **Control**: %s\n", markdownDisplayText(f.controlID))
		fmt.Fprintf(sb, "- **Message**: %s\n", markdownDisplayText(f.message))

		if f.confidence != gemara.Undetermined {
			fmt.Fprintf(sb, "- **Confidence**: %s\n", f.confidence.String())
		}

		if f.recommendation != "" {
			fmt.Fprintf(sb, "- **Recommendation**: %s\n", markdownDisplayText(f.recommendation))
		}

		if len(f.evidence) > 0 {
			fmt.Fprintf(sb, "\n<details>\n<summary>Evidence (%d items)</summary>\n\n",
				len(f.evidence))
			for _, ev := range f.evidence {
				label := ev.Description
				if label == "" {
					label = ev.Id
				}
				meta := formatEvidenceMeta(ev)
				if meta != "" {
					fmt.Fprintf(sb, "- %s (%s)\n", markdownDisplayText(label), markdownDisplayText(meta))
				} else {
					fmt.Fprintf(sb, "- %s\n", markdownDisplayText(label))
				}
				if p, ok := ev.Payload.(string); ok && p != "" {
					fmt.Fprintf(sb, "\n  ```\n  %s\n  ```\n\n", markdownDisplayText(p))
				}
			}
			sb.WriteString("\n</details>\n")
		}

		sb.WriteString("\n")
	}
}

func formatEvidenceMeta(ev gemara.Evidence) string {
	var parts []string
	if string(ev.Type) != "" {
		parts = append(parts, string(ev.Type))
	}
	if string(ev.CollectedAt) != "" {
		parts = append(parts, "collected: "+string(ev.CollectedAt))
	}
	// Append source provenance when reference-id is present.
	// Shows "source: <ref> @ <coord>" when both fields are set,
	// or "source: <ref>" when only reference-id is available.
	if ev.Source.ReferenceId != "" {
		src := "source: " + ev.Source.ReferenceId
		if ev.Source.Coordinate != "" {
			src += " @ " + ev.Source.Coordinate
		}
		parts = append(parts, src)
	}
	return strings.Join(parts, ", ")
}

// markdownLogFence returns the smallest fence of at least three backticks
// absent from the embedded log, without repeatedly rescanning long runs.
func markdownLogFence(data []byte) string {
	longest := 2
	run := 0
	for _, value := range data {
		if value != '`' {
			run = 0
			continue
		}
		run++
		if run > longest {
			longest = run
		}
	}
	return strings.Repeat("`", longest+1)
}

func readMarkdownEvaluationLog(path string) (data []byte, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open evaluation log: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	data, err = reportpublication.ReadBounded(file, reportpublication.MaxReportBytes)
	if err != nil {
		return nil, fmt.Errorf("read evaluation log: %w", err)
	}
	return data, nil
}

func (m *Markdown) writeEvaluationLog(sb *strings.Builder) error {
	if !m.embedLog || m.evaluationLog == "" {
		return nil
	}

	data, err := readMarkdownEvaluationLog(m.evaluationLog)
	if err != nil {
		return err
	}

	fence := markdownLogFence(data)
	sb.WriteString(reportpublication.MarkdownLogSeparator)
	sb.WriteString("<details>\n<summary>Evaluation Log</summary>\n\n")
	sb.WriteString(fence)
	sb.WriteString("yaml\n")
	sb.WriteString(string(data))
	sb.WriteString("\n")
	sb.WriteString(fence)
	sb.WriteString("\n\n</details>\n")
	return nil
}
