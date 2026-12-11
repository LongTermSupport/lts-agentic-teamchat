package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"testing"
)

// declared is every function of the start-path files, as the tables name it, by package.
func declared(t *testing.T) map[allowance]bool {
	t.Helper()
	out := map[allowance]bool{}
	for _, sf := range startPathFiles {
		for _, name := range sf.names {
			path := filepath.Join("..", "..", filepath.FromSlash(sf.pkg), name)
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatalf("a start-path file does not parse (renamed or moved?): %v", err)
			}
			for _, decl := range f.Decls {
				if _, isFunc := decl.(*ast.FuncDecl); isFunc {
					out[allowance{pkg: sf.pkg, fn: funcName(decl)}] = true
				}
			}
		}
	}
	return out
}

func key(a allowance) allowance { return allowance{pkg: a.pkg, fn: a.fn} }

// The detector's scope is a table of function names; a function added to, or renamed in, the
// files of the start path would fall outside it unseen. Each function of those files is in the
// scope or declared out of it with its reason, never both, and a table entry that names no
// function is stale.
func TestEveryFunctionOfTheStartPathFilesIsInOrOutOfScope(t *testing.T) {
	in, out := map[allowance]bool{}, map[allowance]bool{}
	for _, a := range startPathFunctions {
		in[key(a)] = true
	}
	for _, a := range startPathOutOfScope {
		if a.reason == "" {
			t.Errorf("out of scope without a reason: %+v", a)
		}
		out[key(a)] = true
	}
	all := declared(t)
	for a := range all {
		switch {
		case in[a] && out[a]:
			t.Errorf("%s %s is both in the scope and out of it", a.pkg, a.fn)
		case !in[a] && !out[a]:
			t.Errorf("%s %s is in a start-path file and neither in startPathFunctions nor in startPathOutOfScope", a.pkg, a.fn)
		}
	}
	for _, table := range []map[allowance]bool{in, out} {
		for a := range table {
			if !all[a] {
				t.Errorf("%s %s is in a scope table and in no start-path file", a.pkg, a.fn)
			}
		}
	}
}

// The files the scope is read from are the whole start path: each exists and is named once.
func TestTheStartPathFilesAreNamedOnce(t *testing.T) {
	var seen []string
	for _, sf := range startPathFiles {
		for _, name := range sf.names {
			id := sf.pkg + "/" + name
			if slices.Contains(seen, id) {
				t.Errorf("%s is named twice", id)
			}
			seen = append(seen, id)
		}
	}
	if len(declared(t)) == 0 {
		t.Fatal("no function was read from the start-path files")
	}
}
