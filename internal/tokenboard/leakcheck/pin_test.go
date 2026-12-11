package leakcheck

import (
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// analyzerFile is the analyzer that keeps a credential out of the token board's packages. It
// lives in the nested qa module and cannot import this package, so its lists are read from its
// source here and pinned equal to this package's: one list, in two places that cannot differ.
const analyzerFile = "../../../qa/rules/tokenboardleak.go"

// source is a parsed Go file and its text.
type source struct {
	t    *testing.T
	fset *token.FileSet
	file *ast.File
	text []byte
}

func parseAnalyzer(t *testing.T) source {
	t.Helper()
	path := filepath.FromSlash(analyzerFile)
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, text, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return source{t: t, fset: fset, file: file, text: text}
}

// value is the compiler's value of the constant string expression e.
func (s source) value(e ast.Expr) string {
	s.t.Helper()
	expr := string(s.text[s.fset.Position(e.Pos()).Offset:s.fset.Position(e.End()).Offset])
	tv, err := types.Eval(token.NewFileSet(), nil, token.NoPos, expr)
	if err != nil || tv.Value == nil || tv.Value.Kind() != constant.String {
		s.t.Fatalf("%v is not a constant string: %v", s.fset.Position(e.Pos()), err)
	}
	return constant.StringVal(tv.Value)
}

// declared is the one value of the package-level const or var name.
func (s source) declared(name string) ast.Expr {
	s.t.Helper()
	for _, decl := range s.file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			if vs, isValue := spec.(*ast.ValueSpec); isValue && len(vs.Names) == 1 && vs.Names[0].Name == name && len(vs.Values) == 1 {
				return vs.Values[0]
			}
		}
	}
	s.t.Fatalf("%s is not declared in %s", name, analyzerFile)
	return nil
}

// list is the strings of the package-level slice name.
func (s source) list(name string) []string {
	s.t.Helper()
	lit, ok := s.declared(name).(*ast.CompositeLit)
	if !ok {
		s.t.Fatalf("%s is not a slice literal", name)
	}
	var out []string
	for _, elt := range lit.Elts {
		out = append(out, s.value(elt))
	}
	return out
}

func TestAnalyzerListsAreThisPackagesLists(t *testing.T) {
	src := parseAnalyzer(t)
	for _, c := range []struct {
		name string
		mine []string
	}{
		{"credentialSegments", segments},
		{"keyFilePrefixes", keyFilePrefixes},
		{"credentialSuffixes", suffixes},
	} {
		if got := src.list(c.name); !slices.Equal(got, c.mine) {
			t.Errorf("%s in the analyzer differs from leakcheck's:\n analyzer %q\n leakcheck %q", c.name, got, c.mine)
		}
	}
}

// The prefix of an environment file's variants and the characters a path is cut at are pinned
// too: a difference is a segment one of the two sees and the other does not.
func TestAnalyzerCutsAndPrefixAreThisPackagesOwn(t *testing.T) {
	src := parseAnalyzer(t)
	for _, c := range []struct{ name, mine string }{
		{"envFilePrefix", envPrefix},
		{"pathSeparators", separators},
	} {
		if got := src.value(src.declared(c.name)); got != c.mine {
			t.Errorf("%s in the analyzer is %q, leakcheck's is %q", c.name, got, c.mine)
		}
	}
}

func TestEverySegmentIsRefused(t *testing.T) {
	for _, s := range append(slices.Clone(segments), "x/"+segments[0]+"/y", ".env.local", "id_"+"rsa.pub") {
		if _, found := Leak("/home/u/" + s); !found {
			t.Errorf("%q passed", s)
		}
	}
}

func TestEverySeparatorCutsASegment(t *testing.T) {
	for _, sep := range separators {
		text := "x" + string(sep) + segments[0] + string(sep) + "y"
		if _, found := Leak(text); !found {
			t.Errorf("a segment between %q passed", sep)
		}
	}
}
