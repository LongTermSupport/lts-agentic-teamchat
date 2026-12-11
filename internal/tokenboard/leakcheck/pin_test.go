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

// analyzerList is the strings of the package-level slice name in the analyzer's source, each
// element a constant string expression evaluated as the compiler would.
func analyzerList(t *testing.T, name string) []string {
	t.Helper()
	path := filepath.FromSlash(analyzerFile)
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			vs, isValue := spec.(*ast.ValueSpec)
			if !isValue || len(vs.Names) != 1 || vs.Names[0].Name != name || len(vs.Values) != 1 {
				continue
			}
			lit, isLit := vs.Values[0].(*ast.CompositeLit)
			if !isLit {
				t.Fatalf("%s is not a slice literal", name)
			}
			var out []string
			for _, elt := range lit.Elts {
				tv, evalErr := types.Eval(token.NewFileSet(), nil, token.NoPos, string(src[fset.Position(elt.Pos()).Offset:fset.Position(elt.End()).Offset]))
				if evalErr != nil || tv.Value == nil || tv.Value.Kind() != constant.String {
					t.Fatalf("%s: element at %v is not a constant string: %v", name, fset.Position(elt.Pos()), evalErr)
				}
				out = append(out, constant.StringVal(tv.Value))
			}
			return out
		}
	}
	t.Fatalf("%s is not declared in %s", name, analyzerFile)
	return nil
}

func TestAnalyzerListsAreThisPackagesLists(t *testing.T) {
	for _, c := range []struct {
		name string
		mine []string
	}{
		{"credentialSegments", segments},
		{"keyFilePrefixes", keyFilePrefixes},
		{"credentialSuffixes", suffixes},
	} {
		if got := analyzerList(t, c.name); !slices.Equal(got, c.mine) {
			t.Errorf("%s in the analyzer differs from leakcheck's:\n analyzer %q\n leakcheck %q", c.name, got, c.mine)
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
