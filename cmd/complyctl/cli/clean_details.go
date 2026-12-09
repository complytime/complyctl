// SPDX-License-Identifier: Apache-2.0

package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/complytime/complyctl/internal/evidencecleanup"
)

type cleanDetail struct {
	code    evidencecleanup.ReasonCode
	message string
	paths   []string
	pathSet map[string]bool
}

type cleanDetails struct {
	paths        []string
	labels       map[string]string
	causes       []cleanDetail
	index        map[string]int
	identities   map[evidencecleanup.DiagnosticID]int
	recovery     []string
	recoverySet  map[string]bool
	pathReplacer *strings.Replacer
	age          map[evidencecleanup.ReasonCode]string
	verbose      bool
}

func cleanDetailsText(text *strings.Builder, outcome evidencecleanup.Outcome, verbose bool) {
	cleanDetailsTextWithReplacer(text, outcome, verbose, strings.NewReplacer)
}

func cleanDetailsTextWithReplacer(text *strings.Builder, outcome evidencecleanup.Outcome,
	verbose bool, buildReplacer func(...string) *strings.Replacer) {
	d := &cleanDetails{labels: map[string]string{}, index: map[string]int{},
		identities: map[evidencecleanup.DiagnosticID]int{}, recoverySet: map[string]bool{},
		age: map[evidencecleanup.ReasonCode]string{}, verbose: verbose}
	for i, group := range outcome.Groups {
		d.group(text, group, i+1)
	}
	if verbose {
		for _, exclusion := range outcome.Exclusions {
			fmt.Fprintf(text, "Excluded %s\n", d.path(exclusion.Path))
			for _, reason := range exclusion.Reasons {
				d.reason(reason)
			}
		}
	}
	d.errors(outcome.Error)
	if verbose || outcome.Error != nil {
		for _, path := range outcome.RemovedPaths {
			d.path(path)
		}
	}
	d.prepareMessages(buildReplacer)
	for _, detail := range d.causes {
		label := "[FAIL]"
		if cleanAgeReason(detail.code) || detail.code == evidencecleanup.CodeExcluded {
			label = "[KEEP]"
		}
		refs := make([]string, 0, len(detail.paths))
		for _, path := range detail.paths {
			refs = append(refs, d.path(path))
		}
		fmt.Fprintf(text, "%s [%s] %s", label, detail.code, d.message(detail.message))
		if len(refs) > 0 {
			fmt.Fprintf(text, " (%s)", strings.Join(refs, ", "))
		}
		fmt.Fprintln(text)
	}
	if !verbose && len(d.age) > 0 {
		for _, code := range []evidencecleanup.ReasonCode{evidencecleanup.CodeAgeNewer,
			evidencecleanup.CodeAgeCutoff, evidencecleanup.CodeAgeFuture, evidencecleanup.CodeAgeInvalid} {
			if message := d.age[code]; message != "" {
				fmt.Fprintf(text, "Age retention: %s.\n", cleanDiagnosticText(message))
			}
		}
	}
	for _, step := range d.recovery {
		fmt.Fprintf(text, "Recovery: %s\n", d.message(step))
	}
	removed := map[string]bool{}
	if len(outcome.RemovedPaths) > 0 && (verbose || outcome.Error != nil) {
		fmt.Fprintln(text, "Removal progress (actual order; no rollback):")
		for _, path := range outcome.RemovedPaths {
			fmt.Fprintf(text, "    removed %q [%s]\n", path, d.path(path))
			removed[path] = true
		}
	}
	for _, path := range d.paths {
		if removed[path] {
			continue
		}
		fmt.Fprintf(text, "  %s %q\n", d.labels[path], path)
	}
}

func (d *cleanDetails) path(path string) string {
	if label, exists := d.labels[path]; exists {
		return label
	}
	label := fmt.Sprintf("p%d", len(d.paths)+1)
	d.labels[path] = label
	d.paths = append(d.paths, path)
	return label
}

func (d *cleanDetails) reason(reason evidencecleanup.Reason) {
	if reason.SharedError || reason.ErrorMirror {
		for _, path := range reason.Paths {
			d.path(path)
		}
		return
	}
	if cleanAgeReason(reason.Code) && !d.verbose {
		d.age[reason.Code] = reason.Message
		if reason.Code == evidencecleanup.CodeAgeInvalid {
			d.age[reason.Code] = "collection-start timestamp is invalid or unavailable"
		}
		return
	}
	d.add(reason.DiagnosticID, reason.Code, reason.Message, reason.Paths)
}

func (d *cleanDetails) add(id evidencecleanup.DiagnosticID, code evidencecleanup.ReasonCode,
	message string, paths []string) {
	// Identical descriptions may share a display line across paths. Only an
	// explicit producer identity can own a differently wrapped projection;
	// broad code/path matches never suppress another actionable cause.
	key := string(code) + "\x00" + message
	index, owned := d.identities[id]
	exists := owned && id.Valid()
	if !exists {
		index, exists = d.index[key]
	}
	if !exists {
		index = len(d.causes)
		d.index[key] = index
		d.causes = append(d.causes, cleanDetail{code: code, message: message, pathSet: map[string]bool{}})
	}
	if id.Valid() {
		d.identities[id] = index
	}
	for _, path := range paths {
		d.path(path)
		if !d.causes[index].pathSet[path] {
			d.causes[index].paths = append(d.causes[index].paths, path)
			d.causes[index].pathSet[path] = true
		}
	}
}

func (d *cleanDetails) errors(err *evidencecleanup.OutcomeError) {
	for _, detail := range err.Details() {
		for _, path := range detail.Paths {
			d.path(path)
		}
		if !detail.ContextOnly {
			d.add(detail.DiagnosticID, detail.Code, detail.Message, detail.Paths)
		}
		for _, step := range detail.RecoverySteps {
			if !d.recoverySet[step] {
				d.recovery = append(d.recovery, step)
				d.recoverySet[step] = true
			}
		}
	}
}

func (d *cleanDetails) group(text *strings.Builder, group evidencecleanup.OutcomeGroup, number int) {
	if d.verbose {
		fmt.Fprintf(text, "Group %d: %s\n", number, group.Status)
	}
	for _, reason := range group.Reasons {
		d.reason(reason)
	}
	actionable := group.Error != nil || group.Status == evidencecleanup.OutcomeBlocked ||
		group.Status == evidencecleanup.OutcomePartial || group.Status == evidencecleanup.OutcomeFailed
	for _, member := range group.Members {
		if actionable {
			d.path(member.Path)
		}
		if d.verbose {
			fmt.Fprintf(text, "  %s %s %s\n", member.Status, member.Kind, d.path(member.Path))
		}
		for _, reason := range member.Reasons {
			d.reason(reason)
		}
		d.errors(member.Error)
	}
	d.errors(group.Error)
}

// Substitute exact known path spellings, not English error patterns. Full paths
// have one owning listing; references keep repeated context actionable.
func (d *cleanDetails) prepareMessages(build func(...string) *strings.Replacer) {
	paths := slices.Clone(d.paths)
	slices.SortFunc(paths, func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, len(paths)*4)
	for _, path := range paths {
		if path == "" {
			continue
		}
		pairs = append(pairs, strconv.Quote(path), d.labels[path], path, d.labels[path])
	}
	// Build one stdlib prefix matcher after collection, not one all-path scan
	// and sort per cause. Replacement is single-pass and cannot cascade labels.
	d.pathReplacer = build(pairs...)
}

func (d *cleanDetails) message(message string) string {
	return cleanDiagnosticText(d.pathReplacer.Replace(message))
}
