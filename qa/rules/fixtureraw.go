package rules

import (
	"fmt"
	"sort"
	"strings"
)

// rawFile is what the check knows of a file that was not type checked completely. The parts are
// kept as fields and the text for a reader is built from them, so the report counts what they hold
// and never what a printed string happens to contain.
type rawFile struct {
	reason     string   // why the file was not loaded as a package
	typeErr    string   // the first type error of its directory, as one line; empty when none
	unresolved []string // import paths that resolved nowhere
	uses       []string // each use of a name from such an import, as file:line import-path
}

// String is the reason with its detail, for the finding.
func (r rawFile) String() string {
	out := r.reason
	if r.typeErr != "" {
		out += "; its type check had errors, the first: " + r.typeErr
	}
	if len(r.unresolved) > 0 {
		out += "; imports that resolve nowhere: " + strings.Join(r.unresolved, ", ")
	}
	if len(r.uses) > 0 {
		out += "; uses of an unresolved import: " + strings.Join(r.uses, ", ")
	}
	return out
}

// rawSummary counts the files that were not fully type checked by the reason, names each import
// that resolved nowhere once, and counts the uses of a name from one, for the report. The count of
// uses is stated when it is zero, so a later one shows by its number.
func rawSummary(raw map[string]rawFile) string {
	if len(raw) == 0 {
		return "every file was type checked"
	}
	counts := map[string]int{}
	missing := map[string]bool{}
	uses := 0
	for _, r := range raw {
		counts[r.reason]++
		for _, p := range r.unresolved {
			missing[p] = true
		}
		uses += len(r.uses)
	}
	reasons := make([]string, 0, len(counts))
	for why := range counts {
		reasons = append(reasons, why)
	}
	sort.Strings(reasons)
	parts := make([]string, 0, len(reasons)+2)
	for _, why := range reasons {
		noun := "files"
		if counts[why] == 1 {
			noun = "file"
		}
		parts = append(parts, fmt.Sprintf("%d %s: %s", counts[why], noun, why))
	}
	if len(missing) > 0 {
		parts = append(parts, "imports that resolve nowhere: "+strings.Join(sortedKeys(missing), ", "))
	}
	parts = append(parts, fmt.Sprintf("uses of a name from an unresolved import: %d", uses))
	return strings.Join(parts, "; ")
}
