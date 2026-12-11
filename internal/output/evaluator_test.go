// SPDX-License-Identifier: Apache-2.0

package output_test

// These compatibility fixtures intentionally reproduce historical selector
// references. Definition-bound scan behavior is covered in definitions_test.go.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/pkg/provider"
)

func TestNewEvaluator_NilMapsInitialized(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	// Should not panic when adding targets — nil maps are initialized internally.
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})
	assert.Equal(t, gemara.Passed, eval.GemaraLog().Result)
}

func TestNewEvaluator_NonNilMapsPreserved(t *testing.T) {
	reqToControl := map[string]string{"req-1": "ctrl-1"}
	reqToPlan := map[string]string{"req-1": "plan-1"}
	reqToComplypackRef := map[string]string{"plan-1": "registry.example.com/complypacks/opa@sha256:abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", reqToControl, reqToPlan, reqToComplypackRef, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Name: "check", Result: provider.ResultPassed, Message: "ok"}},
		},
	})
	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	assert.Equal(t, "ctrl-1", log.Evaluations[0].Name)
}

func TestGemaraLog_MetadataType(t *testing.T) {
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "REQ-1",
			Steps:         []provider.Step{{Result: provider.ResultPassed, Message: "ok"}},
		},
	})

	log := eval.GemaraLog()
	assert.Equal(t, gemara.EvaluationLogArtifact, log.Metadata.Type)
	assert.Equal(t, gemara.SchemaVersion, log.Metadata.GemaraVersion)
}

func TestGemaraLog_AggregatesResult(t *testing.T) {
	tests := []struct {
		name     string
		steps    []provider.Step
		expected gemara.Result
	}{
		{
			name:     "all passing yields Passed",
			steps:    []provider.Step{{Result: provider.ResultPassed, Message: "ok"}},
			expected: gemara.Passed,
		},
		{
			name:     "any failure yields Failed",
			steps:    []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			expected: gemara.Failed,
		},
		{
			name:     "no steps yields NotRun",
			steps:    nil,
			expected: gemara.NotRun,
		},
		{
			name:     "all skipped yields NotApplicable",
			steps:    []provider.Step{{Result: provider.ResultSkipped, Message: "n/a"}},
			expected: gemara.NotApplicable,
		},
		{
			name: "mixed passed and skipped yields Passed",
			steps: []provider.Step{
				{Result: provider.ResultPassed, Message: "ok"},
				{Result: provider.ResultSkipped, Message: "n/a"},
			},
			expected: gemara.Passed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
			eval.AddTarget([]provider.AssessmentLog{
				{RequirementID: "R1", Steps: tt.steps},
			})
			assert.Equal(t, tt.expected, eval.GemaraLog().Result)
		})
	}
}

func TestGemaraLog_AllSkippedControlsYieldNotApplicable(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultSkipped, Message: "n/a"}}},
		{RequirementID: "R2", Steps: []provider.Step{{Result: provider.ResultSkipped, Message: "n/a"}}},
	})
	log := eval.GemaraLog()
	assert.Equal(t, gemara.NotApplicable, log.Result,
		"overall result should be NotApplicable when all controls are skipped")
	for _, ce := range log.Evaluations {
		assert.Equal(t, gemara.NotApplicable, ce.Result,
			"each control evaluation should be NotApplicable")
	}
}

func TestGemaraLog_NoAssessmentsYieldsNotApplicable(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget(nil)
	log := eval.GemaraLog()
	assert.Equal(t, gemara.NotApplicable, log.Result)
	assert.Empty(t, log.Evaluations)
}

func TestGemaraLog_PopulatesTarget(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy-id", "my-target", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	assert.Equal(t, "my-target", log.Target.Id)
	assert.Equal(t, "my-target", log.Target.Name)
	assert.Equal(t, gemara.Software, log.Target.Type)
}

func TestGemaraLog_AssessmentMessageUsesStepViolation(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "REQ-1",
			Steps: []provider.Step{
				{Result: provider.ResultFailed, Message: "cert validity exceeds 397 days"},
			},
			Message: "0 of 1 targets passed",
		},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	assert.Equal(t, "cert validity exceeds 397 days", log.Evaluations[0].AssessmentLogs[0].Message)
}

