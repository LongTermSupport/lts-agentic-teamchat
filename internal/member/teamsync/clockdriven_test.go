package teamsync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Plan 00035 Task 3.1: the one place a test moves the fake clock by looks is the driver. This
// check reads the package's test files, never runs them, and names every advance of the fake
// clock inside a loop that is not the driver's own function.

// driverFunc is the one function whose loop may advance the fake clock by looks.
const driverFunc = "driveLooks"

// loopAdvances is "file:line" for each call of Advance inside a for or range loop of src, outside
// the function named driverFunc. It is a declared stub until the tests below are red by their
// assertions.
func loopAdvances(_, _ string) []string {
	return nil
}

func TestTheCheckNamesAnAdvanceInALoopOutsideTheDriver(t *testing.T) {
	const bad = `package p

func a() {
	for i := 0; i < 3; i++ {
		clk.Advance(5)
	}
}

func b() {
	for range xs {
		w.clk.Advance(1)
	}
}

func driveLooks() {
	for i := 0; i < 3; i++ {
		clk.Advance(5)
	}
}

func c() {
	clk.Advance(5)
}
`
	got := strings.Join(loopAdvances("x_test.go", bad), " ")
	for _, want := range []string{"x_test.go:5", "x_test.go:11"} {
		if !strings.Contains(got, want) {
			t.Errorf("the advance at %s in a loop is not named: %q", want, got)
		}
	}
	for _, not := range []string{"x_test.go:17", "x_test.go:23"} {
		if strings.Contains(got, not) {
			t.Errorf("%s is the driver's own loop or no loop, and is named: %q", not, got)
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
