// SPDX-License-Identifier: Apache-2.0

package output

import (
	"encoding/json"
	"os"
	"testing"

	oscalTypes "github.com/defenseunicorns/go-oscal/src/types/oscal-1-1-3"
	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/evidencecleanup"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func excludedFixture() *policy.DependencyGraph {
	return &policy.DependencyGraph{
		Controls: []policy.Control{
			{ID: "first.yaml", Parsed: &gemara.ControlCatalog{
				Metadata: gemara.Metadata{Id: "first-catalog", Version: "1"},
				Title:    "First catalog",
				Controls: []gemara.Control{
					{Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{
						{Id: "req-1", Text: "First requirement", Applicability: []string{"all"}},
						{Id: "req-2", Text: "Second requirement", Applicability: []string{"all"}},
					}},
				},
			}},
			{ID: "second.yaml", Parsed: &gemara.ControlCatalog{
				Metadata: gemara.Metadata{Id: "second-catalog", Version: "1"},
				Title:    "Second catalog",
				Controls: []gemara.Control{
					{Id: "AC-2"},
					{Id: "AC-3", AssessmentRequirements: []gemara.AssessmentRequirement{
						{Id: "req-3", Text: "Third requirement", Applicability: []string{"all"}},
					}},
				},
			}},
		},
	}
}

func TestEvaluator_ExcludedControlsAreNotRun(t *testing.T) {
	graph := excludedFixture()
	eval := NewEvaluator("policy", "target", "", nil, nil,
		map[string]string{"req-1": "registry.example/pack@sha256:1234"}, nil)
	_, _, err := eval.BindDefinitions(
		policy.NewDefinitionContext(graph), nil, nil, nil, "req-1", "req-2",
	)
	require.NoError(t, err)
	eval.AddExcludedControls(graph, []string{"AC-1", "AC-2"})
	require.NoError(t, eval.Err())
	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	control := log.Evaluations[0]
	assert.Equal(t, gemara.EntryMapping{ReferenceId: "first-catalog", EntryId: "AC-1"}, control.Control)
	assert.Equal(t, gemara.NotRun, control.Result)
	assert.Contains(t, control.Message, "excluded")
	require.Len(t, control.AssessmentLogs, 2)
	for i, requirement := range []string{"req-1", "req-2"} {
		assessment := control.AssessmentLogs[i]
		assert.Equal(t, gemara.EntryMapping{
			ReferenceId: "first-catalog", EntryId: requirement,
		}, assessment.Requirement)
		assert.Equal(t, gemara.NotRun, assessment.Result)
		assert.Contains(t, assessment.Message, "excluded")
		assert.Equal(t, []string{"all"}, assessment.Applicability)
		assert.Zero(t, assessment.StepsExecuted)
		assert.Empty(t, assessment.Start)
		assert.Empty(t, assessment.Evidence)
	}
	for _, format := range []string{"json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			path, writeErr := eval.Write(t.TempDir(), format)
			require.NoError(t, writeErr)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			var parsed serializableEvaluationLog
			if format == "json" {
				require.NoError(t, json.Unmarshal(data, &parsed))
			} else {
				require.NoError(t, yaml.Unmarshal(data, &parsed))
			}
			require.Len(t, parsed.Evaluations, 1)
			for _, assessment := range parsed.Evaluations[0].AssessmentLogs {
				assert.Equal(t, []string{"Not executed"}, assessment.Steps)
				assert.Empty(t, assessment.Start)
			}
			assert.NotContains(t, string(data), `"start": ""`)
			assert.NotContains(t, string(data), "start: \"\"")
		})
	}
}

func TestEvaluator_ExcludedControlDoesNotAffectAggregate(t *testing.T) {
	graph := excludedFixture()
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	passed := []provider.AssessmentLog{{
		RequirementID: "req-3", Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}}
	_, _, err := eval.BindDefinitions(policy.NewDefinitionContext(graph), passed, nil, nil, "req-1", "req-2")
	require.NoError(t, err)
	eval.AddTarget(passed)
	eval.AddExcludedControls(graph, []string{"AC-1"})
	require.NoError(t, eval.Err())
	assert.Equal(t, gemara.Passed, eval.GemaraLog().Result)
}

func TestEvaluator_ExcludedControlWithoutApplicabilityFails(t *testing.T) {
	graph := excludedFixture()
	graph.Controls[0].Parsed.Controls[0].AssessmentRequirements[0].Applicability = nil
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(policy.NewDefinitionContext(graph), nil, nil, nil, "req-1")
	require.NoError(t, err)
	eval.AddExcludedControls(graph, []string{"AC-1"})
	require.ErrorContains(t, eval.Err(), "applicability")
	assert.Empty(t, eval.GemaraLog().Evaluations)
}

func TestEvaluator_ExcludedRequirementDoesNotBindUnexecutedPlan(t *testing.T) {
	graph := excludedFixture()
	eval := NewEvaluator("policy", "target", "", nil, map[string]string{"req-1": "unused-plan"}, nil, nil)
	_, _, err := eval.BindDefinitions(policy.NewDefinitionContext(graph), nil, nil, nil, "req-1", "req-2")
	require.NoError(t, err)
	eval.AddExcludedControls(graph, []string{"AC-1"})
	require.NoError(t, eval.Err())
	for _, assessment := range eval.GemaraLog().Evaluations[0].AssessmentLogs {
		assert.Nil(t, assessment.Plan)
	}
}

