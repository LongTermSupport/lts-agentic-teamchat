package lxcline_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/host/lxc/lxcline"
	"github.com/LongTermSupport/lts-agentic-teamchat/host/lxc/lxcstate"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func fixtureLine(t *testing.T, kind lxcline.Kind, why string) lxcline.Line {
	t.Helper()
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	user, err := paths.ParseGuestUser("agent")
	if err != nil {
		t.Fatal(err)
	}
	box, err := paths.ParseContainerName("box-1")
	if err != nil {
		t.Fatal(err)
	}
	key := lxcstate.SeatID{Team: team, Checkout: "/srv/checkouts/thing", Seat: 1}.Key()
	return lxcline.Line{Kind: kind, Team: team, User: user, Container: box, Checkout: "/srv/checkouts/thing", Seat: 1, Key: key, Why: why}
}

// The kinds and the why are the host package's own values, so a consumer parsing `lxc apply`'s
// lines holds the program's names and not copies of them.
func TestTheKindsAndTheReachWhyAreTheHostPackagesOwn(t *testing.T) {
	if lxcline.Changed != lxc.Changed || lxcline.Skipped != lxc.Skipped || lxcline.Deferred != lxc.Deferred {
		t.Fatal("a kind differs from the host package's")
	}
	if lxcline.WhyReach != lxc.WhyReach || lxcline.WhyReach == "" {
		t.Fatalf("WhyReach = %q, want %q", lxcline.WhyReach, lxc.WhyReach)
	}
}

// A line prints as the program prints it: kind, team, user@container/repo-seat-key, why, tab
// separated.
func TestALinePrintsAsTheProgramPrintsIt(t *testing.T) {
	l := fixtureLine(t, lxcline.Deferred, lxcline.WhyReach)
	got := l.String()
	want := "DEFERRED\talpha\tagent@box-1/" + paths.LXCRepoLabel(l.Checkout) + "-1-" + l.Key.String() + "\t" + lxcline.WhyReach
	if got != want {
		t.Fatalf("String = %q, want %q", got, want)
	}
	fields := strings.Split(got, "\t")
	if len(fields) != 4 || fields[0] != "DEFERRED" || fields[1] != "alpha" || fields[3] != lxcline.WhyReach {
		t.Fatalf("fields %q", fields)
	}
}
