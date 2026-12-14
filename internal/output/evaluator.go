// SPDX-License-Identifier: Apache-2.0

package output

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/gemaraproj/go-gemara"
	"github.com/goccy/go-yaml"

	"github.com/complytime/complyctl/internal/complytime"
	"github.com/complytime/complyctl/internal/policy"
	"github.com/complytime/complyctl/pkg/provider"
)

// Evaluator accumulates provider assessments for a single target and produces
// a gemara.EvaluationLog grouped by control.
type Evaluator struct {
	definitions        *policy.DefinitionContext
	legacyReferences   bool
	assemblyErr        error
	addedReferences    map[string]gemara.MappingReference
	boundDocuments     map[string]policy.DefinitionDocument
	providerReferences []provider.MappingReference
	policyID           string
	targetID           string
	targetName         string
	reqToControl       map[string]string
	reqToPlan          map[string]string
	reqToComplypackRef map[string]string
	mappingReferences  []gemara.MappingReference
	controlEvals       map[string]*gemara.ControlEvaluation
	controlOrder       []string
	excludedControls   map[string]bool
	// controlStepNames tracks step name strings parallel to each control's
	// AssessmentLogs slice. Keyed by control ID, each value is a slice of
	// step name slices (one per assessment log under that control).
	controlStepNames map[string][][]string
}

// defaultMap returns m if non-nil, otherwise a new empty map.
func defaultMap(m map[string]string) map[string]string {
	if m == nil {
		return make(map[string]string)
	}
	return m
}

// NewEvaluator creates an Evaluator scoped to a single target. Nonempty results
// require a successful BindDefinitions call before AddTarget. Empty evaluation
// logs need no definition bindings.
//
// Parameters:
//   - targetName: raw configured display name for the target, written to the
//     EvaluationLog target block after resolution. When empty or
//     whitespace-only it falls back to targetID verbatim.
//   - reqToControl: maps requirement IDs to control IDs; pass nil when the
//     catalog is unavailable.
//   - reqToPlan: maps requirement IDs to assessment plan IDs for populating
//     the Plan field; pass nil when unavailable.
//   - reqToComplypackRef: maps match IDs (resolved plan ID, otherwise
//     requirement ID) to OCI references (repository@digest) for step
//     identity; pass nil when no complypacks are configured.
//   - mappingReferences: policy-level mapping references propagated into
//     the EvaluationLog metadata so downstream consumers (OSCAL BackMatter,
//     evidence source cross-references) can resolve reference IDs found in
//     evidence source entries; pass nil when the policy has none.
func NewEvaluator(policyID, targetID, targetName string, reqToControl, reqToPlan, reqToComplypackRef map[string]string, mappingReferences []gemara.MappingReference) *Evaluator {
	return &Evaluator{
		policyID:           policyID,
		targetID:           targetID,
		targetName:         targetName,
		reqToControl:       defaultMap(reqToControl),
		reqToPlan:          defaultMap(reqToPlan),
		reqToComplypackRef: defaultMap(reqToComplypackRef),
		mappingReferences:  mappingReferences,
		controlEvals:       make(map[string]*gemara.ControlEvaluation),
		excludedControls:   make(map[string]bool),
		controlStepNames:   make(map[string][][]string),
	}
}

// NewLegacyEvaluator constructs historical selector-qualified logs for replay
// and compatibility fixtures. New scan paths MUST use NewEvaluator and bind
// resolved definitions instead; this constructor deliberately retains old joins.
func NewLegacyEvaluator(policyID, targetID, targetName string,
	reqToControl, reqToPlan, reqToComplypackRef map[string]string,
	mappingReferences []gemara.MappingReference,
) *Evaluator {
	evaluator := NewEvaluator(policyID, targetID, targetName,
		reqToControl, reqToPlan, reqToComplypackRef, mappingReferences)
	evaluator.legacyReferences = true
	return evaluator
}

// Err returns the first result-assembly failure. A failed evaluator MUST NOT
// be passed to formatters; Write refuses it before performing any filesystem I/O.
func (e *Evaluator) Err() error {
	return e.assemblyErr
}

// TargetID returns the target identifier for this evaluator.
func (e *Evaluator) TargetID() string {
	return e.targetID
}

// TargetName returns the effective display name for this evaluator's target.
// It resolves the raw configured name once: the trimmed name when non-empty,
// otherwise the target ID verbatim (preserving padded IDs).
func (e *Evaluator) TargetName() string {
	return complytime.EffectiveTargetName(e.targetID, e.targetName)
}

