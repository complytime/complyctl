// SPDX-License-Identifier: Apache-2.0

// fixture generates real exclusion reports for the schema regression suite.
package main

import (
	"fmt"
	"os"

	"github.com/gemaraproj/go-gemara"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: fixture OUTPUT_DIRECTORY")
		os.Exit(2)
	}
	if err := writeFixtures(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func writeFixtures(dir string) error {
	graph := &policy.DependencyGraph{Controls: []policy.Control{{
		ID: "catalog.yaml", Parsed: &gemara.ControlCatalog{
			Metadata: gemara.Metadata{Id: "catalog", Version: "1"},
			Title:    "Catalog",
			Controls: []gemara.Control{
				{Id: "AC-1", AssessmentRequirements: []gemara.AssessmentRequirement{{
					Id: "req-1", Text: "Excluded requirement", Applicability: []string{"all"},
				}}},
				{Id: "AC-2", AssessmentRequirements: []gemara.AssessmentRequirement{{
					Id: "req-2", Text: "Evaluated requirement", Applicability: []string{"all"},
				}}},
			},
		},
	}}}
	evaluator := output.NewEvaluator("policy", "target", "", nil, nil, nil, nil)
	results := []provider.AssessmentLog{{
		RequirementID: "req-2", Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
	}}
	if _, _, err := evaluator.BindDefinitions(
		policy.NewDefinitionContext(graph), results, nil, nil, "req-1",
	); err != nil {
		return fmt.Errorf("bind fixture definitions: %w", err)
	}
	evaluator.AddTarget(results)
	evaluator.AddExcludedControls(graph, []string{"AC-1"})
	if err := evaluator.Err(); err != nil {
		return fmt.Errorf("assemble fixture: %w", err)
	}
	for _, format := range []string{"json", "yaml"} {
		if _, err := evaluator.Write(dir, format); err != nil {
			return fmt.Errorf("write %s fixture: %w", format, err)
		}
	}
	return nil
}
