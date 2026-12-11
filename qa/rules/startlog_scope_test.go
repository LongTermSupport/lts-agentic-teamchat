package rules

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// The detector's scope is a table of function names; a function added to, or renamed in, the
// files of the start path would fall outside it unseen. Each function of those files is in the
// scope or declared out of it with its reason, never both, and a table entry that names no
// function is stale.
func TestEveryFunctionOfTheStartPathFilesIsInOrOutOfScope(t *testing.T) {
	in, out := map[allowance]bool{}, map[allowance]bool{}
	for _, a := range startPathFunctions {
		in[allowance{pkg: a.pkg, fn: a.fn}] = true
	}
	for _, a := range startPathOutOfScope {
		if a.reason == "" {
			t.Errorf("out of scope without a reason: %+v", a)
		}
		out[allowance{pkg: a.pkg, fn: a.fn}] = true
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

// goFilesOf is the non-test .go files of the package at pkg, by name.
func goFilesOf(t *testing.T, pkg string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("..", "..", filepath.FromSlash(pkg)))
	if err != nil {
		t.Fatalf("a start-path package cannot be read (renamed or moved?): %v", err)
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			out = append(out, name)
		}
	}
	return out
}

// unscopedFiles is every non-test .go file of the start-path packages that is neither a file of
// the scope (startPathFiles) nor declared out of it with a reason (startPathOutOfScopeFiles).
func unscopedFiles(t *testing.T, files []startPathFile, outFiles []startPathFile) []string {
	t.Helper()
	var bad []string
	for _, pkg := range packagesOf(files, outFiles) {
		for _, name := range goFilesOf(t, pkg) {
			if !namedIn(files, pkg, name) && !namedIn(outFiles, pkg, name) {
				bad = append(bad, pkg+"/"+name)
			}
		}
	}
	return bad
}

// packagesOf is the packages the tables name, once each.
func packagesOf(tables ...[]startPathFile) []string {
	var pkgs []string
	for _, table := range tables {
		for _, sf := range table {
			if !slices.Contains(pkgs, sf.pkg) {
				pkgs = append(pkgs, sf.pkg)
			}
		}
	}
	return pkgs
}

func namedIn(table []startPathFile, pkg, name string) bool {
	for _, sf := range table {
		if sf.pkg == pkg && slices.Contains(sf.names, name) {
			return true
		}
	}
	return false
}

// A file added to a package of the start path is outside the scope unseen unless something
// notices: every non-test .go file of those packages is a file of the scope or declared out of it
// with its reason, and a file the tables name that does not exist is stale.
func TestEveryFileOfTheStartPathPackagesIsInOrOutOfScope(t *testing.T) {
	for _, id := range unscopedFiles(t, startPathFiles, startPathOutOfScopeFiles) {
		t.Errorf("%s is in a start-path package and neither in startPathFiles nor in startPathOutOfScopeFiles", id)
	}
	for _, sf := range startPathOutOfScopeFiles {
		if sf.reason == "" {
			t.Errorf("%s is out of scope without a reason", sf.pkg)
		}
	}
	for _, table := range [][]startPathFile{startPathFiles, startPathOutOfScopeFiles} {
		for _, sf := range table {
			on := goFilesOf(t, sf.pkg)
			for _, name := range sf.names {
				if !slices.Contains(on, name) {
					t.Errorf("%s/%s is named in a scope table and is no file", sf.pkg, name)
				}
			}
		}
	}
}

// The detector itself: a file in a start-path package that no table names is found.
func TestAnUnlistedFileIsFound(t *testing.T) {
	listed := []startPathFile{{pkg: linkPkg, names: []string{"link.go"}}}
	if bad := unscopedFiles(t, listed, nil); !slices.Contains(bad, linkPkg+"/hooks.go") || slices.Contains(bad, linkPkg+"/link.go") {
		t.Fatalf("unscoped files = %v", bad)
	}
}

// The files the scope is read from are named once, across both tables.
func TestTheStartPathFilesAreNamedOnce(t *testing.T) {
	var seen []string
	for _, table := range [][]startPathFile{startPathFiles, startPathOutOfScopeFiles} {
		for _, sf := range table {
			for _, name := range sf.names {
				id := sf.pkg + "/" + name
				if slices.Contains(seen, id) {
					t.Errorf("%s is named twice", id)
				}
				seen = append(seen, id)
			}
		}
	}
	if len(declared(t)) == 0 {
		t.Fatal("no function was read from the start-path files")
	}
}
