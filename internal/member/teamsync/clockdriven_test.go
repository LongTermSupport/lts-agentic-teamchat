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

// Plan 00035 Task 3.1: the one place a test moves the fake clock by looks is the driver. This
// check reads the package's test files, never runs them, and names every advance of the fake
// clock inside a loop that is not the driver's own function.

// driverFunc is the one function whose loop may advance the fake clock by looks.
const driverFunc = "driveLooks"

// loopAdvances is "file:line" for each call of Advance inside a for or range loop of src, outside
// the function named driverFunc. A source that does not parse is a failure of the check, so it is
// returned as a site that names the parse error.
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
			switch n.(type) {
			case *ast.ForStmt, *ast.RangeStmt:
				sites = append(sites, advancesIn(fset, n)...)
				return false
			}
			return true
		})
	}
	return sites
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
`
	got := strings.Join(loopAdvances("x_test.go", bad), " ")
	for _, want := range []string{"x_test.go:5", "x_test.go:11"} {
		if !strings.Contains(got, want) {
			t.Errorf("the advance by a look at %s in a loop is not named: %q", want, got)
		}
	}
	for _, not := range []string{"x_test.go:17", "x_test.go:22", "x_test.go:27", "x_test.go:30"} {
		if strings.Contains(got, not) {
			t.Errorf("%s is the driver's own loop, no loop or no look, and is named: %q", not, got)
		}
	}
}

func TestNoTestAdvancesTheFakeClockInALoopButTheDriver(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatalf("the test files could not be listed: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no test file was found, so the check read nothing")
	}
	var sites []string
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s could not be read: %v", f, err)
		}
		sites = append(sites, loopAdvances(f, string(src))...)
	}
	if len(sites) > 0 {
		t.Errorf("%d advances of the fake clock in a loop outside %s: %s",
			len(sites), driverFunc, strings.Join(sites, " "))
	}
}
