// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

// Outcome codes and statuses are service-owned; renderers never classify prose.
const (
	// SchemaVersion identifies the cleanup envelope contract.
	SchemaVersion = 1
	// ModePreview identifies a read-only invocation.
	ModePreview = "preview"
	// ModeExecution identifies an invocation authorized to remove eligible groups.
	ModeExecution = "execution"
	// OutcomeWouldDelete identifies a complete member or group eligible in preview.
	OutcomeWouldDelete OutcomeStatus = "would_delete"
	// OutcomeDeleted identifies a fully removed member or group.
	OutcomeDeleted OutcomeStatus = "deleted"
	// OutcomeKept identifies a wholly retained member or group.
	OutcomeKept OutcomeStatus = "kept"
	// OutcomeBlocked identifies retention due to a failed preflight check.
	OutcomeBlocked OutcomeStatus = "blocked"
	// OutcomePartial identifies actual loss short of complete removal.
	OutcomePartial OutcomeStatus = "partial"
	// OutcomeFailed identifies an unsuccessful operation without partial loss.
	OutcomeFailed OutcomeStatus = "failed"
	// OutcomeExcluded identifies an inventoried entry outside deletion authority.
	OutcomeExcluded OutcomeStatus = "excluded"
	// CodeAgeNewer identifies collection after the cutoff but not in the future.
	CodeAgeNewer ReasonCode = "age_newer"
	// CodeAgeCutoff identifies collection exactly at the exclusive cutoff.
	CodeAgeCutoff ReasonCode = "age_at_cutoff"
	// CodeAgeFuture identifies collection after the captured invocation time.
	CodeAgeFuture ReasonCode = "age_future"
	// CodeAgeInvalid identifies an unavailable or invalid collection timestamp.
	CodeAgeInvalid ReasonCode = "age_invalid"
	// CodeSafety identifies failed confinement or identity checks.
	CodeSafety ReasonCode = "safety_failure"
	// CodeAccess identifies insufficient filesystem permissions.
	CodeAccess ReasonCode = "access_failure"
	// CodeDiscovery identifies an incomplete or unresolved managed inventory.
	CodeDiscovery ReasonCode = "discovery_failure"
	// CodeCoordination identifies unavailable workspace protection or unresolved activity.
	CodeCoordination ReasonCode = "coordination_failure"
	// CodeRemoval identifies an unexpected execution failure.
	CodeRemoval ReasonCode = "removal_failure"
	// CodeExcluded identifies entries outside managed scope.
	CodeExcluded ReasonCode = "outside_managed_scope"
	// CodeValidation identifies invalid invocation input.
	CodeValidation ReasonCode = "validation_failure"
	// CodeWorkspace identifies failed workspace resolution.
	CodeWorkspace ReasonCode = "workspace_failure"
	// CodeCombined identifies multiple independently described failures.
	CodeCombined ReasonCode = "combined_failure"
)

// OutcomeStatus describes an observed group, member, or exclusion state.
type OutcomeStatus string

// ReasonCode identifies a service decision independently of its human message.
type ReasonCode string

// Reason identifies a stable decision and its affected workspace-relative paths.
type Reason struct {
	Code    ReasonCode `json:"code"`
	Message string     `json:"message"`
	Paths   []string   `json:"paths"`
}

// OutcomeError preserves machine-readable failures and actionable recovery.
// Causes are structured children, not strings requiring classification by a client.
type OutcomeError struct {
	Code          ReasonCode      `json:"code"`
	Message       string          `json:"message"`
	Paths         []string        `json:"paths"`
	RecoverySteps []string        `json:"recovery_steps"`
	Causes        []*OutcomeError `json:"causes"`
}

// OutcomeMember describes one indivisible member, even after partial execution.
type OutcomeMember struct {
	Path         string        `json:"path"`
	Kind         MemberKind    `json:"kind"`
	Status       OutcomeStatus `json:"status"`
	Reasons      []Reason      `json:"reasons"`
	RemovedPaths []string      `json:"removed_paths"`
	Error        *OutcomeError `json:"error"`
}

// OutcomeGroup retains membership and exact unlink order independently of display order.
type OutcomeGroup struct {
	ID           string          `json:"id"`
	Status       OutcomeStatus   `json:"status"`
	Reasons      []Reason        `json:"reasons"`
	Members      []OutcomeMember `json:"members"`
	RemovedPaths []string        `json:"removed_paths"`
	Error        *OutcomeError   `json:"error"`
}

