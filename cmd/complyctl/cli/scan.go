// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gemaraproj/go-gemara"
	"github.com/spf13/cobra"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/internal/terminal"
	"github.com/complytime/complyctl/internal/workspacecoord"
	"github.com/complytime/complyctl/pkg/provider"
)

type scanOptions struct {
	*Common
	showPassing    bool
	target         string
	policyID       string
	controlIDs     []string
	excludedIDs    []string
	filterControls bool
	controlMode    policy.ControlSelectionMode
	formats        []string
	logFormat      string
	timeout        time.Duration
	cacheDir       string
	dataDir        string
	providerDir    string
}

// resolvedMappings groups the ID-resolution maps built during scan setup.
// Bundling them into a struct prevents parameter-transposition bugs across
// the identically-typed map[string]string arguments.
type resolvedMappings struct {
	definitions        *policy.DefinitionContext
	reqToControl       map[string]string
	reqToPlan          map[string]string
	reqToComplypackRef map[string]string
	exclusionGraph     *policy.DependencyGraph
	excludedControlIDs []string
	excludedReqIDs     []string
}

func scanCmd(common *Common) *cobra.Command {
	o := &scanOptions{
		Common: common,
	}
	cmd := &cobra.Command{
		Use:   "scan [target] [flags]",
		Short: "Scan targets and produce compliance reports",
		Long: `Scan targets and produce compliance reports.

Specify a target to scope the scan to a single target from complytime.yaml.

When the target references exactly one policy, --policy-id is inferred.
When no target is given, --policy-id is required and all matching targets are scanned.

Control filters require verified provider builds; see:
https://github.com/complytime/complyctl/blob/main/docs/QUICK_START.md#scan-selected-controls

EXIT CODES:
  0  Scan completed (findings are reported, not errors)
  1  Operational error (provider failure, bad config, zero assessed)`,
		Example: `  # Scan a specific target (policy inferred if target has exactly one)
  complyctl scan prod

  # Scan a specific target for a specific policy
  complyctl scan prod --policy-id nist-800-53-r5

  # Scan all targets for a policy (backward compatible)
  complyctl scan --policy-id nist-800-53-r5

  # Scan all targets for specific controls in a policy
  complyctl scan --policy-id nist-800-53-r5 --include-control AC-2,AC-3

  # Scan all targets except specific controls in a policy
  complyctl scan --policy-id nist-800-53-r5 --exclude-control AC-2,AC-3

  # Scan with a single output format
  complyctl scan --policy-id nist-800-53-r5 --format pretty

  # Scan with multiple output formats
  complyctl scan --policy-id nist-800-53-r5 --format oscal,sarif

  # Scan with all output formats (OSCAL, SARIF, Markdown)
  complyctl scan --policy-id nist-800-53-r5 --format all`,
		SilenceUsage: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed(excludeControlFlag) && cmd.Flags().Changed(includeControlFlag) {
				return fmt.Errorf("--%s cannot be combined with --%s", includeControlFlag, excludeControlFlag)
			}
			target := ""
			if len(args) > 0 {
				target = args[0]
			}
			if cmd.Flags().Changed(includeControlFlag) {
				if err := validateControlItems(o.controlIDs, includeControlFlag, o.policyID, target); err != nil {
					return err
				}
			}
			if cmd.Flags().Changed(excludeControlFlag) {
				if err := validateControlItems(o.excludedIDs, excludeControlFlag, o.policyID, target); err != nil {
					return err
				}
			}
			return cobra.MaximumNArgs(1)(cmd, args)
		},
		ValidArgsFunction: completeTargetIDs,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.filterControls = cmd.Flags().Changed(includeControlFlag) ||
				cmd.Flags().Changed(excludeControlFlag)
			if cmd.Flags().Changed(excludeControlFlag) {
				o.controlMode = policy.ExcludeControls
				o.controlIDs = o.excludedIDs
			}
			if len(args) > 0 {
				o.target = args[0]
			}
			if err := o.validate(); err != nil {
				return err
			}
			o.resolveFormats()
			if err := o.complete(); err != nil {
				return err
			}
			// Env var override: COMPLYTIME_SHOW_PASSING takes effect
			// when the --show-passing flag was not explicitly set.
			// Precedence: flag > env var > default (true).
			if !cmd.Flags().Changed("show-passing") {
				if envVal := os.Getenv(complytime.ShowPassingEnvVar); envVal != "" {
					parsed, err := strconv.ParseBool(envVal)
					if err != nil {
						return fmt.Errorf(
							"invalid %s=%q: %w",
							complytime.ShowPassingEnvVar, envVal, err,
						)
					}
					o.showPassing = parsed
				}
			}
			o.logFormat = resolveLogFormat(o.logFormat, cmd.Flags().Changed("log-format"))
			if err := validateLogFormat(o.logFormat); err != nil {
				return err
			}
			return o.run(cmd.Context())
		},
	}
	cmd.Flags().StringVarP(&o.policyID, "policy-id", "p", "", "Policy ID to scan (see complyctl list)")
	cmd.Flags().StringSliceVarP(&o.formats, "format", "f", nil, "Output format(s): oscal, pretty, sarif, all (comma-separated or repeated)")
	cmd.Flags().StringArrayVar(&o.controlIDs, includeControlFlag, nil,
		"Control IDs to scan (comma-separated or repeated; requires verified provider builds)")
	cmd.Flags().StringArrayVar(&o.excludedIDs, excludeControlFlag, nil,
		"Control IDs to exclude (comma-separated or repeated; requires verified provider builds; "+
			"cannot combine with --include-control)")
	cmd.Flags().DurationVarP(&o.timeout, "timeout", "t", complytime.DefaultCommandTimeout, "Maximum time for the scan operation (e.g. 5m, 10m, 1h)")
	cmd.Flags().BoolVar(&o.showPassing, "show-passing", true,
		fmt.Sprintf("Include passing controls in scan summary table (env: %s)", complytime.ShowPassingEnvVar))
	cmd.Flags().StringVar(&o.logFormat, "log-format", complytime.EvalLogFormatYAML,
		fmt.Sprintf("EvaluationLog serialization format: %s, %s (env: %s)",
			complytime.EvalLogFormatYAML, complytime.EvalLogFormatJSON, complytime.EvalLogFormatEnvVar))
	if err := cmd.RegisterFlagCompletionFunc("log-format", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{complytime.EvalLogFormatYAML, complytime.EvalLogFormatJSON}, cobra.ShellCompDirectiveNoFileComp
	}); err != nil {
		logger.Error("Failed to register log-format completion", "error", err)
	}
	if err := cmd.RegisterFlagCompletionFunc("format", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return []string{complytime.OutputFormatOSCAL, complytime.OutputFormatPretty, complytime.OutputFormatSARIF, complytime.OutputFormatAll}, cobra.ShellCompDirectiveNoFileComp
	}); err != nil {
		logger.Error("Failed to register format completion", "error", err)
	}
	if err := cmd.RegisterFlagCompletionFunc("policy-id", func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}); err != nil {
		logger.Error("Failed to register policy-id completion", "error", err)
	}
	return cmd
}

