package rules

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/types/typeutil"
)

// LockAcrossWait forbids a test holding a lock across a wait.
var LockAcrossWait = &analysis.Analyzer{
	Name: "project_lock_across_wait",
	Doc: `project_lock_across_wait flags, in a _test.go file, a lock held across a wait.

A test that holds a lock while it waits for something the code under test does after it calls
back into the test, where the callback needs the same lock, waits for ever: a deadlock between the
waiter and the thing it waits for, with no clock in it.

A lock is a call of Lock or RLock of the sync package (a Mutex, an RWMutex, an embedded one, a
sync.Locker) made as a statement, or a call of a function of the package whose body locks and
never unlocks. A wait is a receive, a select with no default, a range over a channel, a wait
group's Wait, a call of a leakcheck Poll function, a call of a testwait function other than Done,
or a call of a function of the package that waits, one or two calls down. A hold ends only at an
Unlock of the same lock as a statement in the Lock's block or an enclosing block; when the Lock's
block ends with none, the hold goes on into the enclosing block (and into the other branches of
the statement the block belongs to), and a deferred Unlock holds to the end of the function. A
function literal is judged as a function of its own; a wait in a literal that is started, not
called, is not a wait of the function that starts it. A wait is reported once, at the earliest
Lock still held across it.

The rule flags the hold, not the deadlock: a hold with a callback that never takes the lock is
reported too, since the fix (wait first, lock after) is always right. It errs towards a false
positive: a lock and a wait on different branches are reported when the unlock is in a later
block. It does not see a wait in a function of another package, so a count of its reports is a
lower bound.

How to fix: wait first and take the lock only to read what was seen, or release the lock before
the wait.`,
	Run:        perPass(runLockAcrossWait),
	ResultType: noResultType,
}

const lockAcrossWaitMessage = "lock held across a wait (project_lock_across_wait)"

// lockJudge holds what one package's judgement needs: the functions that wait, the helpers that
// return with a lock held, and the waits already reported.
type lockJudge struct {
	pass     *analysis.Pass
	waiters  map[*types.Func]bool
	lockers  map[*types.Func]bool
	reported map[token.Pos]bool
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

func runLockAcrossWait(pass *analysis.Pass) {
	j := &lockJudge{
		pass:     pass,
		waiters:  map[*types.Func]bool{},
		lockers:  map[*types.Func]bool{},
		reported: map[token.Pos]bool{},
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
}

// classify finds the package's functions that wait (directly, then one call further down) and
// those that return with a lock held.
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
	for range 2 {
		next := map[*types.Func]bool{}
		for fn, fd := range decls {
			if _, found := j.findWait(fd.Body, nil); found {
				next[fn] = true
			}
		}
		for fn := range next {
			j.waiters[fn] = true
		}
	}
	for fn, fd := range decls {
		if j.callsSync(fd.Body, "Lock", "RLock") && !j.callsSync(fd.Body, "Unlock", "RUnlock") {
			j.lockers[fn] = true
		}
	}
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
	return fn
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

// unlocks is whether the call is an Unlock of the lock the key names (any lock for an empty key).
func (j *lockJudge) unlocks(call *ast.CallExpr, key string) bool {
	recv, ok := j.syncMethod(call, "Unlock", "RUnlock")
	return ok && (key == "" || types.ExprString(recv) == key)
}

// hold follows a lock from its statement to the end of the function, reporting the first wait it
// is held across.
func (j *lockJudge) hold(key string, pos token.Pos, stack []lockFrame) {
	for k := len(stack) - 1; k >= 0; k-- {
		f := stack[k]
		if k < len(stack)-1 {
			if p, found := j.findWait(f.list[f.idx], f.from); found {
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
	}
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
			return j.selectWait(x, skip, &at, &found)
		case *ast.UnaryExpr:
			if x.Op == token.ARROW {
				at, found = x.Pos(), true
			}
		case *ast.RangeStmt:
			if _, ok := j.pass.TypesInfo.TypeOf(x.X).Underlying().(*types.Chan); ok {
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
// bodies of its clauses. It returns whether the inspection goes on into the select.
func (j *lockJudge) selectWait(s *ast.SelectStmt, skip ast.Node, at *token.Pos, found *bool) bool {
	for _, c := range s.Body.List {
		if cc, ok := c.(*ast.CommClause); ok && cc.Comm == nil {
			for _, other := range s.Body.List {
				for _, st := range other.(*ast.CommClause).Body {
					if p, ok := j.findWait(st, skip); ok {
						*at, *found = p, true
						return false
					}
				}
			}
			return false
		}
	}
	*at, *found = s.Pos(), true
	return false
}

// callWaits is whether a call is a wait: a wait group's Wait, a poll, a testwait call other than
// Done, or a call of a function of the package that waits.
func (j *lockJudge) callWaits(call *ast.CallExpr) bool {
	fn := j.callee(call)
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	path := fn.Pkg().Path()
	switch {
	case path == "sync":
		return fn.Name() == "Wait" && isWaitGroupMethod(fn)
	case path == "leakcheck" || strings.HasSuffix(path, "/leakcheck"):
		return strings.HasPrefix(fn.Name(), "Poll")
	case path == "testwait" || strings.HasSuffix(path, "/testwait"):
		return fn.Name() != "Done"
	}
	return j.waiters[fn]
}

func isWaitGroupMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	return strings.HasSuffix(types.TypeString(sig.Recv().Type(), nil), "sync.WaitGroup")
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
