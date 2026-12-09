// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"reflect"
	"slices"
)

// DiagnosticID is an opaque, comparable, process-local check identity. It is
// deliberately absent from JSON: paths and broad codes alone do not prove that
// two independently actionable errors are duplicate projections.
type DiagnosticID struct{ token *diagnosticToken }

// Use a nonzero-sized allocation; pointers to zero-sized values may alias.
type diagnosticToken byte

// Valid reports whether the producer established a diagnostic identity.
func (id DiagnosticID) Valid() bool { return id.token != nil }

func newDiagnosticID() DiagnosticID { return DiagnosticID{token: new(diagnosticToken)} }

func identifyBlockers(blockers []GroupBlocker) []GroupBlocker {
	identified := slices.Clone(blockers)
	for i := range identified {
		if !identified[i].diagnosticID.Valid() {
			identified[i].diagnosticID = newDiagnosticID()
		}
	}
	return identified
}

func blockerError(blocker GroupBlocker, cause error) *OutcomeError {
	detail := DescribeError(cause, blockerCode(blocker), blocker.Path)
	detail.DiagnosticID = blocker.diagnosticID
	// The generic preflight sentinel is shared by unrelated checks. Only the
	// blocker's explicit identity, never that sentinel, supplies ownership.
	detail.origin = nil
	return detail
}

type diagnosticRegistry map[error]DiagnosticID

func (r diagnosticRegistry) identify(id DiagnosticID, origin error) DiagnosticID {
	// Non-pointer/value errors may be shared sentinels or uncomparable values.
	// Without a concrete operation object, retain rather than guess ownership.
	if origin == nil || reflect.TypeOf(origin).Kind() != reflect.Pointer || !reflect.TypeOf(origin).Comparable() {
		return id
	}
	if id.Valid() {
		if _, exists := r[origin]; !exists {
			r[origin] = id
		}
		return id
	}
	if known, exists := r[origin]; exists {
		return known
	}
	id = newDiagnosticID()
	r[origin] = id
	return id
}

func (r diagnosticRegistry) reasons(reasons []Reason) {
	for i := range reasons {
		reasons[i].DiagnosticID = r.identify(reasons[i].DiagnosticID, reasons[i].origin)
	}
}

func (r diagnosticRegistry) failure(failure *OutcomeError) {
	if failure == nil {
		return
	}
	failure.DiagnosticID = r.identify(failure.DiagnosticID, failure.origin)
	for _, cause := range failure.Causes {
		r.failure(cause)
	}
}

func finalizeDiagnosticOutcome(outcome Outcome) Outcome {
	registry := diagnosticRegistry{}
	// Seed check ownership before visiting its member/group/envelope mirrors.
	for _, group := range outcome.Groups {
		registry.reasons(group.Reasons)
		for _, member := range group.Members {
			registry.reasons(member.Reasons)
		}
	}
	for _, group := range outcome.Groups {
		for _, member := range group.Members {
			registry.failure(member.Error)
		}
		registry.failure(group.Error)
	}
	registry.failure(outcome.Error)
	return FinalizeOutcome(outcome)
}
