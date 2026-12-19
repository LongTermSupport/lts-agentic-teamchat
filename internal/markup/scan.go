package markup

import "strings"

const tokenOpen, tokenClose = "[[", "]]"

// walk rebuilds text with every token outside code replaced by what fn returns for it, or stops
// at fn's first error. A token is [[ up to the first ]] on the same line; its inner text must
// hold no bracket. Fenced code blocks (``` or ~~~ at a line's start) and inline code spans are
// copied untouched.
func walk(text string, fn func(token, inner string) (string, error)) (string, error) {
	var out strings.Builder
	fence := ""
	for _, line := range strings.SplitAfter(text, "\n") {
		if marker := fenceMarker(line); marker != "" && (fence == "" || marker == fence) {
			if fence == "" {
				fence = marker
			} else {
				fence = ""
			}
			out.WriteString(line)
			continue
		}
		if fence != "" {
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

// fenceMarker is the fence a line opens or closes: "```" or "~~~", else "".
func fenceMarker(line string) string {
	trimmed := strings.TrimLeft(line, " ")
	for _, m := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, m) {
			return m
		}
	}
	return ""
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
