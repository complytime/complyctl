// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestScanCommand_IncludeControlValues(t *testing.T) {
	cmd := scanCmd(&Common{})
	require.NoError(t, cmd.ParseFlags([]string{
		"--include-control", "AC-1, AC-2", "--include-control=", "--include-control", "AC-3",
	}))
	values, err := cmd.Flags().GetStringArray("include-control")
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-1", " AC-2", "", "AC-3"}, splitControlIDs(values))
}

func TestScanCommand_ExcludeControlAccepted(t *testing.T) {
	cmd := scanCmd(&Common{})
	require.NoError(t, cmd.ParseFlags([]string{
		"--exclude-control", "AC-1, AC-2", "--exclude-control", "AC-3",
	}))
	assert.False(t, cmd.Flags().Lookup("exclude-control").Hidden)
	require.NoError(t, cmd.Args(cmd, nil))
	values, err := cmd.Flags().GetStringArray("exclude-control")
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-1", " AC-2", "AC-3"}, splitControlIDs(values))
}

func TestScanCommand_ControlFlagConflicts(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"include-first", []string{"--include-control", "AC-1", "--exclude-control", "AC-2"},
			[]string{"--include-control", "--exclude-control"}},
		{"exclude-first", []string{"--exclude-control", "AC-2", "--include-control", "AC-1"},
			[]string{"--include-control", "--exclude-control"}},
		{"empty", []string{"--include-control=", "--exclude-control="},
			[]string{"--include-control", "--exclude-control"}},
		{"empty-include", []string{"--include-control=", "--exclude-control", "AC-1"},
			[]string{"--include-control", "--exclude-control"}},
		{"empty-exclude", []string{"--include-control", "AC-1", "--exclude-control="},
			[]string{"--include-control", "--exclude-control"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cmd := scanCmd(&Common{})
			cmd.SetArgs(tc.args)
			err := cmd.Execute()
			require.Error(t, err)
			for _, part := range tc.want {
				assert.ErrorContains(t, err, part)
			}
		})
	}
}

func TestScanCommand_NoControlFlags(t *testing.T) {
	cmd := scanCmd(&Common{})
	require.NoError(t, cmd.ParseFlags(nil))
	assert.False(t, cmd.Flags().Changed(includeControlFlag))
	assert.False(t, cmd.Flags().Changed(excludeControlFlag))
	require.NoError(t, cmd.Args(cmd, nil))
}

func TestScanCommand_HelpExplainsScopedProviderRequirement(t *testing.T) {
	cmd := scanCmd(&Common{})
	assert.Contains(t, cmd.UsageString(), "verified provider builds")
	assert.Contains(t, cmd.Long, "https://github.com/complytime/complyctl/")
	assert.NotContains(t, cmd.Long, "see docs/QUICK_START.md")
}

func TestScanCommand_ShowsExclusionAndRejectsOldFlags(t *testing.T) {
	cmd := scanCmd(&Common{})
	assert.Contains(t, cmd.UsageString(), "--exclude-control")
	for _, args := range [][]string{{"--control-id", "AC-1"}, {"-c", "AC-1"}} {
		t.Run(args[0], func(t *testing.T) {
			err := scanCmd(&Common{}).ParseFlags(args)
			require.ErrorContains(t, err, "unknown")
		})
	}
}

func TestScanCommand_ConflictPrecedesRootHooks(t *testing.T) {
	original := os.Stderr
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	os.Stderr = writer
	t.Cleanup(func() { os.Stderr = original })

	cmd := New()
	cmd.SetArgs([]string{"scan", "--debug", "--include-control", "AC-1", "--exclude-control", "AC-2"})
	err = cmd.Execute()
	require.NoError(t, writer.Close())
	stderr, readErr := io.ReadAll(reader)
	require.NoError(t, readErr)
	require.NoError(t, reader.Close())
	require.ErrorContains(t, err, "--include-control")
	assert.ErrorContains(t, err, "--exclude-control")
	assert.NotContains(t, string(stderr), "Debug log:")
}

func TestScanCommand_EmptyControlItemPrecedesRootHooks(t *testing.T) {
	for _, flag := range []string{"--include-control", "--exclude-control"} {
		t.Run(flag, func(t *testing.T) {
			original := os.Stderr
			reader, writer, err := os.Pipe()
			require.NoError(t, err)
			os.Stderr = writer
			t.Cleanup(func() { os.Stderr = original })

			cmd := New()
			cmd.SetArgs([]string{"scan", "--debug", flag, "AC-1, "})
			err = cmd.Execute()
			require.NoError(t, writer.Close())
			stderr, readErr := io.ReadAll(reader)
			require.NoError(t, readErr)
			require.NoError(t, reader.Close())
			require.ErrorContains(t, err, flag)
			assert.ErrorContains(t, err, "empty")
			assert.NotContains(t, string(stderr), "Debug log:")
		})
	}
}

