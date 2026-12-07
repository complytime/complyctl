// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hashicorp/go-hclog"
	"github.com/spf13/cobra"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/pkg/log"
)

const cleanAgeFlag = "older-than"

const cleanConsequences = `Expiry irreversibly deletes managed reports and their supporting evaluations together.
Whole-group preflight is not a transaction: unexpected I/O failures can leave partial
deletion; no rollback is promised. Evidence is removed before reports.
Stop older hosts and direct provider calls before cleanup; host locks do not stop them.
Supported: Linux (ext4, XFS, Btrfs, tmpfs) and macOS (APFS), amd64 and arm64.
Other filesystems or unavailable coordination cause refusal before deletion.
`

type cleanClock func() time.Time

func (c cleanClock) Now() time.Time { return c() }

type cleanOptions struct {
	*Common
	olderThan string
	dryRun    bool
	verbose   bool
	format    string
	errOut    io.Writer
	rawArgs   []string
	clock     evidencecleanup.Clock
	// Keep fault injection at the service boundary (dependency inversion), not in
	// public deletion options. Inventory, grouping and removal remain library-owned.
	runCleanup func(evidencecleanup.Options) (*evidencecleanup.Result, error)
}

func cleanCmd(common *Common) *cobra.Command {
	return cleanCmdWithOptions(&cleanOptions{
		Common: common, clock: cleanClock(time.Now), runCleanup: evidencecleanup.Run,
	})
}

// Keep dependencies instance-scoped (dependency inversion); tests can control the
// clock without replacing the command hooks, cleanup service, or workspace lock.
func cleanCmdWithOptions(o *cleanOptions) *cobra.Command {
	common := o.Common
	cmd := &cobra.Command{
		Use:   "clean --older-than <duration> [--dry-run] [--verbose] [--format human|text|json]",
		Short: "Expire workspace reports and their supporting evidence",
		Long: "Expire managed report/evaluation groups beneath .complytime in the selected workspace.\n" +
			"Age uses evaluation collection-start time, strictly before the cutoff.\n" +
			"Strict zero-evaluation reports can use validated first-party publication start.\n" +
			"No configuration, registry credentials, policy resolution or providers are required.\n\n" +
			cleanConsequences + "\nPreview first with --dry-run; it does not reserve a later cleanup.",
		Example: "complyctl clean --older-than 30d --dry-run\n" +
			"complyctl clean --workspace /path/to/workspace --older-than 30d",
		ValidArgsFunction: cobra.NoFileCompletions,
		// Cobra checks arguments before pre-run hooks. Select stream logging here
		// so the executable's Error call cannot mutate logs on validation failures.
		// Keep raw tokens available for error-format intent after a parse failure.
		// Only clean defers parsing; Cobra/pflag still validate the unchanged input.
		DisableFlagParsing: true,
		Args:               func(cmd *cobra.Command, args []string) error { return o.validate(cmd, args) },
		// FR-007 forbids preview writes; FR-012 also preserves logs during deletion.
		// Override both root hooks rather than initializing or closing its file logger.
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			complytime.CheckLegacyDir(cmd.ErrOrStderr())
		},
		PersistentPostRun: func(_ *cobra.Command, _ []string) {},
		RunE: func(cmd *cobra.Command, _ []string) error {
			o.errOut = cmd.ErrOrStderr()
			return cleanError(o.run(cmd.OutOrStdout()))
		},
	}
	// Flag parsing precedes even Args, so its errors need the same routing.
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		configureCleanDiagnostics(cmd, common.Debug)
		return cleanError(o.earlyError(cmd, err))
	})
	cmd.Flags().StringVar(&o.olderThan, cleanAgeFlag, "",
		"Required positive integer with d, h, or m, e.g. 30d, 24h, 60m (24 hours/day; no leading zeroes)")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "Preview complete groups without deleting them")
	cmd.Flags().BoolVar(&o.verbose, "verbose", false, "Include paths, reasons, exclusions, and removal progress")
	cmd.Flags().StringVar(&o.format, "format", "", "Output format: human, text, json (default human; NO_COLOR selects text)")
	if err := cmd.RegisterFlagCompletionFunc("format", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{complytime.OutputFormatHuman, complytime.OutputFormatText, complytime.OutputFormatJSON}, cobra.ShellCompDirectiveNoFileComp
	}); err != nil {
		logger.Error("Failed to register cleanup format completion", "error", err)
	}
	if err := cmd.MarkFlagRequired(cleanAgeFlag); err != nil {
		logger.Error("Failed to mark cleanup age flag required", "error", err)
	}
	return cmd
}

func configureCleanDiagnostics(cmd *cobra.Command, debug bool) {
	logger = log.NewLogger(cmd.ErrOrStderr())
	if debug {
		logger.SetLevel(hclog.Debug)
	}
}

func (o *cleanOptions) run(out io.Writer) error {
	if _, err := evidencecleanup.ParseDays(o.olderThan); err != nil {
		return o.writeEarly(out, fmt.Errorf("validate --%s: %w", cleanAgeFlag, err), evidencecleanup.CodeValidation)
	}
	workspace, err := o.ResolveWorkspace()
	if err != nil {
		return o.writeEarly(out, fmt.Errorf("resolve cleanup workspace: %w", err), evidencecleanup.CodeWorkspace)
	}
	if o.dryRun {
		result, err := evidencecleanup.Preview(evidencecleanup.PreviewOptions{
			Workspace: workspace, OlderThan: o.olderThan, Clock: o.clock,
		})
		outcome := evidencecleanup.PreviewOutcome(result, err)
		if outcome.Workspace == nil {
			outcome.Workspace = &workspace
		}
		return o.writeOutcome(out, outcome, err)
	}
	result, err := o.runCleanup(evidencecleanup.Options{
		Workspace: workspace, OlderThan: o.olderThan, Clock: o.clock,
	})
	// A failed execution can still carry exact progress. Print it before returning
	// the original service error so the caller keeps its nonzero exit behavior.
	outcome := evidencecleanup.ExecutionOutcome(result, err)
	if outcome.Workspace == nil {
		outcome.Workspace = &workspace
	}
	return o.writeOutcome(out, outcome, err)
}

func writeCleanText(out io.Writer, text string) error {
	if text == "" {
		return nil
	}
	n, err := writeCleanupString(out, text)
	if err == nil && n != len(text) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return fmt.Errorf("write cleanup results: %w", err)
	}
	return nil
}

func cleanDiagnosticText(value string) string {
	// Diagnostics can include report-supplied paths and operating-system errors.
	// Keep their controls visible without letting them alter the terminal or rows.
	var safe strings.Builder
	for _, character := range value {
		if unicode.IsPrint(character) {
			safe.WriteRune(character)
			continue
		}
		quoted := strconv.QuoteRuneToASCII(character)
		safe.WriteString(quoted[1 : len(quoted)-1])
	}
	return safe.String()
}

// Sanitize at the command boundary because parser errors can contain raw report
// excerpts. Keep the underlying error available for errors.Is and errors.As.
type cleanCommandError struct{ cause error }

func (e cleanCommandError) Error() string { return cleanDiagnosticText(e.cause.Error()) }

func (e cleanCommandError) Unwrap() error { return e.cause }

func cleanError(err error) error {
	if err == nil {
		return nil
	}
	return cleanCommandError{cause: err}
}
