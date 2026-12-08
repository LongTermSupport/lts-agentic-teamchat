package rules

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/seattext"
)

// seatTextTrees are the trees whose text a person reads at a reissue, a carry, a restore or a
// repair: teamchat-admin's operator text, with its reissue, carry and restore engines.
var seatTextTrees = []string{
	"internal/admin", "internal/reissue", "internal/carry", "internal/restore", "cmd/teamchat-admin",
}

// seatTextAllowances are the functions project_seat_number_text does not judge, each with its
// reason; the owner decides each row.
var seatTextAllowances = []allowance{}

// seatValue stands, in a string's template, for a value the program fills in.
const seatValue = seattext.Value

var (
	// A function that builds the rows or labels of a choice.
	rowBuilderRe = regexp.MustCompile(`(?i)(?:row|rows|choices|options|label)$`)
	// A printf verb, which a format fills in.
	printfVerbRe = regexp.MustCompile(`%[-+# 0-9.*]*[a-zA-Z]`)
)

const seatTextFix = " (project_seat_number_text): " + seattext.Fix

// SeatNumberText keeps a seat number out of the text a person is told to type or pick from.
var SeatNumberText = &analysis.Analyzer{
	Name: "project_seat_number_text",
	Doc: `project_seat_number_text flags, in teamchat-admin's operator text (the admin, reissue,
carry and restore trees and the teamchat-admin command), outside test files, a string (a literal,
a concatenation, or a format of a function whose name ends in f, with its arguments) that has a
person type or pick a seat:

  - a launch with the seat spelt out: --teams <seat>@, --teams SEAT@, --teams 2@, or a seat
    filled in before the @;
  - a seat placeholder anywhere: <seat>, SEAT@, S@T;
  - hand-to=<seat>, or seats conversation / seats model with a seat before an @;
  - --handle followed by a handle to type (filled in, or a placeholder, quoted or not): a handle
    carries the seat; one a command substitution supplies ("$(...)") is the machine's;
  - --seat followed by a seat number to type (not --seat next, which the serving side chooses);
  - --teams filled in by a value spelt as a seat, a ref, a list, a handle or a member;
  - in a function that builds a choice's rows or labels (its name ends in row, rows, choices,
    options or label): a row that labels a seat by its name ("seat " then a value), or shows a
    handle.

A string constant that fills a format is part of the text: --seat %s given the constant next is
--seat next.

Only a seat as the thing a person types or picks is the defect: a person never needs a seat
number, which only the machine knows. An info, progress or error line that names a seat for
diagnosis is not flagged, nor are keeper logs and agent-facing text (teamchat outside
teamchat-admin's trees), which no person is asked to act on.

Not caught: a seat list joined into an argv and printed whole; a row built outside a row builder;
help text and docs outside Go (embedded .txt, markdown).

How to fix: name the command by its team (--team <team>), which finds the seat, and show a seat
by its role and its last activity; supply a handle by a command substitution.`,
	Run:        perPass(runSeatNumberText),
	ResultType: noResultType,
}

func runSeatNumberText(pass *analysis.Pass) {
	if !slices.ContainsFunc(seatTextTrees, func(tree string) bool { return inTree(pass.Pkg.Path(), tree) }) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, d := range f.Decls {
			if allowedIn(pass, funcName(d), seatTextAllowances) {
				continue
			}
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					reportSeatTexts(pass, d.Body, rowBuilderRe.MatchString(d.Name.Name))
				}
			case *ast.GenDecl:
				reportSeatTexts(pass, d, false)
			}
		}
	}
}

// reportSeatTexts reports each outermost string under root that has a person type or pick a
// seat; rows is whether root builds a choice's rows.
func reportSeatTexts(pass *analysis.Pass, root ast.Node, rows bool) {
	ast.Inspect(root, func(n ast.Node) bool {
		e, isExpr := n.(ast.Expr)
		if !isExpr {
			return true
		}
		tmpl, operands, ok := seatTemplate(pass, e)
		if !ok {
			return true
		}
		names := make([]string, len(operands))
		for i, o := range operands {
			names[i] = types.ExprString(o)
		}
		if msg := seattext.Finding(tmpl, names, rows); msg != "" {
			pass.Reportf(e.Pos(), "%s%s", msg, seatTextFix)
		}
		return false
	})
}

// seatTemplate is the text e builds, with each filled-in value as seatValue, and those values in
// order; false for an expression that builds no text of its own.
func seatTemplate(pass *analysis.Pass, e ast.Expr) (string, []ast.Expr, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if s := stringConst(pass, e); s != nil {
			return *s, nil, true
		}
	case *ast.BinaryExpr:
		if e.Op == token.ADD && isString(pass, e) {
			x, xs := concatPart(pass, e.X)
			y, ys := concatPart(pass, e.Y)
			return x + y, append(xs, ys...), true
		}
	case *ast.CallExpr:
		return formatTemplate(pass, e)
	}
	return "", nil, false
}

// concatPart is one operand of a concatenation as template text.
func concatPart(pass *analysis.Pass, e ast.Expr) (string, []ast.Expr) {
	if s := stringConst(pass, e); s != nil {
		return *s, nil
	}
	switch inner := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		if inner.Op == token.ADD {
			if t, ops, ok := seatTemplate(pass, inner); ok {
				return t, ops
			}
		}
	case *ast.CallExpr:
		if t, ops, ok := formatTemplate(pass, inner); ok {
			return t, ops
		}
	}
	return seatValue, []ast.Expr{e}
}

// formatTemplate is a printf-style call's text: the call of a function whose name ends in f, its
// first constant string argument the format, and the arguments after it the values that fill it.
// A value that is itself a string constant is part of the text.
func formatTemplate(pass *analysis.Pass, call *ast.CallExpr) (string, []ast.Expr, bool) {
	if !strings.HasSuffix(calleeName(call), "f") {
		return "", nil, false
	}
	at := slices.IndexFunc(call.Args, func(a ast.Expr) bool { return stringConst(pass, a) != nil })
	if at < 0 {
		return "", nil, false
	}
	format := strings.ReplaceAll(*stringConst(pass, call.Args[at]), "%%", "")
	args := call.Args[at+1:]
	var filled []ast.Expr
	next := 0
	tmpl := printfVerbRe.ReplaceAllStringFunc(format, func(string) string {
		if next >= len(args) {
			return seatValue
		}
		arg := args[next]
		next++
		if s := stringConst(pass, arg); s != nil {
			return *s
		}
		filled = append(filled, arg)
		return seatValue
	})
	return tmpl, filled, true
}

// calleeName is the name of the function a call names, "" for a call through a value.
func calleeName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name
	case *ast.Ident:
		return fn.Name
	}
	return ""
}

// stringConst is the value of e when it is a constant string, nil otherwise.
func stringConst(pass *analysis.Pass, e ast.Expr) *string {
	tv, ok := pass.TypesInfo.Types[e]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return nil
	}
	s := constant.StringVal(tv.Value)
	return &s
}

// isString is whether e has a string type.
func isString(pass *analysis.Pass, e ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(e)
	if t == nil {
		return false
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}
