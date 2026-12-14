// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara/bundle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
)

func TestResolvePolicyGraph_DefinitionOwnership(t *testing.T) {
	root := collisionPolicyFile("authored-policy", "opa", [2]string{"check", "requirement"})
	root.Data = []byte(strings.Replace(string(root.Data), "type: Policy}",
		"type: Policy, version: v3}", 1))
	root.Data = append(root.Data, []byte("title: Authored policy\n")...)
	for _, shape := range []string{"bundle", "split"} {
		t.Run(shape, func(t *testing.T) {
			var loader PolicyLoader
			if shape == "bundle" {
				loader = seedBundlePolicy(t, "selector", "v1", []bundle.File{root,
					collisionPolicyFile("imported", "opa", [2]string{"other-check", "requirement"})})
			} else {
				mock := newMockLoader()
				mock.exists["selector/v1"] = true
				mock.layers["selector/v1/"+complytime.MediaTypePolicy] = root.Data
				loader = mock
			}
			graph, err := NewResolver(loader).ResolvePolicyGraph("selector", "v1")
			require.NoError(t, err)
			assert.Equal(t, "selector", graph.PolicyID)
			assert.Equal(t, "authored-policy", graph.PlanOwners["check"].ID)
			assert.Equal(t, "Authored policy", graph.PlanOwners["check"].Title)
			assert.Equal(t, "v3", graph.PlanOwners["check"].Version)
			assert.Equal(t, "requirement", graph.Assessments[0].RequirementID)
			definitions := NewDefinitionContext(graph)
			assert.Equal(t, PlanDefinition{
				RequirementID: "requirement", Document: graph.PlanOwners["check"],
			}, definitions.Plans["check"])
			assert.Contains(t, definitions.Documents["authored-policy"], graph.PlanOwners["check"])
			if shape == "bundle" {
				assert.Equal(t, "imported", graph.PlanOwners["other-check"].ID)
				assert.Equal(t, graph.PlanOwners["other-check"], definitions.Plans["other-check"].Document)
				assert.Contains(t, definitions.Documents["imported"], graph.PlanOwners["other-check"])
				require.Len(t, graph.Policies, 2)
			} else {
				require.Len(t, graph.Policies, 1)
			}
		})
	}
}

func TestResolvePolicyGraph_DuplicatePolicyIdentity(t *testing.T) {
	root := collisionPolicyFile("same-owner", "opa", [2]string{"check", "requirement"})
	other := collisionPolicyFile("same-owner", "opa", [2]string{"other-check", "other-req"})
	other.Name = "other.yaml"
	graph, err := resolveBundleArtifacts("selector", "v1", BundleArtifacts{
		Source: root, Imports: []bundle.File{other},
	})
	require.Error(t, err)
	assert.Nil(t, graph)
	assert.Contains(t, err.Error(), `duplicate Policy metadata ID "same-owner"`)
	assert.Contains(t, err.Error(), "same-owner.yaml")
	assert.Contains(t, err.Error(), "other.yaml")
}

func TestResolvedTreeDigest_SemanticPlanOwner(t *testing.T) {
	graph := resolvedTreeFixture()
	graph.PlanOwners = map[string]DefinitionDocument{
		"root-plan": {ID: "owner", Source: "original.yaml"},
	}
	before, err := ResolvedTreeDigest(graph)
	require.NoError(t, err)
	graph.PlanOwners["root-plan"] = DefinitionDocument{ID: "owner", Source: "repacked.yaml"}
	after, err := ResolvedTreeDigest(graph)
	require.NoError(t, err)
	assert.Equal(t, before, after)
	graph.PlanOwners["root-plan"] = DefinitionDocument{ID: "different-owner"}
	after, err = ResolvedTreeDigest(graph)
	require.NoError(t, err)
	assert.NotEqual(t, before, after)
}
