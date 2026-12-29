package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
)

const teamLogNotWhy = "this is what the team logged, not why"

// The team's log is named oldest first with the count of all its lines, and the text says that it
// is what the team logged and not why.
func TestTheTeamLogIsNamedOldestFirstWithItsCount(t *testing.T) {
	got := teamLogNamed("first line\nsecond line\nthird line\n", 5)
	for _, want := range []string{"3 lines logged", "the last 3, oldest first", teamLogNotWhy} {
		if !strings.Contains(got, want) {
			t.Errorf("the naming lacks %q:\n%s", want, got)
		}
	}
	first := strings.Index(got, "first line")
	second := strings.Index(got, "second line")
	third := strings.Index(got, "third line")
	if first < 0 || first >= second || second >= third {
		t.Errorf("the lines are not named oldest first (at %d, %d, %d):\n%s", first, second, third, got)
	}
}

// Only the last lines are named when there are more, and the count is of all of them.
func TestOnlyTheLastLinesOfTheTeamLogAreNamedWhenThereAreMore(t *testing.T) {
	got := teamLogNamed("l1\nl2\nl3\nl4\nl5\nl6\n", 2)
	for _, want := range []string{"6 lines logged", "the last 2, oldest first", "l5", "l6"} {
		if !strings.Contains(got, want) {
			t.Errorf("the naming lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "l4") {
		t.Errorf("a line before the last two is named:\n%s", got)
	}
}

// A team that logged nothing is said to have logged nothing, not named as a list with no lines.
func TestATeamThatLoggedNothingIsSaidSo(t *testing.T) {
	got := teamLogNamed("", 4)
	for _, want := range []string{"0 lines logged", teamLogNotWhy} {
		if !strings.Contains(got, want) {
			t.Errorf("the naming lacks %q:\n%s", want, got)
		}
	}
}

// The wait for a session error that ran out names the healths it saw and the team's log, so the
// next red says what the team said after the clock moved.
func TestTheWaitForASessionErrorThatRanOutNamesTheTeamLog(t *testing.T) {
	over := make(chan struct{})
	close(over)
	healths := func() []team.Health { return []team.Health{{}} }
	teamLog := func() string { return "one\ntwo\n" }
	err := sessionErrorWithin(over, healths, make(chan struct{}), teamLog)
	if err == nil {
		t.Fatal("the wait found a session error in a health with none")
	}
	wants := []string{"no session error in", "2 lines logged", "one", "two", teamLogNotWhy}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the failure lacks %q:\n%v", want, err)
		}
	}
}

// A health with a session error ends the wait without an error.
func TestAHealthWithASessionErrorEndsTheWait(t *testing.T) {
	over := make(chan struct{})
	healths := func() []team.Health { return []team.Health{{}, {SessionErr: "the request ran out"}} }
	teamLog := func() string { return "" }
	if err := sessionErrorWithin(over, healths, make(chan struct{}), teamLog); err != nil {
		t.Fatalf("the wait failed with a session error in the health: %v", err)
	}
}