func TestGemaraLog_PassingAssessmentKeepsProviderMessage(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "REQ-1",
			Steps: []provider.Step{
				{Result: provider.ResultPassed, Message: "check ok"},
			},
			Message: "1 of 1 targets passed",
		},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	assert.Equal(t, "1 of 1 targets passed", log.Evaluations[0].AssessmentLogs[0].Message)
}

func TestGemaraLog_NotRunAssessmentKeepsProviderMessage(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{{
		RequirementID: "REQ-1",
		Message:       "Provider did not run the check",
	}})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	assert.Equal(t, gemara.NotRun, log.Evaluations[0].Result)
	assert.Equal(t, "Provider did not run the check", log.Evaluations[0].Message)
}

func TestGemaraLog_PlanFieldPopulated(t *testing.T) {
	reqToPlan := map[string]string{"req-1": "plan-1"}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, reqToPlan, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "req-1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	al := log.Evaluations[0].AssessmentLogs[0]
	require.NotNil(t, al.Plan)
	assert.Equal(t, "pol", al.Plan.ReferenceId)
	assert.Equal(t, "plan-1", al.Plan.EntryId)
}

func TestGemaraLog_PreservesReturnedPlanIdentity(t *testing.T) {
	for _, fallback := range []map[string]string{nil, {"req-1": "other-plan"}} {
		eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, fallback, nil, nil)
		eval.AddTarget([]provider.AssessmentLog{
			{PlanID: "plan-a", RequirementID: "req-1"},
			{PlanID: "plan-b", RequirementID: "req-1"},
		})
		log := eval.GemaraLog()
		require.Len(t, log.Evaluations, 1)
		logs := log.Evaluations[0].AssessmentLogs
		require.Len(t, logs, 2)
		for i, want := range []string{"plan-a", "plan-b"} {
			require.NotNil(t, logs[i].Plan)
			assert.Equal(t, want, logs[i].Plan.EntryId)
			assert.Equal(t, "req-1", logs[i].Requirement.EntryId)
		}
	}
}

func TestGemaraLog_PlanFieldOmittedWhenNoMapping(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "req-1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	assert.Nil(t, log.Evaluations[0].AssessmentLogs[0].Plan)
}

func TestGemaraLog_PlanFieldOmittedForUnmappedRequirement(t *testing.T) {
	reqToPlan := map[string]string{"other-req": "plan-99"}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, reqToPlan, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "req-1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	assert.Nil(t, log.Evaluations[0].AssessmentLogs[0].Plan)
}

func TestEvaluator_Write(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)
	assert.FileExists(t, path)
	assert.Contains(t, path, "evaluation-log-test-policy-target-1-")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	assert.Contains(t, content, "result: Passed", "evaluation log should contain the result field")
	assert.Contains(t, content, "id: test-policy", "evaluation log should contain the policy ID in metadata")
	assert.Contains(t, content, "id: target-1", "evaluation log should contain the target ID")
	assert.Contains(t, content, "name: target-1", "evaluation log should contain the target name")
	assert.Contains(t, content, "entry-id: R1", "evaluation log should contain the requirement entry ID")
	assert.Contains(t, content, "type: EvaluationLog", "evaluation log should contain the artifact type")
	assert.Contains(t, content, "steps-executed: 1", "evaluation log should record steps executed")
}

func TestEvaluator_Write_StepIdentityWithComplypackRef(t *testing.T) {
	outDir := t.TempDir()
	reqToPlan := map[string]string{"req-1": "plan-1"}
	reqToComplypackRef := map[string]string{"plan-1": "registry.example.com/complypacks/opa@sha256:a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2"}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, reqToPlan, reqToComplypackRef, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps: []provider.Step{
				{Name: "kubernetes.run_as_nonroot", Result: provider.ResultPassed, Message: "ok"},
			},
		},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)
	assert.Contains(t, content, "registry.example.com/complypacks/opa@sha256:a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2c3d4e5f6a1b2#kubernetes.run_as_nonroot")
	assert.NotContains(t, content, "providerStepToGemara")
	assert.Contains(t, content, "plan:")
	assert.Contains(t, content, "entry-id: plan-1")
}

func TestEvaluator_Write_StepIdentityWithoutComplypack(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps: []provider.Step{
				{Name: "my-check", Result: provider.ResultPassed, Message: "ok"},
			},
		},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)
	assert.Contains(t, content, "- my-check")
	assert.NotContains(t, content, "providerStepToGemara")
}

