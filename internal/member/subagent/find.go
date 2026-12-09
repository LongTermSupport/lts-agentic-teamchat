package subagent

import (
	"errors"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// ErrUnjudgeable is a command text that names teamchat and cannot be judged: it does not parse,
// or a command word is not a literal (so what runs is not known), or it nests deeper than the
// finder reads. A caller denies it (Plan 00005 D4): no verdict is never a pass.
var ErrUnjudgeable = errors.New("subagent: a command that names teamchat cannot be judged")

// Invocation is one run of a teamchat binary found in a command text: the binary's name, the
// verb (its first word, or two for guest, seat and kit) and the arguments after the binary.
type Invocation struct {
	Binary string
	Verb   []string
	Args   []string
}

// maxDepth is how deep a shell's own text (bash -c, eval, a here-document) is read.
const maxDepth = 4

var binaries = []string{"teamchat", "teamchat-admin", "teamchat-loadgen"}

// twoWordVerbs are the verbs whose name is two words.
var twoWordVerbs = []string{"guest", "seat", "kit"}

// Find is every teamchat binary a Bash command text runs: as a command word (bare or by path),
// behind env, command, exec, nohup, time, nice, timeout and xargs/find, in any chain, pipe,
// subshell or substitution, and inside bash -c, eval or a here-document fed to a shell. Words
// that only mention teamchat run nothing and are not found. A text that names teamchat and
// cannot be judged is ErrUnjudgeable; one that does not name it is never an error.
func Find(text string) ([]Invocation, error) {
	return find(text, 0)
}

func find(text string, depth int) ([]Invocation, error) {
	names := strings.Contains(text, "teamchat")
	if depth > maxDepth {
		return nil, unjudgeable(names)
	}
	file, err := syntax.NewParser().Parse(strings.NewReader(text), "")
	if err != nil {
		return nil, unjudgeable(names)
	}
	var found []Invocation
	var failed error
	syntax.Walk(file, func(n syntax.Node) bool {
		if failed != nil {
			return false
		}
		switch x := n.(type) {
		case *syntax.Stmt:
			failed = heredocs(x, depth, names, &found)
		case *syntax.CallExpr:
			failed = call(x, depth, names, &found)
		}
		return failed == nil
	})
	if failed != nil {
		return nil, failed
	}
	return found, nil
}

// unjudgeable is ErrUnjudgeable when the text names teamchat, else nil (text that cannot be
// parsed and does not name teamchat is none of this guard's business).
func unjudgeable(names bool) error {
	if names {
		return ErrUnjudgeable
	}
	return nil
}

// call reads one simple command.
func call(c *syntax.CallExpr, depth int, names bool, found *[]Invocation) error {
	if len(c.Args) == 0 {
		return nil
	}
	words := make([]string, 0, len(c.Args))
	for i, w := range c.Args {
		s, ok := literal(w)
		if !ok {
			if i == 0 {
				return unjudgeable(names)
			}
			// An argument that is not a literal is never a command word, unless a wrapper
			// takes the next word as the command: kept as an empty word, which names no binary.
			s = ""
		}
		words = append(words, s)
	}
	return process(words, depth, found)
}

// process reads a command's words: the binary's run, or the command a wrapper runs.
func process(words []string, depth int, found *[]Invocation) error {
	for len(words) > 0 {
		name := path.Base(words[0])
		switch {
		case slices.Contains(binaries, name):
			*found = append(*found, invocation(name, words[1:]))
			return nil
		case name == "env":
			words = skipWhile(words[1:], func(s string) bool { return strings.HasPrefix(s, "-") || strings.Contains(s, "=") })
		case slices.Contains([]string{"command", "exec", "nohup", "time", "setsid"}, name):
			words = skipWhile(words[1:], func(s string) bool { return strings.HasPrefix(s, "-") })
		case name == "nice":
			words = skipNice(words[1:])
		case name == "timeout":
			words = skipTimeout(words[1:])
		case slices.Contains([]string{"bash", "sh", "zsh", "dash", "ksh"}, name):
			return shellText(words[1:], depth, found)
		case name == "eval":
			return nested(strings.Join(words[1:], " "), depth, found)
		case name == "xargs" || name == "find":
			j := slices.IndexFunc(words[1:], func(s string) bool { return slices.Contains(binaries, path.Base(s)) })
			if j < 0 {
				return nil
			}
			words = words[1+j:]
		default:
			return nil
		}
	}
	return nil
}

func invocation(name string, args []string) Invocation {
	inv := Invocation{Binary: name, Args: slices.Clone(args)}
	switch {
	case len(args) == 0:
	case slices.Contains(twoWordVerbs, args[0]) && len(args) > 1:
		inv.Verb = slices.Clone(args[:2])
		inv.Args = slices.Clone(args[2:])
	default:
		inv.Verb = []string{args[0]}
		inv.Args = slices.Clone(args[1:])
	}
	return inv
}

func skipWhile(words []string, skip func(string) bool) []string {
	for len(words) > 0 && skip(words[0]) {
		words = words[1:]
	}
	return words
}

// skipNice drops nice's option: -n N, or -N.
func skipNice(words []string) []string {
	if len(words) > 1 && words[0] == "-n" {
		return words[2:]
	}
	return skipWhile(words, func(s string) bool { return strings.HasPrefix(s, "-") })
}

// skipTimeout drops timeout's flags and its duration.
func skipTimeout(words []string) []string {
	words = skipWhile(words, func(s string) bool { return strings.HasPrefix(s, "-") })
	if len(words) > 0 {
		return words[1:]
	}
	return words
}

// shellText reads the script a shell is given with -c (flags like -lc end in c).
func shellText(args []string, depth int, found *[]Invocation) error {
	for i, a := range args {
		if strings.HasPrefix(a, "-") && strings.HasSuffix(a, "c") && i+1 < len(args) {
			return nested(args[i+1], depth, found)
		}
	}
	return nil
}

// nested reads a shell's own text one level deeper.
func nested(text string, depth int, found *[]Invocation) error {
	more, err := find(text, depth+1)
	*found = append(*found, more...)
	return err
}

// heredocs reads the here-document a statement feeds a shell, as that shell's script.
func heredocs(s *syntax.Stmt, depth int, names bool, found *[]Invocation) error {
	c, ok := s.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return nil
	}
	first, ok := literal(c.Args[0])
	if !ok || !slices.Contains([]string{"bash", "sh", "zsh", "dash", "ksh"}, path.Base(first)) {
		return nil
	}
	for _, r := range s.Redirs {
		if r.Hdoc == nil {
			continue
		}
		body, ok := literal(r.Hdoc)
		if !ok {
			return unjudgeable(names)
		}
		if err := nested(body, depth, found); err != nil {
			return err
		}
	}
	return nil
}

// literal is a word's text when it is only literal and quoted text, false when anything in it
// is expanded (a variable, a substitution, a glob-free arithmetic): what it names is not known.
func literal(w *syntax.Word) (string, bool) {
	var b strings.Builder
	for _, p := range w.Parts {
		switch x := p.(type) {
		case *syntax.Lit:
			b.WriteString(x.Value)
		case *syntax.SglQuoted:
			b.WriteString(x.Value)
		case *syntax.DblQuoted:
			for _, q := range x.Parts {
				l, ok := q.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(l.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}