// completeTargetIDs provides shell completion for the scan command's
// positional target argument by reading target IDs from complytime.yaml.
func completeTargetIDs(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	// Only complete the first positional argument.
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	baseDir, err := complytime.ResolveWorkspaceDir("")
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cfg, err := loadWorkspaceConfig(baseDir)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ids := make([]string, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		ids = append(ids, t.ID)
	}
	return ids, cobra.ShellCompDirectiveNoFileComp
}

// resolveLogFormat returns the effective log format value by applying env var
// override logic. When flagChanged is false and COMPLYTIME_LOG_FORMAT is set
// to a non-empty value, the env var value overrides flagValue.
func resolveLogFormat(flagValue string, flagChanged bool) string {
	logFormat := flagValue
	if !flagChanged {
		if envVal := os.Getenv(complytime.EvalLogFormatEnvVar); envVal != "" {
			logFormat = envVal
		}
	}
	return logFormat
}

// validateLogFormat returns an error when logFormat is not a recognized value.
// Valid values are "yaml" and "json" (case-sensitive).
func validateLogFormat(logFormat string) error {
	switch logFormat {
	case complytime.EvalLogFormatYAML, complytime.EvalLogFormatJSON:
		return nil
	default:
		return fmt.Errorf("invalid log format %q: must be one of %s, %s",
			logFormat, complytime.EvalLogFormatYAML, complytime.EvalLogFormatJSON)
	}
}

// allConcreteFormats is the expansion of OutputFormatAll. This slice is
// effectively immutable — callers MUST copy before modification (see validate).
var allConcreteFormats = []string{
	complytime.OutputFormatOSCAL,
	complytime.OutputFormatPretty,
	complytime.OutputFormatSARIF,
}

func (o *scanOptions) validate() error {
	if len(o.formats) == 0 {
		return nil
	}

	// Reject duplicate format values first so that --format all,all
	// reports "duplicate" rather than the misleading "cannot combine".
	seen := make(map[string]bool, len(o.formats))
	for _, f := range o.formats {
		if seen[f] {
			return fmt.Errorf("duplicate format %q", f)
		}
		seen[f] = true
	}

	// Reject "all" combined with specific formats.
	if slices.Contains(o.formats, complytime.OutputFormatAll) {
		if len(o.formats) > 1 {
			return fmt.Errorf(
				"format %q cannot be combined with specific format values",
				complytime.OutputFormatAll,
			)
		}
		return nil
	}

	// Reject unknown format values.
	for _, f := range o.formats {
		switch f {
		case complytime.OutputFormatOSCAL,
			complytime.OutputFormatPretty,
			complytime.OutputFormatSARIF:
		default:
			return fmt.Errorf(
				"invalid format %q: must be one of %s, %s, %s, %s",
				f,
				complytime.OutputFormatOSCAL,
				complytime.OutputFormatPretty,
				complytime.OutputFormatSARIF,
				complytime.OutputFormatAll,
			)
		}
	}

	return nil
}

// resolveFormats expands the "all" shorthand to concrete format values.
// Must be called after validate().
func (o *scanOptions) resolveFormats() {
	if len(o.formats) == 1 && o.formats[0] == complytime.OutputFormatAll {
		o.formats = append([]string{}, allConcreteFormats...)
	}
}

func (o *scanOptions) complete() error {
	var err error
	o.cacheDir, err = complytime.ResolveCacheDir()
	if err != nil {
		return fmt.Errorf("failed to resolve cache directory: %w", err)
	}
	o.dataDir, err = complytime.ResolveDataDir()
	if err != nil {
		return fmt.Errorf("failed to resolve data directory: %w", err)
	}
	o.providerDir, err = complytime.ResolveProviderDir()
	if err != nil {
		return fmt.Errorf("failed to resolve provider directory: %w", err)
	}
	return nil
}

func (o *scanOptions) run(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	baseDir, err := o.ResolveWorkspace()
	if err != nil {
		return err
	}

	cfg, err := loadWorkspaceConfig(baseDir)
	if err != nil {
		return err
	}

	if len(cfg.Targets) == 0 {
		return fmt.Errorf("no targets in complytime.yaml (add targets with policies)")
	}

	// Resolve target (if specified) and determine the effective policy ID.
	var target *complytime.TargetConfig
	if o.target != "" {
		target, err = resolveTarget(cfg, o.target)
		if err != nil {
			return err
		}
	}

	policyID, err := resolvePolicy(target, o.policyID)
	if err != nil {
		return err
	}

	entry, found := complytime.FindPolicy(cfg.Policies, policyID)
	if !found {
		return fmt.Errorf("policy %q not found in config — run complyctl list to see available policy IDs", policyID)
	}

	return o.scanPolicy(ctx, cfg, *entry, o.target, baseDir)
}