func TestGemaraLog_EvidencePopulated(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{
					ID:          "ev-1",
					Type:        "config-file",
					Description: "TLS config snippet",
					Payload:     []byte(`{"tls": "1.0"}`),
					CollectedAt: "2026-06-23T14:00:00Z",
					Source: &provider.EvidenceSource{
						ReferenceID: "policy-ref",
						Coordinate:  "/etc/tls.conf",
						EntryID:     "entry-42",
						Digest:      "sha256:abc123def456",
						Remarks:     "collected from prod",
					},
				},
			},
			Recommendation: "Upgrade to TLS 1.2",
		},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	al := log.Evaluations[0].AssessmentLogs[0]
	require.Len(t, al.Evidence, 1)
	assert.Equal(t, "ev-1", al.Evidence[0].Id)
	assert.Equal(t, gemara.EvidenceType("config-file"), al.Evidence[0].Type)
	assert.Equal(t, "TLS config snippet", al.Evidence[0].Description)
	assert.Equal(t, `{"tls": "1.0"}`, al.Evidence[0].Payload)
	assert.Equal(t, gemara.Datetime("2026-06-23T14:00:00Z"), al.Evidence[0].CollectedAt)
	assert.Equal(t, "Upgrade to TLS 1.2", al.Recommendation)

	// Verify source mapping from provider.EvidenceSource to gemara.EvidenceMapping.
	assert.Equal(t, "policy-ref", al.Evidence[0].Source.ReferenceId)
	assert.Equal(t, "/etc/tls.conf", al.Evidence[0].Source.Coordinate)
	assert.Equal(t, "entry-42", al.Evidence[0].Source.EntryId)
	assert.Equal(t, "sha256:abc123def456", al.Evidence[0].Source.Digest)
	assert.Equal(t, "collected from prod", al.Evidence[0].Source.Remarks)
}

func TestGemaraLog_EvidenceSourceNilPreservesZeroValue(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{
					ID:          "ev-no-source",
					Type:        "log-entry",
					Description: "log without source",
					Payload:     []byte("data"),
					CollectedAt: "2026-06-23T14:00:00Z",
					// Source is nil — no provenance info.
				},
			},
		},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	al := log.Evaluations[0].AssessmentLogs[0]
	require.Len(t, al.Evidence, 1)
	assert.Equal(t, "ev-no-source", al.Evidence[0].Id)
	// When Source is nil, the gemara EvidenceMapping should be zero-value.
	assert.Equal(t, gemara.EvidenceMapping{}, al.Evidence[0].Source,
		"nil Source should produce zero-value gemara.EvidenceMapping")
}

func TestGemaraLog_EvidenceEmptyWhenNotProvided(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "req-1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	assert.Empty(t, log.Evaluations[0].AssessmentLogs[0].Evidence)
	assert.Empty(t, log.Evaluations[0].AssessmentLogs[0].Recommendation)
}

func TestEvaluator_Write_EvidenceSerialized(t *testing.T) {
	t.Run("with source", func(t *testing.T) {
		outDir := t.TempDir()
		eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
		eval.AddTarget([]provider.AssessmentLog{
			{
				RequirementID: "req-1",
				Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
				Evidence: []provider.Evidence{
					{
						ID:          "ev-1",
						Type:        "config-file",
						Description: "TLS config",
						Payload:     []byte("sample"),
						CollectedAt: "2026-06-23T14:00:00Z",
						Source: &provider.EvidenceSource{
							ReferenceID: "policy-ref",
							Coordinate:  "/etc/tls.conf",
						},
					},
				},
				Recommendation: "Fix TLS",
			},
		})

		path, err := eval.Write(outDir, "yaml")
		require.NoError(t, err)

		data, err := os.ReadFile(path)
		require.NoError(t, err)
		content := string(data)
		assert.Contains(t, content, "evidence:")
		assert.Contains(t, content, "id: ev-1")
		assert.Contains(t, content, "type: config-file")
		assert.Contains(t, content, "description: TLS config")
		assert.Contains(t, content, "recommendation: Fix TLS")
		assert.Contains(t, content, "source:")
		assert.Contains(t, content, "reference-id: policy-ref")
		assert.Contains(t, content, "coordinate: /etc/tls.conf")
	})

	t.Run("without source omits source key in YAML", func(t *testing.T) {
		outDir := t.TempDir()
		eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
		eval.AddTarget([]provider.AssessmentLog{
			{
				RequirementID: "req-1",
				Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
				Evidence: []provider.Evidence{
					{
						ID:          "ev-no-src",
						Type:        "log-entry",
						Description: "plain log",
						Payload:     []byte("data"),
						CollectedAt: "2026-06-23T14:00:00Z",
					},
				},
			},
		})

		path, err := eval.Write(outDir, "yaml")
		require.NoError(t, err)

		data, err := os.ReadFile(path)
		require.NoError(t, err)
		content := string(data)
		assert.Contains(t, content, "id: ev-no-src")
		assert.NotContains(t, content, "source:",
			"YAML should omit source when EvidenceSource is nil")
	})
}

