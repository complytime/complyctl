// SPDX-License-Identifier: Apache-2.0

package output

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

func definitionFixture() *policy.DefinitionContext {
	catalog := policy.DefinitionDocument{ID: "catalog", Title: "Catalog", Source: "catalog.yaml"}
	return &policy.DefinitionContext{
		Requirements: map[string]policy.RequirementDefinition{
			"requirement": {ControlID: "control", Document: catalog},
		},
		Plans: map[string]policy.PlanDefinition{
			"root-check": {RequirementID: "requirement", Document: policy.DefinitionDocument{
				ID: "root-policy", Title: "Root", Source: "root.yaml",
			}},
			"imported-check": {RequirementID: "requirement", Document: policy.DefinitionDocument{
				ID: "imported-policy", Title: "Imported", Source: "imported.yaml",
			}},
		},
	}
}

func TestBindDefinitions_BindsOwnersAndPreservesMergeDiagnostics(t *testing.T) {
	context := definitionFixture()
	eval := *NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	authored := []gemara.MappingReference{{Id: "existing", Title: "Authored", Version: "1"}}
	refs := []provider.MappingReference{
		{ID: "existing", Title: "Provider", Version: "2"},
		{Title: "Missing identity"},
		{ID: "evidence", Title: "Evidence", URL: "original/url"},
	}
	collisions, discarded, err := eval.BindDefinitions(context, []provider.AssessmentLog{{
		RequirementID: "requirement", PlanID: "imported-check",
	}}, authored, refs)
	require.NoError(t, err)
	assert.Same(t, context, eval.definitions)
	assert.Equal(t, map[string]policy.DefinitionDocument{
		"catalog":         context.Requirements["requirement"].Document,
		"imported-policy": context.Plans["imported-check"].Document,
	}, eval.boundDocuments)
	assert.Equal(t, []MappingCollision{{
		ID: "existing", RetainedTitle: "Authored", DiscardedTitle: "Provider", PolicyWins: true,
	}}, collisions)
	assert.Equal(t, []string{"Missing identity"}, discarded)
	assert.Equal(t, []gemara.MappingReference{
		{Id: "existing", Title: "Authored", Version: "1",
			Description: "collision: provider ref 'Provider' (id: 'existing') discarded in favor of policy ref; "},
		{Id: "catalog", Title: "Catalog"},
		{Id: "imported-policy", Title: "Imported"},
		{Id: "evidence", Title: "Evidence", Url: "original/url"},
	}, eval.mappingReferences)
	assert.Equal(t, []gemara.MappingReference{{Id: "existing", Title: "Authored", Version: "1"}}, authored)
}

func TestAddTarget_DefinitionBoundGroupingAndStepOrder(t *testing.T) {
	eval := *NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	assessments := []provider.AssessmentLog{
		{RequirementID: "requirement", PlanID: "root-check",
			Steps: []provider.Step{{Name: "root-step", Result: provider.ResultPassed}}},
		{RequirementID: "requirement", PlanID: "imported-check",
			Steps: []provider.Step{{Name: "imported-step", Result: provider.ResultFailed, Message: "failed check"}}},
	}
	collisions, discarded, err := eval.BindDefinitions(definitionFixture(), assessments, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, collisions)
	assert.Empty(t, discarded)
	eval.AddTarget(assessments)
	require.Len(t, eval.controlEvals, 1)
	control := eval.controlEvals["control"]
	require.NotNil(t, control)
	assert.Equal(t, gemara.EntryMapping{ReferenceId: "catalog", EntryId: "control"}, control.Control)
	assert.Equal(t, gemara.Failed, control.Result)
	assert.Equal(t, "failed check", control.Message)
	require.Len(t, control.AssessmentLogs, 2)
	require.NotNil(t, control.AssessmentLogs[0].Plan)
	require.NotNil(t, control.AssessmentLogs[1].Plan)
	assert.Equal(t, "root-policy", control.AssessmentLogs[0].Plan.ReferenceId)
	assert.Equal(t, "imported-policy", control.AssessmentLogs[1].Plan.ReferenceId)
	assert.Equal(t, []string{"control"}, eval.controlOrder)
	assert.Equal(t, map[string][][]string{"control": {{"root-step"}, {"imported-step"}}},
		eval.controlStepNames)
	eval.AddTarget(nil)
	assert.Len(t, eval.controlEvals, 1)
	assert.Equal(t, []string{"control"}, eval.controlOrder)
	assert.Equal(t, map[string][][]string{"control": {{"root-step"}, {"imported-step"}}},
		eval.controlStepNames)
}