// resolveTarget finds a target by ID in the config's target list.
// Returns an error listing available target IDs if the target is not found.
func resolveTarget(cfg *complytime.WorkspaceConfig, targetID string) (*complytime.TargetConfig, error) {
	for i, t := range cfg.Targets {
		if t.ID == targetID {
			return &cfg.Targets[i], nil
		}
	}
	available := make([]string, 0, len(cfg.Targets))
	for _, t := range cfg.Targets {
		available = append(available, t.ID)
	}
	return nil, fmt.Errorf("target %q not found in complytime.yaml (available targets: %s)",
		targetID, strings.Join(available, ", "))
}

// resolvePolicy determines the policy ID to use based on the target and
// --policy-id flag combination. It handles three cases:
//   - Both target and policy-id: validates the target references the policy
//   - Target without policy-id: infers policy if target has exactly one
//   - No target: requires policy-id (backward compatible)
func resolvePolicy(target *complytime.TargetConfig, policyID string) (string, error) {
	if target != nil && policyID != "" {
		// Both specified — validate the target references the policy.
		if !slices.Contains(target.Policies, policyID) {
			return "", fmt.Errorf("target %q does not reference policy %q (available policies: %s)",
				target.ID, policyID, strings.Join(target.Policies, ", "))
		}
		return policyID, nil
	}

	if target != nil && policyID == "" {
		// Target without policy-id — infer if single policy.
		switch len(target.Policies) {
		case 0:
			return "", fmt.Errorf("target %q has no policies configured", target.ID)
		case 1:
			return target.Policies[0], nil
		default:
			return "", fmt.Errorf("target %q references multiple policies — specify one with --policy-id: %s",
				target.ID, strings.Join(target.Policies, ", "))
		}
	}

	// No target — require policy-id.
	if policyID == "" {
		return "", fmt.Errorf("specify a target or --policy-id (see complyctl scan --help)")
	}
	return policyID, nil
}

func loadWorkspaceConfig(baseDir string) (*complytime.WorkspaceConfig, error) {
	ws := complytime.NewWorkspace(baseDir)
	if err := ws.LoadAndValidate(); err != nil {
		return nil, fmt.Errorf("failed to load workspace config: %w", err)
	}
	return ws.Config(), nil
}

func (o *scanOptions) scanPolicy(ctx context.Context, cfg *complytime.WorkspaceConfig, entry complytime.PolicyEntry, targetID, baseDir string) error {
	return withSerializedProviderOperation(ctx, baseDir, workspacecoord.OperationScan, func(op *providerOperation) error {
		return o.scanProtected(ctx, cfg, entry, targetID, baseDir, op)
	})
}

func (o *scanOptions) scanProtected(ctx context.Context, cfg *complytime.WorkspaceConfig, entry complytime.PolicyEntry, targetID, baseDir string, op *providerOperation) error {
	ref, err := complytime.ParsePolicyRef(entry.URL)
	if err != nil {
		return fmt.Errorf("invalid policy reference %q: %w", entry.URL, err)
	}
	eid := entry.EffectiveID()

	version, graph, err := resolveVersionAndGraph(o.cacheDir, ref)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Resolved %s version: %s\n", ref.Repository, version)

	assessmentConfigs := policy.ExtractAssessmentConfigs(graph)
	var selection *policy.ControlSelection
	var requirementScope string
	controlFlag := includeControlFlag
	if o.controlMode == policy.ExcludeControls {
		controlFlag = excludeControlFlag
	}
	if o.filterControls {
		resolved, err := policy.ResolveControlSelection(
			graph, splitControlIDs(o.controlIDs), o.controlMode,
		)
		if err != nil {
			return fmt.Errorf("--%s: %w", controlFlag, err)
		}
		selection = &resolved
		assessmentConfigs = resolved.Configs
		requirementScope = resolved.ScopeDigest()
	}
	groups := policy.GroupByEvaluator(assessmentConfigs, graph)
	policyTargets := filterTargetsForPolicy(cfg.Targets, eid)
	if selection != nil && len(assessmentConfigs) == 0 {
		return fmt.Errorf("no assessment plans matched the selected controls in policy %q", eid)
	}

	mgr, err := op.loadProviders(o.providerDir)
	if err != nil {
		return err
	}

	if selection != nil {
		if err := verifyScopedProviders(ctx, mgr.GetProvider, groups, controlFlag); err != nil {
			return err
		}
	}
	evaluatorIDs := evaluatorIDList(groups)

	// Generation runs for ALL targets referencing the policy (per D7:
	// generation freshness is policy-scoped, not target-scoped). Narrowing
	// before generation would silently skip targets that were never generated.
	if err := ensureGenerated(ctx, o.cacheDir, o.dataDir, baseDir, mgr, groups, policyTargets, cfg.Variables, ref.Repository, eid, evaluatorIDs, graph, requirementScope); err != nil {
		return err
	}

	// Narrow to the requested target AFTER generation, BEFORE scan execution.
	if targetID != "" {
		policyTargets = filterTargetByID(policyTargets, targetID)
	}

	targetIDs := targetIDList(policyTargets)
	fmt.Println(output.FormatPreScanSummary(len(assessmentConfigs), evaluatorIDs, targetIDs))

	reqToComplypackRef := buildReqToComplypackRef(o.dataDir, groups)
	return runScanAndReport(ctx, o.formats, o.logFormat, mgr, groups, reqToComplypackRef, policyTargets, ref.Repository, eid, graph, targetIDs, baseDir, o.showPassing, selection, op.publication)
}

func resolveVersionAndGraph(cacheDir string, ref complytime.PolicyRef) (string, *policy.DependencyGraph, error) {
	cacheMgr := cache.NewCache(cacheDir)
	loader := policy.NewLoader(cacheMgr)
	resolver := policy.NewResolver(loader)

	version, err := loader.ResolveVersion(ref.Repository, ref.VersionString())
	if err != nil {
		return "", nil, err
	}

	graph, err := resolver.ResolvePolicyGraph(ref.Repository, version)
	if err != nil {
		return "", nil, fmt.Errorf("failed to resolve policy graph: %w", err)
	}
	return version, graph, nil
}