func TestEvaluator_Write_JSON_EvidenceSource(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{
					ID:          "ev-json",
					Type:        "config-file",
					Description: "TLS config",
					Payload:     []byte("sample"),
					CollectedAt: "2026-06-23T14:00:00Z",
					Source: &provider.EvidenceSource{
						ReferenceID: "policy-ref",
						Coordinate:  "/etc/tls.conf",
					},
				},
			},
		},
	})

	path, err := eval.Write(outDir, "json")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	// Verify JSON is valid.
	assert.True(t, json.Valid(data), "output should be valid JSON")

	// Verify kebab-case field names from go-gemara JSON tags.
	assert.Contains(t, content, `"reference-id"`,
		"JSON should use kebab-case reference-id from go-gemara tags")
	assert.Contains(t, content, `"policy-ref"`)
	assert.Contains(t, content, `"coordinate"`)
	assert.Contains(t, content, `"/etc/tls.conf"`)
}

// TestEvaluator_Write_JSON_EvidenceSourceNilEmitsEmptyObject verifies that
// encoding/json emits "source": {} for nil-source evidence because
// gemara.EvidenceMapping is a value type without omitempty on the parent
// field. This is a documented upstream serialization characteristic (design
// decision D3) — YAML omits it via goccy/go-yaml omitempty, but JSON does
// not. This test pins the behavior so any upstream change is caught.
func TestEvaluator_Write_JSON_EvidenceSourceNilEmitsEmptyObject(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{
					ID:          "ev-nil-src",
					Type:        "log-entry",
					Description: "log without source",
					Payload:     []byte("data"),
					CollectedAt: "2026-06-23T14:00:00Z",
					// Source is nil — no provenance info.
				},
			},
		},
	})

	path, err := eval.Write(outDir, "json")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	assert.True(t, json.Valid(data), "output should be valid JSON")

	content := string(data)
	assert.Contains(t, content, `"ev-nil-src"`)

	// encoding/json emits zero-value structs — not omitted like YAML.
	// go-gemara's EvidenceMapping.ReferenceId lacks omitempty, so it
	// serializes as "reference-id": "". Pin this behavior so any
	// upstream tag change is caught.
	assert.Contains(t, content, `"source"`,
		"JSON should include source key even when EvidenceSource is nil")
	assert.Contains(t, content, `"reference-id": ""`,
		"nil source should emit empty reference-id, not populated value")
	assert.NotContains(t, content, `"coordinate"`,
		"nil source should not produce coordinate in JSON")
	assert.NotContains(t, content, `"digest"`,
		"nil source should not produce digest in JSON")
}

func TestGemaraLog_EvidenceBinaryPayloadBase64(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{
					ID:      "ev-bin",
					Type:    "binary",
					Payload: []byte{0xff, 0xfe, 0x00, 0x01},
				},
			},
		},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Evaluations, 1)
	require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
	al := log.Evaluations[0].AssessmentLogs[0]
	require.Len(t, al.Evidence, 1)
	assert.Equal(t, "//4AAQ==", al.Evidence[0].Payload,
		"binary payload should be base64-encoded")
}

func TestEvaluator_Write_StepIdentityEmptyName(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps: []provider.Step{
				{Name: "", Result: provider.ResultPassed, Message: "ok"},
			},
		},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)
	assert.NotContains(t, content, "providerStepToGemara")
	assert.Contains(t, content, "steps:\n    - \"\"",
		"empty step name should produce an empty-string step identity")
}

