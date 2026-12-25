package rules

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// buildTags names every tag of the //go:build line that heads a file, sorted and without
// repeats, so the file can be loaded again with them. A file with no such line has none. A
// constraint that does not parse is an error: there is no verdict on a file whose tags are unknown.
func buildTags(src []byte) ([]string, error) {
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package ") {
			return nil, nil
		}
		if !constraint.IsGoBuild(line) {
			continue
		}
		expr, err := constraint.Parse(line)
		if err != nil {
			return nil, fmt.Errorf("the build constraint %q does not parse: %w", line, err)
		}
		set := map[string]bool{}
		collectTags(expr, set)
		tags := make([]string, 0, len(set))
		for tag := range set {
			tags = append(tags, tag)
		}
		sort.Strings(tags)
		return tags, nil
	}
	return nil, nil
}

func collectTags(expr constraint.Expr, set map[string]bool) {
	switch e := expr.(type) {
	case *constraint.TagExpr:
		set[e.Tag] = true
	case *constraint.NotExpr:
		collectTags(e.X, set)
	case *constraint.AndExpr:
		collectTags(e.X, set)
		collectTags(e.Y, set)
	case *constraint.OrExpr:
		collectTags(e.X, set)
		collectTags(e.Y, set)
	}
}

// foldLiterals is the fold for a file no type-checked load reached: the string literals joined
// with + inside one expression become one literal, each replaced span keeping its lines. A name is
// not resolved (that needs types), so a value put together from named constants is not joined here.
// A file that does not parse is an error: it has no verdict.
func foldLiterals(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("the file does not parse: %w", err)
	}
	type edit struct {
		from, to int
		text     string
	}
	var edits []edit
	var walkErr error
	ast.Inspect(file, func(n ast.Node) bool {
		bin, ok := n.(*ast.BinaryExpr)
		if !ok || bin.Op != token.ADD {
			return true
		}
		joined, ok, err := joinedLiterals(bin)
		if err != nil {
			walkErr = err
			return false
		}
		if !ok {
			return true
		}
		from, to := fset.Position(bin.Pos()).Offset, fset.Position(bin.End()).Offset
		pad := strings.Repeat("\n", bytes.Count(src[from:to], []byte("\n")))
		edits = append(edits, edit{from, to, strconv.Quote(joined) + pad})
		return false
	})
	if walkErr != nil {
		return nil, walkErr
	}
	slices.SortFunc(edits, func(a, b edit) int { return b.from - a.from })
	out := slices.Clone(src)
	for _, e := range edits {
		out = append(out[:e.from], append([]byte(e.text), out[e.to:]...)...)
	}
	return out, nil
}

// joinedLiterals is the value of an expression made only of string literals joined with +.
func joinedLiterals(expr ast.Expr) (value string, ok bool, err error) {
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return joinedLiterals(e.X)
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false, nil
		}
		s, err := strconv.Unquote(e.Value)
		if err != nil {
			return "", false, fmt.Errorf("the literal %s does not unquote: %w", e.Value, err)
		}
		return s, true, nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false, nil
		}
		x, okx, err := joinedLiterals(e.X)
		if err != nil || !okx {
			return "", false, err
		}
		y, oky, err := joinedLiterals(e.Y)
		if err != nil || !oky {
			return "", false, err
		}
		return x + y, true, nil
	}
	return "", false, nil
}

// rawSummary counts the files that were not type checked by the reason, for the report.
func rawSummary(raw map[string]string) string {
	if len(raw) == 0 {
		return "no file was scanned as written"
	}
	counts := map[string]int{}
	for _, why := range raw {
		counts[why]++
	}
	reasons := make([]string, 0, len(counts))
	for why := range counts {
		reasons = append(reasons, why)
	}
	sort.Strings(reasons)
	parts := make([]string, 0, len(reasons))
	for _, why := range reasons {
		noun := "files"
		if counts[why] == 1 {
			noun = "file"
		}
		parts = append(parts, fmt.Sprintf("%d %s: %s", counts[why], noun, why))
	}
	return strings.Join(parts, "; ")
}