func TestEvaluator_ExcludedControlsRequireBoundDefinitions(t *testing.T) {
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	eval.AddExcludedControls(excludedFixture(), []string{"AC-1"})
	require.ErrorContains(t, eval.Err(), "resolved definitions")
	assert.Empty(t, eval.GemaraLog().Evaluations)
}

func TestEvaluator_ExcludedRequirementWithAmbiguousOwnerFails(t *testing.T) {
	graph := excludedFixture()
	graph.Controls[1].Parsed.Controls[1].AssessmentRequirements[0].Id = "req-1"
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(policy.NewDefinitionContext(graph), nil, nil, nil, "req-1", "req-2")
	require.NoError(t, err)
	eval.AddExcludedControls(graph, []string{"AC-1"})
	require.ErrorContains(t, eval.Err(), "req-1")
	assert.Empty(t, eval.GemaraLog().Evaluations)
}

func TestBindDefinitions_ExcludedCatalogDoesNotClaimEvidence(t *testing.T) {
	graph := excludedFixture()
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	results := []provider.AssessmentLog{{
		RequirementID: "req-3",
		Evidence: []provider.Evidence{{
			ID: "proof", Source: &provider.EvidenceSource{ReferenceID: "first-catalog"},
		}},
	}}
	_, _, err := eval.BindDefinitions(
		policy.NewDefinitionContext(graph), results, nil, nil, "req-1",
	)
	require.ErrorContains(t, err, "undeclared reference")
	require.Error(t, eval.Err())
}

func TestEvaluator_ExcludedControlDerivedReports(t *testing.T) {
	graph := excludedFixture()
	eval := NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	passed := []provider.AssessmentLog{{
		RequirementID: "req-3", Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}}
	_, _, err := eval.BindDefinitions(policy.NewDefinitionContext(graph), passed, nil, nil, "req-1", "req-2")
	require.NoError(t, err)
	eval.AddTarget(passed)
	eval.AddExcludedControls(graph, []string{"AC-1"})
	require.NoError(t, eval.Err())
	log := eval.GemaraLog()

	markdownPath, err := NewMarkdown("policy", log).Write(t.TempDir())
	require.NoError(t, err)
	markdown, err := os.ReadFile(markdownPath)
	require.NoError(t, err)
	assert.Contains(t, string(markdown), "AC-1")
	assert.Contains(t, string(markdown), "Not Run")
	assert.Contains(t, string(markdown), "excluded")

	oscalPath, err := eval.WriteOSCAL(t.TempDir())
	require.NoError(t, err)
	oscal, err := os.ReadFile(oscalPath)
	require.NoError(t, err)
	assert.Contains(t, string(oscal), `"not-run"`)
	require.NoError(t, evidencecleanup.ValidatePublicationReport("oscal", oscal))
	var doc oscalTypes.OscalModels
	require.NoError(t, json.Unmarshal(oscal, &doc))
	require.NotNil(t, doc.AssessmentResults)
	require.Len(t, doc.AssessmentResults.Results, 1)
	result := doc.AssessmentResults.Results[0]
	require.NotNil(t, result.Findings)
	require.Len(t, *result.Findings, 2)
	require.NotNil(t, result.Observations)
	require.Len(t, *result.Observations, 1, "only the assessed control has an observation")
	require.NotNil(t, result.AssessmentLog)
	require.Len(t, result.AssessmentLog.Entries, 1, "only the assessed control has a log entry")
	for _, finding := range *result.Findings {
		if finding.Target.TargetId == "AC-1" {
			assert.Equal(t, "not-satisfied", finding.Target.Status.State)
			assert.Equal(t, "not-run", finding.Target.Status.Reason)
			assert.Nil(t, finding.RelatedObservations)
		}
	}
	require.Len(t, log.Evaluations[1].AssessmentLogs, 2, "OSCAL conversion must not mutate the EvaluationLog")

	sarifPath, err := ToSARIF(log, "file://target", t.TempDir())
	require.NoError(t, err)
	sarif, err := os.ReadFile(sarifPath)
	require.NoError(t, err)
	assert.NotContains(t, string(sarif), "req-1")
}

func TestEvaluator_WriteOSCAL_PreservesProviderNotRunObservation(t *testing.T) {
	eval := NewLegacyEvaluator("policy", "target", "", map[string]string{"req": "AC-1"}, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "req"}})
	require.NoError(t, eval.Err())
	require.Equal(t, gemara.NotRun, eval.GemaraLog().Evaluations[0].Result)

	path, err := eval.WriteOSCAL(t.TempDir())
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc oscalTypes.OscalModels
	require.NoError(t, json.Unmarshal(data, &doc))
	require.NotNil(t, doc.AssessmentResults)
	require.Len(t, doc.AssessmentResults.Results, 1)
	result := doc.AssessmentResults.Results[0]
	require.NotNil(t, result.Observations)
	assert.Len(t, *result.Observations, 1)
	require.NotNil(t, result.AssessmentLog)
	assert.Len(t, result.AssessmentLog.Entries, 1)
}
