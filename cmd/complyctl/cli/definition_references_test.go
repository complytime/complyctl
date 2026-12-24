// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/gemaraproj/go-gemara/bundle"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

const definitionPolicyYAML = `metadata:
  id: declaring-policy
  type: Policy
title: Declaring Policy
adherence:
  evaluation-methods: [{executor: {id: unchanged-provider}}]
  assessment-plans:
    - id: explicit-check
      requirement-id: authored-requirement
`

func TestWriteTargetReports_StopsOnMandatoryLogFailure(t *testing.T) {
	for _, failFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("fail-first=%v", failFirst), func(t *testing.T) {
			firstPolicy := "first-policy"
			if failFirst {
				firstPolicy = "invalid\x00policy"
			}
			evaluators := []*output.Evaluator{
				output.NewEvaluator(firstPolicy, "first", "", nil, nil, nil, nil),
				output.NewEvaluator("second-policy", "second", "", nil, nil, nil, nil),
			}
			directory := t.TempDir()
			err := writeTargetReports(nil, "json", evaluators, directory, "selector")
			if failFirst {
				require.ErrorContains(t, err, "failed to write evaluation log")
			} else {
				require.NoError(t, err)
			}
			paths, readErr := os.ReadDir(directory)
			require.NoError(t, readErr)
			if failFirst {
				assert.Empty(t, paths, "a failed first report must prevent later target publication")
			} else {
				require.Len(t, paths, 2)
				assert.Contains(t, paths[0].Name(), "first-policy-first-")
				assert.Contains(t, paths[1].Name(), "second-policy-second-")
			}
		})
	}
}

const definitionCatalogYAML = `metadata:
  id: owning-catalog
  type: ControlCatalog
  version: v1
title: Owning catalog
controls:
  - id: authored-control
    assessment-requirements:
      - id: authored-requirement
`

type definitionLoader struct {
	bundle  bool
	imports []bundle.File
}

func (l definitionLoader) LoadLayerByMediaType(_, _, mediaType string) ([]byte, error) {
	switch mediaType {
	case complytime.MediaTypePolicy:
		return []byte(definitionPolicyYAML), nil
	case complytime.MediaTypeCatalog:
		return []byte(definitionCatalogYAML), nil
	default:
		return nil, fmt.Errorf("no layer %q: %w", mediaType, policy.ErrLayerNotFound)
	}
}

func (l definitionLoader) LoadBundleFiles(_, _ string) (map[string][]byte, error) {
	return map[string][]byte{
		"Policy": []byte(definitionPolicyYAML), "ControlCatalog": []byte(definitionCatalogYAML),
	}, nil
}

func (l definitionLoader) LoadBundleArtifacts(_, _ string) (policy.BundleArtifacts, error) {
	artifacts := policy.BundleArtifacts{
		Source: bundle.File{Name: "policy.yaml", Type: "Policy", Data: []byte(definitionPolicyYAML)},
		Imports: []bundle.File{{
			Name: "catalog.yaml", Type: "ControlCatalog", Data: []byte(definitionCatalogYAML),
		}},
	}
	artifacts.Imports = append(artifacts.Imports, l.imports...)
	return artifacts, nil
}

func TestBuildEvaluators_ImportedPlansSharingRequirement(t *testing.T) {
	imported := strings.ReplaceAll(definitionPolicyYAML, "declaring-policy", "imported-policy")
	imported = strings.ReplaceAll(imported, "explicit-check", "imported-check")
	graph, err := policy.NewResolver(definitionLoader{bundle: true, imports: []bundle.File{{
		Name: "imported.yaml", Type: "Policy", Data: []byte(imported),
	}}}).ResolvePolicyGraph("selector", "v1")
	require.NoError(t, err)
	planToReq := extractPlanToReqMap(graph)
	assessments := []provider.AssessmentLog{
		{PlanID: "explicit-check"}, {PlanID: "imported-check"}, {PlanID: "authored-requirement"},
	}
	resolveAssessmentIDs(assessments, planToReq)
	evaluators, _, _, err := buildEvaluators("selector", &resolvedMappings{
		definitions: policy.NewDefinitionContext(graph), reqToControl: extractReqToControlMap(graph),
		reqToPlan: reverseMap(planToReq),
	}, nil, nil, []complytime.TargetConfig{{ID: "target"}}, assessments,
		[]string{"target", "target", "target"})
	require.NoError(t, err)
	require.Len(t, evaluators, 1)
	evaluations := evaluators[0].GemaraLog().Evaluations
	require.Len(t, evaluations, 1)
	logs := evaluations[0].AssessmentLogs
	require.Len(t, logs, 3)
	require.NotNil(t, logs[0].Plan)
	require.NotNil(t, logs[1].Plan)
	assert.Equal(t, gemara.EntryMapping{ReferenceId: "declaring-policy", EntryId: "explicit-check"}, *logs[0].Plan)
	assert.Equal(t, gemara.EntryMapping{ReferenceId: "imported-policy", EntryId: "imported-check"}, *logs[1].Plan)
	assert.Nil(t, logs[2].Plan)
	for _, log := range logs {
		assert.Equal(t, gemara.EntryMapping{ReferenceId: "owning-catalog", EntryId: "authored-requirement"}, log.Requirement)
	}
}

