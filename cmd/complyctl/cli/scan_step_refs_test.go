// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/cache"
	"github.com/complytime/complyctl/internal/cache/cachetest"
	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

type scanStepReferenceLog struct {
	Target      gemara.Resource `json:"target" yaml:"target"`
	Result      gemara.Result   `json:"result" yaml:"result"`
	Evaluations []struct {
		Control        gemara.EntryMapping `json:"control" yaml:"control"`
		Result         gemara.Result       `json:"result" yaml:"result"`
		AssessmentLogs []struct {
			Requirement   gemara.EntryMapping  `json:"requirement" yaml:"requirement"`
			Plan          *gemara.EntryMapping `json:"plan" yaml:"plan"`
			Steps         []string             `json:"steps" yaml:"steps"`
			StepsExecuted int64                `json:"steps-executed" yaml:"steps-executed"`
			Result        gemara.Result        `json:"result" yaml:"result"`
			Evidence      []gemara.Evidence    `json:"evidence" yaml:"evidence"`
		} `json:"assessment-logs" yaml:"assessment-logs"`
	} `json:"evaluations" yaml:"evaluations"`
}

func TestBuildEvaluators_ComplypackStepReferences(t *testing.T) {
	tests := []struct {
		name      string
		matchIDs  []string
		planToReq map[string]string
		digest    string
		cached    bool
		wantPlans []string
		wantRefs  []string
	}{
		{name: "explicit shared plans", matchIDs: []string{"plan-a", "plan-b"},
			planToReq: map[string]string{"plan-a": "req", "plan-b": "req"},
			cached:    true, digest: cachetest.DigestA,
			wantPlans: []string{"plan-a", "plan-b"}, wantRefs: []string{"opa", "ampel"}},
		{name: "reversed shared plans", matchIDs: []string{"plan-b", "plan-a"},
			planToReq: map[string]string{"plan-a": "req", "plan-b": "req"},
			cached:    true, digest: cachetest.DigestA,
			wantPlans: []string{"plan-b", "plan-a"}, wantRefs: []string{"ampel", "opa"}},
		{name: "unique fallback", matchIDs: []string{"req"},
			planToReq: map[string]string{"plan-a": "req"},
			cached:    true, digest: cachetest.DigestA,
			wantPlans: []string{"plan-a"}, wantRefs: []string{"opa"}},
		{name: "ambiguous fallback", matchIDs: []string{"req"},
			planToReq: map[string]string{"plan-a": "req", "plan-b": "req"},
			cached:    true, digest: cachetest.DigestA,
			wantPlans: []string{""}, wantRefs: []string{""}},
		{name: "requirement scoped", matchIDs: []string{"req"},
			cached: true, digest: cachetest.DigestA,
			wantPlans: []string{""}, wantRefs: []string{"opa"}},
		{name: "missing digest", matchIDs: []string{"plan-a"},
			planToReq: map[string]string{"plan-a": "req"}, cached: true,
			wantPlans: []string{"plan-a"}, wantRefs: []string{""}},
		{name: "missing complypack", matchIDs: []string{"plan-a"},
			planToReq: map[string]string{"plan-a": "req"},
			wantPlans: []string{"plan-a"}, wantRefs: []string{""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dataDir := t.TempDir()
			state := &cache.State{Complypacks: map[string]cache.PolicyState{}}
			if tt.cached {
				state.Complypacks["complypacks/opa"] = cache.PolicyState{
					EvaluatorID: "opa", Digest: tt.digest,
				}
				state.Complypacks["complypacks/ampel"] = cache.PolicyState{
					EvaluatorID: "ampel", Digest: cachetest.DigestB,
				}
			}
			require.NoError(t, cache.SaveState(state, dataDir))
			groups := stepReferenceGroups(tt.planToReq)
			refs := buildReqToComplypackRef(dataDir, groups)
			if len(tt.planToReq) > 0 {
				assert.NotContains(t, refs, "req", "builder must not add requirement aliases")
			}
			mappings := &resolvedMappings{
				reqToControl: map[string]string{"req": "control"},
				reqToPlan:    reverseMap(tt.planToReq), reqToComplypackRef: refs,
				definitions: &policy.DefinitionContext{
					Requirements: map[string]policy.RequirementDefinition{
						"req": {ControlID: "control", Document: policy.DefinitionDocument{ID: "catalog"}},
					},
					Plans: make(map[string]policy.PlanDefinition),
				},
			}
			for planID, requirementID := range tt.planToReq {
				mappings.definitions.Plans[planID] = policy.PlanDefinition{
					RequirementID: requirementID, Document: policy.DefinitionDocument{ID: "policy"},
				}
			}
			assessments := make([]provider.AssessmentLog, len(tt.matchIDs))
			targetIDs := make([]string, len(tt.matchIDs))
			for i, matchID := range tt.matchIDs {
				assessments[i] = provider.AssessmentLog{
					PlanID: matchID, Steps: []provider.Step{
						{Name: "provider-check", Result: provider.ResultPassed, Message: "ok"},
						{Name: "second-check", Result: provider.ResultFailed, Message: "violation"},
					},
					Evidence: []provider.Evidence{{
						ID: "evidence", Type: "IntotoAttestation", Payload: []byte("retained"),
						CollectedAt: "2026-10-20T09:58:24Z",
						Source: &provider.EvidenceSource{
							ReferenceID: "source", Coordinate: "results/evidence.json",
							Digest: cachetest.DigestB,
						},
					}},
				}
				targetIDs[i] = "target-id"
			}
			resolveAssessmentIDs(assessments, tt.planToReq)
			targets := []complytime.TargetConfig{
				{ID: "target-id", Name: " Display name "}, {ID: "other-target"},
			}
			evaluators, collisions, discarded, err := buildEvaluators(
				"policy", mappings, nil, nil, targets, assessments, targetIDs,
			)
			require.NoError(t, err)
			require.Empty(t, collisions)
			require.Empty(t, discarded)
			require.Len(t, evaluators, 2)
			assert.Empty(t, evaluators[1].GemaraLog().Evaluations)
			for _, format := range []string{"json", "yaml"} {
				t.Run(format, func(t *testing.T) {
					outDir := t.TempDir()
					historicalPath := filepath.Join(outDir, "evaluation-log-historical."+format)
					historical := []byte("retained historical report bytes\n")
					require.NoError(t, os.WriteFile(historicalPath, historical, 0600))
					path, err := evaluators[0].Write(outDir, format)
					require.NoError(t, err)
					assert.Regexp(t, `^evaluation-log-policy-target-id-\d{8}-\d{6}\.\d{9}\.`+format+`$`,
						filepath.Base(path))
					data, err := os.ReadFile(path)
					require.NoError(t, err)
					var log scanStepReferenceLog
					if format == "json" {
						require.NoError(t, json.Unmarshal(data, &log))
					} else {
						require.NoError(t, yaml.Unmarshal(data, &log))
					}
					assert.Equal(t, gemara.Resource{
						Id: "target-id", Name: "Display name", Type: gemara.Software,
					}, log.Target)
					assert.Equal(t, gemara.Failed, log.Result)
					require.Len(t, log.Evaluations, 1)
					control := log.Evaluations[0]
					assert.Equal(t, gemara.EntryMapping{
						ReferenceId: "catalog", EntryId: "control",
					}, control.Control)
					assert.Equal(t, gemara.Failed, control.Result)
					require.Len(t, control.AssessmentLogs, len(tt.matchIDs))
					for i, assessment := range control.AssessmentLogs {
						assert.Equal(t, gemara.EntryMapping{
							ReferenceId: "catalog", EntryId: "req",
						}, assessment.Requirement)
						if tt.wantPlans[i] == "" {
							assert.Nil(t, assessment.Plan)
						} else {
							require.NotNil(t, assessment.Plan)
							assert.Equal(t, gemara.EntryMapping{
								ReferenceId: "policy", EntryId: tt.wantPlans[i],
							}, *assessment.Plan)
						}
						prefix := ""
						if evaluatorID := tt.wantRefs[i]; evaluatorID != "" {
							digest := tt.digest
							if evaluatorID == "ampel" {
								digest = cachetest.DigestB
							}
							prefix = "complypacks/" + evaluatorID + "@" + digest + "#"
						}
						assert.Equal(t, []string{
							prefix + "provider-check", prefix + "second-check",
						}, assessment.Steps)
						assert.EqualValues(t, 2, assessment.StepsExecuted)
						assert.Equal(t, gemara.Failed, assessment.Result)
						assert.Equal(t, []gemara.Evidence{{
							Id: "evidence", Type: gemara.EvidenceType("IntotoAttestation"),
							Payload: "retained", CollectedAt: "2026-10-20T09:58:24Z",
							Source: gemara.EvidenceMapping{
								ReferenceId: "source", Coordinate: "results/evidence.json",
								Digest: cachetest.DigestB,
							},
						}}, assessment.Evidence)
					}
					retained, err := os.ReadFile(historicalPath)
					require.NoError(t, err)
					assert.Equal(t, historical, retained)
				})
			}
			// Source selection must not mutate provider checks or routing selectors.
			for _, assessment := range assessments {
				assert.Equal(t, "provider-check", assessment.Steps[0].Name)
				assert.Equal(t, "second-check", assessment.Steps[1].Name)
				assert.Equal(t, provider.ResultPassed, assessment.Steps[0].Result)
				assert.Equal(t, provider.ResultFailed, assessment.Steps[1].Result)
			}
			assert.Equal(t, stepReferenceGroups(tt.planToReq), groups)
		})
	}
}

func stepReferenceGroups(planToReq map[string]string) map[string]policy.EvaluatorGroup {
	groups := map[string]policy.EvaluatorGroup{}
	if len(planToReq) == 0 {
		groups["opa"] = policy.EvaluatorGroup{EvaluatorID: "opa",
			Configs: []provider.AssessmentConfiguration{{RequirementID: "req"}}}
		return groups
	}
	for plan, req := range planToReq {
		evaluatorID := "opa"
		if plan == "plan-b" {
			evaluatorID = "ampel"
		}
		groups[evaluatorID] = policy.EvaluatorGroup{EvaluatorID: evaluatorID,
			Configs: []provider.AssessmentConfiguration{{PlanID: plan, RequirementID: req}}}
	}
	return groups
}