// OutcomeExclusion is an inventoried entry outside deletion authority.
type OutcomeExclusion struct {
	Path    string        `json:"path"`
	Status  OutcomeStatus `json:"status"`
	Reasons []Reason      `json:"reasons"`
}

// MemberTotals counts unique whole-member outcomes. Failed may overlap partial.
// Pointers permit unknown counts in future partially enumerated inventories.
type MemberTotals struct {
	Deleted     *int `json:"deleted"`
	Kept        *int `json:"kept"`
	WouldDelete *int `json:"would_delete"`
	Partial     *int `json:"partial"`
	Failed      *int `json:"failed"`
}

// OutcomeTotals distinguishes report files from evaluation units and contained files.
type OutcomeTotals struct {
	Reports     MemberTotals `json:"reports"`
	Evaluations MemberTotals `json:"evaluations"`
}

// Outcome is the version 1 output contract. Nil inventory and totals mean unknown;
// non-nil empty slices mean known-empty. RemovedPaths is always known.
type Outcome struct {
	SchemaVersion int                `json:"schema_version"`
	Mode          *string            `json:"mode"`
	Workspace     *string            `json:"workspace"`
	CapturedTime  *time.Time         `json:"captured_time"`
	Cutoff        *time.Time         `json:"cutoff"`
	Totals        *OutcomeTotals     `json:"totals"`
	Groups        []OutcomeGroup     `json:"groups"`
	Exclusions    []OutcomeExclusion `json:"exclusions"`
	RemovedPaths  []string           `json:"removed_paths"`
	Error         *OutcomeError      `json:"error"`
	PathBytes     map[string]string  `json:"path_bytes"`
}

// NewOutcome represents a request before inventory without reading workspace state.
func NewOutcome(mode *string) Outcome {
	return Outcome{SchemaVersion: SchemaVersion, Mode: mode, RemovedPaths: []string{},
		PathBytes: map[string]string{}}
}

// DescribeError classifies typed errors at a known operation boundary, preserving
// joined causes without parsing their messages. It performs no filesystem I/O.
func DescribeError(err error, code ReasonCode, paths ...string) *OutcomeError {
	if err == nil {
		return nil
	}
	detail := &OutcomeError{Code: code, Message: err.Error(), Paths: nonnil(paths),
		RecoverySteps: []string{}, Causes: []*OutcomeError{}}
	if observed, ok := err.(*observationError); ok {
		detail.Code = observed.code
	}
	if errors.Is(err, ErrPreflightBlocked) && detail.Code == CodeRemoval {
		detail.Code = CodeSafety
	}
	var failure *failureContext
	if errors.As(err, &failure) {
		detail.Code = failure.code
		detail.Paths = nonnil(failure.paths)
	}
	var pathError *os.PathError
	if errors.As(err, &pathError) && len(detail.Paths) == 0 {
		detail.Paths = []string{pathError.Path}
	}
	var activity *workspacecoord.ActivityError
	if errors.As(err, &activity) {
		detail.Code = CodeCoordination
		detail.Paths = nonnil(activity.Paths)
		detail.RecoverySteps = []string{
			"Pause scheduled jobs and prevent new scans. Stop all writers, including hosts, providers, and child tools.",
			"If shutdown is uncertain, restart the complete writer machine/VM or stop the complete isolated container environment; restarting a terminal is insufficient. Prevent automatic restarts and stop external writers too.",
			"Only after all writers stop, remove only the exact reported activity records. Inspect and repair unsafe directories; do not recursively remove them. PIDs are diagnostic hints, not authority to kill processes.",
			"Rerun preview before explicit cleanup. Record removal cannot bypass a live lock. See docs/EVIDENCE.md#interrupted-scan-recovery.",
		}
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			detail.Causes = append(detail.Causes, DescribeError(cause, code))
		}
	} else if wrapped, ok := err.(interface{ Unwrap() error }); ok && wrapped.Unwrap() != nil {
		detail.Causes = append(detail.Causes, DescribeError(wrapped.Unwrap(), code))
	}
	return detail
}

func nonnil[T any](values []T) []T { return append([]T{}, values...) }

func blockerCode(blocker GroupBlocker) ReasonCode {
	if blocker.Code != "" {
		return blocker.Code
	}
	if blocker.AgeExclusion {
		return CodeAgeInvalid
	}
	return CodeSafety
}

