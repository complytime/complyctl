// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/opencontainers/go-digest"

	"github.com/complytime/complyctl/pkg/provider"
)

// ControlSelection contains the selected catalog IDs and their assessment plans.
type ControlSelection struct {
	ControlIDs []string
	Configs    []provider.AssessmentConfiguration
}

// ResolveControlSelection validates explicitly supplied IDs against the resolved
// catalogs and retains every assessment configuration for those controls.
func ResolveControlSelection(graph *DependencyGraph, requested []string) (ControlSelection, error) {
	catalog := make(map[string][]string)
	for _, entry := range graph.Controls {
		if entry.Parsed == nil {
			continue
		}
		for _, control := range entry.Parsed.Controls {
			catalog[control.Id] = nil
			for _, requirement := range control.AssessmentRequirements {
				catalog[control.Id] = append(catalog[control.Id], requirement.Id)
			}
		}
	}

	if len(requested) == 0 {
		return ControlSelection{}, fmt.Errorf("empty --include-control selection for policy %q", graph.PolicyID)
	}
	controlIDs := make([]string, 0, len(requested))
	requirements := make(map[string]bool)
	for _, item := range requested {
		id := strings.TrimSpace(item)
		if id == "" {
			return ControlSelection{}, fmt.Errorf("empty --include-control item for policy %q", graph.PolicyID)
		}
		ids, known := catalog[id]
		if !known {
			available := strings.Join(slices.Sorted(maps.Keys(catalog)), ", ")
			if available == "" {
				available = "none"
			}
			return ControlSelection{}, fmt.Errorf(
				"unknown --include-control %q for policy %q; available controls: %s",
				id, graph.PolicyID, available,
			)
		}
		controlIDs = append(controlIDs, id)
		for _, requirementID := range ids {
			requirements[requirementID] = true
		}
	}

	slices.Sort(controlIDs)
	configs := ExtractAssessmentConfigs(graph)
	configs = slices.DeleteFunc(configs, func(config provider.AssessmentConfiguration) bool {
		return !requirements[config.RequirementID]
	})
	return ControlSelection{ControlIDs: slices.Compact(controlIDs), Configs: configs}, nil
}

// ScopeDigest identifies the distinct requirement IDs that generation will use.
func (s ControlSelection) ScopeDigest() string {
	ids := make([]string, 0, len(s.Configs))
	for _, config := range s.Configs {
		ids = append(ids, config.RequirementID)
	}
	slices.Sort(ids)
	var encoded []byte
	for _, id := range slices.Compact(ids) {
		encoded = binary.AppendUvarint(encoded, uint64(len(id)))
		encoded = append(encoded, id...)
	}
	return digest.FromBytes(encoded).String()
}
