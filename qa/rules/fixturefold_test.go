package rules

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

// The fixture check hands the secret scanner each constant string whole, in the line it was
// written on. A value assembled from constants is invisible to a scan of the source text, so the
// copy it scans has every outermost constant string expression replaced by its folded value, as one
// literal quoted by the language's own quoting, and nothing else changed.

// checked parses and type checks one source file with no imports, failing the test on any error:
// a source that does not type check has no verdict.
func checked(t *testing.T, src string) (*token.FileSet, *ast.File, *types.Info) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "fixture_test.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
		t.Fatalf("type check: %v", err)
	}
	return fset, file, info
}

func fold(t *testing.T, src string) string {
	t.Helper()
	fset, file, info := checked(t, src)
	out, err := foldConstantStrings(fset, file, info, []byte(src))
	if err != nil {
		t.Fatalf("fold: %v", err)
	}
	return string(out)
}

// Case 4: a value assembled by concatenation is seen whole, on its own line.
func TestFoldJoinsAConcatenationIntoOneLiteral(t *testing.T) {
	got := fold(t, "package p\n\nvar key = \"AB\" + \"CD\" + \"EF\"\n")
	want := "package p\n\nvar key = \"ABCDEF\"\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A named constant is folded to its value where it is used, so a value assembled through named
// parts is seen whole too; its own declaration is left as written.
func TestFoldReplacesAUseOfANamedConstantByItsValue(t *testing.T) {
	src := "package p\n\nconst head = \"AB\"\n\nvar key = head + \"CD\"\n"
	got := fold(t, src)
	want := "package p\n\nconst head = \"AB\"\n\nvar key = \"ABCD\"\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// A literal already whole, and any line with no constant string in it, is not touched.
func TestFoldLeavesAWholeLiteralAndOtherLinesAlone(t *testing.T) {
	src := "package p\n\nvar a = \"whole\"\n\nvar b = 1 + 2\n\nvar c = `raw`\n"
	if got := fold(t, src); got != src {
		t.Fatalf("a source with nothing to fold changed: %q", got)
	}
}

// Case 8: a value with a quote, a backslash and a newline goes back as one literal that parses and
// holds the same value, so it cannot end the literal early or break the line.
func TestFoldKeepsTheValueOfAnAwkwardString(t *testing.T) {
	src := "package p\n\nvar v = \"a\\\"b\" + \"\\n\" + \"\\\\\" + \"end\"\n"
	got := fold(t, src)
	fset, file, info := checked(t, got)
	_ = fset
	var found constant.Value
	for _, d := range file.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, s := range gd.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if !ok || vs.Names[0].Name != "v" {
				continue
			}
			found = info.Types[vs.Values[0]].Value
		}
	}
	if found == nil {
		t.Fatal("the folded source holds no constant value for v")
	}
	if want := "a\"b\n\\end"; constant.StringVal(found) != want {
		t.Fatalf("value changed: got %q, want %q", constant.StringVal(found), want)
	}
	if strings.Count(got, "\n") != strings.Count(src, "\n") {
		t.Fatalf("the rewrite changed the number of lines: %q", got)
	}
}