func TestEvaluator_DefinitionJoinsAndPlanFallback(t *testing.T) {
	for _, tc := range []struct{ name, explicit, fallback, owner string }{
		{"explicit root", "root-check", "", "root-policy"},
		{"explicit imported wins", "imported-check", "root-check", "imported-policy"},
		{"unique fallback", "", "imported-check", "imported-policy"},
		{"ambiguous omitted", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, format := range []string{"json", "yaml"} {
				t.Run(format, func(t *testing.T) {
					assessments := []provider.AssessmentLog{{
						RequirementID: "requirement", PlanID: tc.explicit,
						Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
						Evidence: []provider.Evidence{{ID: "proof", Payload: []byte("unchanged"),
							Source: &provider.EvidenceSource{ReferenceID: "evidence-token",
								Coordinate: "retained/proof.json", Remarks: "original remarks",
								Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("unchanged")))}}},
					}}
					eval := NewEvaluator("routing/selector", "target-id", " Display name ",
						map[string]string{"requirement": "control"},
						map[string]string{"requirement": tc.fallback}, nil, nil)
					providerRefs := []provider.MappingReference{{
						ID: "evidence-token", Title: "Evidence", Version: "1", URL: "original/url",
					}}
					collisions, discarded, err := eval.BindDefinitions(definitionFixture(), assessments, nil, providerRefs)
					require.NoError(t, err)
					assert.Empty(t, collisions)
					assert.Empty(t, discarded)
					eval.AddTarget(assessments)
					path, err := eval.Write(t.TempDir(), format)
					require.NoError(t, err)
					data, err := os.ReadFile(path)
					require.NoError(t, err)
					var parsed serializableEvaluationLog
					if format == "json" {
						require.NoError(t, json.Unmarshal(data, &parsed))
					} else {
						require.NoError(t, yaml.Unmarshal(data, &parsed))
					}
					assert.Equal(t, "routing/selector", parsed.Metadata.Id)
					assert.Equal(t, "target-id", parsed.Target.Id)
					assert.Equal(t, "Display name", parsed.Target.Name)
					require.Len(t, parsed.Evaluations, 1)
					control := parsed.Evaluations[0]
					assert.Equal(t, gemara.EntryMapping{ReferenceId: "catalog", EntryId: "control"}, control.Control)
					require.Len(t, control.AssessmentLogs, 1)
					assessment := control.AssessmentLogs[0]
					assert.Equal(t, gemara.EntryMapping{ReferenceId: "catalog", EntryId: "requirement"}, assessment.Requirement)
					if tc.owner == "" {
						assert.Nil(t, assessment.Plan)
					} else {
						require.NotNil(t, assessment.Plan)
						assert.Equal(t, tc.owner, assessment.Plan.ReferenceId)
						planID := tc.explicit
						if planID == "" {
							planID = tc.fallback
						}
						assert.Equal(t, planID, assessment.Plan.EntryId)
					}
					require.Len(t, assessment.Evidence, 1)
					assert.Equal(t, "proof", assessment.Evidence[0].Id)
					assert.Equal(t, "unchanged", assessment.Evidence[0].Payload)
					assert.Equal(t, gemara.EvidenceMapping{ReferenceId: "evidence-token",
						Coordinate: "retained/proof.json", Remarks: "original remarks",
						Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("unchanged")))},
						assessment.Evidence[0].Source)
					for _, mapping := range []gemara.EntryMapping{control.Control, assessment.Requirement} {
						matches := 0
						for _, reference := range parsed.Metadata.MappingReferences {
							if reference.Id == mapping.ReferenceId {
								matches++
								assert.Empty(t, reference.Url)
								assert.Empty(t, reference.Version)
							}
						}
						assert.Equal(t, 1, matches)
					}
				})
			}
		})
	}
}

