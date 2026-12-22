package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// linkPkg is the package of the link, whose keeper dispatch and hooks are the member's start path.
const linkPkg = "internal/member/link"

// startPathPackages are the packages of the member's start path: the link, whose keeper dispatch and
// hooks start a seat, and the engine, whose add of a team is where a team's start fails. The detector
// judges every function of their non-test files, except one the code itself declares out with a
// marker (see markersOf).
var startPathPackages = []string{linkPkg, teamchatEnginePkg}

// startPathFunctions is startPathPackages as the rows the rules' scope declaration reads: one row a
// package, fn "*" for every function of it.
var startPathFunctions = startPathRows(startPathPackages)

func startPathRows(pkgs []string) []allowance {
	rows := make([]allowance, 0, len(pkgs))
	for _, pkg := range pkgs {
		rows = append(rows, allowance{pkg: pkg, fn: "*", reason: "every function of the package is judged, unless its code declares it out with //startpath:out"})
	}
	return rows
}

// The two markers that declare code out of the start path, each with a reason, each a line of its own:
//
//	//startpath:out <reason>       in a function's doc comment: that function is out
//	//startpath:out-file <reason>  in a comment before the file's first declaration: the file is out
//
// What is out is where an error has nowhere left to go: the link's end, the engine's shutdown, what
// answers a request or returns its error to a caller. The reason says which; the diff that adds a
// marker is where it is reviewed, and a count of the markers is pinned by a test.
const startMarkerPrefix = "//startpath:"

const (
	startOutKind     = "out"
	startOutFileKind = "out-file"
)

// startMarker is one //startpath: line: where it stands, the line itself and the reason after its kind.
type startMarker struct {
	pos    token.Pos
	text   string
	reason string
}

// startMarkers are the markers of one file: its file marker if any, its function markers by function,
// and the lines that start //startpath: and are malformed or stand where nothing reads them.
type startMarkers struct {
	file  *startMarker
	funcs map[*ast.FuncDecl]startMarker
	stray []startMarker
}

// parseStartMarker is the kind and marker of c when c is a //startpath: line.
func parseStartMarker(c *ast.Comment) (string, startMarker, bool) {
	rest, ok := strings.CutPrefix(c.Text, startMarkerPrefix)
	if !ok {
		return "", startMarker{}, false
	}
	kind, reason := rest, ""
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		kind, reason = rest[:i], strings.TrimSpace(rest[i+1:])
	}
	return kind, startMarker{pos: c.Pos(), text: c.Text, reason: reason}, true
}

// markersOf reads the markers of f. A function marker counts in the doc comment of a function; a file
// marker counts in a comment that is no function's doc and ends before the file's first declaration;
// every other //startpath: line is stray, never a silent no-op.
func markersOf(f *ast.File) startMarkers {
	m := startMarkers{funcs: map[*ast.FuncDecl]startMarker{}}
	docOf := map[*ast.CommentGroup]*ast.FuncDecl{}
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Doc != nil {
			docOf[fd.Doc] = fd
		}
	}
	firstDecl := f.End()
	if len(f.Decls) > 0 {
		firstDecl = f.Decls[0].Pos()
	}
	for _, group := range f.Comments {
		fd, isDoc := docOf[group]
		for _, c := range group.List {
			kind, marker, ok := parseStartMarker(c)
			if !ok {
				continue
			}
			switch {
			case kind == startOutKind && isDoc && m.funcs[fd].text == "":
				m.funcs[fd] = marker
			case kind == startOutFileKind && !isDoc && c.Pos() < firstDecl && m.file == nil:
				m.file = &marker
			default:
				m.stray = append(m.stray, marker)
			}
		}
	}
	return m
}

// StartErrorOnlyLogged flags an error of the start path that is logged and nothing more.
var StartErrorOnlyLogged = newStartErrorOnlyLogged(startPathPackages)