func evaluatorIDList(groups map[string]policy.EvaluatorGroup) []string {
	ids := make([]string, 0, len(groups))
	for evalID := range groups {
		ids = append(ids, evalID)
	}
	return ids
}

func targetIDList(targets []complytime.TargetConfig) []string {
	ids := make([]string, 0, len(targets))
	for _, t := range targets {
		ids = append(ids, t.ID)
	}
	return ids
}

func ensureGenerated(ctx context.Context, cacheDir, dataDir, baseDir string, mgr *provider.Manager, groups map[string]policy.EvaluatorGroup, policyTargets []complytime.TargetConfig, configVars map[string]string, repository, eid string, evaluatorIDs []string, graph *policy.DependencyGraph, requirementScope string) error {
	treeDigest, err := policy.ResolvedTreeDigest(graph)
	if err != nil {
		return fmt.Errorf("failed to identify resolved policy tree: %w", err)
	}
	needsGenerate, policyDigest, cpDigests, err := checkGenerationFreshness(
		dataDir, baseDir, repository, eid, treeDigest, requirementScope, evaluatorIDs,
	)
	if err != nil {
		return err
	}
	if !needsGenerate {
		return nil
	}
	globalVars := complytime.WithWorkspaceVar(configVars, baseDir)
	return runGeneration(ctx, cacheDir, dataDir, baseDir, mgr, groups, policyTargets, globalVars, repository, policyDigest, treeDigest, evaluatorIDs, cpDigests, requirementScope)
}

// runScanAndReport executes the scan across all targets and processes the
// combined output (reports + error checking). It delegates post-scan handling
// to processScanOutput.
func runScanAndReport(ctx context.Context, formats []string, logFormat string, mgr *provider.Manager, groups map[string]policy.EvaluatorGroup, reqToComplypackRef map[string]string, policyTargets []complytime.TargetConfig, repository, eid string, graph *policy.DependencyGraph, targetIDs []string, baseDir string, showPassing bool, selection *policy.ControlSelection, publications ...*scanPublication) error {
	planToReq := extractPlanToReqMap(graph)
	mappings := resolvedMappings{
		definitions:        policy.NewDefinitionContext(graph),
		reqToControl:       extractReqToControlMap(graph),
		reqToPlan:          reverseMap(planToReq),
		reqToComplypackRef: reqToComplypackRef,
	}
	if selection != nil && len(selection.ExcludedControlIDs) > 0 {
		mappings.exclusionGraph = graph
		mappings.excludedControlIDs = selection.ExcludedControlIDs
		mappings.excludedReqIDs = selection.ExcludedRequirementIDs
	}
	targetsWithWorkspace := injectWorkspaceIntoTargets(policyTargets, baseDir)
	scanOut, err := executeScan(ctx, mgr, groups, targetsWithWorkspace)
	if err != nil {
		return err
	}

	resolveAssessmentIDs(scanOut.assessments, planToReq)
	if selection != nil {
		scopeScanOutput(scanOut, selection)
	}
	return processScanOutput(formats, logFormat, scanOut, repository, &mappings, graph.MappingReferences, policyTargets, eid, targetIDs, baseDir, showPassing, publications...)
}

// processScanOutput handles post-scan output: prints operational warnings to
// stderr, writes the mandatory EvaluationLog, and attempts secondary format
// reports on a best-effort basis. Returns an error when operational failures
// are present (triggering non-zero exit).
func processScanOutput(formats []string, logFormat string, scanOut *scanOutput, repository string, mappings *resolvedMappings, policyRefs []gemara.MappingReference, policyTargets []complytime.TargetConfig, eid string, targetIDs []string, baseDir string, showPassing bool, publications ...*scanPublication) error {
	reportOperationalWarnings(scanOut.errors)
	evaluators, collisions, discardedTitles, bindingErr := buildEvaluators(
		repository, mappings, policyRefs,
		scanOut.mappingReferences, policyTargets,
		scanOut.assessments, scanOut.assessmentTargets, scanOut,
	)
	reportMappingCollisions(collisions)
	reportDiscardedMappingRefs(discardedTitles)

	outDir := filepath.Join(baseDir, complytime.WorkspaceDir, complytime.ScanOutputDir)
	if err := writeTargetReports(formats, logFormat, evaluators, outDir, repository, publications...); err != nil {
		return errors.Join(bindingErr, err)
	}

	fmt.Println(output.FormatScanSummary(scanOut.assessments, scanOut.assessmentTargets, mappings.reqToControl, eid, targetIDs, showPassing))
	if len(mappings.excludedControlIDs) > 0 {
		fmt.Printf("%d controls excluded from scope (Not Run)\n", len(mappings.excludedControlIDs))
	}

	if err := checkOperationalErrors(scanOut.errors); err != nil {
		return errors.Join(bindingErr, err)
	}
	return errors.Join(bindingErr, checkNothingAssessed(scanOut.assessments))
}

func writeTargetReports(formats []string, logFormat string, evaluators []*output.Evaluator,
	outDir, repository string, publications ...*scanPublication,
) error {
	for _, evaluator := range evaluators {
		if err := writeScanReports(formats, logFormat, evaluator, outDir, repository, publications...); err != nil {
			return err
		}
	}
	return nil
}

// reportOperationalWarnings prints provider-reported operational errors as
// WARNING lines to stderr. No output is produced when errors is empty.
func reportOperationalWarnings(errors []string) {
	if warnings := output.FormatOperationalWarnings(errors); warnings != "" {
		fmt.Fprint(os.Stderr, warnings)
	}
}

// reportMappingCollisions prints mapping reference collisions as WARNING lines
// to stderr and logs each collision via the structured logger. No output is
// produced when collisions is empty.
func reportMappingCollisions(collisions []output.MappingCollision) {
	if warnings := output.FormatMappingCollisions(collisions); warnings != "" {
		fmt.Fprint(os.Stderr, warnings)
	}
	for _, c := range collisions {
		logger.Warn("mapping reference collision",
			"id", c.ID,
			"retained", c.RetainedTitle,
			"discarded", c.DiscardedTitle,
			"policy_wins", c.PolicyWins,
		)
	}
}

