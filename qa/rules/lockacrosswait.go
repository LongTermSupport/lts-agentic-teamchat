package rules

import (
	"go/ast"
	"go/build"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// waitsFact marks a function whose body waits. It is a struct with an exported field because a
// fact crosses packages gob-encoded, and gob refuses a type with nothing exported.
type waitsFact struct{ Waits bool }

// AFact marks waitsFact as an analysis fact.
func (*waitsFact) AFact() {}

func (f *waitsFact) String() string { return "waits" }

// LockAcrossWait forbids a test holding a lock across a wait.
var LockAcrossWait = &analysis.Analyzer{
	Name: "project_lock_across_wait",
	Doc: `project_lock_across_wait flags, in a _test.go file, a lock held across a wait.

A test that holds a lock while it waits for something the code under test does after it calls
back into the test, where the callback needs the same lock, waits for ever: a deadlock between the
waiter and the thing it waits for, with no clock in it.

A lock is a call of Lock or RLock of the sync package (a Mutex, an RWMutex, an embedded one, a
sync.Locker) made as a statement, or a call of a function of the package whose body locks and
never unlocks. An unlock is a call of Unlock or RUnlock the same way, or of a function whose body
unlocks and never locks. A wait is a receive, a select with no default, a range over a channel, a
wait group's Wait (named, since the standard library's body is not read), or a call of a function
whose body waits. What a function's body waits for is read from its body, and carried across
packages as an analysis fact, so a new waiting helper is a wait with no list to edit: the fact is
the same wait test the package's own functions are judged by, run to a fixed point.

A hold ends only at an Unlock of the same lock as a statement in the Lock's block or an enclosing
block; when the Lock's block ends with none, the hold goes on into the enclosing block and into
the bodies of the other branches of the statement the block belongs to (not into the statement's
own head, which ran before), unless the block ends in a return; a deferred Unlock holds to the end
of the function. A function literal is judged as a function of its own; a wait in a literal that
is started, not called, is not a wait of the function that starts it. A wait is reported once, at
the earliest Lock still held across it.

The rule flags the hold, not the deadlock: a hold with a callback that never takes the lock is
reported too, since the fix (wait first, lock after) is always right. It errs towards a false
positive: a lock and a wait on different branches are reported when the unlock is in a later
block. It does not see a send (whether it waits depends on a capacity it does not know), a lock
held into the next iteration of a loop, a block that ends in a panic, a wait through a function
value or an interface method, or a wait in a package the run does not analyse, so a count of its
reports is a lower bound. The standard library's bodies are not read (a test's Fatal reaches a
receive deep inside it and is no wait a lock is held across), so its calls are waits only by the
one list in standardWaits (a wait group's Wait, a command's Wait, a test's and a benchmark's Run,
a sleep), and a for loop that calls runtime.Gosched is a wait too: a yield or a sleep in a loop is
polling, a wait by what its body does, which is how the kit's poll carries the fact,
matched by the type-checked callee, never by spelling; nothing is added to it without a fixture.
A fact is exported for a function of a non-test file only, since only those are imported.
Whether a package of another module (the kit's poll) carries the fact is decided by the
whole-tree run, not by the fixtures: the fixtures' stand-in is a model of it.

How to fix: wait first and take the lock only to read what was seen, or release the lock before
the wait.`,
	Run:        runLockAcrossWait,
	FactTypes:  []analysis.Fact{(*waitsFact)(nil)},
	ResultType: noResultType,
}

const lockAcrossWaitMessage = "lock held across a wait (project_lock_across_wait)"

// lockJudge holds what one package's judgement needs: the functions that wait, the helpers that
// return with a lock held or release one, and the waits already reported.
type lockJudge struct {
	pass      *analysis.Pass
	waiters   map[*types.Func]bool
	lockers   map[*types.Func]bool
	unlockers map[*types.Func]bool
	reported  map[token.Pos]bool
}

// lockFrame is one level of the walk: the statement list, the index of the statement the walk is
// in, and the child block it came from (nil for the list the Lock is in).
type lockFrame struct {
	list []ast.Stmt
	idx  int
	from ast.Node
}

// lockChild is a block nested in a statement.
type lockChild struct {
	list []ast.Stmt
	node ast.Node
}

func runLockAcrossWait(pass *analysis.Pass) (any, error) {
	j := &lockJudge{
		pass:      pass,
		waiters:   map[*types.Func]bool{},
		lockers:   map[*types.Func]bool{},
		unlockers: map[*types.Func]bool{},
		reported:  map[token.Pos]bool{},
	}
	if inStandardLibrary(pass) {
		return noResult{}, nil
	}
	j.classify()
	for _, f := range pass.Files {
		if !isTestFile(pass, f) {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Body != nil {
					j.walk(n.Body.List, nil)
				}
			case *ast.FuncLit:
				j.walk(n.Body.List, nil)
			}
			return true
		})
	}
	return noResult{}, nil
}

