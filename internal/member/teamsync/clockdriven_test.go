package teamsync

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Plan 00035: a test moves the fake clock in steps only through the driver or advanceClear, which
// wait for the requests in flight: the client's limit runs on that same clock. This check reads
// the Go source of the package's tests and names every advance of the fake clock inside a loop
// (a for, a range, or the function given to leakcheck.Poll) that is not the driver's own. It does
// not follow a call: an Advance in a function that a loop calls is not named.

// driverFunc is the one function whose loop may advance the fake clock in steps.
const driverFunc = "driveLooks"

// loopAdvances is "file:line" for each advance of the clock inside a for or range loop of src,
// outside the function named driverFunc. A source that does not parse is a failure of the check,
// so it is returned as a site that names the parse error.
func loopAdvances(name, src string) []string {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return []string{name + ": not parsed: " + err.Error()}
	}
	var sites []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name == driverFunc {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				sites = append(sites, advancesIn(fset, n)...)
				return false
			case *ast.CallExpr:
				if polls(v) {
					sites = append(sites, advancesIn(fset, n)...)
					return false
				}
			}
			return true
		})
	}
	return sites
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

// advancesIn is "file:line" for each call of a method named Advance anywhere under n.
func advancesIn(fset *token.FileSet, n ast.Node) []string {
	var sites []string
	ast.Inspect(n, func(m ast.Node) bool {
		call, ok := m.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Advance" {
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
	for _, name := range names {
		src, err := os.ReadFile(name)
		check(t, err)
		for _, site := range loopAdvances(name, string(src)) {
			t.Errorf("%s: a loop moves the fake clock without waiting for the requests in flight; use advanceClear", site)
		}
	}
}