func TestScanCommand_EmptyControlItemReportsAvailableContext(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"explicit policy", []string{"scan", "prod", "--policy-id", "example",
			"--include-control", "AC-1,"}, `policy "example"`},
		{"inferred policy", []string{"scan", "prod", "--exclude-control", ","},
			`target "prod"`},
		{"no policy or target", []string{"scan", "--exclude-control", ""},
			"policy not resolved"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := New()
			cmd.SetArgs(test.args)
			err := cmd.Execute()
			require.ErrorContains(t, err, "empty")
			assert.ErrorContains(t, err, test.want)
		})
	}
}

func TestVerifyScopedProviders_RejectsUnverifiedEvaluator(t *testing.T) {
	groups := map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}}
	lookup := func(string) (*provider.LoadedProvider, error) {
		return &provider.LoadedProvider{
			Client: &scopeTestProvider{version: "unverified"},
		}, nil
	}
	err := verifyScopedProviders(context.Background(), lookup, groups, excludeControlFlag)
	require.ErrorContains(t, err, `"opa"`)
	assert.ErrorContains(t, err, `"unverified"`)
	assert.ErrorContains(t, err, "--exclude-control")
	assert.NotContains(t, err.Error(), "--include-control")

	err = verifyScopedProviders(context.Background(), lookup, groups, includeControlFlag)
	assert.ErrorContains(t, err, "--include-control")
	err = verifyScopedProviders(context.Background(), lookup,
		map[string]policy.EvaluatorGroup{"": {}}, includeControlFlag)
	require.ErrorContains(t, err, "evaluator binding")
	assert.NoError(t, verifyScopedProviders(context.Background(), nil, nil, includeControlFlag))
}

func TestProcessScanOutput_ExcludedControlRecordedNotRun(t *testing.T) {
	graph := &policy.DependencyGraph{Controls: []policy.Control{{
		ID: "catalog.yaml", Parsed: &gemara.ControlCatalog{
			Metadata: gemara.Metadata{Id: "catalog", Version: "1"},
			Title:    "Catalog",
			Controls: []gemara.Control{
				{Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{{
					Id: "req-1", Text: "Excluded requirement", Applicability: []string{"all"},
				}}},
				{Id: "AC-2", AssessmentRequirements: []gemara.AssessmentRequirement{{
					Id: "req-2", Text: "Evaluated requirement", Applicability: []string{"all"},
				}}},
				{Id: "AC-3"},
			},
		},
	}}}
	mappings := &resolvedMappings{
		definitions:        policy.NewDefinitionContext(graph),
		reqToControl:       map[string]string{"req-1": "AC-1", "req-2": "AC-2"},
		exclusionGraph:     graph,
		excludedControlIDs: []string{"AC-1", "AC-3"},
		excludedReqIDs:     []string{"req-1"},
	}
	out := &scanOutput{
		assessments: []provider.AssessmentLog{
			{RequirementID: "req-1", Steps: []provider.Step{{Name: "extra", Result: provider.ResultFailed}}},
			{RequirementID: "req-2", Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}}},
		},
		assessmentTargets: []string{"target", "target"},
	}
	scopeScanOutput(out, &policy.ControlSelection{
		Configs: []provider.AssessmentConfiguration{{RequirementID: "req-2"}},
	})
	workspace := t.TempDir()
	err := processScanOutput(nil, "json", out, "repo", mappings, nil,
		[]complytime.TargetConfig{{ID: "target"}}, "policy", []string{"target"}, workspace, true)
	require.NoError(t, err)
	logs, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	data, err := os.ReadFile(logs[0])
	require.NoError(t, err)
	var log struct {
		Result      gemara.Result              `json:"result"`
		Evaluations []gemara.ControlEvaluation `json:"evaluations"`
	}
	require.NoError(t, json.Unmarshal(data, &log))
	assert.Equal(t, gemara.Passed, log.Result)
	require.Len(t, log.Evaluations, 2)
	assert.Equal(t, "AC-2", log.Evaluations[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, log.Evaluations[0].Result)
	assert.Equal(t, "AC-1", log.Evaluations[1].Control.EntryId)
	assert.Equal(t, gemara.NotRun, log.Evaluations[1].Result)
	assert.Contains(t, log.Evaluations[1].Message, "excluded")
}

