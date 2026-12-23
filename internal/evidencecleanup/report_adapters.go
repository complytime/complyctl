// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	oscalValidation "github.com/defenseunicorns/go-oscal/src/pkg/validation"
	oscal "github.com/defenseunicorns/go-oscal/src/types/oscal-1-1-3"
	"github.com/gemaraproj/go-gemara"
	"github.com/gemaraproj/go-gemara/gemaraconv"
	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"github.com/complytime/complyctl/internal/reportpublication"
)

const (
	maxReportNesting  = 64
	markdownLogPrefix = "<details>\n<summary>Evaluation Log</summary>\n\n"
	markdownLogSuffix = "\n\n</details>\n"
	markdownLogStart  = markdownLogPrefix + "```yaml\n"
	markdownLogEnd    = "\n```" + markdownLogSuffix
	gemaraNamespace   = "https://github.com/gemaraproj/go-gemara/ns/oscal"
)

type parsedReport struct {
	zeroEvaluations bool
	policy          string
	target          string
	evidence        []gemara.Evidence
	references      []gemara.MappingReference
}

// The writer replaces function-valued steps with strings. Do not decode into
// gemara.EvaluationLog: that would reject real reports or lose their assessments.
type inventoryLog struct {
	Metadata    gemara.Metadata     `json:"metadata"`
	Result      *gemara.Result      `json:"result"`
	Target      gemara.Resource     `json:"target"`
	Evaluations []*inventoryControl `json:"evaluations"`
}

type inventoryControl struct {
	Name        string                 `json:"name"`
	Result      *gemara.Result         `json:"result"`
	Message     string                 `json:"message"`
	Control     gemara.EntryMapping    `json:"control"`
	Assessments []*inventoryAssessment `json:"assessment-logs"`
}

type inventoryAssessment struct {
	Requirement    gemara.EntryMapping    `json:"requirement"`
	Plan           *gemara.EntryMapping   `json:"plan,omitempty"`
	Description    string                 `json:"description"`
	Result         *gemara.Result         `json:"result"`
	Message        string                 `json:"message"`
	Applicability  []string               `json:"applicability"`
	Steps          []string               `json:"steps"`
	StepsExecuted  int64                  `json:"steps-executed,omitempty"`
	Start          gemara.Datetime        `json:"start"`
	End            gemara.Datetime        `json:"end,omitempty"`
	Recommendation string                 `json:"recommendation,omitempty"`
	Confidence     gemara.ConfidenceLevel `json:"confidence-level,omitempty"`
	Evidence       []gemara.Evidence      `json:"evidence,omitempty"`
}

func parseManagedReport(format string, data []byte) (*parsedReport, error) {
	switch format {
	case formatEvaluation:
		return parseInventoryLog(data)
	case formatMarkdown:
		return parseInventoryMarkdown(data)
	case formatOSCAL:
		return parseInventoryOSCAL(data)
	case formatSARIF:
		return parseInventorySARIF(data)
	default:
		return nil, fmt.Errorf("unsupported report adapter %q", format)
	}
}

