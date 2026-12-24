package engine

import (
	"regexp"
	"strings"
)

// enumerator is one list marker in a line: (a), a), (1), 1) or 1., each after the line's start or a
// space and before a space. A number with a dot and no space after it (1.2) is a version, not a
// marker.
var enumerator = regexp.MustCompile(`(?:^|\s)(?:\([a-z0-9]{1,2}\)|[a-z]\)|[0-9]{1,2}[.)])(?:\s|$)`)

// semicolonClauseLen is how long a line with three or more semicolon clauses must be to count as a
// list: a short line of clauses reads as a sentence.
const semicolonClauseLen = 100

// listInOneLine is the first line (1-based) of text that holds a list run together, and whether
// there is one (issue 198): two or more list markers in one line, or three or more semicolon
// clauses in a long line. A line in a fenced block or a table row is not judged, and the same
// items one to a line are not a list in one line.
func listInOneLine(text string) (int, bool) {
	fenced := false
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.HasPrefix(trimmed, "|") {
			continue
		}
		if len(enumerator.FindAllStringIndex(line, -1)) >= 2 {
			return i + 1, true
		}
		if strings.Count(line, ";") >= 2 && len(trimmed) > semicolonClauseLen {
			return i + 1, true
		}
	}
	return 0, false
}
