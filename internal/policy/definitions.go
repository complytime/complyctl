// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"fmt"
	"strings"

	"github.com/gemaraproj/go-gemara"
)

// RequirementDefinition binds a requirement and its control to one catalog.
type RequirementDefinition struct {
	ControlID string
	Document  DefinitionDocument
}

// PlanDefinition binds a plan to its requirement and declaring Policy.
type PlanDefinition struct {
	RequirementID string
	Document      DefinitionDocument
}

// DefinitionContext contains source ownership, independently of routing selectors.
type DefinitionContext struct {
	Requirements map[string]RequirementDefinition
	Plans        map[string]PlanDefinition
	// Documents includes unreported owners so a required identity cannot
	// accidentally reuse an authored mapping for another resolved document.
	Documents map[string][]DefinitionDocument
}

// NewDefinitionContext projects resolved definitions without synthesizing document
// identities. Missing ownership is diagnosed when an affected entry is reported.
// A nil graph produces an empty context, never a selector-based fallback.
func NewDefinitionContext(graph *DependencyGraph) *DefinitionContext {
	context := &DefinitionContext{
		Requirements: make(map[string]RequirementDefinition),
		Plans:        make(map[string]PlanDefinition),
		Documents:    make(map[string][]DefinitionDocument),
	}
	if graph == nil {
		return context
	}
	for _, document := range graph.Policies {
		context.Documents[document.ID] = append(context.Documents[document.ID], document)
	}
	for _, guideline := range graph.Guidelines {
		if guideline.Parsed == nil {
			continue
		}
		document := DefinitionDocument{
			ID: guideline.Parsed.Metadata.Id, Title: guideline.Parsed.Title,
			Version: guideline.Parsed.Metadata.Version, Source: guideline.ID,
		}
		context.Documents[document.ID] = append(context.Documents[document.ID], document)
	}
	for _, catalog := range graph.Controls {
		if catalog.Parsed == nil {
			continue
		}
		document := DefinitionDocument{
			ID: catalog.Parsed.Metadata.Id, Title: catalog.Parsed.Title,
			Version: catalog.Parsed.Metadata.Version, Source: catalog.ID,
		}
		context.Documents[document.ID] = append(context.Documents[document.ID], document)
		for _, control := range catalog.Parsed.Controls {
			for _, requirement := range control.AssessmentRequirements {
				context.Requirements[requirement.Id] = RequirementDefinition{
					ControlID: control.Id, Document: document,
				}
			}
		}
	}
	for _, plan := range graph.Assessments {
		context.Plans[plan.ID] = PlanDefinition{
			RequirementID: plan.RequirementID, Document: graph.PlanOwners[plan.ID],
		}
	}
	return context
}

// DefinitionMappings adds canonical mappings for the requested owners, preserving
// authored aliases and metadata. It rejects conflicting document identities.
// The first result is a copy of authored references plus missing canonical
// entries; the second contains only newly synthesized entries, not all owners.
// Errors refuse missing document IDs, conflicting owners, duplicate canonical
// references, or incompatible known mapping/document versions.
func DefinitionMappings(authored []gemara.MappingReference, documents []DefinitionDocument) (
	[]gemara.MappingReference, map[string]gemara.MappingReference, error,
) {
	references := append([]gemara.MappingReference(nil), authored...)
	owners := make(map[string]DefinitionDocument)
	added := make(map[string]gemara.MappingReference)
	for _, document := range documents {
		if strings.TrimSpace(document.ID) == "" {
			return nil, nil, fmt.Errorf("definition document %q has no authored metadata.id",
				document.Source)
		}
		if previous, exists := owners[document.ID]; exists {
			if previous != document {
				return nil, nil, fmt.Errorf("definition ID %q names conflicting documents %q and %q",
					document.ID, previous.Source, document.Source)
			}
			continue
		}
		owners[document.ID] = document
		found := false
		for _, reference := range references {
			if reference.Id != document.ID {
				continue
			}
			if found {
				return nil, nil, fmt.Errorf("definition ID %q conflicts with mapping for document %q",
					document.ID, document.Source)
			}
			if reference.Version != "" && document.Version != "" &&
				reference.Version != document.Version {
				return nil, nil, fmt.Errorf("definition ID %q has mapping version %q but document %q "+
					"declares version %q; align the authored mapping with the resolved document",
					document.ID, reference.Version, document.Source, document.Version)
			}
			found = true
		}
		if !found {
			reference := gemara.MappingReference{
				Id: document.ID, Title: document.Title, Version: document.Version,
			}
			references = append(references, reference)
			added[document.ID] = reference
		}
	}
	return references, added, nil
}
