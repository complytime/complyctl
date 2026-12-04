// SPDX-License-Identifier: Apache-2.0

package reportpublication

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validManifest() Manifest {
	return Manifest{SchemaVersion: 1, ScanID: strings.Repeat("a", 32),
		StartedAt: time.Date(2026, 10, 1, 12, 0, 0, 123, time.UTC),
		Reports: []Report{{Path: ReportDirectory + "/evaluation-log-policy.json",
			Format: FormatJSON, SHA256: Digest([]byte("report"))}}}
}

func TestParse_ExactWireContract(t *testing.T) {
	m := validManifest()
	data, err := Encode(m)
	require.NoError(t, err)
	parsed, err := Parse(data)
	require.NoError(t, err)
	assert.Equal(t, m, *parsed)
	var wire map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &wire))
	assert.Len(t, wire, 4)
	for _, key := range []string{"schema_version", "scan_id", "started_at", "reports"} {
		assert.Contains(t, wire, key)
		assert.NotEqual(t, "null", string(wire[key]))
	}
	assert.NotContains(t, wire, "evaluation_units")
	assert.Equal(t, "845e91831319e89c4d656bdb80c278ac09a7230d61e5dfd2e1b1fbb436ac8917", Digest([]byte("report")))
}

func TestParse_RejectsAmbiguousOrUnboundedMetadata(t *testing.T) {
	data, err := Encode(validManifest())
	require.NoError(t, err)
	base := strings.TrimSpace(string(data))
	cases := map[string]string{
		"unknown":         strings.Replace(base, `"reports":`, `"unknown":0,"reports":`, 1),
		"duplicate":       strings.Replace(base, `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1),
		"casefold":        strings.Replace(base, `"schema_version":1`, `"Schema_Version":1`, 1),
		"null":            strings.Replace(base, `"reports":[`, `"reports":null,"unused":[`, 1),
		"empty":           strings.Replace(base, string(data[strings.Index(base, `[{`):len(base)-1]), `[]`, 1),
		"version":         strings.Replace(base, `"schema_version":1`, `"schema_version":2`, 1),
		"offset":          strings.Replace(base, `000000123Z`, `000000123+00:00`, 1),
		"trailing":        base + `{}`,
		"surrogate":       strings.Replace(base, "policy", `\ud800`, 1),
		"lower-surrogate": strings.Replace(base, "policy", `\udc00`, 1),
		"invalid-utf8":    strings.Replace(base, "policy", "\xff", 1),
		"nested":          strings.Replace(base, `"schema_version":1`, `"schema_version":[[[1]]]`, 1),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			parsed, err := Parse([]byte(input))
			assert.Error(t, err)
			assert.Nil(t, parsed)
		})
	}
	_, err = Parse([]byte(strings.Repeat(" ", MaxBytes+1)))
	assert.ErrorContains(t, err, "oversized")
}

func TestManifest_RejectsInvalidBindings(t *testing.T) {
	for _, path := range []string{"/tmp/report.json", "../report.json", ReportDirectory + "//evaluation-log-x.json",
		ReportDirectory + "/../scan/evaluation-log-x.json", ReportDirectory + "/evaluation-log-\n.json",
		ReportDirectory + "/evaluation-log-\\.json", ReportDirectory + "/other.json"} {
		t.Run(path, func(t *testing.T) {
			m := validManifest()
			m.Reports[0].Path = path
			assert.Error(t, m.Validate())
		})
	}
	m := validManifest()
	m.Reports = append(m.Reports, m.Reports[0])
	assert.ErrorContains(t, m.Validate(), "duplicate")
	m = validManifest()
	m.Reports[0].Format = FormatMarkdown
	assert.Error(t, m.Validate())
	m = validManifest()
	m.Reports[0].SHA256 = strings.Repeat("A", 64)
	assert.Error(t, m.Validate())
	m = validManifest()
	m.Reports = make([]Report, MaxEntries+1)
	assert.ErrorContains(t, m.Validate(), "bounded")
}

func TestReportFormat_AllManagedFormatsAndUnicode(t *testing.T) {
	for name, format := range map[string]string{
		"evaluation-log-例.json": FormatJSON, "evaluation-log-p.yaml": FormatYAML,
		"report-p.md": FormatMarkdown, "assessment-results-p.json": FormatOSCAL,
		"scan-p.sarif.json": FormatSARIF,
	} {
		actual, err := ReportFormat(ReportDirectory + "/" + name)
		require.NoError(t, err)
		assert.Equal(t, format, actual)
	}
	m := validManifest()
	m.StartedAt = time.Time{}
	assert.Error(t, m.Validate())
	m = validManifest()
	m.StartedAt = m.StartedAt.In(time.FixedZone("offset", 3600))
	assert.Error(t, m.Validate())
	for _, id := range []string{"", strings.Repeat("a", 31), strings.Repeat("A", 32), strings.Repeat("g", 32)} {
		assert.False(t, ValidID(id))
	}
}