// AddTarget converts provider assessment results for one target into
// gemara ControlEvaluations, grouping assessments by control. It validates
// ownership before mutation and records failures in Err. After a failure,
// subsequent calls leave all accumulated state unchanged.
func (e *Evaluator) AddTarget(assessments []provider.AssessmentLog) {
	if e.assemblyErr != nil {
		return
	}
	if err := e.validateBoundAssessments(assessments); err != nil {
		e.assemblyErr = err
		return
	}
	e.addValidatedTarget(assessments)
}

func (e *Evaluator) addValidatedTarget(assessments []provider.AssessmentLog) {
	for i := range assessments {
		a := &assessments[i]
		control := e.controlMapping(a.RequirementID)
		controlID := control.EntryId

		gemaraAssessment, stepNames := e.providerToGemaraAssessment(a)

		ce, exists := e.controlEvals[controlID]
		if !exists {
			ce = &gemara.ControlEvaluation{
				Name: controlID, Result: gemara.NotRun, Control: control,
			}
			e.controlEvals[controlID] = ce
			e.controlOrder = append(e.controlOrder, controlID)
		}

		ce.AssessmentLogs = append(ce.AssessmentLogs, gemaraAssessment)
		e.controlStepNames[controlID] = append(e.controlStepNames[controlID], stepNames)
		aggregateResult := gemara.UpdateAggregateResult(ce.Result, gemaraAssessment.Result)
		if aggregateResult != ce.Result {
			ce.Result = aggregateResult
			ce.Message = gemaraAssessment.Message
		} else if ce.Message == "" && gemaraAssessment.Result == aggregateResult {
			ce.Message = gemaraAssessment.Message
		}
	}
}

// GemaraLog returns the assembled gemara.EvaluationLog with fully populated
// metadata, aggregated result, and target resource. Callers MUST check Err
// before using the result, especially when calling secondary formatters directly.
func (e *Evaluator) GemaraLog() *gemara.EvaluationLog {
	evals := make([]*gemara.ControlEvaluation, 0, len(e.controlEvals))
	for _, id := range e.controlOrder {
		evals = append(evals, e.controlEvals[id])
	}

	result := gemara.NotRun
	for _, ce := range evals {
		result = gemara.UpdateAggregateResult(result, ce.Result)
	}

	// A scan that completed with zero evaluations means all controls
	// were not applicable — distinguish from "scan never ran."
	if len(evals) == 0 {
		result = gemara.NotApplicable
	}

	return &gemara.EvaluationLog{
		Evaluations: evals,
		Result:      result,
		Metadata: gemara.Metadata{
			Id:                e.policyID,
			Type:              gemara.EvaluationLogArtifact,
			GemaraVersion:     gemara.SchemaVersion,
			Description:       "Compliance scan evaluation log",
			MappingReferences: e.mappingReferences,
			Author: gemara.Actor{
				Id:   "complytime",
				Name: "complytime",
				Type: gemara.Software,
				Uri:  "https://github.com/complytime/complyctl",
			},
		},
		Target: gemara.Resource{
			Id:   e.targetID,
			Name: e.TargetName(),
			Type: gemara.Software,
		},
	}
}

// Write serializes the evaluation log to outDir and returns the path.
// The logFormat parameter selects the serialization format: "json" produces
// JSON with 2-space indentation; any other value (including "yaml") produces
// YAML. It uses a shadow struct to replace gemara.AssessmentStep function
// closures with human-readable step identity strings.
func (e *Evaluator) Write(outDir, logFormat string) (string, error) {
	if err := e.Err(); err != nil {
		return "", err
	}
	evalLog := e.GemaraLog()
	serializable := e.toSerializable(evalLog)

	var data []byte
	var ext string
	var err error

	if logFormat == complytime.EvalLogFormatJSON {
		ext = complytime.EvalLogFormatJSON
		data, err = json.MarshalIndent(serializable, "", "  ")
	} else {
		ext = complytime.EvalLogFormatYAML
		data, err = yaml.Marshal(serializable)
	}
	if err != nil {
		return "", fmt.Errorf("failed to marshal evaluation log: %w", err)
	}

	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create output directory: %w", err)
	}

	filename := BuildReportFilename("evaluation-log", e.policyID, e.targetID, ext)
	path := filepath.Join(outDir, filename)
	if err := writeReportFile(path, data); err != nil {
		return "", fmt.Errorf("failed to write evaluation log: %w", err)
	}

	return path, nil
}

func (e *Evaluator) resolveControl(requirementID string) string {
	if ctrlID, ok := e.reqToControl[requirementID]; ok {
		return ctrlID
	}
	return requirementID
}

