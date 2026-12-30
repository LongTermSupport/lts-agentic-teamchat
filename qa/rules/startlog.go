package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// linkPkg is the package of the link, whose keeper dispatch and hooks are the member's start path.
const linkPkg = "internal/member/link"

// startPathFunctions are the functions an error of the member's start path surfaces in: the
// non-ending functions of link.go, hooks.go, membership.go, opsignal.go and owed.go, and the engine's
// add of a team. Every other function of those files is in startPathOutOfScope with its reason, and
// a test fails for one that is in neither.
var startPathFunctions = startPath(
	linkPkg, "link.go: the link's start, its keeper dispatch and its recordings: a failure here leaves the seat looking healthy",
	"link.awaitLaunch", "link.awaitAdds", "link.dispatch", "link.add", "link.build", "link.writeRender", "link.recordRender", "link.reportStates",
).and(
	linkPkg, "owed.go: what the link owes the engine, the session's registration among it",
	"link.applyOwed", "link.giveAndRefresh", "link.giveOwed",
).and(
	linkPkg, "hooks.go: the hooks' answers, the first of which registers the session: a failure here is a seat that cannot receive",
	"link.preToolUse", "link.serveHook", "link.countUnusable", "link.answerHook", "link.tellSession", "link.sessionStart",
	"link.bareFrame", "link.prompt", "link.uncounted", "link.handover", "link.stop", "link.workLines", "link.floorLines",
	"link.judgeCall", "link.liaisonMark",
).and(
	linkPkg, "membership.go: the membership notice, told from the frame on",
	"link.announceTeams", "link.announce", "link.holdNotice", "link.owedMembership", "link.recordTold", "link.tellFrame",
).and(
	linkPkg, "opsignal.go: the operator's signal, told in the delivery loop's turn",
	"link.queueSignal", "link.drainSignals", "link.notice", "link.noticeOf", "link.holdSignalErr", "link.signal", "link.owedSignalLines",
).and(
	linkPkg, "verdictsource.go: the keeper's verdict as the link posts it: an unreadable verdict is returned, never only logged",
	"readVerdict", "link.verdictSource",
).and(
	teamchatEnginePkg, "teams.go: the engine's add of a team: a seat whose team could not start must show it",
	"Engine.Add", "Engine.load", "Engine.readBundle", "Engine.start", "Engine.checkMailAlone",
)

// startPathFile is the files of one package that make up the start path, whose every function is
// in startPathFunctions or in startPathOutOfScope.
type startPathFile struct {
	pkg    string
	names  []string
	reason string
}

// startPathOutOfScopeFiles are the files of the start-path packages that are deliberately outside
// the detector, each with why. A test fails for a file of those packages that is in neither table.
var startPathOutOfScopeFiles = []startPathFile{
	{
		pkg:    linkPkg,
		names:  []string{"holds.go", "keptholds.go"},
		reason: "the holds table and its one log, and holds.json, the record of holds kept across a restart: hold is the surfacing of a failure, which is told once for each distinct hold, and a record that cannot be read or written is itself shown as a hold (never logged and passed over), the rest being in memory",
	},
	{
		pkg:    linkPkg,
		names:  []string{"facts.go", "server.go", "proc.go", "parent.go", "stamp.go", "main.go", "observe.go"},
		reason: "after the start: a hook's peer chain and its request server, the /proc reading, the keeper's pidfd, the log stamp, the command's wiring and the hook observer's counting of outcomes, which answer a request, count or return an error to their caller",
	},
	{
		pkg: teamchatEnginePkg,
		names: []string{
			"alarm.go", "batch.go", "coalesce.go", "deliver.go", "deliverloop.go", "digest.go", "dropped.go", "engine.go", "failrecord.go", "firstcontact.go",
			"forgeholdfact.go", "hookview.go", "listline.go", "mailnotice.go", "markup.go", "notgivenfact.go", "outbox.go", "owe.go", "permalink.go", "points.go", "points_armed.go", "points_inert.go",
			"proof.go", "questionsend.go", "questionsverbs.go", "questionswrite.go", "receipts.go", "receiptwarn.go", "recv.go",
			"refusal.go", "relay.go", "render.go", "reply.go", "report.go", "restart.go", "roster.go", "send.go", "sender.go",
			"sentstatus.go", "serve.go", "status.go", "statuspace.go", "storewrite.go", "timeout.go",
		},
		reason: "the engine's work once a team is held (delivery, sends, status, questions, reports, the state goroutine): not the add of a team, whose errors are returned to the verb that asked",
	},
}

// startPathFiles are the files the scope is read from.
var startPathFiles = []startPathFile{
	{pkg: linkPkg, names: []string{"link.go", "hooks.go", "membership.go", "opsignal.go", "owed.go", "verdictsource.go"}},
	{pkg: teamchatEnginePkg, names: []string{"teams.go"}},
}

