package reader

import (
	"testing"

	"failfile/paths"
)

func TestDirect(t *testing.T) {
	var s paths.Seat
	if s.Failures() == "" { // want `the failed delivery record file is named outside`
		t.Fatal("no path")
	}
}
