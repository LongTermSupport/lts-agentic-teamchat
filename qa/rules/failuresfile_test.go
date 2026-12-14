package rules

import (
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The failed delivery record (Plan 00018) is read and written in one package, internal/failures,
// which validates every line because a seat directory can be mounted read-write into a
// container; the name of its file is Seat.Failures in paths. The fixtures are the ways another
// package reads the file itself: the method called, taken as a value, the file name spelt as a
// constant or joined onto a directory, in a test as well; and the clean forms beside them (the
// store's own path, a comment, another file name), with the two exempt packages, paths and
// internal/failures. They have a testdata root of their own, because the exemption is a package.
func TestFailuresFile(t *testing.T) {
	root := filepath.Join(analysistest.TestData(), "failuresfile")
	analysistest.Run(t, root, FailuresFile,
		"failfile/paths", "failfile/internal/failures", "failfile/internal/reader")
}
