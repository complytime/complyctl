// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"sync/atomic"

	pluginv2 "github.com/complytime/complyctl/api/plugin"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

var (
	_ Provider = (*Client)(nil)
)

// GenerateRequest carries assessment plan configuration to a provider.
// See R48: three-tier variable model.
type GenerateRequest struct {
	GlobalVariables       map[string]string
	Configuration         []AssessmentConfiguration
	TargetVariables       map[string]string
	ComplypackContentPath string
}

// AssessmentConfiguration carries one Gemara assessment plan selected for
// provider generation. PlanID is the assessment plan id used by providers for
// matching provider content. RequirementID is the Gemara requirement-id used
// later for report output.
type AssessmentConfiguration struct {
	PlanID        string
	RequirementID string
	Parameters    map[string]string
	// EvaluatorID is used for routing to the correct provider. It is not
	// serialized over gRPC — routing is handled by the provider manager.
	EvaluatorID string
}

// MatchID returns the identifier providers should use to match generated
// content. Assessment plan IDs take precedence when present; global evaluator
// configurations can fall back to requirement IDs.
func (c AssessmentConfiguration) MatchID() string {
	if c.PlanID != "" {
		return c.PlanID
	}
	return c.RequirementID
}

// GenerateResponse confirms whether policy preparation succeeded.
type GenerateResponse struct {
	Success      bool
	ErrorMessage string
}

// ScanRequest carries targets to evaluate.
// The scanning provider evaluates all requirements from Generate-time state.
// See R47: specs/001-gemara-native-workflow/research.md
type ScanRequest struct {
	Targets []Target
}

// Target identifies a system or environment to scan, with provider-specific variables.
type Target struct {
	TargetID  string
	Variables map[string]string
}

// ScanResponse carries assessment results from a provider scan.
// Errors holds operational/infrastructure failures (coverage gaps).
// Assessments holds actual evaluation results (compliance posture known).
// MappingReferences holds provider-declared external document references
// that are merged with policy-level references by complyctl.
type ScanResponse struct {
	Assessments       []AssessmentLog
	Errors            []string
	MappingReferences []MappingReference
}

// AssessmentLog holds the evaluation result for one provider assessment.
type AssessmentLog struct {
	// PlanID carries the provider-returned match ID before scan output resolves
	// it to the Gemara requirement-id.
	PlanID string
	// RequirementID carries the final Gemara requirement-id after scan output
	// resolution. Output/reporting code should use this field.
	RequirementID  string
	Steps          []Step
	Message        string
	Confidence     ConfidenceLevel
	Evidence       []Evidence
	Recommendation string
}

// Step is one discrete check within an assessment.
type Step struct {
	Name    string
	Result  Result
	Message string
}

// Evidence records a piece of data collected during assessment.
type Evidence struct {
	ID          string
	Type        string
	Description string
	Payload     []byte
	CollectedAt string
	Source      *EvidenceSource
}

// EvidenceSource identifies where evidence was collected from.
// Maps to proto EvidenceMapping and gemara EvidenceMapping.
// Design decision D2: named EvidenceSource (not EvidenceMapping) to avoid
// import ambiguity with the go-gemara type of the same name.
// Design decision D3: pointer field on Evidence so nil clearly signals
// "no source provided" vs. zero-value struct with all empty strings.
type EvidenceSource struct {
	ReferenceID string
	Coordinate  string
	EntryID     string
	Digest      string
	Remarks     string
}

// MappingReference identifies an external document or artifact that a
// provider's scan results map to. Mirrors proto MappingReference and
// go-gemara MappingReference.
type MappingReference struct {
	ID          string
	Title       string
	Version     string
	Description string
	URL         string
}

// Result is the outcome of a single assessment step.
// Each value has a 1:1 mapping to a proto Result enum value and
// a corresponding Gemara result state used in report generation.
type Result int32

const (
	// ResultUnspecified indicates the step was never executed.
	// Maps to proto RESULT_UNSPECIFIED / Gemara NotRun.
	ResultUnspecified Result = 0

	// ResultPassed indicates the requirement was evaluated and met.
	// Maps to proto RESULT_PASSED / Gemara Passed.
	ResultPassed Result = 1

	// ResultFailed indicates the requirement was evaluated and not met.
	// Maps to proto RESULT_FAILED / Gemara Failed.
	ResultFailed Result = 2

	// ResultSkipped indicates the requirement was evaluated but does
	// not apply to the target. Providers MUST report not-applicable
	// results with this value rather than omitting the assessment.
	// Maps to proto RESULT_SKIPPED / Gemara NotApplicable.
	ResultSkipped Result = 3

	// ResultError indicates the evaluation could not complete due to
	// a tool or configuration error. Compliance posture is unknown.
	// Maps to proto RESULT_ERROR / Gemara Unknown.
	ResultError Result = 4
)

// ConfidenceLevel indicates the evaluator's confidence in an assessment result.
// Mirrors go-gemara ConfidenceLevel enum values (1:1 mapping).
type ConfidenceLevel int32