func (l definitionLoader) DetectManifestShape(_, _ string) (bool, error) { return l.bundle, nil }
func (l definitionLoader) PolicyExists(_, _ string) bool                 { return true }
func (l definitionLoader) ResolveVersion(_, version string) (string, error) {
	return version, nil
}

type definitionLog struct {
	Metadata    gemara.Metadata `json:"metadata" yaml:"metadata"`
	Target      gemara.Resource `json:"target" yaml:"target"`
	Evaluations []struct {
		Control     gemara.EntryMapping `json:"control" yaml:"control"`
		Assessments []struct {
			Requirement gemara.EntryMapping  `json:"requirement" yaml:"requirement"`
			Plan        *gemara.EntryMapping `json:"plan" yaml:"plan"`
			Evidence    []gemara.Evidence    `json:"evidence" yaml:"evidence"`
		} `json:"assessment-logs" yaml:"assessment-logs"`
	} `json:"evaluations" yaml:"evaluations"`
}

func TestScanReporting_DefinitionJoinsAcrossShapesAndFormats(t *testing.T) {
	var equivalent *definitionLog
	for _, bundleShape := range []bool{false, true} {
		for _, format := range []string{"json", "yaml"} {
			t.Run(fmt.Sprintf("bundle=%v/%s", bundleShape, format), func(t *testing.T) {
				graph, err := policy.NewResolver(definitionLoader{bundle: bundleShape}).
					ResolvePolicyGraph("routing/selector", "oci-tag-not-document-version")
				require.NoError(t, err)
				mappings := &resolvedMappings{
					definitions:  policy.NewDefinitionContext(graph),
					reqToControl: extractReqToControlMap(graph),
					reqToPlan:    reverseMap(extractPlanToReqMap(graph)),
				}
				assessments := []provider.AssessmentLog{{
					PlanID: "explicit-check", Steps: []provider.Step{{
						Name: "unchanged-step", Result: provider.ResultPassed,
					}},
					Evidence: []provider.Evidence{{ID: "original-token", Payload: []byte("original bytes"),
						Source: &provider.EvidenceSource{ReferenceID: "evidence",
							Coordinate: "original/path", Remarks: "original remarks",
							Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("original bytes")))}}},
				}}
				resolveAssessmentIDs(assessments, extractPlanToReqMap(graph))
				directory := t.TempDir()
				err = processScanOutput(nil, format, &scanOutput{
					assessments: assessments, assessmentTargets: []string{"target-id"},
					mappingReferences: map[string][]provider.MappingReference{
						"target-id": {{ID: "evidence", Title: "Unchanged evidence", Version: "1", URL: "original/url"}},
					},
				}, "routing/selector", mappings, graph.MappingReferences,
					[]complytime.TargetConfig{{ID: "target-id", Name: " Target display "}},
					"unchanged-provider", []string{"target-id"}, directory, true)
				require.NoError(t, err)
				paths, err := filepath.Glob(filepath.Join(directory, ".complytime", "scan", "evaluation-log-*."+format))
				require.NoError(t, err)
				require.Len(t, paths, 1)
				assert.Contains(t, filepath.Base(paths[0]), "routing-selector-target-id-")
				data, err := os.ReadFile(paths[0])
				require.NoError(t, err)
				var parsed definitionLog
				if format == "json" {
					require.NoError(t, json.Unmarshal(data, &parsed))
				} else {
					require.NoError(t, yaml.Unmarshal(data, &parsed))
				}
				assert.Equal(t, "routing/selector", parsed.Metadata.Id)
				assert.Equal(t, "target-id", parsed.Target.Id)
				assert.Equal(t, "Target display", parsed.Target.Name)
				assert.Equal(t, []gemara.MappingReference{
					{Id: "owning-catalog", Title: "Owning catalog", Version: "v1"},
					{Id: "declaring-policy", Title: "Declaring Policy"},
					{Id: "evidence", Title: "Unchanged evidence", Version: "1", Url: "original/url"},
				}, parsed.Metadata.MappingReferences)
				require.Len(t, parsed.Evaluations, 1)
				control := parsed.Evaluations[0]
				assert.Equal(t, gemara.EntryMapping{ReferenceId: "owning-catalog", EntryId: "authored-control"}, control.Control)
				require.Len(t, control.Assessments, 1)
				assessment := control.Assessments[0]
				assert.Equal(t, gemara.EntryMapping{ReferenceId: "owning-catalog", EntryId: "authored-requirement"}, assessment.Requirement)
				require.NotNil(t, assessment.Plan)
				assert.Equal(t, gemara.EntryMapping{ReferenceId: "declaring-policy", EntryId: "explicit-check"}, *assessment.Plan)
				for _, entry := range []gemara.EntryMapping{control.Control, assessment.Requirement, *assessment.Plan} {
					matches := 0
					for _, reference := range parsed.Metadata.MappingReferences {
						if reference.Id == entry.ReferenceId {
							matches++
						}
					}
					assert.Equal(t, 1, matches, "mapping %v must join exactly once", entry)
				}
				// Assert membership in the parsed source, not only expected strings.
				assert.Equal(t, graph.Controls[0].Parsed.Controls[0].Id, control.Control.EntryId)
				assert.Equal(t, graph.Controls[0].Parsed.Controls[0].AssessmentRequirements[0].Id,
					assessment.Requirement.EntryId)
				assert.Equal(t, graph.Assessments[0].ID, assessment.Plan.EntryId)
				assert.Equal(t, graph.PlanOwners[assessment.Plan.EntryId].ID, assessment.Plan.ReferenceId)
				assert.Equal(t, "unchanged-provider", policy.ExtractAssessmentConfigs(graph)[0].EvaluatorID)
				assert.Empty(t, graph.MappingReferences, "report-only mappings must not alter generation inputs")
				if equivalent == nil {
					equivalent = &parsed
				} else {
					assert.Equal(t, equivalent, &parsed)
				}
			})
		}
	}
}

