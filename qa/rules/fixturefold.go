package rules

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strconv"
)

// foldConstantStrings returns src with each outermost constant string expression of file that is
// not already one literal replaced, in place, by its folded value as one literal quoted by the
// language's own quoting. Nothing else in src changes, so the keywords around a value (a key name, an
// assignment, a header) and its line are as written. The check holds no pattern: which folded value
// is a secret is the scanner's to say (Plan 00031).
func foldConstantStrings(fset *token.FileSet, file *ast.File, info *types.Info, src []byte) ([]byte, error) {
	type edit struct {
		from, to int
		text     string
	}
	var edits []edit
	var bad error
	ast.Inspect(file, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok || bad != nil {
			return bad == nil
		}
		tv, ok := info.Types[e]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
			return true
		}
		if _, whole := e.(*ast.BasicLit); whole {
			return false
		}
		from, to := fset.PositionFor(e.Pos(), false).Offset, fset.PositionFor(e.End(), false).Offset
		if from < 0 || to > len(src) || from > to {
			bad = fmt.Errorf("%s: the expression lies outside the source it was read from", fset.PositionFor(e.Pos(), false))
			return false
		}
		edits = append(edits, edit{from, to, strconv.Quote(constant.StringVal(tv.Value))})
		return false
	})
	if bad != nil {
		return nil, bad
	}
	slices.SortFunc(edits, func(a, b edit) int { return b.from - a.from })
	out := slices.Clone(src)
	for _, e := range edits {
		out = slices.Concat(out[:e.from], []byte(e.text), out[e.to:])
	}
	return out, nil
}
