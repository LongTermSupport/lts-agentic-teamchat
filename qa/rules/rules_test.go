package rules

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

// Each analyzer is proven alone against a fixture: every line the rule must flag carries a
// want comment, and the clean constructs beside them carry none, so a rule that fires too
// much or too little fails here. The fixtures reproduce the defects the tools actually hit.

func TestFakeClockCount(t *testing.T) {
	allow := []allowance{{pkg: "internal/countallowed", fn: "TestNothingWaits", reason: "claims nothing at all is armed"}}
	analysistest.Run(t, analysistest.TestData(), newFakeClockCount(allow), "fix/internal/fakeclock", "fix/internal/othertimers",
		"fix/internal/badcount", "fix/internal/countallowed")
}

func TestFakeClockSpan(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), FakeClockSpan, "fix/internal/longspan")
}

func TestTestConnRead(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), TestConnRead, "fix/internal/connread", "fix/internal/fakepeer")
}

// An allowance row excuses its one function and nothing else: fakeallowed's Box.accept is not
// judged, while a second unbounded read in the same package (another method) and a function of
// the same name on no receiver are; fakepeer, with no row, is judged whole.
func TestTestConnReadAllowance(t *testing.T) {
	allow := []allowance{{pkg: "internal/fakeallowed", fn: "Box.accept", reason: "the fixture's excused accept loop"}}
	analysistest.Run(t, analysistest.TestData(), newTestConnRead(allow), "fix/internal/fakeallowed", "fix/internal/fakepeer")
}

// The real table excuses exactly one site, the fake inbox's accept loop, and gives its reason.
func TestTestConnReadAllowancesAreOneRow(t *testing.T) {
	if len(connReadAllowances) != 1 {
		t.Fatalf("want one allowance row, got %d", len(connReadAllowances))
	}
	a := connReadAllowances[0]
	if a.pkg != "internal/member/fakeinbox" || a.fn != "Inbox.accept" || a.reason == "" {
		t.Fatalf("row %+v", a)
	}
}

func TestAllIsValid(t *testing.T) {
	if err := analysis.Validate(All()); err != nil {
		t.Fatal(err)
	}
	if got := len(All()); got != 35 {
		t.Fatalf("want 35 rules, got %d", got)
	}
}

func TestOwnedBy(t *testing.T) {
	cases := []struct {
		pkg, owner string
		want       bool
	}{
		{modulePath + "/internal/execx", "internal/execx", true},
		{"fix/internal/execx", "internal/execx", true},
		{modulePath + "/internal/execx_test", "internal/execx", true},
		{modulePath + "/internal/execx [" + modulePath + "/internal/execx.test]", "internal/execx", true},
		{modulePath + "/internal/notexecx", "internal/execx", false},
		{modulePath + "/internal/execx/sub", "internal/execx", false},
		{"github.com/x/internal/execx", "internal/execx", false},
		{"internal/execx", "internal/execx", false},
	}
	for _, c := range cases {
		if got := ownedBy(c.pkg, c.owner); got != c.want {
			t.Errorf("ownedBy(%q, %q) = %v, want %v", c.pkg, c.owner, got, c.want)
		}
	}
}