func TestScanReporting_RefusesInvalidBindingsBeforePublication(t *testing.T) {
	for _, failure := range []string{"unknown requirement", "missing catalog", "missing Policy", "evidence collision"} {
		t.Run(failure, func(t *testing.T) {
			graph, err := policy.NewResolver(definitionLoader{}).ResolvePolicyGraph("selector", "v1")
			require.NoError(t, err)
			assessments := []provider.AssessmentLog{{
				RequirementID: "authored-requirement", PlanID: "explicit-check",
			}}
			var refs []provider.MappingReference
			switch failure {
			case "unknown requirement":
				assessments[0].RequirementID = "unknown-entry"
			case "missing catalog":
				graph.Controls[0].Parsed.Metadata.Id = ""
			case "missing Policy":
				graph.PlanOwners = nil
			case "evidence collision":
				refs = []provider.MappingReference{{ID: "owning-catalog", Title: "Evidence", URL: "evidence/path"}}
			}
			directory := t.TempDir()
			mappings := &resolvedMappings{
				definitions:  policy.NewDefinitionContext(graph),
				reqToControl: extractReqToControlMap(graph), reqToPlan: reverseMap(extractPlanToReqMap(graph)),
			}
			err = processScanOutput(nil, "json", &scanOutput{
				assessments: assessments, assessmentTargets: []string{"target"},
				mappingReferences: map[string][]provider.MappingReference{"target": refs},
			}, "selector", mappings, nil, []complytime.TargetConfig{{ID: "target"}},
				"unchanged-provider", []string{"target"}, directory, true)
			require.Error(t, err)
			assert.Contains(t, err.Error(), `policy "selector" target "target"`)
			_, statErr := os.Stat(filepath.Join(directory, ".complytime", "scan"))
			assert.True(t, os.IsNotExist(statErr), "invalid reports must not reach publication")
		})
	}
}

