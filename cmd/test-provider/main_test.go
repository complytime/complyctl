// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/complytime/complyctl/pkg/provider"
)

func TestScan_UnknownPlanFixtureIsOptIn(t *testing.T) {
	for _, value := range []string{"", "false", "true"} {
		t.Run("variable="+value, func(t *testing.T) {
			evaluator := &testEvaluator{matchIDs: []string{"known-plan", "other-plan"}}
			response, err := evaluator.Scan(t.Context(), &provider.ScanRequest{
				Targets: []provider.Target{{TargetID: "target",
					Variables: map[string]string{unknownPlanVariable: value}}},
			})
			require.NoError(t, err)
			require.Len(t, response.Assessments, 2)
			want := "known-plan"
			if value == "true" {
				want = "e2e-unknown-plan"
			}
			assert.Equal(t, want, response.Assessments[0].PlanID)
			assert.Equal(t, "other-plan", response.Assessments[1].PlanID)
			assert.Equal(t, provider.ResultPassed, response.Assessments[0].Steps[0].Result)
			assert.Empty(t, response.Errors)
		})
	}
}

func TestScan_UnknownPlanFixtureWithoutGeneratedPlans(t *testing.T) {
	response, err := (&testEvaluator{}).Scan(t.Context(), &provider.ScanRequest{
		Targets: []provider.Target{{Variables: map[string]string{unknownPlanVariable: "true"}}},
	})
	require.NoError(t, err)
	assert.Empty(t, response.Assessments)
}
