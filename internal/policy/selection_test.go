// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/pkg/provider"
)

func TestResolveControlSelection_PreservesAllSelectedPlans(t *testing.T) {
	graph := selectionTestGraph()
	selection, err := ResolveControlSelection(graph, []string{" AC-2 ", "AC-3", "AC-2"}, IncludeControls)
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-2", "AC-3"}, selection.ControlIDs)
	assert.Equal(t, []provider.AssessmentConfiguration{
		{PlanID: "plan-1", RequirementID: "req-2", EvaluatorID: "opa",
			Parameters: map[string]string{"threshold": "strict"}},
		{PlanID: "plan-2", RequirementID: "req-2", EvaluatorID: "ampel"},
	}, selection.Configs)
	assert.Len(t, graph.Assessments, 3)

	equivalent, err := ResolveControlSelection(graph, []string{"AC-3", "AC-2"}, IncludeControls)
	require.NoError(t, err)
	other, err := ResolveControlSelection(graph, []string{"AC-1"}, IncludeControls)
	require.NoError(t, err)
	assert.NotEmpty(t, selection.ScopeDigest())
	assert.Equal(t, selection.ScopeDigest(), equivalent.ScopeDigest())
	assert.NotEqual(t, selection.ScopeDigest(), other.ScopeDigest())
}

func TestResolveControlSelection_KnownControlWithoutPlans(t *testing.T) {
	selection, err := ResolveControlSelection(selectionTestGraph(), []string{"AC-3"}, IncludeControls)
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-3"}, selection.ControlIDs)
	assert.Empty(t, selection.Configs)
}

func TestResolveControlSelection_RejectsInvalidItems(t *testing.T) {
	for _, test := range []struct {
		name      string
		requested []string
		want      string
	}{
		{"unknown", []string{"AC-2", "AC-9"}, `"AC-9"`},
		{"case-sensitive", []string{"ac-2"}, `"ac-2"`},
		{"empty item", []string{"AC-2", ""}, "empty"},
		{"whitespace item", []string{" "}, "empty"},
		{"explicit empty list", nil, "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ResolveControlSelection(selectionTestGraph(), test.requested, IncludeControls)
			require.ErrorContains(t, err, test.want)
			assert.ErrorContains(t, err, "sample-policy")
			assert.NotContains(t, err.Error(), "--include-control")
		})
	}
}

func TestResolveControlSelection_UnknownIDListsAvailableControls(t *testing.T) {
	_, err := ResolveControlSelection(selectionTestGraph(), []string{"AC-9"}, IncludeControls)
	require.Error(t, err)
	assert.ErrorContains(t, err, `"AC-9"`)
	assert.ErrorContains(t, err, "sample-policy")
	assert.ErrorContains(t, err, "available controls: AC-1, AC-2, AC-3")
}

func TestResolveControlSelection_AvailableIDsEscapeTerminalControls(t *testing.T) {
	graph := selectionTestGraph()
	graph.Controls[0].Parsed.Controls = append(graph.Controls[0].Parsed.Controls,
		gemara.Control{Id: "AC-4\x1b[31m\nforged"})
	_, err := ResolveControlSelection(graph, []string{"missing"}, ExcludeControls)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `AC-4\x1b[31m\nforged`)
	assert.NotContains(t, err.Error(), "\x1b")
	assert.NotContains(t, err.Error(), "\n")
}

func TestResolveControlSelection_UnknownIDWithEmptyCatalog(t *testing.T) {
	graph := &DependencyGraph{PolicyID: "empty-policy"}
	_, err := ResolveControlSelection(graph, []string{"AC-9"}, IncludeControls)
	require.Error(t, err)
	assert.ErrorContains(t, err, "empty-policy")
	assert.ErrorContains(t, err, "available controls: none")
}

func TestResolveControlSelection_ExcludeControls(t *testing.T) {
	graph := selectionTestGraph()
	selection, err := ResolveControlSelection(graph, []string{" AC-1 ", "AC-1"}, ExcludeControls)
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-2", "AC-3"}, selection.ControlIDs)
	assert.Equal(t, []string{"AC-1"}, selection.ExcludedControlIDs)
	assert.Equal(t, []string{"req-1"}, selection.ExcludedRequirementIDs)
	assert.Equal(t, []provider.AssessmentConfiguration{
		{PlanID: "plan-1", RequirementID: "req-2", EvaluatorID: "opa",
			Parameters: map[string]string{"threshold": "strict"}},
		{PlanID: "plan-2", RequirementID: "req-2", EvaluatorID: "ampel"},
	}, selection.Configs)
	assert.Len(t, graph.Assessments, 3)

	include, err := ResolveControlSelection(graph, []string{"AC-2", "AC-3"}, IncludeControls)
	require.NoError(t, err)
	assert.Equal(t, include.ScopeDigest(), selection.ScopeDigest())
}

