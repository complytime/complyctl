// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
)

func (o *cleanOptions) validate(cmd *cobra.Command, args []string) error {
	o.rawArgs = append([]string{}, args...)
	o.errOut = cmd.ErrOrStderr()
	configureCleanDiagnostics(cmd, o.Debug)
	cmd.DisableFlagParsing = false
	defer func() { cmd.DisableFlagParsing = true }()
	if err := cmd.ParseFlags(args); err != nil {
		return cmd.FlagErrorFunc()(cmd, err)
	}
	configureCleanDiagnostics(cmd, o.Debug)
	if help, _ := cmd.Flags().GetBool("help"); help {
		return pflag.ErrHelp
	}
	if err := cobra.NoArgs(cmd, cmd.Flags().Args()); err != nil {
		return cleanError(o.earlyError(cmd, err))
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return cleanError(o.earlyError(cmd, err))
	}
	format, err := resolveCleanFormat(o.format)
	if err != nil {
		return cleanError(o.earlyError(cmd, err))
	}
	o.format = format
	if _, err := evidencecleanup.ParseDays(o.olderThan); err != nil {
		return cleanError(o.earlyError(cmd, fmt.Errorf("validate --%s: %w", cleanAgeFlag, err)))
	}
	return nil
}

// This probe selects error presentation only. It deliberately scans past bad
// tokens, but never past --, and never changes Cobra's authoritative parse error.
func cleanIntent(args []string) (format string, mode *string) {
	formatReadable := true
	execution := evidencecleanup.ModeExecution
	mode = &execution
	modeReadable := true
	for index := 0; index < len(args); index++ {
		token := args[index]
		if token == "--" {
			break
		}
		switch {
		case token == "--format":
			formatReadable = false
			if index+1 < len(args) && !strings.HasPrefix(args[index+1], "--") {
				index++
				format = args[index]
				formatReadable = true
			}
		case strings.HasPrefix(token, "--format="):
			format = strings.TrimPrefix(token, "--format=")
			formatReadable = true
		case token == "--dry-run":
			preview := evidencecleanup.ModePreview
			mode = &preview
		case strings.HasPrefix(token, "--dry-run="):
			mode = cleanBooleanMode(strings.TrimPrefix(token, "--dry-run="))
			modeReadable = modeReadable && mode != nil
		}
	}
	if !modeReadable {
		mode = nil
	}
	if formatReadable {
		resolved, err := resolveCleanFormat(format)
		if err == nil {
			return resolved, mode
		}
	}
	format = "" // Unreadable/invalid intent, not the automatic human selection.
	return format, mode
}

func cleanBooleanMode(value string) *string {
	preview, err := strconv.ParseBool(value)
	if err != nil {
		return nil
	}
	mode := evidencecleanup.ModeExecution
	if preview {
		mode = evidencecleanup.ModePreview
	}
	return &mode
}

func (o *cleanOptions) earlyError(cmd *cobra.Command, err error) error {
	format, mode := cleanIntent(o.rawArgs)
	if format != complytime.OutputFormatJSON && format != complytime.OutputFormatHuman {
		return err
	}
	o.format = format
	outcome := evidencecleanup.NewOutcome(mode)
	outcome.Error = evidencecleanup.DescribeError(err, evidencecleanup.CodeValidation)
	out := cmd.OutOrStdout()
	if format == complytime.OutputFormatHuman {
		out = cmd.ErrOrStderr()
	}
	return o.writeOutcome(out, outcome, err)
}

func (o *cleanOptions) writeEarly(out io.Writer, err error, code evidencecleanup.ReasonCode) error {
	format, formatErr := resolveCleanFormat(o.format)
	if formatErr != nil || format == complytime.OutputFormatText {
		return err
	}
	o.format = format
	if format == complytime.OutputFormatHuman {
		out = o.diagnosticsWriter()
	}
	mode := evidencecleanup.ModeExecution
	if o.dryRun {
		mode = evidencecleanup.ModePreview
	}
	outcome := evidencecleanup.NewOutcome(&mode)
	outcome.Error = evidencecleanup.DescribeError(err, code)
	return o.writeOutcome(out, outcome, err)
}

func (o *cleanOptions) writeOutcome(out io.Writer, outcome evidencecleanup.Outcome, serviceErr error) error {
	// Workspace fallback and early-error context can be added after the initial
	// service result. Refresh through the service, never by walking paths here.
	outcome = evidencecleanup.FinalizeOutcome(outcome)
	var text string
	if o.format == complytime.OutputFormatJSON || cleanErrorJSON(o.rawArgs, serviceErr) {
		data, err := json.Marshal(outcome)
		if err != nil {
			return o.failedOutcome(outcome, serviceErr, fmt.Errorf("encode cleanup results: %w", err))
		}
		text = string(data) + "\n"
	} else {
		format, err := resolveCleanFormat(o.format)
		if err != nil {
			return errors.Join(serviceErr, err)
		}
		if format == complytime.OutputFormatHuman {
			text = cleanOutcomeProse(outcome, o.verbose, cleanHumanHeading(outcome, serviceErr != nil))
		} else {
			text = cleanOutcomeText(outcome, o.verbose)
		}
	}
	writeErr := writeCleanText(out, text)
	if writeErr == nil {
		if serviceErr != nil {
			return reportedCleanError{cause: serviceErr}
		}
		return nil
	}
	return o.failedOutcome(outcome, serviceErr, writeErr)
}

