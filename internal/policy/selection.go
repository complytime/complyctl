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

// ControlSelectionMode determines whether requested controls are kept or omitted.
type ControlSelectionMode uint8

const (
	// IncludeControls selects only explicitly requested controls.
	IncludeControls ControlSelectionMode = iota
	// ExcludeControls selects all controls except those explicitly requested.
	ExcludeControls
)

// ControlSelection contains the selected catalog IDs and their assessment plans.
type ControlSelection struct {
	ControlIDs         []string
	ExcludedControlIDs []string
	Configs            []provider.AssessmentConfiguration
}

// ResolveControlSelection validates explicitly supplied IDs against the resolved
// catalogs and retains assessment configurations for the effective selection.
func ResolveControlSelection(
	graph *DependencyGraph, requested []string, mode ControlSelectionMode,
) (ControlSelection, error) {
	flag := "--include-control"
	if mode == ExcludeControls {
		flag = "--exclude-control"
	} else if mode != IncludeControls {
		return ControlSelection{}, fmt.Errorf("unknown control selection mode %d", mode)
	}
	catalog := make(map[string][]string)
	for _, entry := range graph.Controls {
		if entry.Parsed == nil {
			continue
		}
		for _, control := range entry.Parsed.Controls {
			if _, exists := catalog[control.Id]; exists && mode == ExcludeControls {
				return ControlSelection{}, fmt.Errorf(
					"control %q has ambiguous ownership in the resolved catalogs", control.Id,
				)
			}
			catalog[control.Id] = nil
			for _, requirement := range control.AssessmentRequirements {
				catalog[control.Id] = append(catalog[control.Id], requirement.Id)
			}
		}
	}

	if len(requested) == 0 {
		return ControlSelection{}, fmt.Errorf("empty %s selection for policy %q", flag, graph.PolicyID)
	}
	requestedIDs := make(map[string]bool, len(requested))
	for _, item := range requested {
		id := strings.TrimSpace(item)
		if id == "" {
			return ControlSelection{}, fmt.Errorf("empty %s item for policy %q", flag, graph.PolicyID)
		}
		_, known := catalog[id]
		if !known {
			available := strings.Join(slices.Sorted(maps.Keys(catalog)), ", ")
			if available == "" {
				available = "none"
			}
			return ControlSelection{}, fmt.Errorf(
				"unknown %s %q for policy %q; available controls: %s",
				flag, id, graph.PolicyID, available,
			)
		}
		requestedIDs[id] = true
	}

	controlIDs := make([]string, 0, len(catalog))
	var excludedIDs []string
	requirements := make(map[string]bool)
	owners := make(map[string]string)
	for _, id := range slices.Sorted(maps.Keys(catalog)) {
		selected := requestedIDs[id]
		if mode == ExcludeControls {
			selected = !selected
			if !selected {
				excludedIDs = append(excludedIDs, id)
			}
		}
		for _, requirementID := range catalog[id] {
			if previous, ok := owners[requirementID]; ok && previous != id &&
				mode == ExcludeControls && requestedIDs[previous] != requestedIDs[id] {
				return ControlSelection{}, fmt.Errorf(
					"requirement %q belongs to excluded and selected controls %q and %q",
					requirementID, previous, id,
				)
			}
			owners[requirementID] = id
			if selected {
				requirements[requirementID] = true
			}
		}
		if selected {
			controlIDs = append(controlIDs, id)
		}
	}

	configs := ExtractAssessmentConfigs(graph)
	configs = slices.DeleteFunc(configs, func(config provider.AssessmentConfiguration) bool {
		return !requirements[config.RequirementID]
	})
	return ControlSelection{
		ControlIDs: controlIDs, ExcludedControlIDs: excludedIDs, Configs: configs,
	}, nil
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
