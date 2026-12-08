package rolegood

import "testing"

// A test spells the expected role: the oracle the constants are checked against.
func TestSpelled(t *testing.T) {
	if Assigned() != "coordinator" {
		t.Fatal("role")
	}
}
