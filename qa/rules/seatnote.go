package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// seatNotePkg holds the records a seat's note is a field of, by its path below the module root.
const seatNotePkg = "internal/apply"

const seatNoteFix = " (project_seat_note_in_text): it is free text, and a message may be pasted into a shell; say that the seat has a note and where to read it"

// SeatNoteInText keeps a seat's note out of the messages the module builds.
var SeatNoteInText = &analysis.Analyzer{
	Name: "project_seat_note_in_text",
	Doc: `project_seat_note_in_text flags, in teamchat's module outside test files, the Note of an
apply.Member or an apply.MemberRequest put into a message: an argument of a formatting function
(one ending in a variadic ...any), of strconv's quoting, or an operand of a string
concatenation.

A note is free text. A message that repeats it in a command a person is told to run again is
pasted into a shell, and neither Go's quoting nor a JSON document's escapes are a shell's.

Not caught: a note copied to a variable, a parameter or another struct field first.

How to fix: say that there is a note and that member list shows it.`,
	Run:        perPass(runSeatNoteInText),
	ResultType: noResultType,
}

func runSeatNoteInText(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			var parts []ast.Expr
			switch n := n.(type) {
			case *ast.CallExpr:
				if isTextCall(pass, n) {
					parts = n.Args
				}
			case *ast.BinaryExpr:
				if n.Op == token.ADD {
					parts = []ast.Expr{n.X, n.Y}
				}
			}
			for _, e := range parts {
				if isSeatNote(pass, e) {
					pass.Reportf(e.Pos(), "a seat's note in a message%s", seatNoteFix)
				}
			}
			return true
		})
	}
}

// isTextCall is whether call formats or quotes its arguments into text.
func isTextCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	fn := calledFunc(pass, call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	if fn.Pkg().Path() == "strconv" {
		return true
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || !sig.Variadic() {
		return false
	}
	last, ok := sig.Params().At(sig.Params().Len() - 1).Type().(*types.Slice)
	if !ok {
		return false
	}
	elem, ok := last.Elem().Underlying().(*types.Interface)
	return ok && elem.Empty()
}

// isSeatNote is whether e is, or is a call's result made straight from, a seat's Note.
func isSeatNote(pass *analysis.Pass, e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		return e.Sel.Name == "Note" && isSeatRecord(pass.TypesInfo.TypeOf(e.X))
	case *ast.CallExpr:
		fn := calledFunc(pass, e)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "strings" {
			return false
		}
		for _, arg := range e.Args {
			if isSeatNote(pass, arg) {
				return true
			}
		}
	}
	return false
}

// isSeatRecord is whether t is apply.Member or apply.MemberRequest, or a pointer to one.
func isSeatRecord(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return (obj.Name() == "Member" || obj.Name() == "MemberRequest") && obj.Pkg() != nil && ownedBy(obj.Pkg().Path(), seatNotePkg)
}
