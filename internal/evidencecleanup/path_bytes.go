// SPDX-License-Identifier: Apache-2.0

package evidencecleanup

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode/utf8"
)

// FinalizeOutcome refreshes lossless path metadata for the final envelope without
// changing its paths, ordering, statuses, or unknown context. Call it again after
// adding workspace or error context. It performs no filesystem I/O.
func FinalizeOutcome(outcome Outcome) Outcome {
	// Explicit traversal keeps path ownership in the service (SRP), rather than
	// guessing from reflected field names or parsing human error messages.
	metadata := pathBytes{}
	if outcome.Workspace != nil {
		metadata.add("/workspace", *outcome.Workspace)
	}
	metadata.paths("/removed_paths", outcome.RemovedPaths)
	metadata.failure("/error", outcome.Error)
	for index, group := range outcome.Groups {
		pointer := pointerChild("/groups", strconv.Itoa(index))
		// Current service group IDs are the first member's path. Do not treat
		// an unrelated opaque identifier as a path in a caller-built envelope.
		if len(group.Members) > 0 && group.ID == group.Members[0].Path {
			metadata.add(pointer+"/id", group.ID)
		}
		metadata.reasons(pointer+"/reasons", group.Reasons)
		metadata.paths(pointer+"/removed_paths", group.RemovedPaths)
		metadata.failure(pointer+"/error", group.Error)
		for index, member := range group.Members {
			memberPointer := pointerChild(pointer+"/members", strconv.Itoa(index))
			metadata.add(memberPointer+"/path", member.Path)
			metadata.reasons(memberPointer+"/reasons", member.Reasons)
			metadata.paths(memberPointer+"/removed_paths", member.RemovedPaths)
			metadata.failure(memberPointer+"/error", member.Error)
		}
	}
	for index, exclusion := range outcome.Exclusions {
		pointer := pointerChild("/exclusions", strconv.Itoa(index))
		metadata.add(pointer+"/path", exclusion.Path)
		metadata.reasons(pointer+"/reasons", exclusion.Reasons)
	}
	outcome.PathBytes = metadata
	return outcome
}

type pathBytes map[string]string

func (p pathBytes) add(pointer, path string) {
	if !utf8.ValidString(path) {
		p[pointer] = base64.StdEncoding.EncodeToString([]byte(path))
	}
}

func (p pathBytes) paths(pointer string, paths []string) {
	for index, path := range paths {
		p.add(pointerChild(pointer, strconv.Itoa(index)), path)
	}
}

func (p pathBytes) reasons(pointer string, reasons []Reason) {
	for index, reason := range reasons {
		p.paths(pointerChild(pointer, strconv.Itoa(index))+"/paths", reason.Paths)
	}
}

func (p pathBytes) failure(pointer string, failure *OutcomeError) {
	if failure == nil {
		return
	}
	p.paths(pointer+"/paths", failure.Paths)
	for index, cause := range failure.Causes {
		p.failure(pointerChild(pointer+"/causes", strconv.Itoa(index)), cause)
	}
}

func pointerChild(parent, token string) string {
	return parent + "/" + strings.ReplaceAll(strings.ReplaceAll(token, "~", "~0"), "/", "~1")
}