func TestVerifyScopedProviders_RejectsLookupDescribeAndHealthFailures(t *testing.T) {
	lookupErr := errors.New("provider lookup failed")
	describeErr := errors.New("describe failed")
	tests := []struct {
		name        string
		lookup      func(string) (*provider.LoadedProvider, error)
		wantErr     error
		wantMessage string
	}{
		{
			name: "lookup failure",
			lookup: func(string) (*provider.LoadedProvider, error) {
				return nil, lookupErr
			},
			wantErr:     lookupErr,
			wantMessage: `cannot verify control filtering for evaluator "opa"`,
		},
		{
			name: "describe failure",
			lookup: func(string) (*provider.LoadedProvider, error) {
				return &provider.LoadedProvider{
					Client: &scopeDescribeProvider{err: describeErr},
				}, nil
			},
			wantErr:     describeErr,
			wantMessage: `cannot verify control filtering for evaluator "opa"`,
		},
		{
			name: "unhealthy verified build",
			lookup: func(string) (*provider.LoadedProvider, error) {
				return &provider.LoadedProvider{
					Client: &scopeDescribeProvider{
						response: &provider.DescribeResponse{Version: opaScopedGenerationVersion},
					},
				}, nil
			},
			wantMessage: `evaluator "opa" version "` + opaScopedGenerationVersion + `" is not verified`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyScopedProviders(context.Background(), tc.lookup,
				map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}}, includeControlFlag)
			require.ErrorContains(t, err, tc.wantMessage)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
			}
		})
	}
}

func TestVerifyScopedProviders_RejectsOPAWithWorkingDirectoryArtifacts(t *testing.T) {
	groups := map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}}
	lookup := func(string) (*provider.LoadedProvider, error) {
		return &provider.LoadedProvider{
			Client: &scopeTestProvider{version: "0.3.0"},
		}, nil
	}
	require.ErrorContains(t, verifyScopedProviders(context.Background(), lookup, groups, includeControlFlag),
		`evaluator "opa" version "0.3.0" is not verified`)
}

func TestVerifyScopedProviders_AcceptsWorkspaceAwareOPABuild(t *testing.T) {
	groups := map[string]policy.EvaluatorGroup{"opa": {EvaluatorID: "opa"}}
	lookup := func(string) (*provider.LoadedProvider, error) {
		return &provider.LoadedProvider{
			Client: &scopeTestProvider{version: opaScopedGenerationVersion},
		}, nil
	}
	require.NoError(t, verifyScopedProviders(context.Background(), lookup, groups, includeControlFlag))
}

func TestVerifyScopedProviders_RequiresAmpelZeroMatchFix(t *testing.T) {
	groups := map[string]policy.EvaluatorGroup{"ampel": {EvaluatorID: "ampel"}}
	plugin := &scopeTestProvider{version: "0.3.0"}
	lookup := func(string) (*provider.LoadedProvider, error) {
		return &provider.LoadedProvider{Client: plugin}, nil
	}
	require.ErrorContains(t, verifyScopedProviders(context.Background(), lookup, groups, includeControlFlag),
		`evaluator "ampel" version "0.3.0" is not verified`)
	plugin.version = ampelScopedGenerationVersion
	require.NoError(t, verifyScopedProviders(context.Background(), lookup, groups, includeControlFlag))
}

func TestScopeScanOutput_KeepsOnlySelectedResultsAndTargetAlignment(t *testing.T) {
	scan := &scanOutput{
		assessments: []provider.AssessmentLog{
			{PlanID: "other-plan", Steps: []provider.Step{{Result: provider.ResultPassed}}},
			{PlanID: "selected-plan", Steps: []provider.Step{{Result: provider.ResultFailed}}},
			{RequirementID: "selected-req", Steps: []provider.Step{{Result: provider.ResultSkipped}}},
		},
		assessmentTargets: []string{"first", "second", "first"},
		errors:            []string{"provider operational error"},
	}
	selection := &policy.ControlSelection{ControlIDs: []string{"AC-2", "AC-3"},
		Configs: []provider.AssessmentConfiguration{{RequirementID: "selected-req"}}}
	resolveAssessmentIDs(scan.assessments, map[string]string{
		"other-plan": "other-req", "selected-plan": "selected-req",
	})
	scopeScanOutput(scan, selection)
	require.Len(t, scan.assessments, 2)
	assert.Equal(t, "selected-plan", scan.assessments[0].PlanID)
	assert.Equal(t, []string{"second", "first"}, scan.assessmentTargets)
	assert.Equal(t, []string{"provider operational error"}, scan.errors)
}