func newStartErrorOnlyLogged(pkgs []string) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "project_start_error_only_logged",
		Doc: `project_start_error_only_logged flags, in every function of the start-path packages
(startPathPackages of the rules package) that is not declared out of the start path, an error that is
only logged: a log call (logf, logErr, fmt.Fprint* to a log writer, the log package) that is given an
error and stands in a block which does nothing else with it. Anything that acts on the error clears
it: returning it, keeping or joining it, counting it, setting state or an atomic flag that owes it, or
calling on it.

A start-up step whose failure is logged and passed over leaves the member in a state that looks
healthy: a seat whose session or team was never registered shows online and receives nothing
(issue 112). The failure must be retried, returned, owed or surfaced in the seat's status.

A function where an error has nowhere left to go (the link's end, the engine's shutdown) is declared
out by a line //startpath:out <reason> in its doc comment, a file by //startpath:out-file <reason>
before its first declaration; a marker without a reason, or one that stands where it is not read, is
itself reported.

How to fix: return the error, retry it with a bound, or record it where status and the
coordinator's notice read it; a log line may stay beside that, never instead of it.`,
		Run: perPass(func(pass *analysis.Pass) {
			runStartErrorOnlyLogged(pass, pkgs)
		}),
		ResultType: noResultType,
	}
}

const startErrorMessage = "an error of the start path is only logged (project_start_error_only_logged): retry it, return it, owe it or surface it"

func runStartErrorOnlyLogged(pass *analysis.Pass, pkgs []string) {
	if !ownedByAny(pass.Pkg.Path(), pkgs) {
		return
	}
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		m := markersOf(f)
		for _, s := range m.stray {
			pass.Reportf(s.pos, "the marker %q is malformed or stands where it is not read (project_start_error_only_logged): //startpath:out <reason> in a function's doc comment, //startpath:out-file <reason> before the first declaration", s.text)
		}
		if m.file != nil {
			if m.file.reason != "" {
				continue
			}
			pass.Reportf(m.file.pos, "the //startpath:out-file marker has no reason (project_start_error_only_logged)")
		}
		for _, decl := range f.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || declaredOut(pass, m, fd) {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if list := statementList(n); list != nil {
					checkStatements(pass, list)
				}
				return true
			})
		}
	}
}

// declaredOut is whether fd is declared out of the start path by a marker with a reason; a marker
// without one is reported and fd is judged all the same.
func declaredOut(pass *analysis.Pass, m startMarkers, fd *ast.FuncDecl) bool {
	marker := m.funcs[fd]
	if marker.text == "" {
		return false
	}
	if marker.reason == "" {
		pass.Reportf(fd.Name.Pos(), "%s: the //startpath:out marker has no reason (project_start_error_only_logged)", funcName(fd))
		return false
	}
	return true
}

// statementList is the statements n holds directly, nil when n holds none.
func statementList(n ast.Node) []ast.Stmt {
	switch s := n.(type) {
	case *ast.BlockStmt:
		return s.List
	case *ast.CaseClause:
		return s.Body
	case *ast.CommClause:
		return s.Body
	}
	return nil
}

// checkStatements reports each log call of list that is given an error nothing in list acts on.
func checkStatements(pass *analysis.Pass, list []ast.Stmt) {
	for i, st := range list {
		call := logCall(st)
		if call == nil {
			continue
		}
		errArg, ok := errorArgument(pass, call)
		if !ok {
			continue
		}
		if _, isCall := errArg.(*ast.CallExpr); isCall || !actsOnError(pass, list, i, errArg) {
			pass.Reportf(call.Pos(), startErrorMessage)
		}
	}
}

// logCall is the call st is when st is a statement that only logs, else nil.
func logCall(st ast.Stmt) *ast.CallExpr {
	es, ok := st.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok || !isLogCall(call) {
		return nil
	}
	return call
}

// isLogCall is whether call writes a log line: the link's and the engine's logf and logErr, the log
// package, and fmt.Fprint* to a writer named for the log.
func isLogCall(call *ast.CallExpr) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name == "logf" || fun.Name == "logErr"
	case *ast.SelectorExpr:
		return isLogSelector(fun, call.Args)
	}
	return false
}

func isLogSelector(sel *ast.SelectorExpr, args []ast.Expr) bool {
	switch sel.Sel.Name {
	case "logf", "logErr":
		return true
	case "Printf", "Println", "Print":
		return isIdentNamed(sel.X, "log")
	case "Fprintf", "Fprintln", "Fprint":
		return isIdentNamed(sel.X, "fmt") && len(args) > 0 && namesLog(args[0])
	}
	return false
}