// reportDiscardedMappingRefs logs provider mapping references that were
// discarded because they had empty IDs. Uses the project's configured
// logger rather than the package-level default.
func reportDiscardedMappingRefs(titles []string) {
	for _, title := range titles {
		logger.Warn("discarding provider mapping reference"+
			" with empty id",
			"title", title,
		)
	}
}

// checkOperationalErrors returns an error summarizing the count of operational
// failures. The returned error causes cobra to exit non-zero. Returns nil when
// no operational errors occurred.
func checkOperationalErrors(errors []string) error {
	if len(errors) > 0 {
		noun := "errors"
		if len(errors) == 1 {
			noun = "error"
		}
		return fmt.Errorf("scan completed with %d operational %s — some targets could not be evaluated", len(errors), noun)
	}
	return nil
}

// checkNothingAssessed returns an error when zero requirements received a
// definitive pass or fail result. A scan that produces no assessed results
// is a false-confidence hazard and must be surfaced.
func checkNothingAssessed(assessments []provider.AssessmentLog) error {
	if output.NothingAssessed(assessments) {
		fmt.Fprintf(os.Stderr, "\nWARNING: scan completed but no requirements were assessed — all may be not applicable for this target\n")
		return fmt.Errorf("scan completed with zero assessed requirements — verify policy and target compatibility")
	}
	return nil
}

// buildEvaluators creates one Evaluator per target, merging policy-level
// mapping references with that target's provider-reported references.
// Per-target merging prevents cross-target reference contamination and
// avoids false collision warnings when different targets return
// identical provider references.
func buildEvaluators(
	repository string,
	mappings *resolvedMappings,
	policyRefs []gemara.MappingReference,
	perTargetRefs map[string][]provider.MappingReference,
	policyTargets []complytime.TargetConfig,
	allAssessments []provider.AssessmentLog,
	assessmentTargets []string,
	scope *scanOutput,
) ([]*output.Evaluator, []output.MappingCollision, []string, error) {
	evaluators := make([]*output.Evaluator, 0, len(policyTargets))
	seenCollision := make(map[string]bool)
	var allCollisions []output.MappingCollision
	var allDiscarded []string
	var bindingErrors []error
	for _, target := range policyTargets {
		targetProviderRefs := perTargetRefs[target.ID]
		eval := output.NewEvaluator(
			repository, target.ID, target.Name,
			mappings.reqToControl, mappings.reqToPlan,
			mappings.reqToComplypackRef, nil,
		)

		targetAssessments := assessmentsForTarget(target.ID, allAssessments, assessmentTargets)
		filtered := scope != nil && scope.filtered
		if filtered && scope.unfilteredAssessments != nil {
			allTargetAssessments := assessmentsForTarget(target.ID, scope.unfilteredAssessments,
				scope.unfilteredTargets)
			validator := output.NewEvaluator(repository, target.ID, target.Name,
				mappings.reqToControl, mappings.reqToPlan, mappings.reqToComplypackRef, nil)
			if _, _, err := validator.BindDefinitions(mappings.definitions, allTargetAssessments,
				policyRefs, targetProviderRefs); err != nil {
				bindingErrors = append(bindingErrors, err)
				continue
			}
		}
		if filtered && len(targetAssessments) == 0 {
			fmt.Fprintf(os.Stderr, "WARNING: target %q returned no selected assessments; no report was written\n", target.ID)
			continue
		}
		collisions, discarded, err := eval.BindDefinitions(mappings.definitions, targetAssessments,
			policyRefs, targetProviderRefs, mappings.excludedReqIDs...)
		if err != nil {
			bindingErrors = append(bindingErrors, err)
			continue
		}
		// The same authored/provider collision across targets is one warning.
		for _, collision := range collisions {
			if !seenCollision[collision.ID] {
				seenCollision[collision.ID] = true
				allCollisions = append(allCollisions, collision)
			}
		}
		allDiscarded = append(allDiscarded, discarded...)
		eval.AddTarget(targetAssessments)
		eval.AddExcludedControls(mappings.exclusionGraph, mappings.excludedControlIDs)
		if err := eval.Err(); err != nil {
			bindingErrors = append(bindingErrors, err)
			continue
		}
		evaluators = append(evaluators, eval)
	}
	return evaluators, allCollisions, allDiscarded, errors.Join(bindingErrors...)
}

func assessmentsForTarget(targetID string, assessments []provider.AssessmentLog,
	assessmentTargets []string,
) []provider.AssessmentLog {
	var result []provider.AssessmentLog
	for index, assessment := range assessments {
		if assessmentTargets[index] == targetID {
			result = append(result, assessment)
		}
	}
	return result
}

// filterTargetByID narrows a target slice to the single target matching the
// given ID. Returns the original slice unchanged if no match is found (the
// caller has already validated the target exists via resolveTarget).
func filterTargetByID(targets []complytime.TargetConfig, targetID string) []complytime.TargetConfig {
	for _, t := range targets {
		if t.ID == targetID {
			return []complytime.TargetConfig{t}
		}
	}
	return targets
}

func filterTargetsForPolicy(targets []complytime.TargetConfig, policyID string) []complytime.TargetConfig {
	var result []complytime.TargetConfig
	for _, t := range targets {
		if slices.Contains(t.Policies, policyID) {
			result = append(result, t)
		}
	}
	return result
}

func checkGenerationFreshness(dataDir, baseDir, repository, eid, treeDigest, requirementScope string, evaluatorIDs []string) (needsGenerate bool, digest string, complypackDigests map[string]string, err error) {
	cacheState, err := cache.LoadState(dataDir)
	if err != nil {
		return false, "", nil, fmt.Errorf("failed to load cache state: %w", err)
	}
	policyState, _ := cacheState.GetPolicyState(repository)
	cpDigests := filterComplypackDigests(complypackDigestsByEvaluator(cacheState), evaluatorIDs)

	genState, err := policy.LoadGenerationState(baseDir, repository)
	if err != nil {
		return false, "", nil, fmt.Errorf("failed to load generation state: %w", err)
	}

	if genState != nil && genState.RequirementScope != requirementScope {
		fmt.Fprintf(os.Stderr, "Assessment scope changed for %s — regenerating\n", eid)
		return true, policyState.Digest, cpDigests, nil
	}
	return needsRegeneration(baseDir, genState, treeDigest, cpDigests, eid), policyState.Digest, cpDigests, nil
}