func blockerReasons(blockers []GroupBlocker) []Reason {
	reasons := []Reason{}
	for _, blocker := range blockers {
		reasons = append(reasons, Reason{Code: blockerCode(blocker), Message: blocker.Reason,
			Paths: []string{blocker.Path}})
	}
	return reasons
}

func preflightCode(err error) ReasonCode {
	if errors.Is(err, os.ErrPermission) {
		return CodeAccess
	}
	return CodeSafety
}

func outcomeExclusions(exclusions []DiscoveryExclusion) []OutcomeExclusion {
	result := []OutcomeExclusion{}
	for _, exclusion := range exclusions {
		result = append(result, OutcomeExclusion{Path: exclusion.Path, Status: OutcomeExcluded,
			Reasons: []Reason{{Code: CodeExcluded, Message: exclusion.Reason,
				Paths: []string{exclusion.Path}}}})
	}
	return result
}

func plannedOutcome(group PlannedGroup) OutcomeGroup {
	result := OutcomeGroup{Status: OutcomeWouldDelete, Reasons: blockerReasons(group.Blockers),
		Members: []OutcomeMember{}, RemovedPaths: []string{}}
	if len(group.Blockers) > 0 {
		result.Status = OutcomeKept
	}
	for _, blocker := range group.Blockers {
		if !blocker.AgeExclusion {
			result.Status = OutcomeBlocked
			result.Error = appendOutcomeError(result.Error,
				DescribeError(ErrPreflightBlocked, blockerCode(blocker), blocker.Path))
		}
	}
	byMember := indexBlockers(group.Blockers)
	for _, member := range group.Members {
		blockers := byMember[member.Path]
		result.Members = append(result.Members, OutcomeMember{Path: member.Path, Kind: member.Kind,
			Status: result.Status, Reasons: blockerReasons(blockers), RemovedPaths: []string{},
			Error: memberBlockerError(member.Path, blockers)})
	}
	if len(result.Members) > 0 {
		result.ID = result.Members[0].Path
	}
	return result
}

// PreviewOutcome exposes the complete read-only result, or observed failure context.
func PreviewOutcome(result *PreviewResult, err error) Outcome {
	mode := ModePreview
	outcome := observedOutcome(err, &mode)
	if result == nil {
		return FinalizeOutcome(outcome)
	}
	setOutcomeContext(&outcome, result.Workspace, result.Age)
	outcome.Groups = []OutcomeGroup{}
	for _, group := range result.Groups {
		outcome.Groups = append(outcome.Groups, plannedOutcome(group))
	}
	outcome.Exclusions = outcomeExclusions(result.Exclusions)
	outcome.Totals = outcomeTotals(outcome.Groups)
	return FinalizeOutcome(outcome)
}

// ExecutionOutcome exposes exact observed progress, not attempted or planned unlinks.
func ExecutionOutcome(result *Result, err error) Outcome {
	mode := ModeExecution
	outcome := observedOutcome(err, &mode)
	if result == nil {
		return FinalizeOutcome(outcome)
	}
	setOutcomeContext(&outcome, result.Workspace, result.Age)
	outcome.Groups = []OutcomeGroup{}
	for _, group := range result.Groups {
		item := executionOutcomeGroup(group)
		outcome.Groups = append(outcome.Groups, item)
		outcome.RemovedPaths = append(outcome.RemovedPaths, item.RemovedPaths...)
	}
	outcome.Exclusions = outcomeExclusions(result.Exclusions)
	outcome.Totals = outcomeTotals(outcome.Groups)
	return FinalizeOutcome(outcome)
}