func parseInventoryLog(data []byte) (*parsedReport, error) {
	var log inventoryLog
	if err := decodeReport(data, &log); err != nil {
		return nil, fmt.Errorf("decode EvaluationLog: %w", err)
	}
	if log.Metadata.Id == "" || log.Metadata.Type != gemara.EvaluationLogArtifact {
		return nil, fmt.Errorf("EvaluationLog policy ID or artifact type is missing/invalid")
	}
	if log.Evaluations == nil || !validReportResult(log.Result) {
		return nil, fmt.Errorf("EvaluationLog evaluations or result is missing/invalid")
	}
	result := &parsedReport{policy: log.Metadata.Id, target: log.Target.Id,
		references: log.Metadata.MappingReferences, zeroEvaluations: len(log.Evaluations) == 0}
	for _, control := range log.Evaluations {
		if err := collectControlEvidence(control, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ValidatePublicationReport validates closed writer output without granting
// cleanup eligibility. SARIF serialization remains publishable, but its cleanup
// adapter still refuses missing evidence provenance.
func ValidatePublicationReport(format string, data []byte) error {
	switch format {
	case reportpublication.FormatJSON:
		if !json.Valid(data) {
			return fmt.Errorf("invalid EvaluationLog JSON")
		}
		_, err := parseInventoryLog(data)
		return err
	case reportpublication.FormatYAML:
		_, err := parseInventoryLog(data)
		return err
	case reportpublication.FormatMarkdown:
		_, err := parseInventoryMarkdown(data)
		return err
	case reportpublication.FormatOSCAL:
		_, err := parseInventoryOSCAL(data)
		return err
	case reportpublication.FormatSARIF:
		if !json.Valid(data) {
			return fmt.Errorf("invalid SARIF JSON")
		}
		return nil
	default:
		return fmt.Errorf("unknown publication format %q", format)
	}
}

func validReportResult(result *gemara.Result) bool {
	return result != nil && *result >= gemara.NotRun && *result <= gemara.Unknown
}

func collectControlEvidence(control *inventoryControl, report *parsedReport) error {
	if control == nil || control.Control.EntryId == "" || !validReportResult(control.Result) {
		return fmt.Errorf("incomplete EvaluationLog control")
	}
	for _, assessment := range control.Assessments {
		if assessment == nil || assessment.Requirement.EntryId == "" {
			return fmt.Errorf("incomplete EvaluationLog assessment")
		}
		if !validReportResult(assessment.Result) {
			return fmt.Errorf("invalid EvaluationLog assessment result")
		}
		report.evidence = append(report.evidence, assessment.Evidence...)
	}
	return nil
}

// lastMarkdownLogStart finds the final writer-shaped embedded-log opener,
// returning its byte offset and backtick fence length. The writer appends the
// log section last, so anchoring on the last opener ignores provider text that
// quotes the delimiter earlier in the findings.
func lastMarkdownLogStart(data []byte) (int, int, bool) {
	end := len(data)
	for end > 0 {
		idx := bytes.LastIndex(data[:end], []byte(markdownLogPrefix))
		if idx < 0 {
			return 0, 0, false
		}
		rest := data[idx+len(markdownLogPrefix):]
		fence := 0
		for fence < len(rest) && rest[fence] == '`' {
			fence++
		}
		if fence >= 3 && bytes.HasPrefix(rest[fence:], []byte("yaml\n")) {
			return idx, fence, true
		}
		end = idx
	}
	return 0, 0, false
}

func parseInventoryMarkdown(data []byte) (*parsedReport, error) {
	log, err := extractInventoryMarkdownLog(data)
	if err != nil {
		return nil, err
	}
	return parseInventoryLog(log)
}

// hasEarlierMarkdownLog scans backwards so each opener uses the nearest
// matching closer. Limit total decoding work even when candidate bodies overlap.
func hasEarlierMarkdownLog(data []byte) bool {
	closings := make(map[int][]int)
	// Exclude only the host writer's separator, not any embedded log bytes.
	// Even the last unmatched opener must prove its trailing body harmless.
	nextOpener := len(bytes.TrimSuffix(data, []byte(reportpublication.MarkdownLogSeparator)))
	remaining := len(data)
	for end := len(data); end > 0; {
		start := bytes.LastIndexByte(data[:end-1], '\n') + 1
		line := data[start:end]
		fence := 0
		for fence < len(line) && line[fence] == '`' {
			fence++
		}
		if fence >= 3 {
			candidates := closings[fence]
			closing := 0
			if len(candidates) > 0 {
				closing = candidates[len(candidates)-1]
			}
			switch {
			case bytes.HasPrefix(data[start+fence:], []byte(markdownLogSuffix)):
				closings[fence] = append(candidates, start)
			case bytes.Equal(line[fence:], []byte("yaml\n")) &&
				bytes.HasSuffix(data[:start], []byte(markdownLogPrefix)):
				prefixStart := start - len(markdownLogPrefix)
				bodyEnd := closing
				if bodyEnd <= end {
					bodyEnd = nextOpener
				}
				nextOpener = prefixStart
				if bodyEnd <= end {
					break
				}
				remaining -= bodyEnd - end
				if remaining < 0 {
					return true
				}
				// An unclosed inline finding may be followed by host Markdown
				// metadata rather than YAML. It is not a standalone log section.
				inlineProse := closing <= end && prefixStart > 0 &&
					data[prefixStart-1] != '\n'
				if ambiguousMarkdownFragment(data[end:bodyEnd], inlineProse) {
					return true
				}
				// A completed quote owns its closer. An incomplete opener
				// farther back must not borrow it. Keep enclosing closers,
				// so a nested quote cannot hide an uncertain outer log.
				if closing > end {
					closings[fence] = candidates[:len(candidates)-1]
				}
			}
		}
		end = start
	}
	return false
}

// ambiguousMarkdownFragment preserves incomplete inline finding text without
// allowing decoded membership or uncertain standalone sections to disappear.
func ambiguousMarkdownFragment(data []byte, inlineProse bool) bool {
	if len(bytes.TrimSpace(data)) == 0 {
		return false
	}
	membership, err := couldContainEvaluationLog(data)
	return membership || (err != nil && !inlineProse)
}

// couldContainEvaluationLog identifies membership-bearing decoded shapes.
// Decode errors let the caller distinguish uncertain sections from inline prose.
func couldContainEvaluationLog(data []byte) (bool, error) {
	var value any
	if err := decodeReport(data, &value); err != nil {
		return false, err
	}
	fields, _ := value.(map[string]any)
	for name, field := range fields {
		switch {
		case strings.EqualFold(name, "evaluations"):
			return true, nil
		case strings.EqualFold(name, "metadata"):
			metadata, _ := field.(map[string]any)
			for key, value := range metadata {
				artifact, _ := value.(string)
				if strings.EqualFold(key, "type") &&
					strings.EqualFold(artifact, gemara.EvaluationLogArtifact.String()) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// extractInventoryMarkdownLog returns the raw EvaluationLog bytes embedded by
// the Markdown writer. It anchors on the last writer-shaped log start and
// requires the matching-length closing fence. Earlier potential logs refuse
// membership, while non-log examples and incomplete lookalikes remain allowed.
func extractInventoryMarkdownLog(data []byte) ([]byte, error) {
	idx, fence, ok := lastMarkdownLogStart(data)
	if !ok {
		return nil, fmt.Errorf("markdown lacks one unambiguous embedded EvaluationLog")
	}
	if idx > 0 && bytes.HasSuffix(data[:idx], []byte(markdownLogPrefix)) {
		return nil, fmt.Errorf("markdown lacks one unambiguous embedded EvaluationLog")
	}
	if hasEarlierMarkdownLog(data[:idx]) {
		return nil, fmt.Errorf("markdown has ambiguous complete embedded EvaluationLogs")
	}
	body := data[idx+len(markdownLogPrefix)+fence+len("yaml\n"):]
	closing := "\n" + strings.Repeat("`", fence) + markdownLogSuffix
	if !bytes.HasSuffix(body, []byte(closing)) {
		return nil, fmt.Errorf("markdown embedded EvaluationLog is incomplete")
	}
	log := body[:len(body)-len(closing)]
	fenceRun := []byte("\n" + strings.Repeat("`", fence))
	if bytes.Contains(log, []byte(markdownLogPrefix)) ||
		bytes.Contains(log, fenceRun) || bytes.HasPrefix(log, fenceRun[1:]) {
		return nil, fmt.Errorf("markdown embedded EvaluationLog has an ambiguous fence")
	}
	return log, nil
}

// decodeReport rejects unknown fields, duplicate keys, aliases, extra documents,
// and excessive nesting before typed decoding. Unknown schema variants must not
// silently erase reference fields. Reuse the vendored YAML parser for JSON too.
func decodeReport(data []byte, target any) error {
	if err := validateReportSyntax(data); err != nil {
		return err
	}
	converted, err := yaml.YAMLToJSON(data)
	if err != nil {
		return fmt.Errorf("normalize report serialization: %w", err)
	}
	if err := validateReportFields(converted); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(converted))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode typed report: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing report content: %v", err)
	}
	return nil
}

func validateReportSyntax(data []byte) error {
	if len(data) > maxReportBytes {
		return fmt.Errorf("report byte limit exceeded")
	}
	depth := 0
	// Columns of the open block collections. The lexer's IndentLevel falls by
	// at most one per dedent, so it grows with every entry of a list.
	var blockColumns []int
	var prev *token.Token
	for _, item := range lexer.Tokenize(string(data)) {
		switch item.Type {
		case token.AnchorType, token.AliasType:
			return fmt.Errorf("report aliases/anchors are unsupported")
		case token.MappingStartType, token.SequenceStartType:
			depth++
		case token.MappingEndType, token.SequenceEndType:
			depth--
		}
		if depth == 0 {
			if column, ok := blockColumn(item, prev); ok {
				blockColumns = openBlockAt(blockColumns, column)
				if len(blockColumns) > maxReportNesting {
					return fmt.Errorf("report indentation nesting limit exceeded")
				}
			}
		}
		if depth+len(blockColumns) > maxReportNesting {
			return fmt.Errorf("report nesting limit exceeded")
		}
		prev = item
	}
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return fmt.Errorf("parse report syntax: %w", err)
	}
	if len(file.Docs) != 1 {
		return fmt.Errorf("expected exactly one report document")
	}
	return nil
}

// blockColumn returns the column at which a block collection entry starts:
// a sequence entry's dash, or the key in front of a mapping value.
func blockColumn(item, prev *token.Token) (int, bool) {
	switch item.Type {
	case token.SequenceEntryType:
		return item.Position.Column, true
	case token.MappingValueType:
		if prev != nil {
			return prev.Position.Column, true
		}
	}
	return 0, false
}

// openBlockAt closes the block collections indented deeper than column and
// opens a new one if column is deeper than the innermost one left.
func openBlockAt(columns []int, column int) []int {
	for len(columns) > 0 && columns[len(columns)-1] > column {
		columns = columns[:len(columns)-1]
	}
	if len(columns) == 0 || columns[len(columns)-1] < column {
		columns = append(columns, column)
	}
	return columns
}

func parseInventorySARIF(data []byte) (*parsedReport, error) {
	var report gemaraconv.SarifReport
	if err := decodeReport(data, &report); err != nil {
		return nil, fmt.Errorf("decode SARIF: %w", err)
	}
	if report.Version != "2.1.0" || len(report.Runs) != 1 {
		return nil, fmt.Errorf("unsupported SARIF version or runs")
	}
	// ToSARIF omits policy, target, and every evidence mapping, and uses the
	// constant file:///scan URI. Even a unique alert projection is not provenance:
	// passed assessments are omitted and another log may have been overwritten.
	// Per FR-015, reject unbounded scope instead of guessing from alert/filename
	// similarity. This also applies to empty (all-passing) SARIF reports.
	return nil, fmt.Errorf("SARIF has no originating EvaluationLog/evidence provenance; " +
		"possible relationships are unbounded; workspace cleanup is blocked")
}

func parseInventoryOSCAL(data []byte) (*parsedReport, error) {
	var document oscal.OscalModels
	if err := decodeReport(data, &document); err != nil {
		return nil, fmt.Errorf("decode OSCAL: %w", err)
	}
	validator, err := oscalValidation.NewValidatorDesiredVersion(document, oscal.Version)
	if err != nil {
		return nil, fmt.Errorf("create OSCAL report validator: %w", err)
	}
	if err := validator.Validate(); err != nil {
		return nil, fmt.Errorf("validate OSCAL report: %w", err)
	}
	assessment := document.AssessmentResults
	if assessment == nil || len(assessment.Results) != 1 {
		return nil, fmt.Errorf("OSCAL requires one complete assessment-results document")
	}
	result := assessment.Results[0]
	policy, ok := strings.CutPrefix(result.Title, "Evaluation: ")
	if !ok || policy == "" || result.Description != "Results from Gemara EvaluationLog "+policy {
		return nil, fmt.Errorf("OSCAL lacks recognized EvaluationLog identity")
	}
	if assessment.Metadata.Title != "Assessment Results: "+policy {
		return nil, fmt.Errorf("OSCAL policy identities disagree")
	}
	parsed := &parsedReport{policy: policy}
	if err := collectOSCALReferences(assessment.BackMatter, parsed); err != nil {
		return nil, err
	}
	if err := collectOSCALEvidence(result, parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func collectOSCALReferences(backMatter *oscal.BackMatter, parsed *parsedReport) error {
	if backMatter == nil || backMatter.Resources == nil {
		return nil
	}
	for _, resource := range *backMatter.Resources {
		props, err := oscalProperties(resource.Props)
		if err != nil {
			return err
		}
		reference := gemara.MappingReference{Id: props["id"], Title: resource.Title,
			Description: resource.Description}
		if resource.Rlinks != nil {
			links := *resource.Rlinks
			if len(links) != 1 {
				return fmt.Errorf("OSCAL mapping-reference links are ambiguous")
			}
			reference.Url = links[0].Href
		}
		parsed.references = append(parsed.references, reference)
	}
	return nil
}

func collectOSCALEvidence(result oscal.Result, parsed *parsedReport) error {
	if result.LocalDefinitions == nil || result.LocalDefinitions.InventoryItems == nil {
		return fmt.Errorf("OSCAL target inventory is missing")
	}
	items := *result.LocalDefinitions.InventoryItems
	if len(items) != 1 {
		return fmt.Errorf("OSCAL target inventory is ambiguous")
	}
	target, err := oscalProperties(items[0].Props)
	if err != nil {
		return err
	}
	var found bool
	parsed.target, found = target["gemara-resource-id"]
	if !found {
		return fmt.Errorf("OSCAL target identity is missing")
	}
	if result.Observations == nil {
		return fmt.Errorf("OSCAL observation inventory is missing")
	}
	for _, observation := range *result.Observations {
		if err := collectOSCALObservation(observation, parsed); err != nil {
			return err
		}
	}
	return nil
}

func collectOSCALObservation(observation oscal.Observation, parsed *parsedReport) error {
	props, err := oscalProperties(observation.Props)
	if err != nil {
		return err
	}
	if props["control-id"] == "" || props["requirement-id"] == "" || props["result"] == "" {
		return fmt.Errorf("OSCAL observation lacks typed assessment identity")
	}
	if observation.RelevantEvidence == nil {
		return nil
	}
	for _, item := range *observation.RelevantEvidence {
		if item.Href != "" {
			return fmt.Errorf("OSCAL evidence href is unsupported; possible scope is unbounded")
		}
		props, err := oscalProperties(item.Props)
		if err != nil {
			return err
		}
		if err := validateOSCALEvidenceProperties(props); err != nil {
			return err
		}
		parsed.evidence = append(parsed.evidence, gemara.Evidence{
			Id: props["id"], Type: gemara.EvidenceType(props["type"]),
			Source: gemara.EvidenceMapping{ReferenceId: props["source-reference-id"],
				Coordinate: props["source-coordinate"], EntryId: props["source-entry-id"],
				Digest: props["source-digest"]},
		})
	}
	return nil
}

func validateOSCALEvidenceProperties(properties map[string]string) error {
	for name := range properties {
		switch name {
		case "id", "type", "collected-at", "source-reference-id", "source-coordinate",
			"source-entry-id", "source-digest":
		default:
			return fmt.Errorf("unsupported OSCAL evidence property %q", name)
		}
	}
	return nil
}

func oscalProperties(properties *[]oscal.Property) (map[string]string, error) {
	result := make(map[string]string)
	if properties == nil {
		return result, nil
	}
	for _, property := range *properties {
		if property.Ns != gemaraNamespace {
			return nil, fmt.Errorf("unsupported OSCAL property namespace %q", property.Ns)
		}
		if _, duplicate := result[property.Name]; duplicate {
			return nil, fmt.Errorf("duplicate OSCAL property %q", property.Name)
		}
		result[property.Name] = property.Value
	}
	return result, nil
}