func complypackDigestsByEvaluator(cacheState *cache.State) map[string]string {
	m := make(map[string]string)
	for _, ps := range cacheState.Complypacks {
		if ps.EvaluatorID != "" && ps.Digest != "" {
			m[ps.EvaluatorID] = ps.Digest
		}
	}
	return m
}

// filterComplypackDigests returns a new map containing only the digests for
// evaluator-ids that had complypack content actually available during
// generation. If availableEvaluators is nil or empty, an empty map is returned.
func filterComplypackDigests(allDigests map[string]string, availableEvaluators []string) map[string]string {
	filtered := make(map[string]string)
	for _, evalID := range availableEvaluators {
		if digest, ok := allDigests[evalID]; ok {
			filtered[evalID] = digest
		}
	}
	return filtered
}

func needsRegeneration(baseDir string, genState *policy.GenerationState, treeDigest string, complypackDigests map[string]string, eid string) bool {
	if genState == nil {
		fmt.Fprintf(os.Stderr, "No prior generation found — generating artifacts for %s\n", eid)
		return true
	}
	if len(genState.EvaluatorIDs) == 0 {
		fmt.Fprintf(os.Stderr, "Generation state has unknown evaluator ownership for %s — regenerating\n", eid)
		return true
	}
	if !genState.IsFresh(treeDigest, complypackDigests) {
		fmt.Fprintf(os.Stderr, "Resolved policy tree or complypack updated for %s — regenerating\n", eid)
		return true
	}
	if !evaluatorArtifactsExist(baseDir, genState.EvaluatorIDs) {
		fmt.Fprintf(os.Stderr, "Generated artifacts missing on disk for %s — regenerating\n", eid)
		return true
	}
	fmt.Fprintf(os.Stderr, "Reusing generated artifacts for %s (unchanged since last generate)\n", eid)
	return false
}

func evaluatorArtifactsExist(baseDir string, evaluatorIDs []string) bool {
	for _, evalID := range evaluatorIDs {
		evalDir := filepath.Join(baseDir, complytime.WorkspaceDir, evalID)
		info, err := os.Stat(evalDir)
		if err != nil || !info.IsDir() {
			return false
		}
		entries, err := os.ReadDir(evalDir)
		if err != nil || len(entries) == 0 {
			return false
		}
	}
	return true
}

func runGeneration(ctx context.Context, cacheDir, dataDir, baseDir string, mgr *provider.Manager, groups map[string]policy.EvaluatorGroup, policyTargets []complytime.TargetConfig, globalVars map[string]string, repository, policyDigest, treeDigest string, evaluatorIDs []string, complypackDigests map[string]string, requirementScope string) error {
	if len(groups) == 0 || len(policyTargets) == 0 {
		return nil
	}
	genSpin := terminal.NewSpinner("Generating policy artifacts...")
	genSpin.Start()
	defer genSpin.Stop()

	availableEvaluators, err := generateForAllTargets(ctx, cacheDir, dataDir, mgr, groups, policyTargets, globalVars)
	if err != nil {
		return err
	}

	filteredDigests := filterComplypackDigests(complypackDigests, availableEvaluators)
	newGenState := policy.NewGenerationState(repository, policyDigest, treeDigest, evaluatorIDs, filteredDigests)
	newGenState.RequirementScope = requirementScope
	if err := policy.SaveGenerationState(baseDir, repository, newGenState); err != nil {
		return fmt.Errorf("failed to save generation state: %w", err)
	}
	return nil
}

// generateForAllTargets invokes providers for each evaluator/target combination.
// It returns the list of evaluator-ids that had complypack content available
// (non-empty content path from LookupByEvaluatorID).
type generationRouter interface {
	GetProvider(string) (*provider.LoadedProvider, error)
	ListProviders() []*provider.LoadedProvider
	RouteGenerate(context.Context, string, map[string]string, map[string]string, []provider.AssessmentConfiguration, string) error
}

func generateForAllTargets(ctx context.Context, cacheDir, dataDir string, mgr generationRouter, groups map[string]policy.EvaluatorGroup, policyTargets []complytime.TargetConfig, globalVars map[string]string) ([]string, error) {
	cacheState, stateErr := cache.LoadState(dataDir)
	if stateErr != nil {
		// Degrade gracefully: a corrupt state.json should not block
		// scanning when the complypack content on disk is valid.
		// LookupByEvaluatorID falls back to directory scan when
		// state is nil.
		fmt.Fprintf(os.Stderr,
			"WARNING: failed to load cache state, falling back to directory scan: %v\n",
			stateErr)
		cacheState = nil
	}
	complypackCache := cache.NewComplypackCache(cacheDir, cacheState)
	workspace := globalVars[complytime.WorkspaceVarKey]
	if len(policyTargets) > 0 {
		if err := invalidateGenerationBeforeWrite(workspace, mgr, groups); err != nil {
			return nil, err
		}
	}
	var availableEvaluators []string
	for evalID, group := range groups {
		// Look up cached complypack content for this evaluator-id.
		// If no complypack is cached, contentPath is "" (backward compatible).
		contentPath, _, err := complypackCache.LookupByEvaluatorID(evalID)
		if err != nil {
			return nil, fmt.Errorf("failed to look up complypack for evaluator %s: %w", evalID, err)
		}
		if contentPath != "" {
			availableEvaluators = append(availableEvaluators, evalID)
		}
		for _, target := range policyTargets {
			targetVars := complytime.WithWorkspaceVar(target.Variables, workspace)
			if err := mgr.RouteGenerate(ctx, evalID, globalVars, targetVars, group.Configs, contentPath); err != nil {
				return nil, err
			}
		}
	}
	return availableEvaluators, nil
}