func (e *Evaluator) providerToGemaraAssessment(a *provider.AssessmentLog) (*gemara.AssessmentLog, []string) {
	result := aggregateResultFromSteps(a.Steps)

	msg := a.Message
	if result != gemara.Passed {
		if stepMsg := matchingStepMessage(a.Steps, result); stepMsg != "" {
			msg = stepMsg
		}
	}

	desc := msg
	if desc == "" && len(a.Steps) > 0 {
		desc = a.Steps[0].Name
	}
	if desc == "" {
		desc = a.RequirementID
	}

	gemaraLog := &gemara.AssessmentLog{
		Requirement:     e.requirementMapping(a.RequirementID),
		Description:     desc,
		Result:          result,
		Message:         msg,
		Applicability:   []string{"default"},
		Steps:           providerStepsToGemara(a.Steps, a.Confidence),
		Start:           gemara.Datetime(time.Now().Format(time.RFC3339)),
		StepsExecuted:   int64(len(a.Steps)),
		ConfidenceLevel: providerConfidenceToGemara(a.Confidence),
		Recommendation:  a.Recommendation,
	}

	if len(a.Evidence) > 0 {
		gemaraEvidence := make([]gemara.Evidence, len(a.Evidence))
		for i, ev := range a.Evidence {
			gemaraEvidence[i] = gemara.Evidence{
				Id:          ev.ID,
				Type:        gemara.EvidenceType(ev.Type),
				Description: ev.Description,
				Payload:     payloadToString(ev.Payload),
				CollectedAt: gemara.Datetime(ev.CollectedAt),
			}
			// Map provider EvidenceSource to gemara EvidenceMapping when present.
			// When Source is nil, leave the gemara field at zero value so
			// goccy/go-yaml omits it via omitempty (design decision D3).
			if ev.Source != nil {
				gemaraEvidence[i].Source = gemara.EvidenceMapping{
					ReferenceId: ev.Source.ReferenceID,
					Coordinate:  ev.Source.Coordinate,
					EntryId:     ev.Source.EntryID,
					Digest:      ev.Source.Digest,
					Remarks:     ev.Source.Remarks,
				}
			}
		}
		gemaraLog.Evidence = gemaraEvidence
	}

	// Preserve provider identity; legacy requirement-only results use a unique fallback.
	planID := a.PlanID
	if planID == "" {
		planID = e.reqToPlan[a.RequirementID]
	}
	if planID != "" {
		plan := e.planMapping(planID)
		gemaraLog.Plan = &plan
	}

	// Collect step names so the shadow struct serialization can produce
	// human-readable step identity strings instead of function pointer names.
	names := make([]string, len(a.Steps))
	for i, s := range a.Steps {
		names[i] = s.Name
	}

	return gemaraLog, names
}

// providerStepToGemara wraps a provider.Step into a gemara.AssessmentStep closure.
// The closure ignores its payload argument and returns the step's pre-computed
// result, message, and the assessment-level confidence.
func providerStepToGemara(step provider.Step, confidence provider.ConfidenceLevel) gemara.AssessmentStep {
	result := providerResultToGemara(step.Result)
	conf := providerConfidenceToGemara(confidence)
	return func(_ interface{}) (gemara.Result, string, gemara.ConfidenceLevel) {
		return result, step.Message, conf
	}
}

// providerStepsToGemara converts a slice of provider steps into gemara AssessmentStep closures.
// Returns nil when the input slice is empty.
func providerStepsToGemara(steps []provider.Step, confidence provider.ConfidenceLevel) []gemara.AssessmentStep {
	if len(steps) == 0 {
		return nil
	}
	gemaraSteps := make([]gemara.AssessmentStep, len(steps))
	for i, s := range steps {
		gemaraSteps[i] = providerStepToGemara(s, confidence)
	}
	return gemaraSteps
}

func providerConfidenceToGemara(c provider.ConfidenceLevel) gemara.ConfidenceLevel {
	switch c {
	case provider.ConfidenceLevelHigh:
		return gemara.High
	case provider.ConfidenceLevelMedium:
		return gemara.Medium
	case provider.ConfidenceLevelLow:
		return gemara.Low
	case provider.ConfidenceLevelUndetermined:
		return gemara.Undetermined
	default:
		// Unknown provider values map to Undetermined as the most conservative confidence level.
		return gemara.Undetermined
	}
}

