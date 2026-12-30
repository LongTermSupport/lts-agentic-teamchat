package markup

import "strings"

const tokenOpen, tokenClose = "[[", "]]"

// plainRuns are the runs of text outside tokens and code.
func plainRuns(text string) []string {
	const cut = "\x00"
	var runs strings.Builder
	var open fence
	for _, line := range strings.SplitAfter(text, "\n") {
		if open.n > 0 {
			if open.closedBy(line) {
				open = fence{}
			}
			continue
		}
		if f := fenceOpening(line); f.n > 0 {
			open = f
			continue
		}
		for i := 0; i < len(line); {
			switch {
			case line[i] == '`':
				i = codeSpanEnd(line, i)
				runs.WriteString(cut)
			case strings.HasPrefix(line[i:], tokenOpen):
				token, ok := tokenAt(line[i:])
				if !ok {
					token = tokenOpen
				}
				i += len(token)
				runs.WriteString(cut)
			default:
				runs.WriteByte(line[i])
				i++
			}
		}
	}
	return strings.Split(runs.String(), cut)
}

// walk rebuilds text with every token outside code replaced by what fn returns for it, or stops
// at fn's first error. A token is [[ up to the first ]] on the same line; its inner text must
// hold no bracket. Fenced code blocks (``` or ~~~ at a line's start) and inline code spans are
// copied untouched.
func walk(text string, fn func(token, inner string) (string, error)) (string, error) {
	var out strings.Builder
	var open fence
	for _, line := range strings.SplitAfter(text, "\n") {
		if open.n > 0 {
			if open.closedBy(line) {
				open = fence{}
			}
			out.WriteString(line)
			continue
		}
		if f := fenceOpening(line); f.n > 0 {
			open = f
			out.WriteString(line)
			continue
		}
		expanded, err := walkLine(line, fn)
		if err != nil {
			return "", err
		}
		out.WriteString(expanded)
	}
	return out.String(), nil
}

// fence is an open fenced code block: the character of its fence and the length of its run.
type fence struct {
	ch byte
	n  int
}

// fenceOpening is the fence line opens: a run of three or more backticks or tildes at its start
// (up to three spaces in), or the zero fence.
func fenceOpening(line string) fence {
	indent := len(line) - len(strings.TrimLeft(line, " "))
	if indent > 3 {
		return fence{}
	}
	rest := line[indent:]
	if rest == "" || (rest[0] != '`' && rest[0] != '~') {
		return fence{}
	}
	n := runLength(rest, rest[0])
	if n < 3 || (rest[0] == '`' && strings.Contains(rest[n:], "`")) {
		return fence{}
	}
	return fence{ch: rest[0], n: n}
}

// closedBy is whether line closes f: a run of f's character at least as long as f's, and
// nothing after it but white space.
func (f fence) closedBy(line string) bool {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 || rest == "" || rest[0] != f.ch {
		return false
	}
	n := runLength(rest, f.ch)
	return n >= f.n && strings.TrimSpace(rest[n:]) == ""
}

// runLength is how many times c repeats at the start of s.
func runLength(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// walkLine expands the tokens of one line outside its inline code spans.
func walkLine(line string, fn func(token, inner string) (string, error)) (string, error) {
	var out strings.Builder
	for i := 0; i < len(line); {
		switch {
		case line[i] == '`':
			end := codeSpanEnd(line, i)
			out.WriteString(line[i:end])
			i = end
		case strings.HasPrefix(line[i:], tokenOpen):
			token, ok := tokenAt(line[i:])
			if !ok {
				out.WriteString(tokenOpen)
				i += len(tokenOpen)
				continue
			}
			repl, err := fn(token, token[len(tokenOpen):len(token)-len(tokenClose)])
			if err != nil {
				return "", err
			}
			out.WriteString(repl)
			i += len(token)
		default:
			out.WriteByte(line[i])
			i++
		}
	}
	return out.String(), nil
}

// tokenAt is the token at the start of s, up to the first ]] , when there is one on the line.
func tokenAt(s string) (string, bool) {
	end := strings.Index(s[len(tokenOpen):], tokenClose)
	if end < 0 || strings.Contains(s[:len(tokenOpen)+end], "\n") {
		return "", false
	}
	return s[:len(tokenOpen)+end+len(tokenClose)], true
}

// codeSpanEnd is the index just past the code span that starts at the backtick run at i: the next
// run of exactly the same length on the line, or just past the opening run when none closes it.
func codeSpanEnd(line string, i int) int {
	n := 0
	for i+n < len(line) && line[i+n] == '`' {
		n++
	}
	for j := i + n; j < len(line); {
		if line[j] != '`' {
			j++
			continue
		}
		m := 0
		for j+m < len(line) && line[j+m] == '`' {
			m++
		}
		if m == n {
			return j + m
		}
		j += m
	}
	return i + n
}