func invalidateGenerationBeforeWrite(workspace string, mgr generationRouter, groups map[string]policy.EvaluatorGroup) error {
	affected := make(map[string]bool)
	for evaluatorID := range groups {
		if evaluatorID == "" {
			for _, loaded := range mgr.ListProviders() {
				affected[loaded.Info.EvaluatorID] = true
			}
			continue
		}
		// Validate all routes before invalidating state or starting any writes.
		if _, err := mgr.GetProvider(evaluatorID); err != nil {
			return fmt.Errorf("no provider registered for evaluator %q: %w", evaluatorID, err)
		}
		affected[evaluatorID] = true
	}
	for evaluatorID := range affected {
		warnings, err := policy.InvalidateForEvaluator(workspace, evaluatorID)
		if err != nil {
			return fmt.Errorf("invalidate generation for %q: %w", evaluatorID, err)
		}
		if len(warnings) > 0 {
			return fmt.Errorf("cannot safely invalidate generation for %q: %s; "+
				"pause workspace activity and inspect the reported state; see "+
				"docs/EVIDENCE.md#coordinated-operations",
				evaluatorID, strings.Join(warnings, "; "))
		}
	}
	return nil
}

func executeScan(ctx context.Context, mgr *provider.Manager, groups map[string]policy.EvaluatorGroup, policyTargets []complytime.TargetConfig) (*scanOutput, error) {
	scanSpin := terminal.NewSpinner("Scanning targets...")
	scanSpin.Start()
	defer scanSpin.Stop()

	return scanAllTargets(ctx, mgr, groups, policyTargets)
}

func scanAllTargets(ctx context.Context, mgr *provider.Manager, groups map[string]policy.EvaluatorGroup, policyTargets []complytime.TargetConfig) (*scanOutput, error) {
	out := &scanOutput{
		mappingReferences: make(map[string][]provider.MappingReference),
	}

	for _, target := range policyTargets {
		results, opErrors, mappingRefs, err := scanSingleTarget(ctx, mgr, groups, target)
		if err != nil {
			return nil, err
		}
		out.assessments = append(out.assessments, results...)
		for range results {
			out.assessmentTargets = append(out.assessmentTargets, target.ID)
		}
		out.errors = append(out.errors, opErrors...)
		out.mappingReferences[target.ID] = append(
			out.mappingReferences[target.ID], mappingRefs...,
		)
	}

	return out, nil
}

// scanOutput holds the combined results of scanning all targets, separating
// evaluation results (assessments) from operational failures (errors).
// Mapping references are stored per-target to prevent cross-target
// contamination when building per-target EvaluationLogs.
type scanOutput struct {
	filtered              bool
	assessments           []provider.AssessmentLog
	assessmentTargets     []string
	unfilteredAssessments []provider.AssessmentLog
	unfilteredTargets     []string
	errors                []string
	mappingReferences     map[string][]provider.MappingReference
}

func scanSingleTarget(
	ctx context.Context,
	mgr *provider.Manager,
	groups map[string]policy.EvaluatorGroup,
	target complytime.TargetConfig,
) ([]provider.AssessmentLog, []string, []provider.MappingReference, error) {
	providerTargets := []provider.Target{{
		TargetID:  target.ID,
		Variables: target.Variables,
	}}

	// Sort evaluator IDs for deterministic iteration order (D6).
	evalIDs := make([]string, 0, len(groups))
	for evalID := range groups {
		evalIDs = append(evalIDs, evalID)
	}
	slices.Sort(evalIDs)

	var results []provider.AssessmentLog
	var operationalErrors []string
	var mappingRefs []provider.MappingReference
	for _, evalID := range evalIDs {
		scanResult, routeErr := mgr.RouteScanResult(ctx, evalID, providerTargets)
		if routeErr != nil {
			return nil, nil, nil, routeErr
		}
		results = append(results, scanResult.Assessments...)
		operationalErrors = append(operationalErrors, scanResult.Errors...)
		mappingRefs = append(mappingRefs, scanResult.MappingReferences...)
	}
	return results, operationalErrors, mappingRefs, nil
}

func writeScanReports(formats []string, logFormat string, eval *output.Evaluator, outDir, repository string, publications ...*scanPublication) error {
	if err := eval.Err(); err != nil {
		return err
	}
	logPath, err := eval.Write(outDir, logFormat)
	if err != nil {
		return fmt.Errorf("failed to write evaluation log: %w", err)
	}
	fmt.Printf("Evaluation log written: %s [target: %s]\n", logPath, eval.TargetID())
	recordScanReport(publications, logPath)

	writeFormatReports(formats, eval, logPath, outDir, repository, publications...)

	return nil
}

// writeFormatReports iterates over requested formats, calling the per-format
// writer for each. Errors are collected as warnings and printed to stderr
// rather than aborting the scan — secondary reports are best-effort outputs
// derived from the EvaluationLog (which is already written).
func writeFormatReports(formats []string, eval *output.Evaluator, logPath, outDir, repository string, publications ...*scanPublication) {
	if err := eval.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: secondary reports refused: %v\n", err)
		return
	}
	var warnings []string
	for _, f := range formats {
		var err error
		var path string
		switch f {
		case complytime.OutputFormatPretty:
			path, err = writePrettyReport(eval, logPath, outDir, repository)
		case complytime.OutputFormatSARIF:
			path, err = writeSARIFReport(eval, outDir)
		case complytime.OutputFormatOSCAL:
			path, err = writeOSCALReport(eval, outDir)
		default:
			warnings = append(warnings,
				fmt.Sprintf("warning: unsupported format %q (skipped)", f))
			continue
		}
		if err != nil {
			warnings = append(warnings,
				fmt.Sprintf("warning: %s formatter failed: %v", f, err))
		} else {
			recordScanReport(publications, path)
		}
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, w)
	}
}

