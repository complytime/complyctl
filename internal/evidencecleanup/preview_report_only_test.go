// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/reportpublication"
)

func reportOnlyPlanningGroup(count int) Group {
	start := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	manifest := reportpublication.Manifest{SchemaVersion: 1, ScanID: strings.Repeat("a", 32), StartedAt: start}
	inventory := &ReportInventory{}
	for i := count - 1; i >= 0; i-- {
		path := filepath.Join(reportDirectory, fmt.Sprintf("evaluation-log-%05d.json", i))
		inventory.Reports = append(inventory.Reports, ManagedReport{
			Path: path, ZeroEvaluations: true, PublicationStart: start})
		manifest.Reports = append(manifest.Reports, reportpublication.Report{
			Path: path, Format: reportpublication.FormatJSON, SHA256: reportpublication.Digest([]byte(path))})
	}
	inventory.Publications = []ManagedPublication{{
		Path: filepath.Join(reportpublication.Directory, manifest.ScanID+".json"), Manifest: manifest}}
	return buildGroups(inventory)[0]
}

func TestPlanGroup_ReportOnlyPublicationWholeGroupAuthority(t *testing.T) {
	const count = 10000
	for _, variant := range []string{"eligible", "last-report-missing-start", "last-report-nonzero"} {
		t.Run(variant, func(t *testing.T) {
			group := reportOnlyPlanningGroup(count)
			// A late failing report must retain even the earlier individually old
			// reports and metadata. This is not an expected-value mirror of Eligible.
			want := StatusWouldDelete
			switch variant {
			case "last-report-missing-start":
				group.Reports[count-1].PublicationStart = time.Time{}
				want = StatusRetained
			case "last-report-nonzero":
				group.Reports[count-1].ZeroEvaluations = false
				want = StatusRetained
			}
			planned := planGroup(group)
			require.Len(t, planned.Members, count+1)
			assert.Equal(t, MemberMetadata, planned.Members[0].Kind)
			assert.Equal(t, group.Publications[0].Path, planned.Members[0].Path)
			for i, member := range planned.Members {
				assert.Equal(t, want, member.Status, "member %s", member.Path)
				if i == 0 {
					continue
				}
				assert.Equal(t, MemberReport, member.Kind)
				assert.Equal(t, filepath.Join(reportDirectory, fmt.Sprintf("evaluation-log-%05d.json", i-1)), member.Path)
			}
			assert.Empty(t, group.Blockers, "planning must not mutate the preflighted group")
		})
	}
}

func BenchmarkPlanGroup_ReportOnlyPublication(b *testing.B) {
	for _, count := range []int{100, 1000, 10000} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			group := reportOnlyPlanningGroup(count)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				_ = planGroup(group)
			}
		})
	}
}
