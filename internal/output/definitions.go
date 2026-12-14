// SPDX-License-Identifier: Apache-2.0

package output

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/gemaraproj/go-gemara"

	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

// BindDefinitions validates every returned entry and binds it to its resolved
// source document before any report is written. Provider evidence is not mutated.
// The context owns the assessment definitions; authored and providerRefs carry
// their respective mapping declarations. It returns existing merge diagnostics
// or a contextual error for unknown ownership or newly claimed evidence tokens.
// excludedRequirementIDs binds catalog owners for Not Run records without
// treating those requirements as provider results or inferring plan execution.
// A nil context is valid only for empty results or explicit legacy replay.
// AddTarget validates subsequent results again before changing report state.
// Bindings cannot be replaced after results accumulate. Any failure is sticky
// through Err and refuses publication, even if the immediate error is ignored.
// Later batches must use the unchanged owners captured by this successful bind;
// a retained provider reference never establishes definition ownership.
func (e *Evaluator) BindDefinitions(context *policy.DefinitionContext,
	assessments []provider.AssessmentLog, authored []gemara.MappingReference,
	providerRefs []provider.MappingReference, excludedRequirementIDs ...string,
) (collisions []MappingCollision, discarded []string, bindErr error) {
	defer func() {
		if bindErr != nil && e.assemblyErr == nil {
			e.assemblyErr = bindErr
		}
	}()
	if err := e.Err(); err != nil {
		return nil, nil, err
	}
	if len(e.controlEvals) > 0 {
		return nil, nil, fmt.Errorf("policy %q target %q: cannot replace definition bindings after adding results",
			e.policyID, e.targetID)
	}
	documents, err := e.definitionDocuments(context, assessments, true)
	if err != nil {
		return nil, nil, err
	}
	excluded := make([]provider.AssessmentLog, len(excludedRequirementIDs))
	for i, id := range excludedRequirementIDs {
		excluded[i].RequirementID = id
	}
	excludedDocuments, err := e.definitionDocuments(context, excluded, false)
	if err != nil {
		return nil, nil, err
	}
	documents = append(documents, excludedDocuments...)
	references, added, err := policy.DefinitionMappings(authored, documents)
	if err != nil {
		return nil, nil, fmt.Errorf("policy %q target %q definition bindings: %w",
			e.policyID, e.targetID, err)
	}
	if err := guardDefinitionEvidence(added, providerRefs, assessments); err != nil {
		return nil, nil, fmt.Errorf("policy %q target %q: %w", e.policyID, e.targetID, err)
	}
	bound := make(map[string]policy.DefinitionDocument)
	for _, document := range documents {
		bound[document.ID] = document
	}
	e.definitions = context
	e.addedReferences = added
	e.boundDocuments = bound
	e.providerReferences = append([]provider.MappingReference(nil), providerRefs...)
	e.mappingReferences, collisions, discarded = MergeMappingReferences(references, providerRefs)
	return collisions, discarded, nil
}

func (e *Evaluator) definitionDocuments(context *policy.DefinitionContext,
	assessments []provider.AssessmentLog, useFallback bool,
) ([]policy.DefinitionDocument, error) {
	if context == nil {
		if len(assessments) > 0 && !e.legacyReferences {
			return nil, fmt.Errorf("policy %q target %q: resolved definition context is required for nonempty results",
				e.policyID, e.targetID)
		}
		return nil, nil
	}
	var documents []policy.DefinitionDocument
	for _, assessment := range assessments {
		requirement, exists := context.Requirements[assessment.RequirementID]
		if !exists {
			return nil, fmt.Errorf("policy %q target %q: unknown requirement %q in resolved catalogs",
				e.policyID, e.targetID, assessment.RequirementID)
		}
		if strings.TrimSpace(requirement.Document.ID) == "" {
			return nil, fmt.Errorf("policy %q target %q: requirement %q catalog %q has no authored metadata.id",
				e.policyID, e.targetID, assessment.RequirementID, requirement.Document.Source)
		}
		documents = append(documents, requirement.Document)
		planID := assessment.PlanID
		if planID == "" && useFallback {
			planID = e.reqToPlan[assessment.RequirementID]
		}
		if planID == "" {
			continue
		}
		plan, exists := context.Plans[planID]
		if !exists || plan.RequirementID != assessment.RequirementID {
			return nil, fmt.Errorf("policy %q target %q: plan %q has no owner for requirement %q",
				e.policyID, e.targetID, planID, assessment.RequirementID)
		}
		if strings.TrimSpace(plan.Document.ID) == "" {
			return nil, fmt.Errorf("policy %q target %q: plan %q for requirement %q has no declaring Policy identity",
				e.policyID, e.targetID, planID, assessment.RequirementID)
		}
		documents = append(documents, plan.Document)
	}
	for _, document := range documents {
		owners := context.Documents[document.ID]
		if len(owners) > 1 {
			return nil, fmt.Errorf("policy %q target %q: definition ID %q has ambiguous document owners %q and %q",
				e.policyID, e.targetID, document.ID, owners[0].Source, owners[1].Source)
		}
	}
	return documents, nil
}

