// SPDX-License-Identifier: Apache-2.0

// test-provider is a standalone gRPC provider for E2E testing.
// It implements the provider.Provider interface with predefined responses
// and registers via provider.Serve().
//
// Build:
//
//	go build -o complyctl-provider-test ./cmd/test-provider
//
// The resulting binary follows the complyctl-provider-* naming convention
// so the provider discovery system finds it automatically when placed in
// the providers directory (~/.local/share/complytime/providers/ or a test-specific path).
//
// This binary is NOT referenced by any production code.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/hashicorp/go-hclog"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/pkg/provider"
)

// Compile-time checks
var (
	_ provider.Provider = (*testEvaluator)(nil)
)

// testEvaluator returns predefined responses for all RPCs.
type testEvaluator struct {
	matchIDs      []string
	describeCalls atomic.Int64
}

// Opt-in fixture names are confined to the standalone test provider.
const (
	unknownPlanVariable = "e2e_unknown_plan"
	unknownPlanID       = "e2e-unknown-plan"
)

func (t *testEvaluator) Describe(_ context.Context, _ *provider.DescribeRequest) (*provider.DescribeResponse, error) {
	if t.describeCalls.Add(1) > 1 {
		switch os.Getenv("COMPLYCTL_TEST_DESCRIBE_MODE") {
		case "error":
			return nil, fmt.Errorf("test Describe failure")
		case "unhealthy":
			return &provider.DescribeResponse{Version: "test-v0.1.0"}, nil
		}
	}
	return &provider.DescribeResponse{
		Healthy:                 true,
		Version:                 "test-v0.1.0",
		RequiredGlobalVariables: []string{"workspace"},
	}, nil
}

func (t *testEvaluator) Generate(_ context.Context, req *provider.GenerateRequest) (*provider.GenerateResponse, error) {
	if os.Getenv("COMPLYCTL_TEST_GENERATE_MARKER") == "1" {
		root, err := os.OpenRoot(req.GlobalVariables[complytime.WorkspaceVarKey])
		if err != nil {
			return nil, fmt.Errorf("open test workspace: %w", err)
		}
		defer root.Close()
		if err := root.WriteFile("generated-by-test-provider", []byte("generated"), 0o600); err != nil {
			return nil, fmt.Errorf("write generation marker: %w", err)
		}
	}
	t.matchIDs = make([]string, 0, len(req.Configuration))
	for _, cfg := range req.Configuration {
		t.matchIDs = append(t.matchIDs, cfg.MatchID())
	}
	if err := traceScope("generate", t.matchIDs); err != nil {
		return nil, err
	}

	// Log complypack content path receipt for E2E test observability.
	logComplypackPath(req.ComplypackContentPath)

	return &provider.GenerateResponse{Success: true}, nil
}

func traceScope(method string, ids []string) (err error) {
	dir := os.Getenv("COMPLYCTL_TEST_SCOPE_TRACE")
	if dir == "" {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open test scope trace directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	file, err := root.OpenFile("provider-scope.jsonl", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open test scope trace: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	event := struct {
		Method string   `json:"method"`
		IDs    []string `json:"ids"`
	}{Method: method, IDs: ids}
	if err := json.NewEncoder(file).Encode(event); err != nil {
		return fmt.Errorf("write test scope trace: %w", err)
	}
	return nil
}

// logComplypackPath logs the complypack content path when non-empty.
// Extracted to keep Generate's cyclomatic complexity low.
func logComplypackPath(path string) {
	if path != "" {
		hclog.Default().Info("complypack content path received",
			"complypack_content_path", path)
	}
}

func (t *testEvaluator) Scan(_ context.Context, req *provider.ScanRequest) (*provider.ScanResponse, error) {
	assessments := make([]provider.AssessmentLog, 0, len(t.matchIDs))
	for _, matchID := range t.matchIDs {
		assessments = append(assessments, provider.AssessmentLog{
			PlanID: matchID,
			Steps: []provider.Step{
				{
					Name:    "test-check",
					Result:  provider.ResultPassed,
					Message: "predefined pass from test-provider",
				},
			},
			Message:    "all checks passed",
			Confidence: provider.ConfidenceLevelHigh,
			Evidence: []provider.Evidence{
				{
					ID:          "ev-" + matchID,
					Type:        "log",
					Description: "test evidence for " + matchID,
					Payload:     []byte("sample payload"),
					CollectedAt: time.Now().Format(time.RFC3339),
					Source: &provider.EvidenceSource{
						ReferenceID: "test-policy",
						Coordinate:  "/checks/" + matchID,
						Digest:      "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
					},
				},
			},
			Recommendation: "No action needed",
		})
	}
	// Let binary tests verify that one target's invalid definition binding
	// does not suppress another target's valid report.
	if len(req.Targets) == 1 && req.Targets[0].Variables[unknownPlanVariable] == "true" &&
		len(assessments) > 0 {
		assessments[0].PlanID = unknownPlanID
	}
	if err := traceScope("scan", t.matchIDs); err != nil {
		return nil, err
	}
	return &provider.ScanResponse{
		Assessments: assessments,
		MappingReferences: []provider.MappingReference{
			{
				ID:    "test-source",
				Title: "Test Data Source",
			},
		},
	}, nil
}

func main() {
	provider.Serve(&testEvaluator{})
}
