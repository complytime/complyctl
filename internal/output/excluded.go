// SPDX-License-Identifier: Apache-2.0

package output

import (
	"fmt"
	"slices"

	"github.com/gemaraproj/go-gemara"

	"github.com/complytime/complyctl/internal/policy"
)

const (
	excludedMessage = "Not executed because the control was excluded from the scan"
	excludedStep    = "Not executed"
)

// AddExcludedControls records excluded, catalog-backed requirements as Not Run.
// Requirement owners must have been included in the preceding BindDefinitions call.
func (e *Evaluator) AddExcludedControls(graph *policy.DependencyGraph, controlIDs []string) {
	if e.assemblyErr != nil || len(controlIDs) == 0 {
		return
	}
	controls, err := e.excludedEvaluations(graph, controlIDs)
	if err != nil {
		e.assemblyErr = err
		return
	}
	for _, control := range controls {
		id := control.Control.EntryId
		e.controlEvals[id] = control
		e.controlOrder = append(e.controlOrder, id)
		e.excludedControls[id] = true
		for range control.AssessmentLogs {
			e.controlStepNames[id] = append(e.controlStepNames[id], []string{excludedStep})
		}
	}
}

func (e *Evaluator) excludedEvaluations(
	graph *policy.DependencyGraph, controlIDs []string,
) ([]*gemara.ControlEvaluation, error) {
	if graph == nil || e.definitions == nil {
		return nil, fmt.Errorf("policy %q target %q: excluded controls require resolved definitions",
			e.policyID, e.targetID)
	}
	var evaluations []*gemara.ControlEvaluation
	seenControls := make(map[string]bool)
	seenRequirements := make(map[string]bool)
	for _, catalog := range graph.Controls {
		if catalog.Parsed == nil {
			continue
		}
		for _, control := range catalog.Parsed.Controls {
			if !slices.Contains(controlIDs, control.Id) {
				continue
			}
			if seenControls[control.Id] || e.controlEvals[control.Id] != nil {
				return nil, fmt.Errorf("excluded control %q has ambiguous or existing results", control.Id)
			}
			seenControls[control.Id] = true
			evaluation := &gemara.ControlEvaluation{
				Name: control.Id, Result: gemara.NotRun, Message: excludedMessage,
				Control: gemara.EntryMapping{ReferenceId: catalog.Parsed.Metadata.Id, EntryId: control.Id},
			}
			for _, requirement := range control.AssessmentRequirements {
				if seenRequirements[requirement.Id] {
					return nil, fmt.Errorf("excluded requirement %q has ambiguous ownership", requirement.Id)
				}
				seenRequirements[requirement.Id] = true
				definition, exists := e.definitions.Requirements[requirement.Id]
				bound, boundExists := e.boundDocuments[definition.Document.ID]
				if !exists || definition.ControlID != control.Id ||
					definition.Document.ID != catalog.Parsed.Metadata.Id ||
					definition.Document.Source != catalog.ID || !boundExists || bound != definition.Document {
					return nil, fmt.Errorf("excluded requirement %q has no bound catalog owner", requirement.Id)
				}
				if len(requirement.Applicability) == 0 {
					return nil, fmt.Errorf("excluded requirement %q has no applicability", requirement.Id)
				}
				evaluation.AssessmentLogs = append(evaluation.AssessmentLogs, &gemara.AssessmentLog{
					Requirement: gemara.EntryMapping{
						ReferenceId: catalog.Parsed.Metadata.Id, EntryId: requirement.Id,
					},
					Description: requirement.Text, Result: gemara.NotRun, Message: excludedMessage,
					Applicability: slices.Clone(requirement.Applicability),
					Steps: []gemara.AssessmentStep{func(any) (gemara.Result, string, gemara.ConfidenceLevel) {
						return gemara.NotRun, excludedMessage, gemara.Undetermined
					}},
				})
			}
			if len(evaluation.AssessmentLogs) > 0 {
				evaluations = append(evaluations, evaluation)
			}
		}
	}
	for _, id := range controlIDs {
		if !seenControls[id] {
			return nil, fmt.Errorf("excluded control %q is not in the resolved catalogs", id)
		}
	}
	return evaluations, nil
}