func TestEvaluator_Write_JSON(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "json")
	require.NoError(t, err)
	assert.FileExists(t, path)
	assert.True(t, strings.HasSuffix(path, ".json"), "file should have .json extension")

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	// Verify the output is valid JSON.
	assert.True(t, json.Valid(data), "output should be valid JSON")

	// Verify structural content by unmarshalling with value assertions.
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))
	assert.Contains(t, parsed, "metadata")
	assert.Contains(t, parsed, "result")
	assert.Contains(t, parsed, "evaluations")
	assert.Contains(t, parsed, "target")

	// Verify specific values round-trip correctly.
	assert.Equal(t, "Passed", parsed["result"])
	metadata, ok := parsed["metadata"].(map[string]interface{})
	require.True(t, ok, "metadata should be a map")
	assert.Equal(t, "EvaluationLog", metadata["type"])
	assert.Equal(t, "test-policy", metadata["id"])
	evaluations, ok := parsed["evaluations"].([]interface{})
	require.True(t, ok, "evaluations should be an array")
	assert.NotEmpty(t, evaluations)
}

func TestEvaluator_Write_JSON_FieldNames(t *testing.T) {
	outDir := t.TempDir()
	reqToPlan := map[string]string{"req-1": "plan-1"}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, reqToPlan, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{
			RequirementID: "req-1",
			Steps:         []provider.Step{{Name: "check", Result: provider.ResultFailed, Message: "bad"}},
			Evidence: []provider.Evidence{
				{ID: "ev-1", Type: "config-file", Description: "snippet", Payload: []byte("data")},
			},
			Recommendation: "Fix it",
		},
	})

	path, err := eval.Write(outDir, "json")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	// Verify kebab-case field names from shadow structs.
	assert.Contains(t, content, `"assessment-logs"`)
	assert.Contains(t, content, `"steps-executed"`)

	// Verify embedded gemara types use their own kebab-case tags.
	assert.Contains(t, content, `"gemara-version"`)
	assert.Contains(t, content, `"reference-id"`)
	assert.Contains(t, content, `"entry-id"`)

	// Verify no camelCase or PascalCase field names leak through.
	assert.NotContains(t, content, `"AssessmentLogs"`)
	assert.NotContains(t, content, `"assessmentLogs"`)
	assert.NotContains(t, content, `"StepsExecuted"`)
	assert.NotContains(t, content, `"GemaraVersion"`)
}

func TestGemaraLog_MappingReferencesPopulated(t *testing.T) {
	refs := []gemara.MappingReference{
		{Id: "nist-800-53", Title: "NIST SP 800-53 Rev 5", Version: "5.0"},
		{Id: "cis-k8s", Title: "CIS Kubernetes Benchmark", Version: "1.8"},
	}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, refs)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	require.Len(t, log.Metadata.MappingReferences, 2)
	assert.Equal(t, "nist-800-53", log.Metadata.MappingReferences[0].Id)
	assert.Equal(t, "NIST SP 800-53 Rev 5", log.Metadata.MappingReferences[0].Title)
	assert.Equal(t, "5.0", log.Metadata.MappingReferences[0].Version)
	assert.Equal(t, "cis-k8s", log.Metadata.MappingReferences[1].Id)
}

func TestGemaraLog_NilMappingReferencesOmitted(t *testing.T) {
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	log := eval.GemaraLog()
	assert.Nil(t, log.Metadata.MappingReferences)
}

func TestEvaluator_Write_MappingReferencesSerializedInYAML(t *testing.T) {
	outDir := t.TempDir()
	refs := []gemara.MappingReference{
		{
			Id:      "nist-800-53",
			Title:   "NIST SP 800-53 Rev 5",
			Version: "5.0",
			Url:     "https://csrc.nist.gov/publications/detail/sp/800-53/rev-5/final",
		},
	}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, refs)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	assert.Contains(t, content, "mapping-references:")
	assert.Contains(t, content, "id: nist-800-53")
	assert.Contains(t, content, "title: NIST SP 800-53 Rev 5")
}

func TestEvaluator_Write_NilMappingReferencesOmittedFromYAML(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "mapping-references:")
}

func TestEvaluator_Write_MappingReferencesSerializedInJSON(t *testing.T) {
	outDir := t.TempDir()
	refs := []gemara.MappingReference{
		{Id: "nist-800-53", Title: "NIST SP 800-53 Rev 5", Version: "5.0"},
	}
	eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, nil, refs)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "json")
	require.NoError(t, err)

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))

	metadata, ok := parsed["metadata"].(map[string]interface{})
	require.True(t, ok)
	mappingRefs, ok := metadata["mapping-references"].([]interface{})
	require.True(t, ok, "mapping-references should be present in JSON output")
	require.Len(t, mappingRefs, 1)

	ref := mappingRefs[0].(map[string]interface{})
	assert.Equal(t, "nist-800-53", ref["id"])
	assert.Equal(t, "NIST SP 800-53 Rev 5", ref["title"])
}

