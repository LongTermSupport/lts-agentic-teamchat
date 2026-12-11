package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// An error of the link's start path that is only logged is flagged: given straight to logErr, or
// in an if whose body logs and does nothing else; one the function returns, counts or acts on, and a
// function off the start path, are not.
func TestStartErrorOnlyLogged(t *testing.T) {
	fns := []allowance{
		{pkg: "internal/member/link", fn: "link.dispatch", reason: "the keeper's messages"},
		{pkg: "internal/member/link", fn: "link.add", reason: "a seat's team added"},
		{pkg: "internal/member/link", fn: "link.acts", reason: "the error acted on through its string"},
		{pkg: "internal/member/link", fn: "link.unrelated", reason: "the error with nothing acting on it"},
		{pkg: "internal/member/link", fn: "link.end", reason: "the link's end"},
		{pkg: "internal/member/link", fn: "link.lines", reason: "the lines the session is told"},
		{pkg: "internal/member/link", fn: "link.note", reason: "a log with no error"},
	}
	analysistest.Run(t, analysistest.TestData(), newStartErrorOnlyLogged(fns), "startlog/internal/member/link")
}

func TestEveryStartPathFunctionHasAReason(t *testing.T) {
	for _, a := range startPathFunctions {
		if a.reason == "" || a.pkg == "" || a.fn == "" {
			t.Errorf("start path function %+v needs a package, a function and a reason", a)
		}
	}
}
