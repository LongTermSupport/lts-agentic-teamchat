// Package rules holds ccy's project rules (Defence Before Fix): go/analysis analyzers for the
// defect classes the ccy-teams and ccy-sessions ports hit. Each is proven alone on a fixture
// reproducing the defect (testdata) and run over this module by go-qa, which loads the driver
// that registers All (qa/go-qa.toml, [analyzers]).
//
// The tables below are the rules' data: which package owns which seam, and the narrow, reasoned
// exceptions. Nothing is suppressed in the code under check.
package rules

import (
	"go/ast"
	"go/types"
	pathpkg "path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// noResult is what every rule hands the analysis framework: the rules only report.
type noResult struct{}

var noResultType = reflect.TypeFor[noResult]()

// perPass adapts a reporting function to an analyzer's Run.
func perPass(run func(*analysis.Pass)) func(*analysis.Pass) (any, error) {
	return func(pass *analysis.Pass) (any, error) {
		run(pass)
		return noResult{}, nil
	}
}

// All is every rule, in the order the driver registers them.
func All() []*analysis.Analyzer {
	return []*analysis.Analyzer{
		LifecycleTurn, KeeperLogBarrier, FakeClockCount, AgentBranch, TransportHome, HostnameRead,
		ProblemErrorText, TestConnRead, RoomDefault, CoordinatorAbsence, IdentityFold, InboxSocketDir,
		ClassWithoutDetail, FloorByTime, QuestionsItem, LedgerBuilt, SeatHoldUnrecorded,
		ForeignStrictParse, RefusalReasonText, QuestionUnresolved, StoreRefusalLost,
		PendingLossUnsettled, MemoryAheadOfStore, TrustClassUnproven, MultipartSendUnchecked,
		MessagesLoop, SeatNumberText, TestWaitUnbounded, FakeClockSpan, TestWaitShort,
		RoleLiteral, RoleBranch, StartErrorOnlyLogged, TokenBoardLeak, FailuresFile, StatfsBlockSize,
		ActingCoordinatorWrite, GoschedLoop, LockAcrossWait, LeakCheckOnce,
		SeatNoteInText, TeamCommand,
	}
}

// modulePath is teamchat's module, the one the rules judge. Every owner, scope and allowance row
// names a package by its path below it ("member/state", "internal/member/keeper").
const modulePath = "github.com/LongTermSupport/lts-agentic-teamchat"

// qaModulePath is the QA module below the root (the rules and their driver): go-qa runs the
// analyzers over it too, and the rules judge teamchat, not themselves.
const qaModulePath = modulePath + "/qa"

// fixtureRoots are the roots the analysistest fixtures under testdata stand the module at, so the
// fixtures and the real module share the tables. A fixture package outside every root (other/...)
// is outside the module.
var fixtureRoots = []string{
	"fix", "failfile", "ledger", "memahead", "messagesloop", "multipart", "pendingloss", "qitem", "qres",
	"seathold/bad", "seathold/good", "seathold/late", "startlog", "storeadd", "trustclass",
}

// basePackage is the package path without its test variant: "p [p.test]" and "p_test" are p.
func basePackage(pkgPath string) string {
	path := pkgPath
	if i := strings.IndexByte(path, ' '); i >= 0 {
		path = path[:i]
	}
	return strings.TrimSuffix(path, "_test")
}

// moduleRel is the package's path below the module root ("" for the root itself), and whether
// the package is in the module (or a fixture's stand-in for it) at all.
func moduleRel(pkgPath string) (string, bool) {
	path := basePackage(pkgPath)
	if path == qaModulePath || strings.HasPrefix(path, qaModulePath+"/") {
		return "", false
	}
	for _, root := range append([]string{modulePath}, fixtureRoots...) {
		if path == root {
			return "", true
		}
		if rel, ok := strings.CutPrefix(path, root+"/"); ok {
			return rel, true
		}
	}
	return "", false
}

// ownedBy is whether the package (the test variants of it included) is owner, a path below the
// module root: anchored at the root, so "state" is never also "member/state".
func ownedBy(pkgPath, owner string) bool {
	rel, ok := moduleRel(pkgPath)
	return ok && rel == owner
}

// inModule is whether the package (the test variants of it included) is in teamchat's module.
func inModule(pkgPath string) bool {
	_, ok := moduleRel(pkgPath)
	return ok
}

// inTree is whether the package (the test variants of it included) is the module's tree, a path
// below the module root, or a package below it.
func inTree(pkgPath, tree string) bool {
	rel, ok := moduleRel(pkgPath)
	return ok && (rel == tree || strings.HasPrefix(rel, tree+"/"))
}

// inFile is whether f is the file, a path below the module root: the file of that name in the
// package that owns its directory, and no other.
func inFile(pass *analysis.Pass, f *ast.File, file string) bool {
	dir, name := pathpkg.Split(file)
	return ownedBy(pass.Pkg.Path(), strings.TrimSuffix(dir, "/")) &&
		filepath.Base(pass.Fset.Position(f.Pos()).Filename) == name
}

// ownedByAny is whether the package path is any of the owners.
func ownedByAny(pkgPath string, owners []string) bool {
	return slices.ContainsFunc(owners, func(o string) bool { return ownedBy(pkgPath, o) })
}

// funcName is the name an allowance row uses for a declaration: "func" or "Type.method",
// and "" for a package-level declaration that is not a function.
func funcName(decl ast.Decl) string {
	fd, ok := decl.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	recv := fd.Recv.List[0].Type
	if star, isStar := recv.(*ast.StarExpr); isStar {
		recv = star.X
	}
	if idx, isIdx := recv.(*ast.IndexExpr); isIdx {
		recv = idx.X
	}
	if id, isIdent := recv.(*ast.Ident); isIdent {
		return id.Name + "." + fd.Name.Name
	}
	return fd.Name.Name
}

// isTestFile is whether the file is a _test.go file.
func isTestFile(pass *analysis.Pass, f *ast.File) bool {
	return strings.HasSuffix(filepath.Base(pass.Fset.Position(f.Pos()).Filename), "_test.go")
}

// calledFunc is the function a call expression calls, or nil for a conversion, a builtin or
// a call through a value.
func calledFunc(pass *analysis.Pass, call *ast.CallExpr) *types.Func {
	var id *ast.Ident
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		id = fn.Sel
	case *ast.Ident:
		id = fn
	default:
		return nil
	}
	f, ok := pass.TypesInfo.Uses[id].(*types.Func)
	if !ok {
		return nil
	}
	return f
}

// isPkgFunc is whether f is the package-level function pkgPath.name (not a method).
func isPkgFunc(f *types.Func, pkgPath, name string) bool {
	if f == nil || f.Pkg() == nil || f.Pkg().Path() != pkgPath || f.Name() != name {
		return false
	}
	sig, ok := f.Type().(*types.Signature)
	return ok && sig.Recv() == nil
}
