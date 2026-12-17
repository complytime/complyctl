// SPDX-License-Identifier: Apache-2.0

// Package reportpublication defines first-party report publication bindings.
// It opens no filesystem paths and makes no provider allocation claims.
package reportpublication

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Publication schema and bounded-input constants are shared by writers/readers.
const (
	// SchemaVersion identifies the first-party publication schema.
	SchemaVersion = 1
	// Directory is the only managed publication metadata directory.
	Directory = ".complytime/coordination/report-publications"
	// ReportDirectory confines manifest report paths to managed host outputs.
	ReportDirectory = ".complytime/scan"
	// MaxBytes bounds each manifest read.
	MaxBytes = 8 << 20
	// MaxReportBytes bounds a single report body read. Reports embed full
	// EvaluationLogs and may legitimately exceed MaxBytes, which bounds the
	// manifest metadata alone.
	MaxReportBytes = 64 << 20
	// MaxInventoryBytes bounds the combined report/metadata inventory.
	MaxInventoryBytes = 256 << 20
	// MaxEntries bounds report/publication enumeration and manifest membership.
	MaxEntries = 10000
	// FormatJSON identifies a JSON EvaluationLog.
	FormatJSON = "evaluation-log-json"
	// FormatYAML identifies a YAML EvaluationLog.
	FormatYAML = "evaluation-log-yaml"
	// FormatMarkdown identifies Markdown containing an embedded EvaluationLog.
	FormatMarkdown = "markdown"
	// MarkdownLogSeparator introduces the final embedded log section.
	MarkdownLogSeparator = "---\n\n"
	// FormatOSCAL identifies an OSCAL assessment-results report.
	FormatOSCAL = "oscal"
	// FormatSARIF identifies SARIF serialization, not cleanup eligibility.
	FormatSARIF  = "sarif"
	scanIDLength = 32
)

// Report binds exactly one successfully closed writer output to its full bytes.
type Report struct {
	Path   string `json:"path"`
	Format string `json:"format"`
	SHA256 string `json:"sha256"`
}

// Manifest describes only the listed successful reports, not requested formats
// or provider-created files. StartedAt is the existing activity's single start.
type Manifest struct {
	SchemaVersion int       `json:"schema_version"`
	ScanID        string    `json:"scan_id"`
	StartedAt     time.Time `json:"started_at"`
	Reports       []Report  `json:"reports"`
}

// Digest computes a content binding, not authentication of a workspace owner.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ValidID accepts the existing activity's 128-bit lowercase hexadecimal ID.
func ValidID(id string) bool { return lowerHex(id, scanIDLength) }

func lowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, c := range value {
		if c >= '0' && c <= '9' {
			continue
		}
		if c < 'a' || c > 'f' {
			return false
		}
	}
	return true
}

// ReportFormat validates exact new-manifest path spelling and a managed name.
// This strict new format does not narrow legacy evidence path-byte handling.
func ReportFormat(value string) (string, error) {
	if !utf8.ValidString(value) || strings.ContainsRune(value, '\\') ||
		path.Clean(value) != value || path.Dir(value) != ReportDirectory {
		return "", fmt.Errorf("noncanonical managed report path %q", value)
	}
	for _, c := range value {
		if unicode.IsControl(c) {
			return "", fmt.Errorf("control in report path %q", value)
		}
	}
	name := path.Base(value)
	switch {
	case strings.HasPrefix(name, "evaluation-log-") && strings.HasSuffix(name, ".json"):
		return FormatJSON, nil
	case strings.HasPrefix(name, "evaluation-log-") && strings.HasSuffix(name, ".yaml"):
		return FormatYAML, nil
	case strings.HasPrefix(name, "report-") && strings.HasSuffix(name, ".md"):
		return FormatMarkdown, nil
	case strings.HasPrefix(name, "assessment-results-") && strings.HasSuffix(name, ".json"):
		return FormatOSCAL, nil
	case strings.HasPrefix(name, "scan-") && strings.HasSuffix(name, ".sarif.json"):
		return FormatSARIF, nil
	default:
		return "", fmt.Errorf("unrecognized managed report path %q", value)
	}
}

// Validate checks required values and complete, nonduplicated report bindings.
func (m Manifest) Validate() error {
	if m.SchemaVersion != SchemaVersion || !ValidID(m.ScanID) || m.StartedAt.IsZero() {
		return fmt.Errorf("invalid publication version, identity, or start")
	}
	_, offset := m.StartedAt.Zone()
	if offset != 0 || len(m.Reports) == 0 || len(m.Reports) > MaxEntries {
		return fmt.Errorf("publication requires UTC start and bounded nonempty reports")
	}
	seen := make(map[string]bool, len(m.Reports))
	for _, report := range m.Reports {
		format, err := ReportFormat(report.Path)
		if err != nil {
			return err
		}
		if format != report.Format || !lowerHex(report.SHA256, sha256.Size*2) || seen[report.Path] {
			return fmt.Errorf("invalid/duplicate report binding %q", report.Path)
		}
		seen[report.Path] = true
	}
	return nil
}

// Encode validates and serializes one manifest with a terminal newline.
func Encode(m Manifest) ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("encode report publication: %w", err)
	}
	if len(data)+1 > MaxBytes {
		return nil, fmt.Errorf("publication byte limit exceeded")
	}
	return append(data, '\n'), nil
}

// Parse rejects unknown/duplicate/noncanonical fields before typed decoding.
func Parse(data []byte) (*Manifest, error) {
	if len(data) > MaxBytes || !utf8.Valid(data) || !json.Valid(data) {
		return nil, fmt.Errorf("invalid or oversized publication JSON")
	}
	if err := validateSurrogates(data); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := validateObject(decoder, false); err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("decode report publication: %w", err)
	}
	// time.Time accepts offsets; the wire contract requires an actual Z spelling.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	var started string
	if err := json.Unmarshal(fields["started_at"], &started); err != nil ||
		!strings.HasSuffix(started, "Z") {
		return nil, fmt.Errorf("publication start must use UTC Z")
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}