func TestEvaluator_DefinitionRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*policy.DefinitionContext, *provider.AssessmentLog)
		refs   []provider.MappingReference
		want   string
	}{
		{"unknown requirement", func(_ *policy.DefinitionContext, a *provider.AssessmentLog) {
			a.RequirementID = "unknown"
		}, nil, `unknown requirement "unknown"`},
		{"missing catalog ID", func(c *policy.DefinitionContext, _ *provider.AssessmentLog) {
			r := c.Requirements["requirement"]
			r.Document.ID = ""
			c.Requirements["requirement"] = r
		}, nil, `requirement "requirement" catalog "catalog.yaml"`},
		{"missing plan owner", func(c *policy.DefinitionContext, _ *provider.AssessmentLog) {
			p := c.Plans["root-check"]
			p.Document = policy.DefinitionDocument{}
			c.Plans["root-check"] = p
		}, nil, `plan "root-check" for requirement "requirement"`},
		{"unknown plan", func(_ *policy.DefinitionContext, a *provider.AssessmentLog) {
			a.PlanID = "unknown-check"
		}, nil, `plan "unknown-check"`},
		{"plan wrong requirement", func(c *policy.DefinitionContext, _ *provider.AssessmentLog) {
			p := c.Plans["root-check"]
			p.RequirementID = "other"
			c.Plans["root-check"] = p
		}, nil, `plan "root-check"`},
		{"owner identity conflict", func(c *policy.DefinitionContext, _ *provider.AssessmentLog) {
			p := c.Plans["root-check"]
			p.Document.ID = "catalog"
			c.Plans["root-check"] = p
		}, nil, `conflicting documents`},
		{"evidence collision", func(_ *policy.DefinitionContext, _ *provider.AssessmentLog) {},
			[]provider.MappingReference{{ID: "catalog", Title: "Different evidence", URL: "evidence/path"}},
			`definition "catalog" conflicts with provider evidence mapping`},
		{"same title does not establish URL identity", func(_ *policy.DefinitionContext, _ *provider.AssessmentLog) {},
			[]provider.MappingReference{{ID: "catalog", Title: "Catalog", URL: "other/document.json"}},
			`URL "other/document.json"`},
		{"unspecified provider identity", func(_ *policy.DefinitionContext, _ *provider.AssessmentLog) {},
			[]provider.MappingReference{{ID: "catalog"}}, "cannot prove identical document metadata"},
		{"undeclared evidence reference", func(_ *policy.DefinitionContext, _ *provider.AssessmentLog) {},
			nil, `would claim undeclared reference used by evidence "original"`},
		{"unreported conflicting document", func(c *policy.DefinitionContext, _ *provider.AssessmentLog) {
			c.Documents = map[string][]policy.DefinitionDocument{"root-policy": {
				{ID: "root-policy", Source: "root.yaml"},
				{ID: "root-policy", Source: "unreported-catalog.yaml"},
			}}
		}, nil, `ambiguous document owners "root.yaml" and "unreported-catalog.yaml"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			context := definitionFixture()
			assessment := provider.AssessmentLog{RequirementID: "requirement", PlanID: "root-check",
				Evidence: []provider.Evidence{{ID: "original", Source: &provider.EvidenceSource{
					ReferenceID: "catalog", Coordinate: "original/path", Digest: "original-digest",
				}}}}
			tc.mutate(context, &assessment)
			eval := *NewEvaluator("selector", "target", "", nil, nil, nil, nil)
			_, _, err := eval.BindDefinitions(context, []provider.AssessmentLog{assessment}, nil, tc.refs)
			require.ErrorContains(t, err, tc.want)
			assert.Same(t, err, eval.assemblyErr)
			assert.Contains(t, err.Error(), `policy "selector" target "target"`)
			assert.Equal(t, "catalog", assessment.Evidence[0].Source.ReferenceID)
			assert.Equal(t, "original/path", assessment.Evidence[0].Source.Coordinate)
			assert.Equal(t, "original-digest", assessment.Evidence[0].Source.Digest)
			assert.Empty(t, eval.GemaraLog().Evaluations)
			assert.Nil(t, eval.definitions)
			assert.Empty(t, eval.mappingReferences)
			assert.Empty(t, eval.boundDocuments)
		})
	}
}

func TestBindDefinitions_PreservesEstablishedEvidenceReferences(t *testing.T) {
	for _, authored := range []bool{false, true} {
		t.Run(fmt.Sprintf("authored=%v", authored), func(t *testing.T) {
			eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
			providerRefs := []provider.MappingReference{{ID: "catalog", Title: "Catalog"}}
			var policyRefs []gemara.MappingReference
			if authored {
				policyRefs = []gemara.MappingReference{{Id: "catalog", Title: "Authored catalog"}}
				providerRefs[0].URL = "original/provider/location"
			}
			assessments := []provider.AssessmentLog{{
				RequirementID: "requirement", Evidence: []provider.Evidence{{
					ID: "proof", Source: &provider.EvidenceSource{
						ReferenceID: "catalog", Coordinate: "unchanged/path",
					},
				}},
			}}
			collisions, discarded, err := eval.BindDefinitions(
				definitionFixture(), assessments, policyRefs, providerRefs)
			require.NoError(t, err)
			require.Len(t, collisions, 1, "retain existing collision warning behavior")
			assert.Equal(t, "catalog", collisions[0].ID)
			assert.Empty(t, discarded)
			eval.AddTarget(assessments)
			require.NoError(t, eval.Err())
			evidence := eval.GemaraLog().Evaluations[0].AssessmentLogs[0].Evidence[0]
			assert.Equal(t, "catalog", evidence.Source.ReferenceId)
			assert.Equal(t, "unchanged/path", evidence.Source.Coordinate)
			if authored {
				assert.Equal(t, "Authored catalog", eval.mappingReferences[0].Title)
				assert.Empty(t, eval.mappingReferences[0].Url)
			} else {
				assert.Equal(t, "Catalog", eval.mappingReferences[0].Title)
			}
		})
	}
}

func TestAddTarget_InvalidBindingsAreStickyAndRefuseWrite(t *testing.T) {
	for _, scenario := range []string{"unbound", "unknown requirement", "unknown plan", "unbound document", "new evidence token"} {
		t.Run(scenario, func(t *testing.T) {
			eval := *NewEvaluator("selector", "target", "", nil, nil, nil, nil)
			context := definitionFixture()
			context.Requirements["other-requirement"] = policy.RequirementDefinition{
				ControlID: "other-control",
				Document:  policy.DefinitionDocument{ID: "other-catalog", Source: "other.yaml"},
			}
			valid := provider.AssessmentLog{RequirementID: "requirement", PlanID: "root-check"}
			invalid := valid
			if scenario != "unbound" {
				_, _, err := eval.BindDefinitions(context, []provider.AssessmentLog{valid}, nil, nil)
				require.NoError(t, err)
			}
			switch scenario {
			case "unknown requirement":
				invalid.RequirementID = "unknown"
			case "unknown plan":
				invalid.PlanID = "unknown-plan"
			case "unbound document":
				invalid.RequirementID, invalid.PlanID = "other-requirement", ""
			case "new evidence token":
				invalid.Evidence = []provider.Evidence{{ID: "proof",
					Source: &provider.EvidenceSource{ReferenceID: "catalog"}}}
			}
			eval.AddTarget([]provider.AssessmentLog{valid, invalid})
			failure := eval.Err()
			require.Error(t, failure)
			assert.Same(t, failure, eval.assemblyErr)
			assert.Contains(t, failure.Error(), `policy "selector" target "target"`)
			assert.Empty(t, eval.controlEvals)
			assert.Empty(t, eval.controlOrder)
			assert.Empty(t, eval.controlStepNames)
			eval.AddTarget([]provider.AssessmentLog{valid})
			assert.Same(t, failure, eval.Err())
			assert.Empty(t, eval.controlEvals)
			assert.Empty(t, eval.GemaraLog().Evaluations)
			directory := filepath.Join(t.TempDir(), "must-not-exist")
			path, err := eval.Write(directory, "json")
			assert.ErrorIs(t, err, failure)
			assert.Empty(t, path)
			assert.NoDirExists(t, directory, "validation must happen before filesystem I/O")
		})
	}
}

func TestAddTarget_ErrorProtectsPreviouslyAccumulatedResults(t *testing.T) {
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	valid := []provider.AssessmentLog{{RequirementID: "requirement"}}
	_, _, err := eval.BindDefinitions(definitionFixture(), valid, nil, nil)
	require.NoError(t, err)
	eval.AddTarget(valid)
	require.NoError(t, eval.Err())
	require.Len(t, eval.controlEvals["control"].AssessmentLogs, 1)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "unknown"}})
	require.Error(t, eval.Err())
	eval.AddTarget(valid)
	assert.Len(t, eval.controlEvals["control"].AssessmentLogs, 1)
	assert.Equal(t, []string{"control"}, eval.controlOrder)
	_, err = eval.Write(filepath.Join(t.TempDir(), "not-published"), "yaml")
	assert.ErrorIs(t, err, eval.Err())
}

func TestAddTarget_RevalidatesKnownDocumentVersions(t *testing.T) {
	context := definitionFixture()
	first := context.Requirements["requirement"]
	first.Document.Version = "v1"
	context.Requirements["requirement"] = first
	second := first
	second.ControlID = "second-control"
	second.Document.Version = "v2"
	context.Requirements["second-requirement"] = second
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(context, []provider.AssessmentLog{{
		RequirementID: "requirement",
	}}, nil, nil)
	require.NoError(t, err)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "second-requirement"}})
	require.ErrorContains(t, eval.Err(), "changed after binding")
	assert.Contains(t, eval.Err().Error(), `version "v1"`)
	assert.Contains(t, eval.Err().Error(), `version "v2"`)
	assert.Empty(t, eval.GemaraLog().Evaluations)
	directory := filepath.Join(t.TempDir(), "not-created")
	_, err = eval.Write(directory, "yaml")
	assert.ErrorIs(t, err, eval.Err())
	assert.NoDirExists(t, directory)
}

func TestAddTarget_EmptyStrictEvaluatorNeedsNoDefinitions(t *testing.T) {
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	eval.AddTarget(nil)
	require.NoError(t, eval.Err())
	for _, format := range []string{"json", "yaml"} {
		path, err := eval.Write(t.TempDir(), format)
		require.NoError(t, err)
		assert.FileExists(t, path)
	}
	assert.Equal(t, gemara.NotApplicable, eval.GemaraLog().Result)
}

func TestBindDefinitions_CannotRebindAccumulatedOrFailedEvaluator(t *testing.T) {
	valid := []provider.AssessmentLog{{RequirementID: "requirement"}}
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(definitionFixture(), valid, nil, nil)
	require.NoError(t, err)
	eval.AddTarget(valid)
	require.NoError(t, eval.Err())
	before := append([]gemara.MappingReference(nil), eval.mappingReferences...)
	_, _, err = eval.BindDefinitions(&policy.DefinitionContext{}, valid, nil, nil)
	require.ErrorContains(t, err, "cannot replace definition bindings after adding results")
	assert.ErrorIs(t, eval.Err(), err)
	assert.Equal(t, before, eval.mappingReferences)
	assert.Len(t, eval.controlEvals["control"].AssessmentLogs, 1)
	_, _, retryErr := eval.BindDefinitions(definitionFixture(), valid, nil, nil)
	assert.ErrorIs(t, retryErr, err)
	directory := filepath.Join(t.TempDir(), "not-created")
	_, writeErr := eval.Write(directory, "json")
	assert.ErrorIs(t, writeErr, err)
	assert.NoDirExists(t, directory)

	unbound := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, bindErr := unbound.BindDefinitions(nil, valid, nil, nil)
	require.ErrorContains(t, bindErr, "definition context is required")
	assert.ErrorIs(t, unbound.Err(), bindErr)
	_, writeErr = unbound.Write(directory, "yaml")
	assert.ErrorIs(t, writeErr, bindErr)
	assert.NoDirExists(t, directory)
}

func TestAddTarget_ProviderOnlyReferenceCannotEstablishBoundOwnership(t *testing.T) {
	context := definitionFixture()
	context.Requirements["other-requirement"] = policy.RequirementDefinition{
		ControlID: "other-control",
		Document: policy.DefinitionDocument{
			ID: "other-catalog", Title: "Other catalog", Source: "other.yaml",
		},
	}
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(context, []provider.AssessmentLog{{
		RequirementID: "requirement",
	}}, nil, []provider.MappingReference{{
		ID: "other-catalog", Title: "Snappy observations", URL: "https://evidence.example/run",
	}})
	require.NoError(t, err)
	eval.AddTarget([]provider.AssessmentLog{{RequirementID: "other-requirement"}})
	require.ErrorContains(t, eval.Err(), `document "other-catalog" has not been bound`)
	assert.Empty(t, eval.controlEvals)
	assert.Empty(t, eval.controlOrder)
	directory := filepath.Join(t.TempDir(), "not-created")
	_, err = eval.Write(directory, "json")
	assert.ErrorIs(t, err, eval.Err())
	assert.NoDirExists(t, directory)
}

func TestAddTarget_SubsequentBatchesUseCapturedOwners(t *testing.T) {
	assessments := []provider.AssessmentLog{
		{RequirementID: "requirement", PlanID: "root-check",
			Steps: []provider.Step{{Result: provider.ResultPassed}}},
		{RequirementID: "requirement", PlanID: "imported-check",
			Steps: []provider.Step{{Result: provider.ResultFailed}}},
	}
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(definitionFixture(), assessments, nil, nil)
	require.NoError(t, err)
	eval.AddTarget(assessments[:1])
	require.NoError(t, eval.Err())
	eval.AddTarget(assessments[1:])
	require.NoError(t, eval.Err())
	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 2)
	require.NotNil(t, log.Evaluations[0].AssessmentLogs[0].Plan)
	require.NotNil(t, log.Evaluations[0].AssessmentLogs[1].Plan)
	assert.Equal(t, gemara.Failed, log.Evaluations[0].Result)
	assert.Equal(t, "root-policy", log.Evaluations[0].AssessmentLogs[0].Plan.ReferenceId)
	assert.Equal(t, "imported-policy", log.Evaluations[0].AssessmentLogs[1].Plan.ReferenceId)
	path, err := eval.Write(t.TempDir(), "json")
	require.NoError(t, err)
	assert.FileExists(t, path)
}

func TestDefinitionReferenceLocator_RedactsCredentialMaterial(t *testing.T) {
	credentialURL := (&url.URL{
		Scheme: "https", Host: "example.com", Path: "/catalog",
		User:     url.UserPassword("fixture-user", "fixture-secret"),
		RawQuery: "token=fixture-secret", Fragment: "fixture-secret",
	}).String()
	for _, tc := range []struct{ locator, want string }{
		{"", ""},
		{"other/document.json", "other/document.json"},
		{credentialURL, "https://example.com/catalog"},
		{"%zz-secret", "<invalid locator>"},
		{"mailto:secret@example.com", "<opaque locator>"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			actual := definitionReferenceLocator(tc.locator)
			assert.Equal(t, tc.want, actual)
			assert.NotContains(t, actual, "secret")
		})
	}
	eval := NewEvaluator("selector", "target", "", nil, nil, nil, nil)
	_, _, err := eval.BindDefinitions(definitionFixture(), []provider.AssessmentLog{{
		RequirementID: "requirement",
	}}, nil, []provider.MappingReference{{
		ID: "catalog", Title: "Catalog",
		URL: credentialURL,
	}})
	require.ErrorContains(t, err, "https://example.com/catalog")
	assert.NotContains(t, err.Error(), "secret")
	assert.NotContains(t, err.Error(), "user:")
}