func guardDefinitionEvidence(added map[string]gemara.MappingReference,
	references []provider.MappingReference, assessments []provider.AssessmentLog,
) error {
	declared := make(map[string]bool, len(references))
	for _, reference := range references {
		declared[reference.ID] = true
		if definition, exists := added[reference.ID]; exists &&
			providerRefToGemara(reference) != definition {
			return fmt.Errorf("new definition %q conflicts with provider evidence mapping "+
				"(title %q, version %q, URL %q): cannot prove identical document metadata "+
				"(including description)",
				reference.ID, reference.Title, reference.Version, definitionReferenceLocator(reference.URL))
		}
	}
	for _, assessment := range assessments {
		for _, evidence := range assessment.Evidence {
			if evidence.Source == nil {
				continue
			}
			id := evidence.Source.ReferenceID
			if _, exists := added[id]; exists && !declared[id] {
				return fmt.Errorf("new definition %q would claim undeclared reference used by evidence %q "+
					"on requirement %q", id, evidence.ID, assessment.RequirementID)
			}
		}
	}
	return nil
}

// Provider locators can contain credentials. Diagnostics identify the location
// without echoing authentication, query values, or fragments.
func definitionReferenceLocator(locator string) string {
	parsed, err := url.Parse(locator)
	if err != nil {
		return "<invalid locator>"
	}
	if parsed.Opaque != "" {
		return "<opaque locator>"
	}
	parsed.User = nil
	parsed.RawQuery, parsed.Fragment, parsed.RawFragment = "", "", ""
	parsed.ForceQuery = false
	return parsed.String()
}

func (e *Evaluator) validateBoundAssessments(assessments []provider.AssessmentLog) error {
	documents, err := e.definitionDocuments(e.definitions, assessments, true)
	if err != nil {
		return err
	}
	for _, document := range documents {
		bound, exists := e.boundDocuments[document.ID]
		if !exists {
			return fmt.Errorf("policy %q target %q: document %q has not been bound before adding results",
				e.policyID, e.targetID, document.ID)
		}
		if bound != document {
			return fmt.Errorf("policy %q target %q: document %q changed after binding "+
				"(bound title %q, version %q, source %q; current title %q, version %q, source %q); "+
				"use a new evaluator",
				e.policyID, e.targetID, document.ID,
				bound.Title, bound.Version, bound.Source,
				document.Title, document.Version, document.Source)
		}
	}
	if err := guardDefinitionEvidence(e.addedReferences, e.providerReferences, assessments); err != nil {
		return fmt.Errorf("policy %q target %q: %w", e.policyID, e.targetID, err)
	}
	return nil
}

func (e *Evaluator) controlMapping(requirementID string) gemara.EntryMapping {
	if e.definitions == nil {
		return gemara.EntryMapping{ReferenceId: e.policyID, EntryId: e.resolveControl(requirementID)}
	}
	definition := e.definitions.Requirements[requirementID]
	return gemara.EntryMapping{ReferenceId: definition.Document.ID, EntryId: definition.ControlID}
}

func (e *Evaluator) requirementMapping(requirementID string) gemara.EntryMapping {
	return gemara.EntryMapping{
		ReferenceId: e.controlMapping(requirementID).ReferenceId, EntryId: requirementID,
	}
}

func (e *Evaluator) planMapping(planID string) gemara.EntryMapping {
	if e.definitions == nil {
		return gemara.EntryMapping{ReferenceId: e.policyID, EntryId: planID}
	}
	return gemara.EntryMapping{ReferenceId: e.definitions.Plans[planID].Document.ID, EntryId: planID}
}
