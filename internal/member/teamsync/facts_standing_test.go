package teamsync

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00002 Task 1.8a: a verification reads from the roster whether this seat stands in for the
// declared primary, and whether the primary is returning, and nothing else makes a seat a stand-in.
func TestReadFactsSaysWhoASeatStandsInFor(t *testing.T) {
	a := proto.Anchors{Server: server, Team: teamName, MainRoom: "!main:" + server, Self: user(me)}
	primary, ok := proto.AgentHandle(user(coord), server)
	if !ok {
		t.Fatalf("no handle for %s", user(coord))
	}
	standing := func(mutate func(*proto.Roster)) proto.Roster {
		r := baseRoster()
		r.Members[user(coord)] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
		r.Members[user(me)] = proto.RosterMember{Role: proto.RoleCoordinator, HumanText: true}
		r.Failover = proto.Failover{Primary: user(coord), Standbys: []string{user(me)}}
		mutate(&r)
		return r
	}
	for _, c := range []struct {
		name      string
		mutate    func(*proto.Roster)
		standing  string
		returning bool
	}{
		{"a declared standby that leads", func(*proto.Roster) {}, primary.String(), false},
		{"with the primary returning", func(r *proto.Roster) { r.Failover.Returning = true }, primary.String(), true},
		{"the primary itself leading", func(r *proto.Roster) { r.Failover.Primary = user(me); r.Failover.Standbys = nil }, "", false},
		{"a coordinator that is no standby", func(r *proto.Roster) { r.Failover.Standbys = []string{user(peer)} }, "", false},
		{"a standby that is a worker", func(r *proto.Roster) {
			r.Members[user(me)] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
		}, "", false},
		{"a team that declares no standby", func(r *proto.Roster) { r.Failover = proto.Failover{} }, "", false},
		{"a worker whose coordinator is the declared standby", func(r *proto.Roster) {
			r.Members[user(me)] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
			r.Members[user(peer)] = proto.RosterMember{Role: proto.RoleCoordinator, HumanText: true}
			r.Failover.Standbys = []string{user(peer)}
		}, primary.String(), false},
		{"a worker whose coordinator is the declared primary", func(r *proto.Roster) {
			r.Members[user(me)] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
			r.Members[user(coord)] = proto.RosterMember{Role: proto.RoleCoordinator, HumanText: true}
		}, "", false},
		{"a worker whose coordinator is no declared standby", func(r *proto.Roster) {
			r.Members[user(me)] = proto.RosterMember{Role: proto.RoleWorker, HumanText: true}
			r.Members[user(peer)] = proto.RosterMember{Role: proto.RoleCoordinator, HumanText: true}
		}, "", false},
	} {
		f, note := readFacts(nil, standing(c.mutate), a)
		if note != "" {
			t.Errorf("%s: note %q", c.name, note)
		}
		if got := text(f.standingFor); got != c.standing || (f.standingFor == nil) != (c.standing == "") {
			t.Errorf("%s: standing for %q, want %q", c.name, got, c.standing)
		}
		if f.returning != c.returning {
			t.Errorf("%s: returning %t, want %t", c.name, f.returning, c.returning)
		}
	}
}
