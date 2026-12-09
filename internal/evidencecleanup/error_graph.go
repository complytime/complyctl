// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"os"

	"github.com/complytime/complyctl/internal/workspacecoord"
)

const combinedCleanupMessage = "multiple cleanup failures"

// errorScope collects direct typed context once, in depth-first cause order.
// Repeated errors.As/Is on every subtree would make a left-deep join quadratic.
type errorScope struct {
	failure  *failureContext
	path     *os.PathError
	activity *workspacecoord.ActivityError
	blocked  bool
	observed *observationError
}

func (s *errorScope) note(err error) {
	switch typed := err.(type) {
	case *failureContext:
		if s.failure == nil {
			s.failure = typed
		}
	case *os.PathError:
		if s.path == nil {
			s.path = typed
		}
	case *workspacecoord.ActivityError:
		if s.activity == nil {
			s.activity = typed
		}
	case *observationError:
		if s.observed == nil {
			s.observed = typed
		}
	}
	s.blocked = s.blocked || err == ErrPreflightBlocked
}

func (s errorScope) detail(code ReasonCode, paths []string) *OutcomeError {
	detail := &OutcomeError{Code: code, Paths: nonnil(paths),
		RecoverySteps: []string{}, Causes: []*OutcomeError{}}
	if s.observed != nil {
		detail.Code = s.observed.code
	}
	if s.blocked && detail.Code == CodeRemoval {
		detail.Code = CodeSafety
	}
	if s.failure != nil {
		detail.Code, detail.Paths = s.failure.code, nonnil(s.failure.paths)
		detail.DiagnosticID = s.failure.diagnosticID
		detail.origin = s.failure.diagnosticCause
	}
	if s.path != nil && len(detail.Paths) == 0 {
		detail.Paths = []string{s.path.Path}
	}
	if s.activity != nil {
		detail.Code, detail.Paths = CodeCoordination, nonnil(s.activity.Paths)
		detail.RecoverySteps = []string{
			"Pause scheduled jobs and prevent new scans. Stop all writers, including hosts, providers, and child tools.",
			"If shutdown is uncertain, restart the complete writer machine/VM or stop the complete isolated container environment; restarting a terminal is insufficient. Prevent automatic restarts and stop external writers too.",
			"Only after all writers stop, remove only the exact reported activity records. Inspect and repair unsafe directories; do not recursively remove them. PIDs are diagnostic hints, not authority to kill processes.",
			"Rerun preview before explicit cleanup. Record removal cannot bypass a live lock. See docs/EVIDENCE.md#interrupted-scan-recovery.",
		}
	}
	return detail
}

func describeErrorGraph(err error, code ReasonCode, paths []string) *OutcomeError {
	var scope errorScope
	var branches []*OutcomeError
	pending := []error{err}
	aggregated := false
	for len(pending) > 0 {
		last := len(pending) - 1
		branch := pending[last]
		pending = pending[:last]
		head, current := branch, branch
		var local errorScope
		wrapped := false
		for current != nil {
			scope.note(current)
			local.note(current)
			if joined, ok := current.(interface{ Unwrap() []error }); ok {
				aggregated = true
				// Typed wrappers can themselves unwrap to a join (ActivityError
				// does). Retain their paths/recovery once, not on every child.
				if local.failure != nil || local.path != nil || local.activity != nil {
					context := local.detail(code, nil)
					context.Message = combinedCleanupMessage
					context.ContextOnly = true
					branches = append(branches, context)
				}
				children := joined.Unwrap()
				for i := len(children) - 1; i >= 0; i-- {
					if children[i] != nil {
						pending = append(pending, children[i])
					}
				}
				break
			}
			if unary, ok := current.(interface{ Unwrap() error }); ok {
				if child := unary.Unwrap(); child != nil {
					wrapped = true
					current = child
					continue
				}
			}
			detail := local.detail(code, nil)
			if detail.origin == nil && !detail.DiagnosticID.Valid() {
				detail.origin = head
			}
			// Only unary, non-aggregate context reaches this point. Preserve its
			// complete contextual message once, never a joined subtree's Error().
			detail.Message = head.Error()
			if wrapped {
				leaf := (&errorScope{}).detail(code, nil)
				leaf.Message = current.Error()
				detail.Causes = append(detail.Causes, leaf)
			}
			branches = append(branches, detail)
			break
		}
	}
	detail := scope.detail(code, paths)
	if !aggregated && len(branches) == 1 {
		detail.Message, detail.Causes = branches[0].Message, branches[0].Causes
		detail.DiagnosticID, detail.origin = branches[0].DiagnosticID, branches[0].origin
		return detail
	}
	// Flatten joins, including joins underneath wrappers. Structural summaries
	// carry no descendant prose; ordered branches retain every leaf and message.
	// This bounds both wire depth and storage by the input graph (SRP).
	detail.Message, detail.Causes = combinedCleanupMessage, branches
	detail.aggregate = true
	if len(paths) == 0 {
		seen := make(map[string]bool)
		allPaths := []string{}
		for _, branch := range append(branches, detail) {
			for _, path := range branch.Paths {
				if !seen[path] {
					seen[path] = true
					allPaths = append(allPaths, path)
				}
			}
		}
		detail.Paths = allPaths
	}
	return detail
}