func TestScanReporting_GuidanceIdentityAmbiguity(t *testing.T) {
	for _, guidanceID := range []string{"declaring-policy", "unrelated-guidance"} {
		for _, format := range []string{"json", "yaml"} {
			t.Run(guidanceID+"/"+format, func(t *testing.T) {
				guidance := fmt.Sprintf(`metadata:
  id: %s
  type: GuidanceCatalog
  version: v2
title: Separate guidance
`, guidanceID)
				graph, err := policy.NewResolver(definitionLoader{bundle: true, imports: []bundle.File{{
					Name: "guidance.yaml", Type: "GuidanceCatalog", Data: []byte(guidance),
				}}}).ResolvePolicyGraph("selector", "v1")
				require.NoError(t, err)
				require.Len(t, graph.Guidelines, 1)
				var authored []gemara.MappingReference
				collision := guidanceID == "declaring-policy"
				if collision {
					authored = []gemara.MappingReference{{
						Id: guidanceID, Title: "Separate guidance", Url: "guidance.yaml",
					}}
				}
				directory := t.TempDir()
				err = processScanOutput(nil, format, &scanOutput{
					assessments: []provider.AssessmentLog{{
						RequirementID: "authored-requirement", PlanID: "explicit-check",
						Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
					}}, assessmentTargets: []string{"target"},
				}, "selector", &resolvedMappings{
					definitions:  policy.NewDefinitionContext(graph),
					reqToControl: extractReqToControlMap(graph),
					reqToPlan:    reverseMap(extractPlanToReqMap(graph)),
				}, authored, []complytime.TargetConfig{{ID: "target"}},
					"unchanged-provider", []string{"target"}, directory, true)
				outDir := filepath.Join(directory, complytime.WorkspaceDir, complytime.ScanOutputDir)
				if collision {
					require.ErrorContains(t, err, `definition ID "declaring-policy" has ambiguous document owners`)
					assert.Contains(t, err.Error(), `policy "selector" target "target"`)
					_, statErr := os.Stat(outDir)
					assert.True(t, os.IsNotExist(statErr), "ambiguous joins must refuse publication")
					return
				}
				require.NoError(t, err)
				paths, err := filepath.Glob(filepath.Join(outDir, "*."+format))
				require.NoError(t, err)
				require.Len(t, paths, 1)
				data, err := os.ReadFile(paths[0])
				require.NoError(t, err)
				var parsed definitionLog
				if format == "json" {
					require.NoError(t, json.Unmarshal(data, &parsed))
				} else {
					require.NoError(t, yaml.Unmarshal(data, &parsed))
				}
				assert.Equal(t, []gemara.MappingReference{
					{Id: "owning-catalog", Title: "Owning catalog", Version: "v1"},
					{Id: "declaring-policy", Title: "Declaring Policy"},
				}, parsed.Metadata.MappingReferences, "do not synthesize unreported guidance mappings")
				require.Len(t, parsed.Evaluations, 1)
				require.Len(t, parsed.Evaluations[0].Assessments, 1)
				require.NotNil(t, parsed.Evaluations[0].Assessments[0].Plan)
				assert.Equal(t, gemara.EntryMapping{ReferenceId: "declaring-policy", EntryId: "explicit-check"},
					*parsed.Evaluations[0].Assessments[0].Plan)
			})
		}
	}
}

