package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// actingCoordinatorFields are the roster file's fields that name who acts as coordinator, and
// Returning, the marker that the primary is back and a stand-in is to hand back to it, and
// StandingFor, whom the acting standby stands in for.
var actingCoordinatorFields = []string{"Coordinator", "CoordinatorWanted", "Returning", "StandingFor"}

// actingCoordinatorWriters are where those fields may be written: the functions of a package
// ("*" is every function of it). internal/apply's assignActing is the one assigner, setReturning the
// one writer of the marker, its decoder reads the file, and internal/restore copies a whole record
// from a backup.
var actingCoordinatorWriters = map[string][]string{
	"internal/apply":   {"run.assignActing", "run.setReturning", "DecodeRosterFile"},
	"internal/restore": {"*"},
}

const actingCoordinatorMessage = "the roster's acting coordinator written outside the one function that assigns it (project_acting_coordinator_write): " +
	"change who acts in internal/apply's assignActing, so a standby's takeover and a hand-back cannot be undone or doubled by a second assigner"

// ActingCoordinatorWrite forbids writing the roster file's acting coordinator outside the one
// function that assigns it.
var ActingCoordinatorWrite = &analysis.Analyzer{
	Name: "project_acting_coordinator_write",
	Doc: `project_acting_coordinator_write flags, in a non-test file of teamchat's module, an assignment to
the Coordinator, CoordinatorWanted, Returning or StandingFor field of internal/apply's RosterFile, and a composite
literal that sets one, outside internal/apply's run.assignActing, run.setReturning and
DecodeRosterFile and outside internal/restore. The returning marker is the authority to hand the
role back to the primary: only the health tick's decision, made through the child's returning verb,
sets or withdraws it, and the hand-back clears it.

With a standby declared, the seat that acts as coordinator is not always the one the declaration
names, so who acts is decided from presence by one function and recorded before any write. A
second place that writes the field can promote the declared seat over a stand-in, or leave two
coordinators, and the next run cannot tell it was not the decision.

Not caught: a write through a copy of the field made by another type, and test files.

How to fix: make the change in assignActing, or, to copy a whole record, in internal/restore.`,
	Run:        perPass(runActingCoordinatorWrite),
	ResultType: noResultType,
}

func runActingCoordinatorWrite(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			if actingWriterAllowed(pass, funcName(decl)) {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				reportActingWrite(pass, n)
				return true
			})
		}
	}
}

// reportActingWrite reports n when it assigns an acting field of the roster file, or builds a
// roster file that sets one.
func reportActingWrite(pass *analysis.Pass, n ast.Node) {
	switch n := n.(type) {
	case *ast.AssignStmt:
		for _, lhs := range n.Lhs {
			if sel, ok := ast.Unparen(lhs).(*ast.SelectorExpr); ok && isActingField(pass, sel.X, sel.Sel.Name) {
				pass.Reportf(lhs.Pos(), "%s", actingCoordinatorMessage)
			}
		}
	case *ast.CompositeLit:
		for _, el := range n.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok && setsActingField(pass, n, kv) {
				pass.Reportf(kv.Pos(), "%s", actingCoordinatorMessage)
			}
		}
	}
}

// setsActingField is whether kv, an element of lit, sets an acting field of a roster file.
func setsActingField(pass *analysis.Pass, lit *ast.CompositeLit, kv *ast.KeyValueExpr) bool {
	key, isIdent := kv.Key.(*ast.Ident)
	return isIdent && isActingLiteral(pass, lit, key.Name)
}

// actingWriterAllowed is whether the function (named as an allowance row names it) of this package
// may write the field.
func actingWriterAllowed(pass *analysis.Pass, fn string) bool {
	for pkg, names := range actingCoordinatorWriters {
		if !ownedBy(pass.Pkg.Path(), pkg) {
			continue
		}
		for _, name := range names {
			if name == "*" || (fn != "" && name == fn) {
				return true
			}
		}
	}
	return false
}

func isActingFieldName(name string) bool {
	for _, f := range actingCoordinatorFields {
		if f == name {
			return true
		}
	}
	return false
}

// isRosterFile is whether t, or what it points to, is internal/apply's RosterFile.
func isRosterFile(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Name() == "RosterFile" && ownedBy(named.Obj().Pkg().Path(), "internal/apply")
}

// isActingField is whether x.name is one of the roster file's acting coordinator fields.
func isActingField(pass *analysis.Pass, x ast.Expr, name string) bool {
	t := pass.TypesInfo.TypeOf(x)
	return t != nil && isActingFieldName(name) && isRosterFile(t)
}

// isActingLiteral is whether lit builds a RosterFile and key is one of its acting fields.
func isActingLiteral(pass *analysis.Pass, lit *ast.CompositeLit, key string) bool {
	t := pass.TypesInfo.TypeOf(lit)
	return t != nil && isActingFieldName(key) && isRosterFile(t)
}