func TestResolveControlSelection_ExcludeControlWithoutPlans(t *testing.T) {
	selection, err := ResolveControlSelection(selectionTestGraph(), []string{"AC-3"}, ExcludeControls)
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-1", "AC-2"}, selection.ControlIDs)
	assert.Equal(t, []string{"AC-3"}, selection.ExcludedControlIDs)
	assert.Empty(t, selection.ExcludedRequirementIDs)
	assert.Len(t, selection.Configs, 3)
}

func TestResolveControlSelection_ExcludeAllPlans(t *testing.T) {
	selection, err := ResolveControlSelection(
		selectionTestGraph(), []string{"AC-1", "AC-2"}, ExcludeControls,
	)
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-3"}, selection.ControlIDs)
	assert.Empty(t, selection.Configs)
}

func TestResolveControlSelection_ExcludeInvalid(t *testing.T) {
	for _, test := range []struct {
		name string
		ids  []string
		want string
	}{
		{"unknown", []string{"AC-9"}, `"AC-9"`},
		{"case", []string{"ac-1"}, `"ac-1"`},
		{"empty", nil, "empty"},
		{"empty item", []string{"AC-1", ""}, "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := ResolveControlSelection(selectionTestGraph(), test.ids, ExcludeControls)
			require.ErrorContains(t, err, test.want)
			assert.NotContains(t, err.Error(), "--exclude-control")
			assert.ErrorContains(t, err, "sample-policy")
			if test.name == "unknown" || test.name == "case" {
				assert.ErrorContains(t, err, "available controls: AC-1, AC-2, AC-3")
			}
		})
	}
}

func TestResolveControlSelection_ExcludeAmbiguousRequirement(t *testing.T) {
	graph := selectionTestGraph()
	graph.Controls[1].Parsed.Controls[0].AssessmentRequirements =
		append(graph.Controls[1].Parsed.Controls[0].AssessmentRequirements,
			gemara.AssessmentRequirement{Id: "req-1"})
	_, err := ResolveControlSelection(graph, []string{"AC-1"}, ExcludeControls)
	require.ErrorContains(t, err, "req-1")
	require.ErrorContains(t, err, "AC-1")
	require.ErrorContains(t, err, "AC-2")
}

func TestResolveControlSelection_ExcludeDuplicateControlOwnership(t *testing.T) {
	graph := selectionTestGraph()
	graph.Controls = append(graph.Controls, Control{ID: "duplicate", Parsed: &gemara.ControlCatalog{
		Controls: []gemara.Control{{
			Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "other-req"}},
		}},
	}})
	_, err := ResolveControlSelection(graph, []string{"AC-1"}, ExcludeControls)
	require.ErrorContains(t, err, "AC-1")
	require.ErrorContains(t, err, "ambiguous")
}

func TestResolveControlSelection_IncludeDuplicateControlOwnership(t *testing.T) {
	graph := selectionTestGraph()
	graph.Controls = append(graph.Controls, Control{ID: "duplicate", Parsed: &gemara.ControlCatalog{
		Controls: []gemara.Control{{
			Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "other-req"}},
		}},
	}})
	_, err := ResolveControlSelection(graph, []string{"AC-1"}, IncludeControls)
	require.ErrorContains(t, err, "AC-1")
	require.ErrorContains(t, err, "ambiguous")
}

func TestResolveControlSelection_IncludeAmbiguousRequirement(t *testing.T) {
	graph := selectionTestGraph()
	graph.Controls[1].Parsed.Controls[0].AssessmentRequirements =
		append(graph.Controls[1].Parsed.Controls[0].AssessmentRequirements,
			gemara.AssessmentRequirement{Id: "req-1"})
	_, err := ResolveControlSelection(graph, []string{"AC-1"}, IncludeControls)
	require.ErrorContains(t, err, "req-1")
	require.ErrorContains(t, err, "AC-1")
	require.ErrorContains(t, err, "AC-2")
}

func selectionTestGraph() *DependencyGraph {
	return &DependencyGraph{
		PolicyID: "sample-policy",
		Controls: []Control{
			{ID: "root", Parsed: &gemara.ControlCatalog{Controls: []gemara.Control{
				{Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "req-1"}}},
			}}},
			{ID: "imported", Parsed: &gemara.ControlCatalog{Controls: []gemara.Control{
				{Id: "AC-2", AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "req-2"}}},
				{Id: "AC-3"},
			}}},
		},
		Assessments: []Assessment{
			{ID: "unselected", RequirementID: "req-1", EvaluatorID: "opa"},
			{ID: "plan-1", RequirementID: "req-2", EvaluatorID: "opa",
				Parameters: map[string]string{"threshold": "strict"}},
			{ID: "plan-2", RequirementID: "req-2", EvaluatorID: "ampel"},
		},
	}
}
