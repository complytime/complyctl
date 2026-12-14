// SPDX-License-Identifier: Apache-2.0

package output_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/internal/output"
	"github.com/complytime/complyctl/pkg/provider"
)

const stepPlanRef = "registry.example.com/complypacks/opa@sha256:" +
	"abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"

type stepReferenceLog struct {
	Evaluations []struct {
		AssessmentLogs []struct {
			Requirement gemara.EntryMapping  `json:"requirement" yaml:"requirement"`
			Plan        *gemara.EntryMapping `json:"plan" yaml:"plan"`
			Steps       []string             `json:"steps" yaml:"steps"`
		} `json:"assessment-logs" yaml:"assessment-logs"`
	} `json:"evaluations" yaml:"evaluations"`
}

func readStepReferenceLog(t *testing.T, eval *output.Evaluator, format string) stepReferenceLog {
	t.Helper()
	path, err := eval.Write(t.TempDir(), format)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var log stepReferenceLog
	if format == "json" {
		require.NoError(t, json.Unmarshal(data, &log))
	} else {
		require.NoError(t, yaml.Unmarshal(data, &log))
	}
	require.Len(t, log.Evaluations, 1)
	return log
}

func TestEvaluator_Write_StepReferenceMatchIdentity(t *testing.T) {
	tests := []struct {
		name         string
		plan         string
		fallback     map[string]string
		refs         map[string]string
		resolvedPlan string
		want         string
	}{
		{name: "distinct IDs", plan: "plan-1",
			refs:         map[string]string{"plan-1": stepPlanRef},
			resolvedPlan: "plan-1", want: stepPlanRef + "#check"},
		{name: "plan wins over requirement", plan: "plan-1",
			refs:         map[string]string{"plan-1": stepPlanRef, "req-1": "other-source"},
			resolvedPlan: "plan-1", want: stepPlanRef + "#check"},
		{name: "missing plan reference never borrows requirement", plan: "plan-1",
			refs:         map[string]string{"req-1": "other-source"},
			resolvedPlan: "plan-1", want: "check"},
		{name: "empty plan reference never borrows requirement", plan: "plan-1",
			refs:         map[string]string{"plan-1": "", "req-1": "other-source"},
			resolvedPlan: "plan-1", want: "check"},
		{name: "equal IDs", plan: "req-1",
			refs:         map[string]string{"req-1": stepPlanRef},
			resolvedPlan: "req-1", want: stepPlanRef + "#check"},
		{name: "requirement scoped", refs: map[string]string{"req-1": stepPlanRef},
			want: stepPlanRef + "#check"},
		{name: "unique plan fallback", fallback: map[string]string{"req-1": "plan-1"},
			refs:         map[string]string{"plan-1": stepPlanRef},
			resolvedPlan: "plan-1", want: stepPlanRef + "#check"},
		{name: "ambiguous plans have no fallback",
			refs: map[string]string{"plan-1": stepPlanRef, "plan-2": "other-source"},
			want: "check"},
		{name: "no complypack", plan: "plan-1", resolvedPlan: "plan-1", want: "check"},
		{name: "no requirement reference", want: "check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, format := range []string{"json", "yaml"} {
				t.Run(format, func(t *testing.T) {
					eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, tt.fallback, tt.refs, nil)
					eval.AddTarget([]provider.AssessmentLog{{
						PlanID: tt.plan, RequirementID: "req-1",
						Steps: []provider.Step{
							{Name: "check", Result: provider.ResultPassed},
							{Name: "", Result: provider.ResultPassed},
						},
					}})
					log := readStepReferenceLog(t, eval, format)
					require.Len(t, log.Evaluations[0].AssessmentLogs, 1)
					assessment := log.Evaluations[0].AssessmentLogs[0]
					assert.Equal(t, gemara.EntryMapping{ReferenceId: "pol", EntryId: "req-1"},
						assessment.Requirement)
					if tt.resolvedPlan == "" {
						assert.Nil(t, assessment.Plan)
					} else {
						require.NotNil(t, assessment.Plan)
						assert.Equal(t, gemara.EntryMapping{
							ReferenceId: "pol", EntryId: tt.resolvedPlan,
						}, *assessment.Plan)
					}
					assert.Equal(t, []string{tt.want, ""}, assessment.Steps)
				})
			}
		})
	}
}

func TestEvaluator_Write_SharedRequirementStepReferences(t *testing.T) {
	const secondRef = "registry.example.com/complypacks/ampel@sha256:" +
		"1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"
	refs := map[string]string{"plan-a": stepPlanRef, "plan-b": secondRef}
	for _, plans := range [][]string{{"plan-a", "plan-b"}, {"plan-b", "plan-a"}} {
		t.Run(plans[0], func(t *testing.T) {
			for _, format := range []string{"json", "yaml"} {
				t.Run(format, func(t *testing.T) {
					eval := output.NewLegacyEvaluator("pol", "tgt", "", nil, nil, refs, nil)
					for _, plan := range plans {
						eval.AddTarget([]provider.AssessmentLog{{
							PlanID: plan, RequirementID: "shared-requirement",
							Steps: []provider.Step{{Name: "check", Result: provider.ResultPassed}},
						}})
					}
					log := readStepReferenceLog(t, eval, format)
					require.Len(t, log.Evaluations[0].AssessmentLogs, 2)
					for i, assessment := range log.Evaluations[0].AssessmentLogs {
						require.NotNil(t, assessment.Plan)
						assert.Equal(t, plans[i], assessment.Plan.EntryId)
						assert.Equal(t, "shared-requirement", assessment.Requirement.EntryId)
						assert.Equal(t, []string{refs[plans[i]] + "#check"}, assessment.Steps)
					}
				})
			}
		})
	}
}
