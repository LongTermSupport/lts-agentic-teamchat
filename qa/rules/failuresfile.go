package rules

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// failuresFileName is the failed delivery record's file name, as paths.Seat.Failures gives it.
const failuresFileName = "failures.jsonl"

const failuresFileFix = " (project_failures_file): the record is read and written by internal/failures alone, which validates each line because a seat directory can be mounted read-write into a container; read it through failures.Collect or failures.Load (the verb is `teamchat failures`), write it through state.StoreWriter.AddFailures"

// FailuresFile confines the failed delivery record's file to its package.
var FailuresFile = &analysis.Analyzer{
	Name: "project_failures_file",
	Doc: `project_failures_file flags, in every package of teamchat's module but paths and
internal/failures, a use of the method paths.Seat.Failures (a call, or the method taken as a
value) and a constant string expression whose value contains "failures.jsonl".

The failed delivery record (Plan 00018, issue 131) is the file a local consumer learns of a
failed delivery from. Its seat directory can be mounted read-write into a container, so every
line of it is untrusted: internal/failures validates each line against the team, the seat ID
grammar, the reason, the time and the line's size, bounds the file and the record count, and
names what it drops. A second reader of the file would trust lines the first does not, and a
second writer would break its one-record-per-(item, seat) and time order. The verb is the one
interface; the package is the one implementation.

Test files are judged too: a test of another package that reads the file by its name proves
nothing the package's own tests do not, and a path spelt in a test is the path a later reader
copies.

Not caught: the name built at run time from parts that are not constants; a file reached by
listing the seat directory; and code in another language.

How to fix: collect through failures.Collect or failures.Load, and write through
state.StoreWriter.AddFailures; never open the file.`,
	Run:        perPass(runFailuresFile),
	ResultType: noResultType,
}

func runFailuresFile(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) || ownedBy(pass.Pkg.Path(), "paths") || ownedBy(pass.Pkg.Path(), "internal/failures") {
		return
	}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if isSeatFailures(pass, n) {
					pass.Reportf(n.Sel.Pos(), "the failed delivery record file is named outside internal/failures%s", failuresFileFix)
				}
			case ast.Expr:
				if _, ident := n.(*ast.Ident); ident {
					return true
				}
				tv, ok := pass.TypesInfo.Types[n]
				if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
					return true
				}
				if strings.Contains(constant.StringVal(tv.Value), failuresFileName) {
					pass.Reportf(n.Pos(), "the failed delivery record file is named outside internal/failures%s", failuresFileFix)
				}
				return false
			}
			return true
		})
	}
}

// isSeatFailures is whether sel is the method Failures of paths.Seat.
func isSeatFailures(pass *analysis.Pass, sel *ast.SelectorExpr) bool {
	fn, ok := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
	return ok && fn.Name() == "Failures" && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), "paths")
}