// classify finds the package's functions that wait (to a fixed point, so a helper of a helper
// counts), exports a fact for each, and finds those that return with a lock held or release one.
func (j *lockJudge) classify() {
	decls := map[*types.Func]*ast.FuncDecl{}
	for _, f := range j.pass.Files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fn, ok := j.pass.TypesInfo.Defs[fd.Name].(*types.Func); ok {
				decls[fn] = fd
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for fn, fd := range decls {
			if j.waiters[fn] {
				continue
			}
			if _, found := j.findWait(fd.Body, nil); found {
				j.waiters[fn] = true
				if !isTestFile(j.pass, j.fileOf(fd)) {
					j.pass.ExportObjectFact(fn, &waitsFact{Waits: true})
				}
				changed = false
			}
		}
	}
	for fn, fd := range decls {
		locks := j.callsSync(fd.Body, "Lock", "RLock")
		unlocks := j.callsSync(fd.Body, "Unlock", "RUnlock")
		switch {
		case locks && !unlocks:
			j.lockers[fn] = true
		case unlocks && !locks:
			j.unlockers[fn] = true
		}
	}
}

// fileOf is the file a declaration is in.
func (j *lockJudge) fileOf(fd *ast.FuncDecl) *ast.File {
	for _, f := range j.pass.Files {
		if f.Pos() <= fd.Pos() && fd.End() <= f.End() {
			return f
		}
	}
	return nil
}

// inStandardLibrary is whether the package is one of the standard library's: its bodies are not
// read, since a call such as a test's Fatal reaches a receive deep inside it and is not a wait
// anyone holds a lock across; the wait group's Wait is the one standard wait known by name.
func inStandardLibrary(pass *analysis.Pass) bool {
	if len(pass.Files) == 0 {
		return false
	}
	name := pass.Fset.File(pass.Files[0].Pos()).Name()
	root := filepath.Join(build.Default.GOROOT, "src") + string(filepath.Separator)
	return strings.HasPrefix(name, root)
}

// callsSync is whether the body calls a method of the sync package with one of the names.
func (j *lockJudge) callsSync(body ast.Node, names ...string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if _, ok := j.syncMethod(call, names...); ok {
				found = true
			}
		}
		return !found
	})
	return found
}

// syncMethod is the receiver expression of a call of a sync method with one of the names.
func (j *lockJudge) syncMethod(call *ast.CallExpr, names ...string) (ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	fn := j.callee(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sync" {
		return nil, false
	}
	for _, name := range names {
		if fn.Name() == name {
			return sel.X, true
		}
	}
	return nil, false
}

func (j *lockJudge) callee(call *ast.CallExpr) *types.Func {
	fn, ok := typeutil.Callee(j.pass.TypesInfo, call).(*types.Func)
	if !ok {
		return nil
	}
	return fn.Origin()
}

// walk finds the Locks of one function's statement lists and judges the hold of each.
func (j *lockJudge) walk(list []ast.Stmt, stack []lockFrame) {
	for i, s := range list {
		if key, pos, ok := j.lockStmt(s); ok {
			j.hold(key, pos, append(append([]lockFrame(nil), stack...), lockFrame{list: list, idx: i}))
		}
		for _, c := range lockChildren(s) {
			next := append(append([]lockFrame(nil), stack...), lockFrame{list: list, idx: i, from: c.node})
			j.walk(c.list, next)
		}
	}
}

// lockStmt is the lock a statement takes, as the text of the locked expression (empty for a call
// of a helper that returns with a lock held) and the position to report.
func (j *lockJudge) lockStmt(s ast.Stmt) (string, token.Pos, bool) {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return "", 0, false
	}
	call, ok := es.X.(*ast.CallExpr)
	if !ok {
		return "", 0, false
	}
	if recv, ok := j.syncMethod(call, "Lock", "RLock"); ok {
		return types.ExprString(recv), call.Pos(), true
	}
	if fn := j.callee(call); fn != nil && j.lockers[fn] {
		return "", call.Pos(), true
	}
	return "", 0, false
}

