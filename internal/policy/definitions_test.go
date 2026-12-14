// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefinitionMappings_CanonicalMetadata(t *testing.T) {
	catalog := DefinitionDocument{ID: "catalog", Title: "Source catalog", Version: "v1", Source: "catalog.yaml"}
	policy := DefinitionDocument{ID: "policy", Title: "Source Policy", Source: "policy.yaml"}
	versioned := DefinitionDocument{ID: "versioned", Title: "Versioned Policy", Version: "v3"}
	authored := []gemara.MappingReference{
		{Id: "catalog", Title: "Authored catalog title", Version: "v1", Url: "https://example.com/unrepaired"},
		{Id: "alias", Title: "Source Policy", Version: "other", Url: "relative/alias.yaml"},
	}
	before := append([]gemara.MappingReference(nil), authored...)
	got, added, err := DefinitionMappings(authored, []DefinitionDocument{catalog, policy, catalog, versioned})
	require.NoError(t, err)
	require.Len(t, got, 4)
	assert.Equal(t, authored, got[:2], "preserve authored metadata and aliases verbatim")
	assert.Equal(t, gemara.MappingReference{Id: "policy", Title: "Source Policy"}, got[2])
	assert.Equal(t, gemara.MappingReference{Id: "versioned", Title: "Versioned Policy", Version: "v3"}, got[3])
	assert.Equal(t, map[string]gemara.MappingReference{"policy": got[2], "versioned": got[3]}, added)
	assert.Equal(t, before, authored, "report synthesis must not mutate graph references")
}

func TestNewDefinitionContext_NilGraph(t *testing.T) {
	context := NewDefinitionContext(nil)
	require.NotNil(t, context)
	assert.Empty(t, context.Requirements)
	assert.Empty(t, context.Plans)
}

func TestDefinitionMappings_RefusesAmbiguity(t *testing.T) {
	for _, tc := range []struct {
		name      string
		authored  []gemara.MappingReference
		documents []DefinitionDocument
		want      string
	}{
		{"missing identity", nil, []DefinitionDocument{{Source: "missing.yaml"}}, "missing.yaml"},
		{"different owners", nil, []DefinitionDocument{
			{ID: "same", Source: "first.yaml"}, {ID: "same", Source: "second.yaml"},
		}, `conflicting documents "first.yaml" and "second.yaml"`},
		{"different versions", []gemara.MappingReference{{Id: "same", Version: "v2"}},
			[]DefinitionDocument{{ID: "same", Version: "v1", Source: "source.yaml"}}, "source.yaml"},
		{"duplicate canonical mapping", []gemara.MappingReference{{Id: "same"}, {Id: "same"}},
			[]DefinitionDocument{{ID: "same", Source: "source.yaml"}}, "same"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, added, err := DefinitionMappings(tc.authored, tc.documents)
			require.ErrorContains(t, err, tc.want)
			assert.Nil(t, got)
			assert.Nil(t, added)
		})
	}
}

func TestNewDefinitionContext_CatalogOwnershipAndMissingMetadata(t *testing.T) {
	graph := &DependencyGraph{Controls: []Control{
		{ID: "unparsed"},
		{ID: "graph-a", Parsed: &gemara.ControlCatalog{
			Metadata: gemara.Metadata{Id: "authored-a", Version: "v1"}, Title: "A",
			Controls: []gemara.Control{{Id: "control-a",
				AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "req-a"}}}},
		}},
		{ID: "fallback-b", Parsed: &gemara.ControlCatalog{
			Controls: []gemara.Control{{Id: "control-b",
				AssessmentRequirements: []gemara.AssessmentRequirement{{Id: "req-b"}}}},
		}},
	}}
	context := NewDefinitionContext(graph)
	assert.Equal(t, RequirementDefinition{ControlID: "control-a", Document: DefinitionDocument{
		ID: "authored-a", Version: "v1", Title: "A", Source: "graph-a",
	}}, context.Requirements["req-a"])
	assert.Equal(t, "control-b", context.Requirements["req-b"].ControlID)
	assert.Empty(t, context.Requirements["req-b"].Document.ID, "never promote internal fallback IDs")
	assert.Equal(t, "fallback-b", context.Requirements["req-b"].Document.Source)
}

func TestNewDefinitionContext_GuidanceDocumentInventory(t *testing.T) {
	owner := DefinitionDocument{ID: "shared", Title: "Policy", Source: "policy.yaml"}
	graph := &DependencyGraph{
		Policies: []DefinitionDocument{owner},
		Guidelines: []Guideline{
			{ID: "unparsed"},
			{ID: "guidance-source", Parsed: &gemara.GuidanceCatalog{
				Metadata: gemara.Metadata{Id: "shared", Version: "v2"}, Title: "Guidance",
			}},
			{ID: "fallback-guidance", Parsed: &gemara.GuidanceCatalog{}},
		},
	}
	context := NewDefinitionContext(graph)
	assert.Equal(t, map[string][]DefinitionDocument{
		"shared": {
			owner,
			{ID: "shared", Title: "Guidance", Version: "v2", Source: "guidance-source"},
		},
		"": {{Source: "fallback-guidance"}},
	}, context.Documents)
	assert.Empty(t, context.Requirements, "guidance does not own reported requirements")
	assert.Empty(t, context.Plans, "guidance does not declare assessment plans")
}