func executionOutcomeGroup(group GroupExecution) OutcomeGroup {
	result := OutcomeGroup{Status: OutcomeKept, Reasons: blockerReasons(group.Blockers),
		Members: []OutcomeMember{}, RemovedPaths: nonnil(group.RemovedPaths)}
	if len(group.Blockers) > 0 {
		planned := plannedOutcome(PlannedGroup{Blockers: group.Blockers})
		result.Status, result.Error = planned.Status, planned.Error
	}
	if group.Deleted {
		result.Status = OutcomeDeleted
	}
	if group.Failure != "" && len(group.Blockers) == 0 {
		result.Status = OutcomeFailed
		if group.PartialLoss {
			result.Status = OutcomePartial
		}
		result.Error = DescribeError(group.cause, CodeRemoval)
		if result.Error == nil {
			result.Error = DescribeError(errors.New(group.Failure), CodeRemoval)
		}
		result.Reasons = append(result.Reasons, Reason{Code: CodeRemoval,
			Message: "group stopped after failure; remaining members retained; no rollback",
			Paths:   []string{}})
	}
	byMember := indexBlockers(group.Blockers)
	for _, member := range group.Members {
		blockers := byMember[member.Path]
		item := executionOutcomeMember(member, blockerReasons(blockers))
		if result.Status == OutcomeBlocked {
			item.Status = OutcomeBlocked
			if item.Error != nil {
				code := preflightCode(member.cause)
				item.Error.Code = code
				item.Reasons = blockerReasons(blockers)
			} else {
				item.Error = memberBlockerError(member.Path, blockers)
			}
		}
		result.Members = append(result.Members, item)
	}
	if len(result.Members) > 0 {
		result.ID = result.Members[0].Path
	}
	return result
}

func executionOutcomeMember(member MemberResult, reasons []Reason) OutcomeMember {
	item := OutcomeMember{Path: member.Path, Kind: member.Kind, Status: OutcomeKept,
		Reasons: nonnil(reasons), RemovedPaths: nonnil(member.RemovedPaths)}
	switch member.Status {
	case ExecutionDeleted:
		item.Status = OutcomeDeleted
	case ExecutionPartial:
		item.Status = OutcomePartial
	}
	if member.Failure != "" {
		if item.Status != OutcomePartial {
			item.Status = OutcomeFailed
		}
		item.Error = DescribeError(member.cause, CodeRemoval, member.Path)
		if item.Error == nil {
			item.Error = DescribeError(errors.New(member.Failure), CodeRemoval, member.Path)
		}
		item.Reasons = append(item.Reasons, Reason{Code: CodeRemoval, Message: member.Failure,
			Paths: []string{member.Path}})
	}
	return item
}

func outcomeTotals(groups []OutcomeGroup) *OutcomeTotals {
	totals := &OutcomeTotals{Reports: emptyMemberTotals(), Evaluations: emptyMemberTotals()}
	seen := map[string]bool{}
	for _, group := range groups {
		for _, member := range group.Members {
			if seen[member.Path] {
				continue
			}
			seen[member.Path] = true
			counts := &totals.Evaluations
			if member.Kind == MemberReport {
				counts = &totals.Reports
			}
			countOutcome(counts, member)
		}
	}
	return totals
}

func emptyMemberTotals() MemberTotals {
	return MemberTotals{Deleted: new(int), Kept: new(int), WouldDelete: new(int),
		Partial: new(int), Failed: new(int)}
}

func countOutcome(counts *MemberTotals, member OutcomeMember) {
	switch member.Status {
	case OutcomeDeleted:
		*counts.Deleted++
	case OutcomeKept, OutcomeBlocked:
		*counts.Kept++
	case OutcomeWouldDelete:
		*counts.WouldDelete++
	case OutcomePartial:
		*counts.Partial++
	}
	if member.Error != nil || member.Status == OutcomeFailed {
		*counts.Failed++
	}
}

// observationError adds reporting context without returning an actionable partial
// inventory. Existing callers still receive nil/error and cannot delete from it.
type observationError struct {
	cause   error
	outcome Outcome
	code    ReasonCode
}

// failureContext records a service operation boundary without classifying prose.
type failureContext struct {
	cause error
	code  ReasonCode
	paths []string
}

func (e *failureContext) Error() string { return e.cause.Error() }
func (e *failureContext) Unwrap() error { return e.cause }

func (e *observationError) Error() string { return e.cause.Error() }
func (e *observationError) Unwrap() error { return e.cause }

func observedOutcome(err error, mode *string) Outcome {
	outcome := NewOutcome(mode)
	code := CodeRemoval
	var observed *observationError
	if errors.As(err, &observed) {
		outcome = observed.outcome
		outcome.Mode = mode
		code = observed.code
	}
	outcome.Error = DescribeError(err, code)
	return outcome
}

func setOutcomeContext(outcome *Outcome, workspace string, age AgeWindow) {
	if workspace != "" {
		outcome.Workspace = &workspace
	}
	if !age.CapturedAt().IsZero() {
		captured, cutoff := age.CapturedAt(), age.Cutoff()
		outcome.CapturedTime, outcome.Cutoff = &captured, &cutoff
	}
}