func TestEvaluator_Write_YAML_Default(t *testing.T) {
	outDir := t.TempDir()
	eval := output.NewLegacyEvaluator("test-policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	path, err := eval.Write(outDir, "yaml")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(path, ".yaml"), "file should have .yaml extension")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	content := string(data)

	// YAML output should contain YAML-style fields, not JSON braces.
	assert.Contains(t, content, "result: Passed")
	assert.Contains(t, content, "type: EvaluationLog")
	assert.NotContains(t, content, `"result":`, "YAML output should not contain JSON-style fields")
}

func TestEvaluator_TargetNameDistinct(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", "soar-123", "APP-001", nil, nil, nil, nil)

	assert.Equal(t, "soar-123", eval.TargetID())
	assert.Equal(t, "APP-001", eval.TargetName())

	log := eval.GemaraLog()
	assert.Equal(t, "soar-123", log.Target.Id)
	assert.Equal(t, "APP-001", log.Target.Name)
}

func TestEvaluator_TargetNameDefaultsToID(t *testing.T) {
	for _, name := range []string{"", "   "} {
		eval := output.NewLegacyEvaluator("policy", "host-1", name, nil, nil, nil, nil)

		assert.Equal(t, "host-1", eval.TargetName())
		log := eval.GemaraLog()
		assert.Equal(t, "host-1", log.Target.Id)
		assert.Equal(t, "host-1", log.Target.Name)
	}
}

func TestEvaluator_Write_DistinctTargetNameYAMLAndJSON(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", "soar-123", "APP-001", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	yamlDir := t.TempDir()
	yamlPath, err := eval.Write(yamlDir, "yaml")
	require.NoError(t, err)
	yamlData, err := os.ReadFile(yamlPath)
	require.NoError(t, err)
	assert.Contains(t, string(yamlData), "id: soar-123")
	assert.Contains(t, string(yamlData), "name: APP-001")
	assert.Contains(t, filepath.Base(yamlPath), "soar-123")
	assert.NotContains(t, filepath.Base(yamlPath), "APP-001")

	jsonDir := t.TempDir()
	jsonPath, err := eval.Write(jsonDir, "json")
	require.NoError(t, err)
	jsonData, err := os.ReadFile(jsonPath)
	require.NoError(t, err)
	assert.Contains(t, string(jsonData), `"id": "soar-123"`)
	assert.Contains(t, string(jsonData), `"name": "APP-001"`)
	assert.NotContains(t, string(jsonData), `"name": "soar-123"`)
	assert.Contains(t, filepath.Base(jsonPath), "soar-123")
	assert.NotContains(t, filepath.Base(jsonPath), "APP-001")
}

func TestEvaluator_TargetNamePreservesPaddedIDFallback(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", " host-1 ", "", nil, nil, nil, nil)

	assert.Equal(t, " host-1 ", eval.TargetID())
	assert.Equal(t, " host-1 ", eval.TargetName())

	log := eval.GemaraLog()
	assert.Equal(t, " host-1 ", log.Target.Id)
	assert.Equal(t, log.Target.Id, log.Target.Name)
}

func TestEvaluator_TargetNameResolvesRawName(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", " host-1 ", "  APP-001  ", nil, nil, nil, nil)

	assert.Equal(t, " host-1 ", eval.TargetID())
	assert.Equal(t, "APP-001", eval.TargetName())

	log := eval.GemaraLog()
	assert.Equal(t, " host-1 ", log.Target.Id)
	assert.Equal(t, "APP-001", log.Target.Name)

	// An explicit name equal to a padded ID is still a name: it is trimmed,
	// not treated as the verbatim fallback.
	equal := output.NewLegacyEvaluator("policy", " host-1 ", " host-1 ", nil, nil, nil, nil)
	assert.Equal(t, "host-1", equal.TargetName())
}

func TestEvaluator_Write_PaddedIDFallbackYAMLAndJSON(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", " host-1 ", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	yamlDir := t.TempDir()
	yamlPath, err := eval.Write(yamlDir, "yaml")
	require.NoError(t, err)
	yamlData, err := os.ReadFile(yamlPath)
	require.NoError(t, err)
	var yamlDoc struct {
		Target struct {
			Id   string `yaml:"id"`
			Name string `yaml:"name"`
		} `yaml:"target"`
	}
	require.NoError(t, yaml.Unmarshal(yamlData, &yamlDoc))
	assert.Equal(t, " host-1 ", yamlDoc.Target.Id)
	assert.Equal(t, " host-1 ", yamlDoc.Target.Name)

	jsonDir := t.TempDir()
	jsonPath, err := eval.Write(jsonDir, "json")
	require.NoError(t, err)
	jsonData, err := os.ReadFile(jsonPath)
	require.NoError(t, err)
	var jsonDoc struct {
		Target struct {
			Id   string `json:"id"`
			Name string `json:"name"`
		} `json:"target"`
	}
	require.NoError(t, json.Unmarshal(jsonData, &jsonDoc))
	assert.Equal(t, " host-1 ", jsonDoc.Target.Id)
	assert.Equal(t, " host-1 ", jsonDoc.Target.Name)
}

func TestEvaluator_Write_JSON_DefaultsToID(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", "target-1", "", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	dir := t.TempDir()
	jsonPath, err := eval.Write(dir, "json")
	require.NoError(t, err)
	data, err := os.ReadFile(jsonPath)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &parsed))
	target, ok := parsed["target"].(map[string]interface{})
	require.True(t, ok, "target should be a map")
	assert.Equal(t, "target-1", target["id"])
	assert.Equal(t, "target-1", target["name"])
}