const (
	ConfidenceLevelNotSet       ConfidenceLevel = 0
	ConfidenceLevelUndetermined ConfidenceLevel = 1
	ConfidenceLevelLow          ConfidenceLevel = 2
	ConfidenceLevelMedium       ConfidenceLevel = 3
	ConfidenceLevelHigh         ConfidenceLevel = 4
)

// DescribeRequest is sent to discover provider identity and requirements.
type DescribeRequest struct{}

// DescribeResponse reports provider identity, health, version, and declared
// variable requirements used by doctor diagnostics (R51).
type DescribeResponse struct {
	Healthy                      bool
	Version                      string
	ErrorMessage                 string
	RequiredGlobalVariables      []string
	RequiredTargetVariables      []string
	OptionalTargetVariableGroups []string
}

// Client provides gRPC communication with a provider subprocess managed by
// hashicorp/go-plugin.
type Client struct {
	executablePath string
	gopluginClient *goplugin.Client
	grpcClient     pluginv2.PluginClient
	cmd            *exec.Cmd
	// uncertain is sticky after operation RPC errors, cancelled Describe calls,
	// or Describe errors without SDK handler-completion evidence. A process
	// exiting 0 does not prove that go-plugin waited for a blocked handler.
	// closeNormal independently rejects abnormal process exits.
	uncertain atomic.Bool
	// servedOperation records that Generate or Scan was invoked on this
	// client. It distinguishes an operation-bearing provider from a
	// discovery-only one so a shutdown error names the actual risk, without
	// weakening the fail-closed predicate in closeNormal.
	servedOperation atomic.Bool
	closeOnce       sync.Once
	closeErr        error
}

// Close shuts down the managed provider. It is safe to call repeatedly.
// Callers needing confirmation of normal shutdown must use Manager.CleanupNormal.
func (c *Client) Close() {
	// Legacy callers have no shutdown-result contract. Coordinated operations
	// consume this same cached result through Manager.CleanupNormal instead.
	_ = c.closeNormal()
}

func (c *Client) closeNormal() error {
	c.closeOnce.Do(func() {
		if c.gopluginClient == nil {
			c.closeErr = fmt.Errorf("provider %s has no managed process", c.executablePath)
			return
		}
		exited := c.gopluginClient.Exited()
		c.gopluginClient.Kill()
		// Kill waits for the process-wait goroutine, but returns no status and
		// may force-kill. Per Testability, inspect our own exec.Cmd only after
		// that join; PID disappearance or returning from Kill is not evidence
		// of normal completion. This does not certify arbitrary descendants.
		//
		// Exited() samples a flag the go-plugin wait goroutine sets only after
		// cmd.Wait() plus logging. A provider that self-exits with status 0
		// inside that stale sample window is indistinguishable from a
		// host-initiated graceful exit, so it is treated as normal shutdown
		// rather than retained. Non-zero exits, forced kills, and uncertain
		// operations are unaffected by this bounded limitation.
		if exited || c.uncertain.Load() || c.cmd == nil ||
			c.cmd.ProcessState == nil || !c.cmd.ProcessState.Success() {
			kind := "operation"
			if !c.servedOperation.Load() {
				kind = "discovery-only"
			}
			c.closeErr = fmt.Errorf(
				"provider %s %s completion or shutdown is uncertain",
				c.executablePath, kind,
			)
		}
	})
	return c.closeErr
}

func (c *Client) Describe(ctx context.Context, req *DescribeRequest) (*DescribeResponse, error) {
	_ = req

	var trailers metadata.MD
	protoResp, err := c.grpcClient.Describe(ctx, &pluginv2.DescribeRequest{}, grpc.Trailer(&trailers))
	if err != nil {
		c.retainDescribeUncertainty(ctx, err, trailers)
		return nil, fmt.Errorf("Describe RPC failed: %w", err)
	}

	return &DescribeResponse{
		Healthy:                      protoResp.GetHealthy(),
		Version:                      protoResp.GetVersion(),
		ErrorMessage:                 protoResp.GetErrorMessage(),
		RequiredGlobalVariables:      protoResp.GetRequiredGlobalVariables(),
		RequiredTargetVariables:      protoResp.GetRequiredTargetVariables(),
		OptionalTargetVariableGroups: protoResp.GetOptionalTargetVariableGroups(),
	}, nil
}

func (c *Client) retainDescribeUncertainty(ctx context.Context, err error, trailers metadata.MD) {
	// Non-cancellation statuses can also come from interrupted transport
	// or an early response while provider code is still running. Require
	// the adapter's exact completion attestation, not merely any trailers.
	completion := trailers.Get(describeCompletionTrailer)
	code := status.Code(err)
	if ctx.Err() != nil || code == codes.Canceled || code == codes.DeadlineExceeded ||
		len(completion) != 1 || completion[0] != describeCompletionVersion {
		c.uncertain.Store(true)
	}
}

