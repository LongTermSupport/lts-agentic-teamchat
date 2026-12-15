package rules

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// statfsStructs are the packages whose Statfs_t carries the counts of statfs(2).
var statfsStructs = []string{syscallPkg, "golang.org/x/sys/unix"}

const statfsFix = " (project_statfs_block_size): statfs(2) counts f_blocks, f_bfree and f_bavail in units of " +
	"f_frsize, the fragment size; f_bsize is only the preferred size of an I/O. Size the counts by Frsize " +
	"and refuse an Frsize of zero or less."

// StatfsBlockSize confines the Bsize of a statfs result to nowhere: a size of a filesystem comes
// from Frsize.
var StatfsBlockSize = &analysis.Analyzer{
	Name: "project_statfs_block_size",
	Doc: `project_statfs_block_size flags, in teamchat's module (its commands and tests included),
every read of the Bsize field of a syscall.Statfs_t or a golang.org/x/sys/unix Statfs_t.

statfs(2) counts a filesystem's blocks (f_blocks, f_bfree, f_bavail) in units of f_frsize, the
fragment size. f_bsize is the preferred size of an I/O. On a filesystem where the two differ, free
and total bytes sized by Bsize are wrong by their ratio: a health check reports room on a full disk,
or refuses work when there is room. The rule flags the field itself, not a product, because the
size reaches the count through a variable or a call's parameter and a rule that follows the
multiplication loses it.

A composite literal's key (Statfs_t{Bsize: 4096}) is not a read and is not flagged: a test gives a
Statfs_t a Bsize and a different Frsize to show the code sizes by the second.

How to fix: size the counts by Frsize, and refuse an Frsize of zero or less.`,
	Run:        perPass(runStatfsBlockSize),
	ResultType: noResultType,
}

func runStatfsBlockSize(pass *analysis.Pass) {
	if !inModule(pass.Pkg.Path()) {
		return
	}
	for _, f := range pass.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Bsize" {
				return true
			}
			if s, ok := pass.TypesInfo.Selections[sel]; ok && isStatfsStruct(s.Recv()) {
				pass.Reportf(sel.Sel.Pos(), "Bsize of a statfs result read%s", statfsFix)
			}
			return true
		})
	}
}

// isStatfsStruct is whether t, or what it points to, is a Statfs_t of one of statfsStructs.
func isStatfsStruct(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Name() != "Statfs_t" {
		return false
	}
	for _, path := range statfsStructs {
		if named.Obj().Pkg().Path() == path {
			return true
		}
	}
	return false
}