func (o *cleanOptions) failedOutcome(outcome evidencecleanup.Outcome, serviceErr, writeErr error) error {
	// One attempted document, no deletion retry. Stderr gets the full observation
	// even when default text normally hides routine paths.
	var fallback strings.Builder
	format, err := resolveCleanFormat(o.format)
	if err == nil && format == complytime.OutputFormatHuman && !cleanErrorJSON(o.rawArgs, serviceErr) {
		fallback.WriteString(complytime.StatusFailed + " ")
	}
	fmt.Fprintf(&fallback, "Cleanup output failed: %s\n", cleanDiagnosticText(writeErr.Error()))
	fallback.WriteString(cleanOutcomeText(outcome, true))
	fallbackErr := writeCleanText(o.diagnosticsWriter(), fallback.String())
	return errors.Join(serviceErr, writeErr, fallbackErr)
}

func (o *cleanOptions) diagnosticsWriter() io.Writer {
	if o.errOut != nil {
		return o.errOut
	}
	return io.Discard
}

func cleanErrorJSON(args []string, err error) bool {
	format, _ := cleanIntent(args)
	return err != nil && format == complytime.OutputFormatJSON
}

func cleanOutcomeText(outcome evidencecleanup.Outcome, verbose bool) string {
	return cleanOutcomeProse(outcome, verbose, "")
}

func cleanOutcomeProse(outcome evidencecleanup.Outcome, verbose bool, heading string) string {
	var text strings.Builder
	if outcome.Workspace != nil {
		fmt.Fprintf(&text, "Workspace: %q\n", *outcome.Workspace)
	}
	preview := outcome.Mode != nil && *outcome.Mode == evidencecleanup.ModePreview
	if preview {
		fmt.Fprintln(&text, "Preview only; no deletion occurred.")
	}
	if heading != "" {
		fmt.Fprintln(&text, heading)
	}
	cleanOutcomeSummary(&text, outcome, preview)
	if verbose {
		if outcome.CapturedTime != nil {
			fmt.Fprintf(&text, "Captured time (UTC): %s\n", outcome.CapturedTime.Format(time.RFC3339Nano))
		}
		if outcome.Cutoff != nil {
			fmt.Fprintf(&text, "Cutoff (UTC, exclusive): %s\n", outcome.Cutoff.Format(time.RFC3339Nano))
		}
	}
	cleanDetailsText(&text, outcome, verbose)
	return text.String()
}

func cleanOutcomeSummary(text *strings.Builder, outcome evidencecleanup.Outcome, preview bool) {
	if outcome.Totals == nil {
		return
	}
	reports, evaluations := outcome.Totals.Reports, outcome.Totals.Evaluations
	deletedReports, deletedEvaluations := reports.Deleted, evaluations.Deleted
	verb := "Deleted"
	if preview {
		verb = "Would delete"
		deletedReports, deletedEvaluations = reports.WouldDelete, evaluations.WouldDelete
	}
	if cleanCountsZero(deletedReports, deletedEvaluations, reports.Partial, evaluations.Partial,
		reports.Failed, evaluations.Failed) && outcome.Error == nil {
		fmt.Fprintln(text, "Nothing to clean: no report/evaluation groups qualify for deletion.")
	}
	fmt.Fprintf(text, "%s: %s.\nRetained (includes blocked): %s.\n", verb,
		cleanSummaryCounts(deletedReports, deletedEvaluations), cleanSummaryCounts(reports.Kept, evaluations.Kept))
	if !cleanCountsZero(reports.Partial, evaluations.Partial, reports.Failed, evaluations.Failed) {
		fmt.Fprintf(text, "Partial: %s; failed (overlapping): %s.\n",
			cleanSummaryCounts(reports.Partial, evaluations.Partial), cleanSummaryCounts(reports.Failed, evaluations.Failed))
	}
}

func cleanAgeReason(code evidencecleanup.ReasonCode) bool {
	switch code {
	case evidencecleanup.CodeAgeNewer, evidencecleanup.CodeAgeCutoff,
		evidencecleanup.CodeAgeFuture, evidencecleanup.CodeAgeInvalid:
		return true
	default:
		return false
	}
}
