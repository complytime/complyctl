// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

const (
	includeControlFlag = "include-control"
	excludeControlFlag = "exclude-control"
)

func splitControlIDs(values []string) []string {
	var ids []string
	for _, value := range values {
		ids = append(ids, strings.Split(value, ",")...)
	}
	return ids
}

func validateControlItems(values []string, flag, policyID, target string) error {
	selectionContext := " (policy not resolved)"
	if policyID != "" {
		selectionContext = fmt.Sprintf(" for policy %q", policyID)
	} else if target != "" {
		selectionContext = fmt.Sprintf(" for target %q", target)
	}
	ids := splitControlIDs(values)
	if len(ids) == 0 {
		return fmt.Errorf("--%s: empty control selection%s", flag, selectionContext)
	}
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("--%s: empty control item%s", flag, selectionContext)
		}
	}
	return nil
}

func verifyScopedProviders(
	ctx context.Context, lookup func(string) (*provider.LoadedProvider, error),
	groups map[string]policy.EvaluatorGroup, flag string,
) error {
	for _, evaluatorID := range slices.Sorted(maps.Keys(groups)) {
		if evaluatorID == "" {
			return fmt.Errorf("--%s requires an explicit evaluator binding for each selected assessment",
				flag)
		}
		loaded, err := lookup(evaluatorID)
		if err != nil {
			return fmt.Errorf("cannot verify control filtering for evaluator %q: %w", evaluatorID, err)
		}
		description, err := loaded.Client.Describe(ctx, &provider.DescribeRequest{})
		if err != nil {
			return fmt.Errorf("cannot verify control filtering for evaluator %q: %w", evaluatorID, err)
		}
		if !description.Healthy || !supportsScopedGeneration(evaluatorID, description.Version) {
			return fmt.Errorf("evaluator %q version %q is not verified to support --%s",
				evaluatorID, description.Version, flag)
		}
	}
	return nil
}

// Verified provider builds for scoped generation, keyed by evaluator ID.
// Versions are self-reported via Describe, so the string alone does not
// establish build support; keep these in sync with docs/QUICK_START.md
// and docs/man/complyctl.md. Follow-up: replace with RPC-level
// capability negotiation (see openspec design.md).
const (
	// Rejects zero matches before Scan can reuse a prior bundle.
	ampelScopedGenerationVersion = "0.3.0-dev.g7ff0a37"
	// Verified with Conftest 0.68.2 and an explicit workspace outside
	// the working directory. The v0.3.0 release uses the working directory.
	opaScopedGenerationVersion  = "0.3.0-89-g6d934f8"
	testScopedGenerationVersion = "test-v0.1.0"
)

var scopedGenerationVersions = map[string]string{
	"ampel": ampelScopedGenerationVersion,
	"opa":   opaScopedGenerationVersion,
	"test":  testScopedGenerationVersion,
}

func exclusionRequirementIDs(graph *policy.DependencyGraph, controlIDs []string) []string {
	if graph == nil || len(controlIDs) == 0 {
		return nil
	}
	var requirements []string
	for _, catalog := range graph.Controls {
		if catalog.Parsed == nil {
			continue
		}
		for _, control := range catalog.Parsed.Controls {
			if slices.Contains(controlIDs, control.Id) {
				for _, requirement := range control.AssessmentRequirements {
					requirements = append(requirements, requirement.Id)
				}
			}
		}
	}
	return requirements
}

func supportsScopedGeneration(evaluatorID, version string) bool {
	verified, ok := scopedGenerationVersions[evaluatorID]
	return ok && verified == version
}

func scopeScanOutput(out *scanOutput, selection *policy.ControlSelection) {
	out.filtered = true
	out.unfilteredAssessments = slices.Clone(out.assessments)
	out.unfilteredTargets = slices.Clone(out.assessmentTargets)
	requirements := make(map[string]bool, len(selection.Configs))
	for _, config := range selection.Configs {
		requirements[config.RequirementID] = true
	}
	assessments := out.assessments[:0]
	targets := out.assessmentTargets[:0]
	for index, assessment := range out.assessments {
		if requirements[assessment.RequirementID] {
			assessments = append(assessments, assessment)
			targets = append(targets, out.assessmentTargets[index])
		}
	}
	out.assessments, out.assessmentTargets = assessments, targets
}
