// SPDX-License-Identifier: Apache-2.0

package policy

import (
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strconv"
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
	ControlIDs             []string
	ExcludedControlIDs     []string
	ExcludedRequirementIDs []string
	Configs                []provider.AssessmentConfiguration
}

// ResolveControlSelection validates explicitly supplied IDs against the resolved
// catalogs and retains assessment configurations for the effective selection.
func ResolveControlSelection(
	graph *DependencyGraph, requested []string, mode ControlSelectionMode,
) (ControlSelection, error) {
	if mode != IncludeControls && mode != ExcludeControls {
		return ControlSelection{}, fmt.Errorf("unknown control selection mode %d", mode)
	}
	catalog := make(map[string][]string)
	for _, entry := range graph.Controls {
		if entry.Parsed == nil {
			continue
		}
		for _, control := range entry.Parsed.Controls {
			if _, exists := catalog[control.Id]; exists {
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
		return ControlSelection{}, fmt.Errorf("empty control selection for policy %q", graph.PolicyID)
	}
	requestedIDs := make(map[string]bool, len(requested))
	for _, item := range requested {
		id := strings.TrimSpace(item)
		if id == "" {
			return ControlSelection{}, fmt.Errorf("empty control item for policy %q", graph.PolicyID)
		}
		_, known := catalog[id]
		if !known {
			ids := slices.Sorted(maps.Keys(catalog))
			for i := range ids {
				ids[i] = printableControlID(ids[i])
			}
			available := strings.Join(ids, ", ")
			if available == "" {
				available = "none"
			}
			return ControlSelection{}, fmt.Errorf(
				"unknown control %q for policy %q; available controls: %s",
				id, graph.PolicyID, available,
			)
		}
		requestedIDs[id] = true
	}

	controlIDs := make([]string, 0, len(catalog))
	var excludedIDs []string
	var excludedRequirements []string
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
			if previous, ok := owners[requirementID]; ok && previous != id {
				return ControlSelection{}, fmt.Errorf(
					"requirement %q has ambiguous ownership between controls %q and %q",
					requirementID, previous, id,
				)
			}
			owners[requirementID] = id
			if selected {
				requirements[requirementID] = true
			} else if mode == ExcludeControls {
				excludedRequirements = append(excludedRequirements, requirementID)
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
	slices.Sort(excludedRequirements)
	return ControlSelection{
		ControlIDs: controlIDs, ExcludedControlIDs: excludedIDs,
		ExcludedRequirementIDs: slices.Compact(excludedRequirements), Configs: configs,
	}, nil
}

func printableControlID(id string) string {
	if strings.TrimSpace(id) != id || strings.ContainsAny(id, ",\"\\") {
		return strconv.Quote(id)
	}
	for _, r := range id {
		if !strconv.IsPrint(r) {
			return strconv.Quote(id)
		}
	}
	return id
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
