// SPDX-License-Identifier: Apache-2.0

package output

import (
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"

	"github.com/complytime/complyctl/internal/complytime"
)

func TestMarkdownDisplayText_IndentsOnlyContinuationLines(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"empty", "", ""},
		{"single line", "unchanged", "unchanged"},
		{"continuations", "first\nsecond\nthird", "first\n  second\n  third"},
		{"leading newline", "\n<details>\n<summary>Evaluation Log</summary>",
			"\n  <details>\n  <summary>Evaluation Log</summary>"},
		{"CRLF", "first\r\nsecond", "first\r\n  second"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, markdownDisplayText(tt.text))
		})
	}
}

func TestMarkdownLogFence(t *testing.T) {
	tests := []struct {
		name string
		data string
		want string
	}{
		{"plain", "test: true\n", "```"},
		{"contains triple fence", "a\n```\nb", "````"},
		{"contains quadruple fence", "a\n````\nb", "`````"},
		{"starts with triple fence", "```bash\necho hi\n", "````"},
		{"inline runs also excluded", "text ```` inline\n", "`````"},
		{"long run", strings.Repeat("`", 4096), strings.Repeat("`", 4097)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, markdownLogFence([]byte(tt.data)))
		})
	}
}

func TestResultEmoji(t *testing.T) {
	tests := []struct {
		name   string
		result gemara.Result
		want   string
	}{
		{"Passed", gemara.Passed, complytime.StatusPassed},
		{"Failed", gemara.Failed, complytime.StatusFailed},
		{"NotApplicable", gemara.NotApplicable, complytime.StatusSkipped},
		{"NotRun", gemara.NotRun, complytime.StatusSkipped},
		{"Unknown", gemara.Unknown, complytime.StatusError},
		{"NeedsReview", gemara.NeedsReview, complytime.StatusError},
		{"default", gemara.Result(99), complytime.StatusError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resultEmoji(tt.result)
			assert.Equal(t, tt.want, got)
		})
	}
}