func isIdentNamed(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// namesLog is whether e is a writer named for the log: log, Log, or a field of that name.
func namesLog(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == "log" || x.Name == "Log"
	case *ast.SelectorExpr:
		return x.Sel.Name == "log" || x.Sel.Name == "Log"
	}
	return false
}

// errorArgument is the error the log call is given: an argument that is an error value, or one
// that is made from an error (its Error() string, or a fmt call formatting it).
func errorArgument(pass *analysis.Pass, call *ast.CallExpr) (ast.Expr, bool) {
	for _, a := range call.Args {
		if e, ok := errorIn(pass, a); ok {
			return e, true
		}
	}
	return nil, false
}

// errorIn is the error value e is or is made from: e itself, the receiver of its Error() call, or
// an error among the arguments of a fmt call that formats it.
func errorIn(pass *analysis.Pass, e ast.Expr) (ast.Expr, bool) {
	if isErrorValue(pass.TypesInfo.TypeOf(e)) {
		return e, true
	}
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	if sel.Sel.Name == "Error" && len(call.Args) == 0 && isErrorValue(pass.TypesInfo.TypeOf(sel.X)) {
		return sel.X, true
	}
	if isIdentNamed(sel.X, "fmt") {
		return errorArgument(pass, call)
	}
	return nil, false
}

// isErrorValue is whether t is an error: the predeclared error or a type that is one, never the
// untyped nil.
func isErrorValue(t types.Type) bool {
	if t == nil {
		return false
	}
	if b, ok := t.(*types.Basic); ok && b.Kind() == types.UntypedNil {
		return false
	}
	return types.AssignableTo(t, types.Universe.Lookup("error").Type())
}

// actsOnError is whether a statement of list other than the log call at index skip does something
// with the error errArg: uses it beyond a nil test or a log call (assigning it to the blank
// identifier is not a use), returns an error made from it, or changes state that owes it (a flag
// set, a count, an atomic Store, Add or Swap). A field set to something else, or another error
// returned, says nothing of this one.
func actsOnError(pass *analysis.Pass, list []ast.Stmt, skip int, errArg ast.Expr) bool {
	var obj types.Object
	if id, ok := errArg.(*ast.Ident); ok {
		obj = pass.TypesInfo.Uses[id]
	}
	for i, st := range list {
		if i == skip || logCall(st) != nil {
			continue
		}
		if stmtActs(pass, st, obj) {
			return true
		}
	}
	return false
}

// stmtActs is whether st acts on the error held in obj (nil when the error is not a variable): st
// itself returns an error made from it, sets a flag or records an atomic, or anything inside it
// uses obj beyond a nil test or a log call.
func stmtActs(pass *analysis.Pass, st ast.Stmt, obj types.Object) bool {
	switch x := st.(type) {
	case *ast.ReturnStmt:
		if returnsError(pass, x, obj) || returnsExitCode(pass, x) {
			return true
		}
	case *ast.AssignStmt:
		if redefines(pass, x, obj) {
			return false
		}
		if changesState(x.Lhs) && setsFlag(x.Rhs) {
			return true
		}
	case *ast.IncDecStmt:
		if changesState([]ast.Expr{x.X}) {
			return true
		}
	case *ast.ExprStmt:
		if call, ok := x.X.(*ast.CallExpr); ok && recordsState(call) {
			return true
		}
	}
	return endsLink(st) || showsToSession(pass, st) || usesError(pass, st, obj)
}

// linkEnders are the calls that end the link: its end of the session's teams, its refusal to run and
// the failure that ends it.
var linkEnders = []string{"finish", "refuse", "fail"}

// endsLink is whether st is, or returns, a call that ends the link.
func endsLink(st ast.Stmt) bool {
	var exprs []ast.Expr
	switch x := st.(type) {
	case *ast.ExprStmt:
		exprs = []ast.Expr{x.X}
	case *ast.ReturnStmt:
		exprs = x.Results
	}
	for _, e := range exprs {
		call, ok := e.(*ast.CallExpr)
		if ok && slices.Contains(linkEnders, calleeName(call)) {
			return true
		}
	}
	return false
}

// hooktextPkg is the package of the lines a hook says to the session.
const hooktextPkg = "internal/member/hooktext"