func TestScopedScanOutput_RejectsInvalidUnselectedResultsPerTarget(t *testing.T) {
	for _, invalid := range []provider.AssessmentLog{
		{RequirementID: "unknown"},
		{RequirementID: "other", PlanID: "unknown-plan"},
	} {
		t.Run(invalid.RequirementID, func(t *testing.T) {
			workspace := t.TempDir()
			out := &scanOutput{
				assessments: []provider.AssessmentLog{
					{RequirementID: "selected", Steps: []provider.Step{{Result: provider.ResultPassed}}},
					invalid,
					{RequirementID: "selected", Steps: []provider.Step{{Result: provider.ResultPassed}}},
				},
				assessmentTargets: []string{"bad", "bad", "good"},
			}
			scopeScanOutput(out, &policy.ControlSelection{
				Configs: []provider.AssessmentConfiguration{{RequirementID: "selected"}},
			})
			mappings := &resolvedMappings{
				definitions:  testRequirementDefinitions(map[string]string{"selected": "AC-1", "other": "AC-2"}),
				reqToControl: map[string]string{"selected": "AC-1", "other": "AC-2"},
			}
			err := processScanOutput(nil, "json", out, "repo", mappings, nil,
				[]complytime.TargetConfig{{ID: "bad"}, {ID: "good"}}, "policy",
				[]string{"bad", "good"}, workspace, true)
			require.Error(t, err)
			assert.Contains(t, err.Error(), `target "bad"`)
			logs, globErr := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
			require.NoError(t, globErr)
			require.Len(t, logs, 1)
			assert.Contains(t, filepath.Base(logs[0]), "-good-")
		})
	}
}

func TestScopedScanOutput_RejectsInvalidTargetWithoutSelectedResults(t *testing.T) {
	workspace := t.TempDir()
	out := &scanOutput{
		assessments: []provider.AssessmentLog{
			{RequirementID: "unknown"},
			{RequirementID: "selected", Steps: []provider.Step{{Result: provider.ResultPassed}}},
		},
		assessmentTargets: []string{"bad", "good"},
	}
	scopeScanOutput(out, &policy.ControlSelection{
		Configs: []provider.AssessmentConfiguration{{RequirementID: "selected"}},
	})
	mappings := &resolvedMappings{
		definitions:  testRequirementDefinitions(map[string]string{"selected": "AC-1"}),
		reqToControl: map[string]string{"selected": "AC-1"},
	}
	err := processScanOutput(nil, "json", out, "repo", mappings, nil,
		[]complytime.TargetConfig{{ID: "bad"}, {ID: "good"}}, "policy",
		[]string{"bad", "good"}, workspace, true)
	require.ErrorContains(t, err, `target "bad"`)
	assert.ErrorContains(t, err, `unknown requirement "unknown"`)
	logs, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Contains(t, filepath.Base(logs[0]), "-good-")
}

func TestScopedScanOutput_RejectsUnknownWireMatchID(t *testing.T) {
	workspace := t.TempDir()
	out := &scanOutput{
		assessments: []provider.AssessmentLog{
			{PlanID: "unknown-plan"},
			{PlanID: "selected-plan", Steps: []provider.Step{{Result: provider.ResultPassed}}},
		},
		assessmentTargets: []string{"bad", "good"},
	}
	resolveAssessmentIDs(out.assessments, map[string]string{"selected-plan": "selected"})
	scopeScanOutput(out, &policy.ControlSelection{
		Configs: []provider.AssessmentConfiguration{{RequirementID: "selected"}},
	})
	definitions := testRequirementDefinitions(map[string]string{"selected": "AC-1"})
	definitions.Plans["selected-plan"] = policy.PlanDefinition{
		RequirementID: "selected", Document: policy.DefinitionDocument{ID: "policy", Title: "Policy"},
	}
	mappings := &resolvedMappings{definitions: definitions,
		reqToControl: map[string]string{"selected": "AC-1"}, reqToPlan: map[string]string{"selected": "selected-plan"}}
	err := processScanOutput(nil, "json", out, "repo", mappings, nil,
		[]complytime.TargetConfig{{ID: "bad"}, {ID: "good"}}, "policy",
		[]string{"bad", "good"}, workspace, true)
	require.ErrorContains(t, err, `unknown requirement "unknown-plan"`)
	logs, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Contains(t, filepath.Base(logs[0]), "-good-")
}