// startPathOutOfScope are the functions of those files that are deliberately outside the detector,
// each with why.
var startPathOutOfScope = startPath(
	linkPkg, "link.go: the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)",
	"Run", "link.run", "link.finish", "link.teardown", "link.stopReading", "link.closeFile", "link.send", "link.leave", "link.remove", "link.owed",
	"link.fail", "link.exitCode", "refuse", "link.logErr", "link.logf",
).and(
	linkPkg, "link.go: a function with no error to log, or the keeper's reader, whose error is the message dispatch handles",
	"newLink", "link.read", "link.tellClaude", "link.tellStarted", "link.heldToken", "link.onState", "link.onUnusable", "link.runtime", "wrapErr",
).and(
	linkPkg, "hooks.go: a pure function of a hook's view or text, or the hook that ends the session, with no error to log",
	"isHookOp", "answered", "hookEvent", "factsOf", "link.takeToken", "deref", "frameTeams", "stopDecision", "due", "totals", "pendingLine",
	"failureLines", "digestOf", "link.refusals", "link.sessionEnd", "endReason", "told", "strOrEmpty", "endJudged",
).and(
	linkPkg, "membership.go: the held teams' diff and its memory, pure or in memory, with no error to log",
	"link.onTeams", "link.noteFarewell", "link.setGeneration", "membership.snapshot", "link.changeNow", "framedCurrent", "newTold", "keepTold",
	"diffMembership", "tellTeam", "coordinatingFacts", "markDemoted", "diffGone", "newNonce",
).and(
	linkPkg, "opsignal.go: the keeper's word that a signal is taken, a message sent with nothing to log",
	"link.taken",
).and(
	linkPkg, "owed.go: the debt's own bookkeeping, in memory, with no error to log",
	"owed.session", "owed.taken", "owed.pending", "owed.restore", "cmpOr", "owed.unusableCounts", "owed.poke", "owed.take", "link.oweSession",
	"link.oweUnusable", "link.oweSecondClaude", "owed.secondClaude", "owed.takeSecond", "owed.restoreSecond",
).and(
	teamchatEnginePkg, "teams.go: a team's removal and the engine's shutdown, where an error has nothing left to reach, or a pure view of a held team",
	"held.shown", "held.pokeSender", "restoreHanded", "Engine.teamEnded", "Engine.Remove", "Engine.stop", "Engine.stopAndFlush", "Engine.drop", "droppedErr",
	"Engine.Shutdown", "Engine.EndTeams",
)

// startPathTable builds the table of startPathFunctions.
type startPathTable []allowance

// startPath is the table of the functions of pkg, each for reason.
func startPath(pkg, reason string, fns ...string) startPathTable {
	var t startPathTable
	for _, fn := range fns {
		t = append(t, allowance{pkg: pkg, fn: fn, reason: reason})
	}
	return t
}

// and is t with the functions of pkg, each for reason.
func (t startPathTable) and(pkg, reason string, fns ...string) startPathTable {
	return append(t, startPath(pkg, reason, fns...)...)
}

// StartErrorOnlyLogged flags an error of the start path that is logged and nothing more.
var StartErrorOnlyLogged = newStartErrorOnlyLogged(startPathFunctions)

func newStartErrorOnlyLogged(fns []allowance) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "project_start_error_only_logged",
		Doc: `project_start_error_only_logged flags, in the start-path functions named in the
startPathFunctions table of the rules package, an error that is only logged: a log call (logf,
logErr, fmt.Fprint* to a log writer, the log package) that is given an error and stands in a block
which does nothing else with it. Anything that acts on the error clears it: returning it, keeping or
joining it, counting it, setting state or an atomic flag that owes it, or calling on it.

A start-up step whose failure is logged and passed over leaves the member in a state that looks
healthy: a seat whose session or team was never registered shows online and receives nothing
(issue 112). The failure must be retried, returned, owed or surfaced in the seat's status.

How to fix: return the error, retry it with a bound, or record it where status and the
coordinator's notice read it; a log line may stay beside that, never instead of it.`,
		Run: perPass(func(pass *analysis.Pass) {
			runStartErrorOnlyLogged(pass, fns)
		}),
		ResultType: noResultType,
	}
}

const startErrorMessage = "an error of the start path is only logged (project_start_error_only_logged): retry it, return it, owe it or surface it"

func runStartErrorOnlyLogged(pass *analysis.Pass, fns []allowance) {
	for _, f := range pass.Files {
		if isTestFile(pass, f) {
			continue
		}
		for _, decl := range f.Decls {
			fn := funcName(decl)
			if fn == "" || !allowedIn(pass, fn, fns) {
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
