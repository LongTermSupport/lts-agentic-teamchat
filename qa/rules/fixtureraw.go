package rules

import (
	"fmt"
	"sort"
	"strings"
)

// rawSummary counts the files that were not fully type checked by the reason, for the report.
func rawSummary(raw map[string]string) string {
	if len(raw) == 0 {
		return "every file was type checked"
	}
	counts := map[string]int{}
	missing := map[string]bool{}
	uses := 0
	for _, why := range raw {
		// The detail of a type error names a path and is per file; the count is by the reason, and
		// the imports that resolve nowhere are named once each.
		why, detail, _ := strings.Cut(why, "; its type check had errors")
		detail, used, _ := strings.Cut(detail, "; uses of an unresolved import: ")
		if used != "" {
			uses += len(strings.Split(used, ", "))
		}
		if _, paths, ok := strings.Cut(detail, "; imports that resolve nowhere: "); ok {
			for _, p := range strings.Split(paths, ", ") {
				missing[p] = true
			}
		}
		counts[why]++
	}
	reasons := make([]string, 0, len(counts))
	for why := range counts {
		reasons = append(reasons, why)
	}
	sort.Strings(reasons)
	parts := make([]string, 0, len(reasons))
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
