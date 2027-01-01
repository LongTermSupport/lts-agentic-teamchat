package teamsync

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Plan 00035: a test moves the fake clock in steps only through the driver or advanceClear, which
// wait for the requests in flight: the client's limit runs on that same clock. This check reads
// the Go source of the package's tests and names every advance of the fake clock inside a loop
// (a for, a range, or the function given to leakcheck.Poll) that is not the driver's own, the
// calls of a loop followed through the package's test functions.

// driverFunc is the one function whose loop may advance the fake clock in steps, and safeStep the
// one step a loop of a test takes.
const (
	driverFunc = "driveLooks"
	safeStep   = "advanceClear"
)

// loopAdvances is loopAdvancesAcross for one file.
func loopAdvances(name, src string) []string {
	return loopAdvancesAcross(map[string]string{name: src})
}

// loopAdvancesAcross is "file:line" for each advance of the clock inside a for or range loop of the
// sources, and for each call inside one of a function of theirs that advances it, itself or through
// its calls; driverFunc and safeStep are neither. Functions are told apart by name alone, so two of
// one name are read as one: a check that names too much, never too little. A source that does not
// parse is a failure of the check, so it is returned as a site that names the parse error.
func loopAdvancesAcross(sources map[string]string) []string {
	fset := token.NewFileSet()
	var sites []string
	var funcs []*ast.FuncDecl
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		file, err := parser.ParseFile(fset, name, sources[name], 0)
		if err != nil {
			sites = append(sites, name+": not parsed: "+err.Error())
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Body != nil && fn.Name.Name != driverFunc && fn.Name.Name != safeStep {
				funcs = append(funcs, fn)
			}
		}
	}
	movers := moversOf(fset, funcs)
	for _, fn := range funcs {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				sites = append(sites, movesIn(fset, n, movers)...)
				return false
			case *ast.CallExpr:
				if polls(v) {
					sites = append(sites, movesIn(fset, n, movers)...)
					return false
				}
			}
			return true
		})
	}
	return sites
}

// moversOf names the functions that advance the clock, themselves or through a call.
func moversOf(fset *token.FileSet, funcs []*ast.FuncDecl) map[string]bool {
	movers := map[string]bool{}
	for found := true; found; {
		found = false
		for _, fn := range funcs {
			if !movers[fn.Name.Name] && len(movesIn(fset, fn.Body, movers)) > 0 {
				movers[fn.Name.Name], found = true, true
			}
		}
	}
	return movers
}

// polls says whether call is leakcheck.Poll, whose function is run over and over: a loop.
func polls(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Poll" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "leakcheck"
}

// movesIn is "file:line" for each call anywhere under n of a method named Advance, or of a function
// named in movers.
func movesIn(fset *token.FileSet, n ast.Node, movers map[string]bool) []string {
	var sites []string
	ast.Inspect(n, func(m ast.Node) bool {
		call, ok := m.(*ast.CallExpr)
		if !ok {
			return true
		}
		var name string
		switch fun := call.Fun.(type) {
		case *ast.SelectorExpr:
			name = fun.Sel.Name
		case *ast.Ident:
			name = fun.Name
		}
		if name == "Advance" || movers[name] {
			pos := fset.Position(call.Pos())
			sites = append(sites, pos.Filename+":"+strconv.Itoa(pos.Line))
		}
		return true
	})
	return sites
}

func TestTheCheckNamesAnAdvanceInALoopOutsideTheDriver(t *testing.T) {
	const bad = `package p

func a() {
	for i := 0; i < 3; i++ {
		clk.Advance(verdictLook)
	}
}

func b() {
	for range xs {
		w.clk.Advance(verdictLook)
	}
}

func driveLooks() {
	for i := 0; i < 3; i++ {
		clk.Advance(verdictLook)
	}
}

func c() {
	clk.Advance(verdictLook)
}

func d() {
	for _, x := range xs {
		clk.Advance(mailRecheck)
	}
	for {
		clk.Advance(step)
	}
}

func e() {
	leakcheck.Poll(t, func() bool {
		clk.Advance(mailRecheck)
		return true
	})
}

func advanceClear() {
	clk.Advance(step)
}

func f() {
	for range xs {
		w.advanceClear(step)
	}
}
`
	got := strings.Join(loopAdvances("x_test.go", bad), " ")
	for _, want := range []string{"x_test.go:5", "x_test.go:11", "x_test.go:27", "x_test.go:30", "x_test.go:36"} {
		if !strings.Contains(got, want) {
			t.Errorf("the advance at %s in a loop is not named: %q", want, got)
		}
	}
	for _, not := range []string{"x_test.go:17", "x_test.go:22"} {
		if strings.Contains(got, not) {
			t.Errorf("%s is the driver's own loop or no loop, and is named: %q", not, got)
		}
	}
}

func TestASourceThatDoesNotParseIsASiteOfTheCheck(t *testing.T) {
	got := loopAdvances("x_test.go", "package p\nfunc (")
	if len(got) != 1 || !strings.Contains(got[0], "not parsed") {
		t.Errorf("a source that does not parse gave %q, want one site that says so", got)
	}
}

// Every test of the package moves the clock in steps through the driver or advanceClear.
func TestNoTestOfThePackageAdvancesTheClockInALoop(t *testing.T) {
	names, err := filepath.Glob("*_test.go")
	check(t, err)
	if len(names) == 0 {
		t.Fatal("no test file of the package was found to read")
	}
	sources := map[string]string{}
	for _, name := range names {
		src, err := os.ReadFile(name)
		check(t, err)
		sources[name] = string(src)
	}
	for _, site := range loopAdvancesAcross(sources) {
		t.Errorf("%s: a loop moves the fake clock without waiting for the requests in flight; use advanceClear", site)
	}
}

// An advance in a helper that a loop calls, itself or through another helper, is a loop's
// advance, in whichever file the helper stands.
func TestTheCheckFollowsTheCallsOfALoop(t *testing.T) {
	const loop = `package p

func a() {
	for range xs {
		w.outer()
	}
}

func b() {
	leakcheck.Poll(t, func() bool {
		inner()
		return true
	})
}

func once() {
	w.outer()
}

func c() {
	for range xs {
		w.advanceClear(step)
	}
}
`
	const helpers = `package p

func (w *world) outer() { inner() }

func inner() { clk.Advance(step) }

func (w *world) advanceClear(step int) { w.clk.Advance(step) }
`
	got := strings.Join(loopAdvancesAcross(map[string]string{"a_test.go": loop, "h_test.go": helpers}), " ")
	for _, want := range []string{"a_test.go:5", "a_test.go:11"} {
		if !strings.Contains(got, want) {
			t.Errorf("the call at %s reaches an advance and is not named: %q", want, got)
		}
	}
	for _, not := range []string{"a_test.go:18", "a_test.go:23"} {
		if strings.Contains(got, not) {
			t.Errorf("%s is no loop, or calls the safe step, and is named: %q", not, got)
		}
	}
}