func TestScanReporting_PreservesHealthyTargetsWhenAnotherBindingFails(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%v", reverse), func(t *testing.T) {
			graph, err := policy.NewResolver(definitionLoader{}).ResolvePolicyGraph("selector", "v1")
			require.NoError(t, err)
			mappings := &resolvedMappings{
				definitions:  policy.NewDefinitionContext(graph),
				reqToControl: extractReqToControlMap(graph), reqToPlan: reverseMap(extractPlanToReqMap(graph)),
			}
			targets := []complytime.TargetConfig{{ID: "healthy"}, {ID: "refused"}}
			if reverse {
				slices.Reverse(targets)
			}
			assessments := []provider.AssessmentLog{
				{RequirementID: "authored-requirement", PlanID: "explicit-check",
					Steps: []provider.Step{{Result: provider.ResultPassed}}},
				{RequirementID: "unknown-requirement"},
			}
			refs := []gemara.MappingReference{{Id: "existing", Title: "Authored source"}}
			providerRefs := map[string][]provider.MappingReference{
				"healthy": {{ID: "existing", Title: "Provider source"}, {Title: "Missing ID"}},
			}
			evaluators, collisions, discarded, err := buildEvaluators("selector", mappings, refs,
				providerRefs, targets, assessments, []string{"healthy", "refused"})
			require.ErrorContains(t, err, `target "refused"`)
			assert.NotContains(t, err.Error(), `target "healthy"`)
			require.Len(t, evaluators, 1)
			assert.Equal(t, "healthy", evaluators[0].TargetID())
			assert.Equal(t, []output.MappingCollision{{
				ID: "existing", RetainedTitle: "Authored source",
				DiscardedTitle: "Provider source", PolicyWins: true,
			}}, collisions)
			assert.Equal(t, []string{"Missing ID"}, discarded)
			directory := t.TempDir()
			err = processScanOutput(nil, "json", &scanOutput{
				assessments: assessments, assessmentTargets: []string{"healthy", "refused"},
				mappingReferences: providerRefs,
			}, "selector", mappings, refs, targets, "unchanged-provider",
				[]string{"healthy", "refused"}, directory, true)
			require.ErrorContains(t, err, `target "refused"`)
			assert.NotContains(t, err.Error(), `target "healthy"`)
			paths, err := filepath.Glob(filepath.Join(directory, ".complytime", "scan", "*.json"))
			require.NoError(t, err)
			require.Len(t, paths, 1)
			assert.Contains(t, paths[0], "-healthy-")
			data, err := os.ReadFile(paths[0])
			require.NoError(t, err)
			var parsed definitionLog
			require.NoError(t, json.Unmarshal(data, &parsed))
			assert.Equal(t, "healthy", parsed.Target.Id)
			require.Len(t, parsed.Evaluations, 1)
			assert.Equal(t, "owning-catalog", parsed.Evaluations[0].Control.ReferenceId)
			assert.Empty(t, refs[0].Description, "target assembly must not mutate authored references")
		})
	}
}

func TestWriteScanReports_AssemblyFailureBlocksEveryFormatter(t *testing.T) {
	eval := output.NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "unbound"}})
	require.Error(t, eval.Err())
	original := writeOSCALReport
	t.Cleanup(func() { writeOSCALReport = original })
	calls := 0
	writeOSCALReport = func(*output.Evaluator, string) (string, error) {
		calls++
		return "", nil
	}
	directory := filepath.Join(t.TempDir(), "not-created")
	err := writeScanReports([]string{complytime.OutputFormatOSCAL}, "json",
		eval, directory, "selector")
	assert.ErrorIs(t, err, eval.Err())
	writeFormatReports([]string{complytime.OutputFormatOSCAL}, eval, "", directory, "selector")
	assert.Zero(t, calls)
	assert.NoDirExists(t, directory)
}

func TestProcessScanOutput_JoinsBindingAndReportWriteFailures(t *testing.T) {
	graph, err := policy.NewResolver(definitionLoader{}).ResolvePolicyGraph("selector", "v1")
	require.NoError(t, err)
	mappings := &resolvedMappings{
		definitions:  policy.NewDefinitionContext(graph),
		reqToControl: extractReqToControlMap(graph), reqToPlan: reverseMap(extractPlanToReqMap(graph)),
	}
	workspace := filepath.Join(t.TempDir(), "blocked-workspace")
	require.NoError(t, os.WriteFile(workspace, []byte("unchanged"), 0o600))
	err = processScanOutput(nil, "json", &scanOutput{
		assessments: []provider.AssessmentLog{
			{RequirementID: "authored-requirement", PlanID: "explicit-check",
				Steps: []provider.Step{{Result: provider.ResultPassed}}},
			{RequirementID: "unknown"},
		},
		assessmentTargets: []string{"healthy", "refused"},
	}, "selector", mappings, nil,
		[]complytime.TargetConfig{{ID: "healthy"}, {ID: "refused"}},
		"unchanged-provider", []string{"healthy", "refused"}, workspace, true)
	require.ErrorContains(t, err, `target "refused"`)
	require.ErrorContains(t, err, "failed to write evaluation log")
	assert.Less(t, strings.Index(err.Error(), `target "refused"`),
		strings.Index(err.Error(), "failed to write evaluation log"))
	var pathErr *os.PathError
	require.ErrorAs(t, err, &pathErr, "joined errors must preserve filesystem causes")
	data, readErr := os.ReadFile(workspace)
	require.NoError(t, readErr)
	assert.Equal(t, []byte("unchanged"), data)
}

