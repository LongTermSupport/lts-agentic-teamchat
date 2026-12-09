package lxcunit_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/host/lxc/lxcunit"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host/lxc/unit"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/v1names"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func fixtureSession(t *testing.T) lxcunit.Session {
	t.Helper()
	user, err := paths.ParseGuestUser("agent1")
	if err != nil {
		t.Fatal(err)
	}
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	return lxcunit.Session{User: user, Group: "agents", Home: "/srv/agent1", Checkout: "/srv/agent1/src/repo.1", Team: team, Seat: 2}
}

// The unit text is the unit package's own render, byte for byte, with one ExecStart=.
func TestTheUnitIsTheUnitPackagesOwnRender(t *testing.T) {
	s := fixtureSession(t)
	got, err := lxcunit.Render(s)
	if err != nil {
		t.Fatal(err)
	}
	want, err := unit.Render(s)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) || strings.Count(string(got), "ExecStart=") != 1 {
		t.Fatalf("render differs from the unit package's:\n%s", got)
	}
}

// A value outside its grammar is refused as the unit package refuses it.
func TestAValueOutsideItsGrammarIsRefused(t *testing.T) {
	s := fixtureSession(t)
	s.Home = "/srv/agent 1"
	if _, err := lxcunit.Render(s); err == nil {
		t.Fatal("a home with a space was rendered")
	}
}

// The seat document's path is the one the unit is checked against.
func TestTheSeatDocIsTheNamedDocument(t *testing.T) {
	if lxcunit.SeatDoc != v1names.LXCSeatDoc || lxcunit.SeatDoc == "" {
		t.Fatalf("SeatDoc = %q, want %q", lxcunit.SeatDoc, v1names.LXCSeatDoc)
	}
}
