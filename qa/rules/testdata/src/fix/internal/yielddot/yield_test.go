package yielddot

import (
	. "runtime"
	"testing"
)

var posted int

// A dot import names the yield by an identifier alone; it is the same wait.
func TestDotImportedYield(t *testing.T) {
	for posted < 1 {
		Gosched() // want `wait by a count of yields \(project_gosched_loop\)`
	}
}