func observeContext(err error, workspace string, age AgeWindow, code ReasonCode) error {
	if err == nil {
		return nil
	}
	outcome := observedOutcome(err, nil)
	setOutcomeContext(&outcome, workspace, age)
	return &observationError{cause: err, outcome: outcome, code: code}
}

func observeInventory(err error, inventory *ReportInventory) error {
	if err == nil || inventory == nil {
		return err
	}
	outcome := NewOutcome(nil)
	outcome.Groups = []OutcomeGroup{}
	for _, group := range buildGroups(inventory) {
		item := plannedOutcome(planGroup(group))
		item.Status = OutcomeBlocked
		item.Reasons = []Reason{{Code: CodeDiscovery,
			Message: "inventory incomplete; no removal authorized", Paths: []string{item.ID}}}
		item.Error = DescribeError(err, CodeDiscovery, item.ID)
		for i := range item.Members {
			item.Members[i].Status = OutcomeBlocked
			item.Members[i].Reasons = nonnil(item.Reasons)
			item.Members[i].Error = DescribeError(err, CodeDiscovery, item.Members[i].Path)
		}
		outcome.Groups = append(outcome.Groups, item)
	}
	outcome.Exclusions = outcomeExclusions(inventory.Exclusions)
	slices.SortFunc(outcome.Exclusions, func(a, b OutcomeExclusion) int {
		return cmp.Compare(a.Path, b.Path)
	})
	return &observationError{cause: err, outcome: outcome, code: CodeDiscovery}
}

func ageBlocker(evaluation Evaluation, age AgeWindow) (ReasonCode, string) {
	switch {
	case evaluation.Reason != "":
		return CodeAgeInvalid, evaluation.Reason
	case evaluation.StartedAt.IsZero():
		return CodeAgeInvalid, "evaluation has no collection-start timestamp"
	case evaluation.StartedAt.After(age.CapturedAt()):
		return CodeAgeFuture, "evaluation collection start is in the future"
	case evaluation.StartedAt.Equal(age.Cutoff()):
		return CodeAgeCutoff, "evaluation collection start equals the cutoff"
	default:
		return CodeAgeNewer, fmt.Sprintf("evaluation newer than the %s cutoff", ageThresholdText(age))
	}
}

func ageThresholdText(age AgeWindow) string {
	duration := age.CapturedAt().Sub(age.Cutoff())
	if duration%dayDuration == 0 {
		return fmt.Sprintf("%d-day", duration/dayDuration)
	}
	if duration%time.Hour == 0 {
		return fmt.Sprintf("%d-hour", duration/time.Hour)
	}
	return fmt.Sprintf("%d-minute", duration/time.Minute)
}

func appendOutcomeError(existing, next *OutcomeError) *OutcomeError {
	if next == nil {
		return existing
	}
	if existing == nil {
		return next
	}
	// This accumulator owns its combined node. A flat cause list avoids copying
	// every preceding path into a recursive tree (Simplicity & Isolation).
	if existing.Code == CodeCombined {
		existing.Paths = append(existing.Paths, next.Paths...)
		existing.Causes = append(existing.Causes, next)
		return existing
	}
	return &OutcomeError{Code: CodeCombined, Message: "multiple cleanup failures",
		Paths: append(nonnil(existing.Paths), next.Paths...), RecoverySteps: []string{},
		Causes: []*OutcomeError{existing, next}}
}

// Index once rather than scanning all group blockers for every member. Group
// reasons describe shared retention; member reasons identify only that member's
// own blockers, keeping presentation space linear in the inventory size.
func indexBlockers(blockers []GroupBlocker) map[string][]GroupBlocker {
	byMember := make(map[string][]GroupBlocker)
	for _, blocker := range blockers {
		byMember[blocker.Path] = append(byMember[blocker.Path], blocker)
	}
	return byMember
}

func memberBlockerError(path string, blockers []GroupBlocker) *OutcomeError {
	var detail *OutcomeError
	for _, blocker := range blockers {
		if blocker.Path == path && !blocker.AgeExclusion {
			detail = appendOutcomeError(detail,
				DescribeError(errors.New(blocker.Reason), blockerCode(blocker), path))
		}
	}
	return detail
}
