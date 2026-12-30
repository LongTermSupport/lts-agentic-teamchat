package apply

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.6: the roster the host derives names the declared primary and its standbys in the
// optional `failover` key, for the seats that are members; a team that declares no standby, or whose
// primary or every standby is not a member, writes no key.
func TestDeriveRosterNamesTheDeclaredFailover(t *testing.T) {
	w, team := switchWorld(t)
	r, err := DeriveRoster(w.file(t).roster, team, true)
	if err != nil {
		t.Fatalf("DeriveRoster: %v", err)
	}
	server := team.ServerName
	if r.Failover.Primary != proto.UserID(coord, server) || !slices.Equal(r.Failover.Standbys, []string{proto.UserID(other, server)}) || r.Failover.Returning {
		t.Fatalf("failover = %+v", r.Failover)
	}
}

// Plan 00002 Task 4.9: a member sees only the roster, so the roster carries the host's switch: a
// declared standby with the switch off writes no key, and the fence and the replay stay unarmed.
func TestDeriveRosterWritesNoFailoverWhileTheHostSwitchIsOff(t *testing.T) {
	w, team := switchWorld(t)
	r, err := DeriveRoster(w.file(t).roster, team, false)
	if err != nil {
		t.Fatalf("DeriveRoster: %v", err)
	}
	if r.DeclaresStandby() {
		t.Fatalf("a team whose host switch is off carries a failover: %+v", r.Failover)
	}
}

func TestDeriveRosterLeavesOutASeatThatIsNoMember(t *testing.T) {
	w, team := switchWorld(t)
	f := w.file(t).roster
	delete(f.Members, other)
	r, err := DeriveRoster(f, team, true)
	if err != nil {
		t.Fatalf("DeriveRoster: %v", err)
	}
	if r.Failover.Primary != "" || len(r.Failover.Standbys) != 0 {
		t.Fatalf("a standby that is no member is named: %+v", r.Failover)
	}
}

func TestDeriveRosterWritesNoFailoverForATeamWithNoStandby(t *testing.T) {
	w := newWorld(t)
	team := w.team(t)
	r, err := DeriveRoster(w.file(t).roster, team, true)
	if err != nil {
		t.Fatalf("DeriveRoster: %v", err)
	}
	if r.Failover.Primary != "" || len(r.Failover.Standbys) != 0 {
		t.Fatalf("a team with no standby has a failover: %+v", r.Failover)
	}
}
