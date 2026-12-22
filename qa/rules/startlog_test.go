package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// An error of the link's start path that is only logged is flagged: given straight to logErr, or
// in an if whose body logs and does nothing else; one the function returns, counts or acts on, a
// function declared out of the start path with //startpath:out and a reason, a file declared out
// with //startpath:out-file, and a function with no error to log, are not. A function is judged
// unless something in the code says it is out, and a marker with no reason is reported and its
// function or file still judged. A marker that stands where nothing reads it (in a body, after the
// first declaration, misspelt, of the wrong kind, on a type) is reported as stray.
func TestStartErrorOnlyLogged(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), newStartErrorOnlyLogged([]string{linkPkg}), "startlog/internal/member/link")
}
