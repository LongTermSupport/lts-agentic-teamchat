package engine

import (
	"regexp"
	"strings"
)

// enumerator is one list marker in a line: (a), (A), a), A), (1), 1) or 1., each after the line's
// start, a space or a colon, comma or semicolon, and before a space (checked by the caller: the
// pattern holds no look-ahead, so a marker's trailing space stays free to open the next one). A
// letter is one letter, a number one or two digits. A number with a dot and no space after it
// (1.2) is a version, not a marker. The token is in group 1, 2 or 3.
var enumerator = regexp.MustCompile(`(?:^|[\s:,;])(?:\(([A-Za-z]|[0-9]{1,2})\)|([A-Za-z]|[0-9]{1,2})\)|([0-9]{1,2})\.)`)

// startsAList is whether a line's markers run in order from the first: a 1 then a later 2, or an
// a then a later b (either case). A sentence that ends on a number ("PR 44. Next is PR 45.") or
// holds two abbreviations in parentheses does not begin at 1, so it is not a list.
func startsAList(line string) bool {
	seenFirst := map[bool]bool{}
	for _, m := range enumerator.FindAllStringSubmatchIndex(line, -1) {
		if end := m[1]; end < len(line) && line[end] != ' ' && line[end] != '\t' {
			continue
		}
		numeric, ord := markerOrdinal(line, m)
		switch ord {
		case 1:
			seenFirst[numeric] = true
		case 2:
			if seenFirst[numeric] {
				return true
			}
		}
	}
	return false
}

// markerOrdinal is a matched marker's place in its sequence (a or 1 is 1, b or 2 is 2) and whether
// it is a number. m is the match's submatch indexes in line.
func markerOrdinal(line string, m []int) (numeric bool, ord int) {
	token := ""
	for g := 1; g <= 3; g++ {
		if m[2*g] >= 0 {
			token = line[m[2*g]:m[2*g+1]]
		}
	}
	if token[0] >= '0' && token[0] <= '9' {
		for _, c := range token {
			ord = ord*10 + int(c-'0')
		}
		return true, ord
	}
	return false, int(strings.ToLower(token)[0]-'a') + 1
}

// fenceMarker opens or closes a fenced block.
const fenceMarker = "```"

// semicolonClauseLen is how long a line with three or more semicolon clauses must be to count as a
// list: a short line of clauses reads as a sentence.
const semicolonClauseLen = 100

// ListInOneLine is the first line (1-based) of text that holds a list run together, and whether
// there is one (issue 198): list markers in one line that run in order from the first (1 then 2,
// a then b), or three or more semicolon clauses in a long line. A line in a fenced block or a table row is not judged, and the same
// items one to a line are not a list in one line.
func ListInOneLine(text string) (int, bool) {
	lines := strings.Split(text, "\n")
	// A fence with no closing one hides nothing: its lines are judged like any other.
	fences := 0
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), fenceMarker) {
			fences++
		}
	}
	unclosed := fences%2 == 1
	fenced, seen := false, 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, fenceMarker) {
			seen++
			if !unclosed || seen != fences {
				fenced = !fenced
			}
			continue
		}
		if fenced || strings.HasPrefix(trimmed, "|") {
			continue
		}
		if startsAList(line) {
			return i + 1, true
		}
		if strings.Count(line, ";") >= 2 && len(trimmed) > semicolonClauseLen {
			return i + 1, true
		}
	}
	return 0, false
}