func TestScopedScanOutput_DoesNotPublishUnselectedDefinition(t *testing.T) {
	workspace := t.TempDir()
	definitions := testRequirementDefinitions(map[string]string{"selected": "AC-1", "other": "AC-2"})
	definitions.Requirements["other"] = policy.RequirementDefinition{
		ControlID: "AC-2", Document: policy.DefinitionDocument{ID: "other-catalog", Title: "Other"},
	}
	out := &scanOutput{
		assessments: []provider.AssessmentLog{
			{RequirementID: "selected", Steps: []provider.Step{{Result: provider.ResultPassed}}},
			{RequirementID: "other", Steps: []provider.Step{{Result: provider.ResultPassed}}},
		},
		assessmentTargets: []string{"target", "target"},
	}
	scopeScanOutput(out, &policy.ControlSelection{
		Configs: []provider.AssessmentConfiguration{{RequirementID: "selected"}},
	})
	mappings := &resolvedMappings{definitions: definitions,
		reqToControl: map[string]string{"selected": "AC-1", "other": "AC-2"}}
	require.NoError(t, processScanOutput(nil, "json", out, "repo", mappings, nil,
		[]complytime.TargetConfig{{ID: "target"}}, "policy", []string{"target"}, workspace, true))
	logs, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	data, err := os.ReadFile(logs[0])
	require.NoError(t, err)
	assert.NotContains(t, string(data), "other-catalog")
}

type scopeTestProvider struct {
	provider.Provider
	version string
}

type scopeDescribeProvider struct {
	provider.Provider
	response *provider.DescribeResponse
	err      error
}

func (p *scopeDescribeProvider) Describe(context.Context, *provider.DescribeRequest) (*provider.DescribeResponse, error) {
	return p.response, p.err
}

func (p *scopeTestProvider) Describe(context.Context, *provider.DescribeRequest) (*provider.DescribeResponse, error) {
	return &provider.DescribeResponse{Healthy: true, Version: p.version}, nil
}

func TestProcessScanOutput_OmitsTargetsAndControlsWithoutAssessments(t *testing.T) {
	workspace := t.TempDir()
	mappings := &resolvedMappings{
		reqToControl: map[string]string{"req": "AC-2", "skipped-req": "AC-4"},
		definitions:  testRequirementDefinitions(map[string]string{"req": "AC-2", "skipped-req": "AC-4"}),
	}
	out := &scanOutput{
		filtered: true,
		assessments: []provider.AssessmentLog{
			{RequirementID: "req", Steps: []provider.Step{{Result: provider.ResultPassed}}},
			{RequirementID: "skipped-req", Steps: []provider.Step{{Result: provider.ResultSkipped}}},
		},
		assessmentTargets: []string{"first", "first"},
	}
	targets := []complytime.TargetConfig{{ID: "first"}, {ID: "second"}}
	err := processScanOutput(nil, "json", out, "repo", mappings, nil, targets,
		"policy", []string{"first", "second"}, workspace, true)
	require.NoError(t, err)
	logs, err := filepath.Glob(filepath.Join(workspace, ".complytime", "scan", "*.json"))
	require.NoError(t, err)
	require.Len(t, logs, 1)
	assert.Contains(t, filepath.Base(logs[0]), "-first-")
	data, err := os.ReadFile(logs[0])
	require.NoError(t, err)
	var log struct {
		Evaluations []gemara.ControlEvaluation `json:"evaluations"`
	}
	require.NoError(t, json.Unmarshal(data, &log))
	require.Len(t, log.Evaluations, 2)
	assert.Equal(t, "AC-2", log.Evaluations[0].Control.EntryId)
	assert.Equal(t, gemara.Passed, log.Evaluations[0].Result)
	assert.Equal(t, "AC-4", log.Evaluations[1].Control.EntryId)
	assert.Equal(t, gemara.NotApplicable, log.Evaluations[1].Result)
}

func TestProcessScanOutput_NoSelectedAssessmentsWritesNoReport(t *testing.T) {
	workspace := t.TempDir()
	err := processScanOutput(nil, "yaml", &scanOutput{filtered: true}, "repo",
		&resolvedMappings{}, nil, []complytime.TargetConfig{{ID: "target"}},
		"policy", []string{"target"}, workspace, true)
	require.ErrorContains(t, err, "zero assessed requirements")
	assert.NoDirExists(t, filepath.Join(workspace, ".complytime", "scan"))
}
