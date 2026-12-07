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
	selection, err := ResolveControlSelection(graph, []string{" AC-2 ", "AC-3", "AC-2"})
	require.NoError(t, err)
	assert.Equal(t, []string{"AC-2", "AC-3"}, selection.ControlIDs)
	assert.Equal(t, []provider.AssessmentConfiguration{
		{PlanID: "plan-1", RequirementID: "req-2", EvaluatorID: "opa",
			Parameters: map[string]string{"threshold": "strict"}},
		{PlanID: "plan-2", RequirementID: "req-2", EvaluatorID: "ampel"},
	}, selection.Configs)
	assert.Len(t, graph.Assessments, 3)

	equivalent, err := ResolveControlSelection(graph, []string{"AC-3", "AC-2"})
	require.NoError(t, err)
	other, err := ResolveControlSelection(graph, []string{"AC-1"})
	require.NoError(t, err)
	assert.NotEmpty(t, selection.ScopeDigest())
	assert.Equal(t, selection.ScopeDigest(), equivalent.ScopeDigest())
	assert.NotEqual(t, selection.ScopeDigest(), other.ScopeDigest())
}

func TestResolveControlSelection_KnownControlWithoutPlans(t *testing.T) {
	selection, err := ResolveControlSelection(selectionTestGraph(), []string{"AC-3"})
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
			_, err := ResolveControlSelection(selectionTestGraph(), test.requested)
			require.ErrorContains(t, err, test.want)
			assert.ErrorContains(t, err, "sample-policy")
			assert.ErrorContains(t, err, "--include-control")
		})
	}
}

func TestResolveControlSelection_UnknownIDListsAvailableControls(t *testing.T) {
	_, err := ResolveControlSelection(selectionTestGraph(), []string{"AC-9"})
	require.Error(t, err)
	assert.ErrorContains(t, err, `"AC-9"`)
	assert.ErrorContains(t, err, "sample-policy")
	assert.ErrorContains(t, err, "available controls: AC-1, AC-2, AC-3")
}

func TestResolveControlSelection_UnknownIDWithEmptyCatalog(t *testing.T) {
	graph := &DependencyGraph{PolicyID: "empty-policy"}
	_, err := ResolveControlSelection(graph, []string{"AC-9"})
	require.Error(t, err)
	assert.ErrorContains(t, err, "empty-policy")
	assert.ErrorContains(t, err, "available controls: none")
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