func (c *Client) Generate(ctx context.Context, req *GenerateRequest) (*GenerateResponse, error) {
	c.servedOperation.Store(true)
	protoConfigs := make([]*pluginv2.AssessmentConfiguration, 0, len(req.Configuration))
	for _, cfg := range req.Configuration {
		protoConfigs = append(protoConfigs, &pluginv2.AssessmentConfiguration{
			PlanId:        cfg.PlanID,
			RequirementId: cfg.RequirementID,
			Parameters:    cfg.Parameters,
		})
	}

	protoResp, err := c.grpcClient.Generate(ctx, &pluginv2.GenerateRequest{
		GlobalVariables:       req.GlobalVariables,
		Configurations:        protoConfigs,
		TargetVariables:       req.TargetVariables,
		ComplypackContentPath: req.ComplypackContentPath,
	})
	if err != nil {
		c.uncertain.Store(true)
		return nil, fmt.Errorf("Generate RPC failed: %w", err)
	}

	return &GenerateResponse{
		Success:      protoResp.GetSuccess(),
		ErrorMessage: protoResp.GetErrorMessage(),
	}, nil
}

func (c *Client) Scan(ctx context.Context, req *ScanRequest) (*ScanResponse, error) {
	c.servedOperation.Store(true)
	protoTargets := make([]*pluginv2.Target, 0, len(req.Targets))
	for _, t := range req.Targets {
		protoTargets = append(protoTargets, &pluginv2.Target{
			TargetId:  t.TargetID,
			Variables: t.Variables,
		})
	}

	protoResp, err := c.grpcClient.Scan(ctx, &pluginv2.ScanRequest{
		Targets: protoTargets,
	})
	if err != nil {
		c.uncertain.Store(true)
		return nil, fmt.Errorf("Scan RPC failed: %w", err)
	}

	assessments := make([]AssessmentLog, 0, len(protoResp.GetAssessments()))
	for _, pa := range protoResp.GetAssessments() {
		steps := make([]Step, 0, len(pa.GetSteps()))
		for _, ps := range pa.GetSteps() {
			steps = append(steps, Step{
				Name:    ps.GetName(),
				Result:  protoResultToInternal(ps.GetResult()),
				Message: ps.GetMessage(),
			})
		}
		assessments = append(assessments, AssessmentLog{
			PlanID:         pa.GetRequirementId(),
			Steps:          steps,
			Message:        pa.GetMessage(),
			Confidence:     protoConfidenceToInternal(pa.GetConfidence()),
			Evidence:       protoEvidenceToInternal(pa.GetEvidence()),
			Recommendation: pa.GetRecommendation(),
		})
	}

	return &ScanResponse{
		Assessments:       assessments,
		Errors:            protoResp.GetErrors(),
		MappingReferences: protoMappingRefsToInternal(protoResp.GetMappingReferences()),
	}, nil
}

func protoEvidenceToInternal(pe []*pluginv2.Evidence) []Evidence {
	if len(pe) == 0 {
		return nil
	}
	evidence := make([]Evidence, len(pe))
	for i, e := range pe {
		evidence[i] = Evidence{
			ID:          e.GetId(),
			Type:        e.GetType(),
			Description: e.GetDescription(),
			Payload:     e.GetPayload(),
			CollectedAt: e.GetCollectedAt(),
			Source:      protoEvidenceMappingToInternal(e.GetSource()),
		}
	}
	return evidence
}

func protoEvidenceMappingToInternal(
	em *pluginv2.EvidenceMapping,
) *EvidenceSource {
	if em == nil {
		return nil
	}
	return &EvidenceSource{
		ReferenceID: em.GetReferenceId(),
		Coordinate:  em.GetCoordinate(),
		EntryID:     em.GetEntryId(),
		Digest:      em.GetDigest(),
		Remarks:     em.GetRemarks(),
	}
}

func protoMappingRefsToInternal(
	refs []*pluginv2.MappingReference,
) []MappingReference {
	if len(refs) == 0 {
		return nil
	}
	mr := make([]MappingReference, len(refs))
	for i, r := range refs {
		mr[i] = MappingReference{
			ID:          r.GetId(),
			Title:       r.GetTitle(),
			Version:     r.GetVersion(),
			Description: r.GetDescription(),
			URL:         r.GetUrl(),
		}
	}
	return mr
}

func protoResultToInternal(r pluginv2.Result) Result {
	switch r {
	case pluginv2.Result_RESULT_PASSED:
		return ResultPassed
	case pluginv2.Result_RESULT_FAILED:
		return ResultFailed
	case pluginv2.Result_RESULT_SKIPPED:
		return ResultSkipped
	case pluginv2.Result_RESULT_ERROR:
		return ResultError
	default:
		return ResultUnspecified
	}
}

func protoConfidenceToInternal(c pluginv2.ConfidenceLevel) ConfidenceLevel {
	switch c {
	case pluginv2.ConfidenceLevel_CONFIDENCE_LEVEL_UNDETERMINED:
		return ConfidenceLevelUndetermined
	case pluginv2.ConfidenceLevel_CONFIDENCE_LEVEL_LOW:
		return ConfidenceLevelLow
	case pluginv2.ConfidenceLevel_CONFIDENCE_LEVEL_MEDIUM:
		return ConfidenceLevelMedium
	case pluginv2.ConfidenceLevel_CONFIDENCE_LEVEL_HIGH:
		return ConfidenceLevelHigh
	default:
		return ConfidenceLevelNotSet
	}
}