func payloadToString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) {
		return string(b)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// Shadow struct types mirror gemara types but replace Steps []AssessmentStep
// (function type) with Steps []string (identity strings) for YAML serialization.

type serializableEvaluationLog struct {
	Metadata    gemara.Metadata                  `json:"metadata" yaml:"metadata"`
	Result      gemara.Result                    `json:"result" yaml:"result"`
	Evaluations []*serializableControlEvaluation `json:"evaluations" yaml:"evaluations"`
	Target      gemara.Resource                  `json:"target" yaml:"target"`
}

type serializableControlEvaluation struct {
	Name           string                       `json:"name" yaml:"name"`
	Result         gemara.Result                `json:"result" yaml:"result"`
	Message        string                       `json:"message" yaml:"message"`
	Control        gemara.EntryMapping          `json:"control" yaml:"control"`
	AssessmentLogs []*serializableAssessmentLog `json:"assessment-logs" yaml:"assessment-logs"`
}

type serializableAssessmentLog struct {
	Requirement     gemara.EntryMapping    `json:"requirement" yaml:"requirement"`
	Plan            *gemara.EntryMapping   `json:"plan,omitempty" yaml:"plan,omitempty"`
	Description     string                 `json:"description" yaml:"description"`
	Result          gemara.Result          `json:"result" yaml:"result"`
	Message         string                 `json:"message" yaml:"message"`
	Applicability   []string               `json:"applicability" yaml:"applicability"`
	Steps           []string               `json:"steps" yaml:"steps"`
	StepsExecuted   int64                  `json:"steps-executed,omitempty" yaml:"steps-executed,omitempty"`
	Start           gemara.Datetime        `json:"start,omitempty" yaml:"start,omitempty"`
	End             gemara.Datetime        `json:"end,omitempty" yaml:"end,omitempty"`
	Recommendation  string                 `json:"recommendation,omitempty" yaml:"recommendation,omitempty"`
	ConfidenceLevel gemara.ConfidenceLevel `json:"confidence-level,omitempty" yaml:"confidence-level,omitempty"`
	Evidence        []gemara.Evidence      `json:"evidence,omitempty" yaml:"evidence,omitempty"`
}

// formatStepIdentity produces a step identity string. When complypackRef is
// non-empty, the format is "{complypackRef}#{stepName}". Otherwise, the bare
// stepName is returned.
func formatStepIdentity(complypackRef, stepName string) string {
	if complypackRef != "" && stepName != "" {
		return complypackRef + "#" + stepName
	}
	return stepName
}

// assessmentMatchID selects the resolved identity for exact source lookup.
// A resolved plan never borrows a requirement's source.
func assessmentMatchID(assessment *gemara.AssessmentLog) string {
	if assessment.Plan != nil && assessment.Plan.EntryId != "" {
		return assessment.Plan.EntryId
	}
	return assessment.Requirement.EntryId
}

// toSerializable converts a gemara.EvaluationLog into the shadow struct,
// replacing AssessmentStep closures with formatted step identity strings.
func (e *Evaluator) toSerializable(log *gemara.EvaluationLog) *serializableEvaluationLog {
	sEvals := make([]*serializableControlEvaluation, len(log.Evaluations))
	for i, ce := range log.Evaluations {
		controlID := ce.Control.EntryId
		controlNames := e.controlStepNames[controlID]
		sLogs := make([]*serializableAssessmentLog, len(ce.AssessmentLogs))
		for j, al := range ce.AssessmentLogs {
			complypackRef := e.reqToComplypackRef[assessmentMatchID(al)]
			if e.excludedControls[controlID] {
				complypackRef = ""
			}
			var names []string
			if j < len(controlNames) {
				names = controlNames[j]
			}
			steps := make([]string, len(names))
			for k, name := range names {
				steps[k] = formatStepIdentity(complypackRef, name)
			}
			sLogs[j] = &serializableAssessmentLog{
				Requirement:     al.Requirement,
				Plan:            al.Plan,
				Description:     al.Description,
				Result:          al.Result,
				Message:         al.Message,
				Applicability:   al.Applicability,
				Steps:           steps,
				StepsExecuted:   al.StepsExecuted,
				Start:           al.Start,
				End:             al.End,
				Recommendation:  al.Recommendation,
				ConfidenceLevel: al.ConfidenceLevel,
				Evidence:        al.Evidence,
			}
		}
		sEvals[i] = &serializableControlEvaluation{
			Name:           ce.Name,
			Result:         ce.Result,
			Message:        ce.Message,
			Control:        ce.Control,
			AssessmentLogs: sLogs,
		}
	}
	return &serializableEvaluationLog{
		Metadata:    log.Metadata,
		Result:      log.Result,
		Evaluations: sEvals,
		Target:      log.Target,
	}
}
