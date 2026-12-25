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
	for _, why := range raw {
		// The detail of a type error names a path and is per file; the count is by the reason.
		why, _, _ = strings.Cut(why, "; its type check had errors")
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
	return strings.Join(parts, "; ")
}
