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
	if o.format != complytime.OutputFormatText && o.format != complytime.OutputFormatJSON {
		return cleanError(o.earlyError(cmd, fmt.Errorf("invalid clean format %q: expected text or json", o.format)))
	}
	if _, err := evidencecleanup.ParseDays(o.olderThan); err != nil {
		return cleanError(o.earlyError(cmd, fmt.Errorf("validate --%s: %w", cleanAgeFlag, err)))
	}
	return nil
}

// This probe selects error presentation only. It deliberately scans past bad
// tokens, but never past --, and never changes Cobra's authoritative parse error.
func cleanIntent(args []string) (format string, mode *string) {
	format = complytime.OutputFormatText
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
			format = ""
			if index+1 < len(args) && !strings.HasPrefix(args[index+1], "--") {
				index++
				format = args[index]
			}
		case strings.HasPrefix(token, "--format="):
			format = strings.TrimPrefix(token, "--format=")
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
	if format != complytime.OutputFormatJSON {
		return err
	}
	outcome := evidencecleanup.NewOutcome(mode)
	outcome.Error = evidencecleanup.DescribeError(err, evidencecleanup.CodeValidation)
	return o.writeOutcome(cmd.OutOrStdout(), outcome, err)
}

func (o *cleanOptions) writeEarly(out io.Writer, err error, code evidencecleanup.ReasonCode) error {
	if o.format != complytime.OutputFormatJSON {
		return err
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
	text := cleanOutcomeText(outcome, o.verbose)
	if o.format == complytime.OutputFormatJSON || cleanErrorJSON(o.rawArgs, serviceErr) {
		data, err := json.Marshal(outcome)
		if err != nil {
			return errors.Join(serviceErr, fmt.Errorf("encode cleanup results: %w", err))
		}
		text = string(data) + "\n"
	}
	writeErr := writeCleanText(out, text)
	if writeErr == nil {
		return serviceErr
	}
	// One attempted document, no deletion retry. Stderr gets the full observation
	// even when default text normally hides routine paths.
	var fallback strings.Builder
	fmt.Fprintf(&fallback, "Cleanup output failed: %s\n", cleanDiagnosticText(writeErr.Error()))
	fallback.WriteString(cleanOutcomeText(outcome, true))
	for _, path := range outcome.RemovedPaths {
		fmt.Fprintf(&fallback, "Actually removed: %q\n", path)
	}
	stderr := o.errOut
	if stderr == nil {
		stderr = io.Discard
	}
	fallbackErr := writeCleanText(stderr, fallback.String())
	return errors.Join(serviceErr, writeErr, fallbackErr)
}

func cleanErrorJSON(args []string, err error) bool {
	format, _ := cleanIntent(args)
	return err != nil && format == complytime.OutputFormatJSON
}

func cleanOutcomeText(outcome evidencecleanup.Outcome, verbose bool) string {
	var text strings.Builder
	if outcome.Workspace != nil {
		fmt.Fprintf(&text, "Workspace: %q\n", *outcome.Workspace)
	}
	preview := outcome.Mode != nil && *outcome.Mode == evidencecleanup.ModePreview
	if preview {
		fmt.Fprintln(&text, "Preview only; no deletion occurred.")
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
	for _, group := range outcome.Groups {
		cleanOutcomeGroupText(&text, group, verbose)
	}
	if verbose {
		for _, exclusion := range outcome.Exclusions {
			fmt.Fprintf(&text, "Excluded %q\n", exclusion.Path)
			cleanReasonText(&text, exclusion.Reasons, true)
		}
	}
	if outcome.Error != nil {
		cleanOutcomeErrorText(&text, outcome.Error)
	}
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
	if *deletedReports == 0 && *deletedEvaluations == 0 && outcome.Error == nil {
		fmt.Fprintln(text, "Nothing to clean: no report/evaluation groups qualify for deletion.")
	}
	fmt.Fprintf(text, "%s: %d reports and %d evaluations.\nKept: %d reports and %d evaluations.\n",
		verb, *deletedReports, *deletedEvaluations, *reports.Kept, *evaluations.Kept)
	if *reports.Partial+*evaluations.Partial+*reports.Failed+*evaluations.Failed > 0 {
		fmt.Fprintf(text, "Partial: %d reports and %d evaluations; failed: %d reports and %d evaluations.\n",
			*reports.Partial, *evaluations.Partial, *reports.Failed, *evaluations.Failed)
	}
}

func cleanOutcomeGroupText(text *strings.Builder, group evidencecleanup.OutcomeGroup, verbose bool) {
	actionable := group.Error != nil
	for _, reason := range group.Reasons {
		if !cleanAgeReason(reason.Code) {
			actionable = true
		}
	}
	if verbose || actionable {
		fmt.Fprintf(text, "Group %q: %s\n", group.ID, group.Status)
	}
	cleanReasonText(text, group.Reasons, verbose || actionable)
	if verbose || actionable {
		for _, member := range group.Members {
			fmt.Fprintf(text, "  %s %s %q\n", member.Status, member.Kind, member.Path)
			if verbose {
				cleanReasonText(text, member.Reasons, true)
			}
			for _, path := range member.RemovedPaths {
				fmt.Fprintf(text, "    removed %q\n", path)
			}
			if member.Error != nil {
				cleanOutcomeErrorText(text, member.Error)
			}
		}
		if group.Status == evidencecleanup.OutcomePartial {
			fmt.Fprintln(text, "Partial deletion; remaining members retained; no rollback.")
		}
		if group.Error != nil {
			cleanOutcomeErrorText(text, group.Error)
		}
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

func cleanReasonText(text *strings.Builder, reasons []evidencecleanup.Reason, paths bool) {
	for _, reason := range reasons {
		fmt.Fprintf(text, "  %s", cleanDiagnosticText(reason.Message))
		if paths {
			for _, path := range reason.Paths {
				fmt.Fprintf(text, " %q", path)
			}
		}
		fmt.Fprintln(text)
	}
}

func cleanOutcomeErrorText(text *strings.Builder, err *evidencecleanup.OutcomeError) {
	fmt.Fprintf(text, "Error [%s]: %s\n", err.Code, cleanDiagnosticText(err.Message))
	for _, path := range err.Paths {
		fmt.Fprintf(text, "  Affected: %q\n", path)
	}
	for _, step := range err.RecoverySteps {
		fmt.Fprintf(text, "  Recovery: %s\n", cleanDiagnosticText(step))
	}
	for _, cause := range err.Causes {
		if cause != nil {
			cleanOutcomeErrorText(text, cause)
		}
	}
}