// showsToSession is whether st (an assignment, a return or a call) makes a line the session is told:
// a call of the hooktext package other than its empty answer.
func showsToSession(pass *analysis.Pass, st ast.Stmt) bool {
	switch st.(type) {
	case *ast.AssignStmt, *ast.ReturnStmt, *ast.ExprStmt:
	default:
		return false
	}
	shown := false
	ast.Inspect(st, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return !shown
		}
		fn, isFunc := pass.TypesInfo.Uses[sel.Sel].(*types.Func)
		shown = shown || isFunc && fn.Pkg() != nil && ownedBy(fn.Pkg().Path(), hooktextPkg) && fn.Name() != "Empty"
		return !shown
	})
	return shown
}

// returnsExitCode is whether r returns an exit code: a link that returns its exit code ends.
func returnsExitCode(pass *analysis.Pass, r *ast.ReturnStmt) bool {
	for _, e := range r.Results {
		if named, ok := pass.TypesInfo.TypeOf(e).(*types.Named); ok && named.Obj().Name() == "ExitCode" {
			return true
		}
	}
	return false
}

// usesError is whether st uses obj other than in a log call or a nil test.
func usesError(pass *analysis.Pass, st ast.Stmt, obj types.Object) bool {
	if obj == nil {
		return false
	}
	used := false
	ast.Inspect(st, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			return !allBlank(x.Lhs)
		case *ast.CallExpr:
			return !isLogCall(x)
		case *ast.BinaryExpr:
			return !isNilTest(x)
		case *ast.Ident:
			used = used || pass.TypesInfo.Uses[x] == obj
		}
		return !used
	})
	return used
}

// allBlank is whether every one of lhs is the blank identifier.
func allBlank(lhs []ast.Expr) bool {
	for _, l := range lhs {
		if !isIdentNamed(l, "_") {
			return false
		}
	}
	return true
}

// setsFlag is whether an assignment of rhs sets a flag: true, or an empty struct as a set's element.
func setsFlag(rhs []ast.Expr) bool {
	for _, r := range rhs {
		switch x := r.(type) {
		case *ast.Ident:
			if x.Name == "true" {
				return true
			}
		case *ast.CompositeLit:
			if st, ok := x.Type.(*ast.StructType); ok && len(st.Fields.List) == 0 {
				return true
			}
		}
	}
	return false
}

// redefines is whether a assigns obj itself, as `err := f()` or `x, err = f()` do.
func redefines(pass *analysis.Pass, a *ast.AssignStmt, obj types.Object) bool {
	if obj == nil {
		return false
	}
	for _, l := range a.Lhs {
		if id, ok := l.(*ast.Ident); ok && (pass.TypesInfo.Uses[id] == obj || pass.TypesInfo.Defs[id] == obj) {
			return true
		}
	}
	return false
}

// recordsState is whether call is an atomic Store, Add, Swap or CompareAndSwap: a flag or count set,
// not one cleared to nil.
func recordsState(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Store", "Add", "Swap", "CompareAndSwap":
		return len(call.Args) != 1 || !isNil(call.Args[0])
	}
	return false
}

// changesState is whether an assignment to one of lhs sets a field or an element: a variable local
// to the function says nothing.
func changesState(lhs []ast.Expr) bool {
	for _, l := range lhs {
		switch l.(type) {
		case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
			return true
		}
	}
	return false
}

func isNilTest(b *ast.BinaryExpr) bool {
	return (b.Op == token.NEQ || b.Op == token.EQL) && (isNil(b.X) || isNil(b.Y))
}

// returnsError is whether r returns an error value made from obj, or any error value when the
// logged error is not a variable (obj nil).
func returnsError(pass *analysis.Pass, r *ast.ReturnStmt, obj types.Object) bool {
	for _, e := range r.Results {
		if isErrorValue(pass.TypesInfo.TypeOf(e)) && (obj == nil || mentions(pass, e, obj)) {
			return true
		}
	}
	return false
}

// mentions is whether e uses obj.
func mentions(pass *analysis.Pass, e ast.Expr, obj types.Object) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && pass.TypesInfo.Uses[id] == obj {
			found = true
		}
		return !found
	})
	return found
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}
