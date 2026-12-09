// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func resolveCleanFormat(value string) (string, error) {
	format, err := resolveFormat(value)
	if err != nil {
		return "", fmt.Errorf("invalid clean format %q: expected human, text, or json", value)
	}
	if format == "" {
		return complytime.OutputFormatHuman, nil
	}
	return format, nil
}

func cleanHumanHeading(outcome evidencecleanup.Outcome, serviceFailed bool) string {
	failed := serviceFailed || outcome.Error != nil
	for _, group := range outcome.Groups {
		failed = failed || group.Error != nil || cleanFailureStatus(group.Status)
		for _, member := range group.Members {
			failed = failed || member.Error != nil || cleanFailureStatus(member.Status)
		}
	}
	mode := "Cleanup"
	if outcome.Mode != nil && *outcome.Mode == evidencecleanup.ModePreview {
		mode += " preview"
	}
	if failed {
		return complytime.StatusFailed + " " + mode + " failed."
	}
	// No service verdict is available before a known operation mode. Do not
	// turn unknown context into a successful completion or infer it from counts.
	if outcome.Mode == nil || (*outcome.Mode != evidencecleanup.ModeExecution && *outcome.Mode != evidencecleanup.ModePreview) {
		return ""
	}
	return complytime.StatusPassed + " " + mode + " completed."
}

func cleanFailureStatus(status evidencecleanup.OutcomeStatus) bool {
	return status == evidencecleanup.OutcomeBlocked || status == evidencecleanup.OutcomePartial || status == evidencecleanup.OutcomeFailed
}

func cleanCountsZero(counts ...*int) bool {
	for _, count := range counts {
		if count == nil || *count != 0 {
			return false
		}
	}
	return true
}

func cleanSummaryCounts(reports, evaluations *int) string {
	return cleanQuantity(reports, "report file", "report files") + " and " +
		cleanQuantity(evaluations, "evaluation directory", "evaluation directories")
}

func cleanQuantity(count *int, singular, plural string) string {
	if count == nil {
		return "unknown " + plural
	}
	if *count == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", *count, plural)
}