// unlocks is whether the call is an Unlock of the lock the key names (any lock for an empty key),
// or a call of a helper that releases one.
func (j *lockJudge) unlocks(call *ast.CallExpr, key string) bool {
	if recv, ok := j.syncMethod(call, "Unlock", "RUnlock"); ok {
		return key == "" || types.ExprString(recv) == key
	}
	fn := j.callee(call)
	return fn != nil && j.unlockers[fn]
}

// hold follows a lock from its statement to the end of the function, reporting the first wait it
// is held across. It goes outward frame by frame; a list that ends in a return does not go on.
func (j *lockJudge) hold(key string, pos token.Pos, stack []lockFrame) {
	for k := len(stack) - 1; k >= 0; k-- {
		f := stack[k]
		if k < len(stack)-1 {
			if p, found := j.siblingWait(f.list[f.idx], f.from); found {
				j.report(pos, p)
				return
			}
		}
		for _, s := range f.list[f.idx+1:] {
			if j.deferredUnlock(s, key) {
				continue
			}
			if j.unlockStmt(s, key) {
				return
			}
			if p, found := j.findWait(s, nil); found {
				j.report(pos, p)
				return
			}
		}
		if endsInReturn(f.list) {
			return
		}
	}
}

// endsInReturn is whether the list's last statement is a return.
func endsInReturn(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	_, ok := list[len(list)-1].(*ast.ReturnStmt)
	return ok
}

// siblingWait is the first wait in what the statement s runs after or beside its child block from
// has run: the else of an if whose body it came from, the bodies of the other clauses of a switch
// or select. The statement's own head (an if's init and condition, a switch's tag, a select's
// waiting) ran before the child and is not looked at.
func (j *lockJudge) siblingWait(s ast.Stmt, from ast.Node) (token.Pos, bool) {
	switch s := s.(type) {
	case *ast.IfStmt:
		if s.Else != nil && from == ast.Node(s.Body) {
			return j.findWait(s.Else, nil)
		}
	case *ast.SwitchStmt:
		return j.otherClauses(s.Body, from)
	case *ast.TypeSwitchStmt:
		return j.otherClauses(s.Body, from)
	case *ast.SelectStmt:
		return j.otherClauses(s.Body, from)
	}
	return 0, false
}

// otherClauses is the first wait in the bodies of the clauses of a switch or select other than
// the one the walk came from; a clause's own condition or receive is not looked at.
func (j *lockJudge) otherClauses(body *ast.BlockStmt, from ast.Node) (token.Pos, bool) {
	for _, c := range body.List {
		if ast.Node(c) == from {
			continue
		}
		for _, st := range clauseBody(c) {
			if p, found := j.findWait(st, nil); found {
				return p, true
			}
		}
	}
	return 0, false
}

func clauseBody(c ast.Stmt) []ast.Stmt {
	switch c := c.(type) {
	case *ast.CaseClause:
		return c.Body
	case *ast.CommClause:
		return c.Body
	}
	return nil
}

func (j *lockJudge) report(lockPos, waitPos token.Pos) {
	if j.reported[waitPos] {
		return
	}
	j.reported[waitPos] = true
	j.pass.Report(analysis.Diagnostic{Pos: lockPos, Message: lockAcrossWaitMessage})
}

func (j *lockJudge) unlockStmt(s ast.Stmt, key string) bool {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := es.X.(*ast.CallExpr)
	return ok && j.unlocks(call, key)
}

func (j *lockJudge) deferredUnlock(s ast.Stmt, key string) bool {
	d, ok := s.(*ast.DeferStmt)
	return ok && j.unlocks(d.Call, key)
}

// findWait is the position of the first wait in n, not looking into a function literal, a go or
// defer statement, or the node skip.
func (j *lockJudge) findWait(n ast.Node, skip ast.Node) (token.Pos, bool) {
	var at token.Pos
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if found || x == nil || x == skip {
			return false
		}
		switch x := x.(type) {
		case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
			return false
		case *ast.SelectStmt:
			at, found = j.selectWait(x, skip)
			return false
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				at, found = x.Pos(), true
			}
		case *ast.RangeStmt:
			if _, ok := j.pass.TypesInfo.TypeOf(x.X).Underlying().(*types.Chan); ok {
				at, found = x.Pos(), true
			}
		case *ast.ForStmt:
			if j.yieldsInLoop(x) {
				at, found = x.Pos(), true
			}
		case *ast.CallExpr:
			if j.callWaits(x) {
				at, found = x.Pos(), true
			}
		}
		return !found
	})
	return at, found
}