func TestScanReporting_MultipleCatalogOwnershipIgnoresInventoryOrder(t *testing.T) {
	otherCatalog := strings.NewReplacer("owning-catalog", "other-catalog",
		"authored-control", "other-control", "authored-requirement", "other-requirement").
		Replace(definitionCatalogYAML)
	otherPolicy := strings.NewReplacer("declaring-policy", "imported-policy",
		"explicit-check", "other-check", "authored-requirement", "other-requirement").
		Replace(definitionPolicyYAML)
	var equivalent *gemara.EvaluationLog
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%v", reverse), func(t *testing.T) {
			graph, err := policy.NewResolver(definitionLoader{bundle: true, imports: []bundle.File{
				{Name: "other-catalog.yaml", Type: "ControlCatalog", Data: []byte(otherCatalog)},
				{Name: "imported-policy.yaml", Type: "Policy", Data: []byte(otherPolicy)},
			}}).ResolvePolicyGraph("selector", "v1")
			require.NoError(t, err)
			if reverse {
				slices.Reverse(graph.Controls)
			}
			assessments := []provider.AssessmentLog{
				{PlanID: "explicit-check"}, {PlanID: "other-check"},
			}
			resolveAssessmentIDs(assessments, extractPlanToReqMap(graph))
			evaluators, _, _, err := buildEvaluators("selector", &resolvedMappings{
				definitions:  policy.NewDefinitionContext(graph),
				reqToControl: extractReqToControlMap(graph), reqToPlan: reverseMap(extractPlanToReqMap(graph)),
			}, nil, nil, []complytime.TargetConfig{{ID: "target"}}, assessments,
				[]string{"target", "target"})
			require.NoError(t, err)
			require.Len(t, evaluators, 1)
			log := evaluators[0].GemaraLog()
			require.Len(t, log.Evaluations, 2)
			assert.Equal(t, gemara.EntryMapping{ReferenceId: "owning-catalog", EntryId: "authored-control"},
				log.Evaluations[0].Control)
			assert.Equal(t, gemara.EntryMapping{ReferenceId: "other-catalog", EntryId: "other-control"},
				log.Evaluations[1].Control)
			assert.Equal(t, "other-catalog", log.Evaluations[1].AssessmentLogs[0].Requirement.ReferenceId)
			if equivalent == nil {
				equivalent = log
			} else {
				assert.Equal(t, equivalent.Metadata.MappingReferences, log.Metadata.MappingReferences)
				assert.Equal(t, equivalent.Evaluations[0].Control, log.Evaluations[0].Control)
				assert.Equal(t, equivalent.Evaluations[1].Control, log.Evaluations[1].Control)
			}
		})
	}
}

func TestScanReporting_RefusesUnreportedCrossTypeIdentityConflict(t *testing.T) {
	unreported := strings.NewReplacer(
		"owning-catalog", "declaring-policy",
		"authored-control", "unreported-control",
		"authored-requirement", "unreported-requirement",
	).Replace(definitionCatalogYAML)
	graph, err := policy.NewResolver(definitionLoader{bundle: true, imports: []bundle.File{{
		Name: "unreported-catalog.yaml", Type: "ControlCatalog", Data: []byte(unreported),
	}}}).ResolvePolicyGraph("selector", "v1")
	require.NoError(t, err, "inventory resolution remains independent of affected report binding")
	_, _, _, err = buildEvaluators("selector", &resolvedMappings{
		definitions:  policy.NewDefinitionContext(graph),
		reqToControl: extractReqToControlMap(graph), reqToPlan: reverseMap(extractPlanToReqMap(graph)),
	}, []gemara.MappingReference{{
		Id: "declaring-policy", Title: "Unreported catalog", Url: "unreported-catalog.yaml",
	}}, nil, []complytime.TargetConfig{{ID: "target"}}, []provider.AssessmentLog{{
		RequirementID: "authored-requirement", PlanID: "explicit-check",
	}}, []string{"target"})
	require.ErrorContains(t, err, `definition ID "declaring-policy" has ambiguous document owners`)
	assert.Contains(t, err.Error(), "policy.yaml")
	assert.Contains(t, err.Error(), "declaring-policy")
}