var writePrettyReport = func(eval *output.Evaluator, logPath, outDir, repository string) (string, error) {
	md := output.NewMarkdown(repository, eval.GemaraLog())
	md.SetEmbedEvaluationLog(logPath)
	mdPath, err := md.Write(outDir)
	if err != nil {
		return "", fmt.Errorf("failed to write markdown report: %w", err)
	}
	fmt.Printf("Markdown report written: %s\n\n", mdPath)
	return mdPath, nil
}

var writeSARIFReport = func(eval *output.Evaluator, outDir string) (string, error) {
	sarifPath, err := output.ToSARIF(eval.GemaraLog(), "file:///scan", outDir)
	if err != nil {
		return "", fmt.Errorf("failed to export SARIF: %w", err)
	}
	fmt.Printf("SARIF report written: %s\n\n", sarifPath)
	return sarifPath, nil
}

var writeOSCALReport = func(eval *output.Evaluator, outDir string) (string, error) {
	oscalPath, err := eval.WriteOSCAL(outDir)
	if err != nil {
		return "", fmt.Errorf("failed to export OSCAL: %w", err)
	}
	fmt.Printf("OSCAL report written: %s\n\n", oscalPath)
	return oscalPath, nil
}

// injectWorkspaceIntoTargets returns a copy of targets with the resolved
// workspace directory injected into each target's Variables map. This ensures
// providers receive the absolute workspace path during scan without mutating
// the original config.
func injectWorkspaceIntoTargets(targets []complytime.TargetConfig, baseDir string) []complytime.TargetConfig {
	result := make([]complytime.TargetConfig, len(targets))
	for i, t := range targets {
		result[i] = t
		result[i].Variables = complytime.WithWorkspaceVar(t.Variables, baseDir)
	}
	return result
}

// extractReqToControlMap builds a requirement-ID → control-ID mapping
// from the parsed control catalogs in the dependency graph.
func extractReqToControlMap(graph *policy.DependencyGraph) map[string]string {
	m := make(map[string]string)
	if graph == nil {
		return m
	}
	for _, ctrl := range graph.Controls {
		if ctrl.Parsed == nil {
			continue
		}
		for _, c := range ctrl.Parsed.Controls {
			for _, ar := range c.AssessmentRequirements {
				m[ar.Id] = c.Id
			}
		}
	}
	return m
}

// extractPlanToReqMap builds a plan-ID → requirement-ID mapping from the
// assessment plans in the dependency graph. Providers return plan IDs in
// their results; this map resolves them to actual requirement IDs.
func extractPlanToReqMap(graph *policy.DependencyGraph) map[string]string {
	m := make(map[string]string)
	if graph == nil {
		return m
	}
	for _, a := range graph.Assessments {
		if a.RequirementID != "" {
			m[a.ID] = a.RequirementID
		}
	}
	return m
}

// resolveAssessmentIDs replaces provider match IDs in assessment results with
// actual requirement IDs using the plan-to-requirement mapping from the policy
// graph. Providers return plan IDs for plan-scoped assessments, while global
// evaluators can return requirement IDs directly.
func resolveAssessmentIDs(assessments []provider.AssessmentLog, planToReq map[string]string) {
	requirements := make(map[string]bool, len(planToReq))
	for _, reqID := range planToReq {
		requirements[reqID] = true
	}
	for i := range assessments {
		matchID := assessments[i].PlanID
		if matchID == "" {
			matchID = assessments[i].RequirementID
		}
		if reqID, ok := planToReq[matchID]; ok {
			assessments[i].PlanID = matchID
			assessments[i].RequirementID = reqID
		} else {
			// The wire field is a match ID, not necessarily an assessment plan.
			assessments[i].PlanID = ""
			if assessments[i].RequirementID == "" {
				if !requirements[matchID] {
					logger.Warn("unresolved assessment ID",
						"matchID", matchID,
						"hint", "provider returned an ID not found in the policy graph")
				}
				assessments[i].RequirementID = matchID
			}
		}
	}
}

// reverseMap inverts a string-to-string map. If multiple keys map to the same
// value, omit that ambiguous fallback rather than selecting an arbitrary key.
func reverseMap(m map[string]string) map[string]string {
	r := make(map[string]string, len(m))
	ambiguous := make(map[string]bool)
	for k, v := range m {
		if ambiguous[v] {
			continue
		}
		if _, ok := r[v]; ok {
			delete(r, v)
			ambiguous[v] = true
			continue
		}
		r[v] = k
	}
	return r
}

// buildReqToComplypackRef produces a pre-resolved match-ID →
// OCI reference (repository@digest) map by composing two lookups:
//
//  1. state.Complypacks: evaluator-ID → repository@digest
//  2. evaluator groups: match-ID → evaluator-ID
//
// The match-ID is cfg.MatchID(), which prefers PlanID and falls back to
// RequirementID. Resolving the chain here keeps the Evaluator free of
// evaluator-ID routing concerns and makes it easier to change selection
// logic later (e.g., per-requirement complypack selection).
func buildReqToComplypackRef(dataDir string, groups map[string]policy.EvaluatorGroup) map[string]string {
	m := make(map[string]string)
	if len(groups) == 0 {
		return m
	}
	state, err := cache.LoadState(dataDir)
	if err != nil {
		logger.Debug("failed to load cache state for complypack ref resolution", "error", err)
		return m
	}

	evalToRef := make(map[string]string)
	for repo, ps := range state.Complypacks {
		if ps.Digest == "" || ps.EvaluatorID == "" {
			continue
		}
		if existing, ok := evalToRef[ps.EvaluatorID]; ok {
			logger.Warn("multiple complypacks cached for same evaluator",
				"evaluator", ps.EvaluatorID, "kept", existing, "dropped", repo+"@"+ps.Digest)
		}
		evalToRef[ps.EvaluatorID] = repo + "@" + ps.Digest
	}
	if len(evalToRef) == 0 {
		return m
	}

	for evalID, group := range groups {
		ref, ok := evalToRef[evalID]
		if !ok {
			continue
		}
		for _, cfg := range group.Configs {
			m[cfg.MatchID()] = ref
		}
	}
	return m
}