func TestEvaluator_Write_TwoTargetsSameNameDistinctIDs(t *testing.T) {
	newEval := func(id string) *output.Evaluator {
		e := output.NewLegacyEvaluator("policy", id, "APP-001", nil, nil, nil, nil)
		e.AddTarget([]provider.AssessmentLog{
			{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
		})
		return e
	}

	dir := t.TempDir()
	pathA, err := newEval("soar-1").Write(dir, "yaml")
	require.NoError(t, err)
	pathB, err := newEval("soar-2").Write(dir, "yaml")
	require.NoError(t, err)

	assert.NotEqual(t, filepath.Base(pathA), filepath.Base(pathB))
	assert.Contains(t, filepath.Base(pathA), "soar-1")
	assert.Contains(t, filepath.Base(pathB), "soar-2")
	assert.NotContains(t, filepath.Base(pathA), "APP-001")
	assert.NotContains(t, filepath.Base(pathB), "APP-001")
}

func TestToOSCAL_TargetFieldsDerivedFromID(t *testing.T) {
	eval := output.NewLegacyEvaluator("policy", "soar-123", "APP-001", nil, nil, nil, nil)
	eval.AddTarget([]provider.AssessmentLog{
		{RequirementID: "R1", Steps: []provider.Step{{Result: provider.ResultPassed, Message: "ok"}}},
	})

	outDir := t.TempDir()
	outPath, err := output.ToOSCAL(eval.GemaraLog(), outDir)
	require.NoError(t, err)
	data, err := os.ReadFile(outPath)
	require.NoError(t, err)

	var doc map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &doc))
	results, ok := doc["assessment-results"].(map[string]interface{})
	require.True(t, ok, "assessment-results should be present")
	resultsList, ok := results["results"].([]interface{})
	require.True(t, ok && len(resultsList) > 0, "results should be present")
	result, ok := resultsList[0].(map[string]interface{})
	require.True(t, ok, "result should be a map")
	localDefs, ok := result["local-definitions"].(map[string]interface{})
	require.True(t, ok, "local-definitions should be present")
	items, ok := localDefs["inventory-items"].([]interface{})
	require.True(t, ok && len(items) > 0, "inventory-items should be present")

	item, ok := items[0].(map[string]interface{})
	require.True(t, ok, "inventory item should be a map")
	assert.Equal(t, "soar-123", item["description"])
	assert.NotEqual(t, "APP-001", item["description"])

	props, _ := item["props"].([]interface{})
	var nameValue interface{}
	for _, p := range props {
		prop, ok := p.(map[string]interface{})
		if ok && prop["name"] == "name" {
			nameValue = prop["value"]
		}
	}
	assert.Equal(t, "soar-123", nameValue)
}