// selectWait judges a select: one with no default is a wait; one with a default waits only in the
// bodies of its clauses.
func (j *lockJudge) selectWait(s *ast.SelectStmt, skip ast.Node) (token.Pos, bool) {
	hasDefault := false
	for _, c := range s.Body.List {
		if cc, ok := c.(*ast.CommClause); ok && cc.Comm == nil {
			hasDefault = true
		}
	}
	if !hasDefault {
		return s.Pos(), true
	}
	for _, c := range s.Body.List {
		for _, st := range clauseBody(c) {
			if p, found := j.findWait(st, skip); found {
				return p, true
			}
		}
	}
	return 0, false
}

// callWaits is whether a call is a wait: a wait group's Wait, or a call of a function whose body
// waits (of this package, or of another that carries the fact).
func (j *lockJudge) callWaits(call *ast.CallExpr) bool {
	fn := j.callee(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	if inStandardPackage(fn.Pkg().Path()) {
		return isStandardWait(fn)
	}
	if j.waiters[fn] {
		return true
	}
	var fact waitsFact
	return fn.Pkg() != j.pass.Pkg && j.pass.ImportObjectFact(fn, &fact) && fact.Waits
}

// standardWaits is the one list of the standard library's waits known by name, as package path,
// receiver type and method: a wait group's Wait, a command's Wait, a test's and a benchmark's Run.
// The standard library's bodies are not read, so a wait is in this list or it is not seen.
var standardWaits = map[string]map[string][]string{
	"sync":    {"WaitGroup": {"Wait"}},
	"os/exec": {"Cmd": {"Wait"}},
	"testing": {"T": {"Run"}, "B": {"Run"}},
	"time":    {"": {"Sleep"}},
}

// loopMarkers are the calls that make a for loop a polling loop: a loop that yields is a wait by
// what its body does. A sleep is a wait on its own, so it is in standardWaits above, the same one
// list, and a yield is a wait only inside a loop, so it is here, for the loop test.
var loopMarkers = map[string]string{"runtime": "Gosched"}

// yieldsInLoop is whether a for loop's body (not a literal in it) calls a loop marker.
func (j *lockJudge) yieldsInLoop(loop *ast.ForStmt) bool {
	found := false
	ast.Inspect(loop.Body, func(n ast.Node) bool {
		switch c := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if fn := j.callee(c); fn != nil && fn.Pkg() != nil && loopMarkers[fn.Pkg().Path()] == fn.Name() {
				found = true
			}
		}
		return !found
	})
	return found
}

// inStandardPackage is whether the path is one the list names.
func inStandardPackage(path string) bool {
	_, ok := standardWaits[path]
	return ok
}

// isStandardWait is whether the type-checked callee is a method in the list.
func isStandardWait(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	if sig.Recv() == nil {
		for _, m := range standardWaits[fn.Pkg().Path()][""] {
			if m == fn.Name() {
				return true
			}
		}
		return false
	}
	recv := sig.Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	named, ok := recv.(*types.Named)
	if !ok {
		return false
	}
	for _, m := range standardWaits[fn.Pkg().Path()][named.Obj().Name()] {
		if m == fn.Name() {
			return true
		}
	}
	return false
}

// lockChildren are the blocks nested directly in a statement.
func lockChildren(s ast.Stmt) []lockChild {
	switch s := s.(type) {
	case *ast.BlockStmt:
		return []lockChild{{s.List, s}}
	case *ast.IfStmt:
		out := []lockChild{{s.Body.List, s.Body}}
		switch e := s.Else.(type) {
		case *ast.BlockStmt:
			out = append(out, lockChild{e.List, e})
		case *ast.IfStmt:
			out = append(out, lockChild{[]ast.Stmt{e}, e})
		}
		return out
	case *ast.ForStmt:
		return []lockChild{{s.Body.List, s.Body}}
	case *ast.RangeStmt:
		return []lockChild{{s.Body.List, s.Body}}
	case *ast.SwitchStmt:
		return clauseChildren(s.Body)
	case *ast.TypeSwitchStmt:
		return clauseChildren(s.Body)
	case *ast.SelectStmt:
		return clauseChildren(s.Body)
	case *ast.LabeledStmt:
		return []lockChild{{[]ast.Stmt{s.Stmt}, s.Stmt}}
	}
	return nil
}

func clauseChildren(body *ast.BlockStmt) []lockChild {
	var out []lockChild
	for _, c := range body.List {
		switch c := c.(type) {
		case *ast.CaseClause:
			out = append(out, lockChild{c.Body, c})
		case *ast.CommClause:
			out = append(out, lockChild{c.Body, c})
		}
	}
	return out
}
