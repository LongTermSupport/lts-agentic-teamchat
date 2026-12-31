package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The `restart` verb (Plan 00013 Task 2.1): the coordinator's request for one seat of its team,
// posted to the meta room alone, judged on send by proto.JudgeRestart on the verified roster.

// metaRoomOf is the meta room restartRoster names.
func metaRoomOf() string { return "!" + strings.Repeat("m", 43) }

// restartRoster is coordinatorRoster with a meta room: this member (agent 1) coordinates, agent 2
// is a worker and agent 3 is a worker.
func restartRoster(id paths.TeamID) proto.Roster {
	r := coordinatorRoster(id)
	r.Rooms.Meta = metaRoomOf()
	return r
}

func (w *world) askRestart(tm *paths.TeamID, seat string) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpRestart, wire.RestartArgs{Team: tm, Seat: seat}, nil)
}

// restartPosted is a restart answered posted, in the meta room: its event id.
func restartPosted(t *testing.T, a answer) string {
	t.Helper()
	s := sentOf(t, a)
	if s.Queued || s.ID == nil || s.Room != proto.PurposeMeta {
		t.Fatalf("the restart was not posted to the meta room: %+v", s)
	}
	return *s.ID
}

// A coordinator's request for a worker, by its full handle or its short name, is posted to the
// meta room and no other, as the typed request's content exactly.
func TestRestartIsPostedToTheMetaRoom(t *testing.T) {
	for _, seat := range []string{"repo.2", "repo.2+site.podman"} {
		t.Run(seat, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.sendingUnder(ops, w.newStore(ops), restartRoster(ops))
			restartPosted(t, w.askRestart(&ops, seat))
			if got := f.notices.sentRooms(); !slices.Equal(got, []string{metaRoomOf()}) {
				t.Fatalf("%s: the request went to %v, want the meta room alone", seat, got)
			}
			want, err := proto.RestartRequestContent(proto.RestartRequest{Target: agent(ops, 2)})
			check(t, err)
			if got := string(lastContent(t, f)); got != string(want.Compact()) {
				t.Errorf("%s: the PUT's content\n got %s\nwant %s", seat, got, want.Compact())
			}
			s := w.store(ops)
			if len(s.Outbox.Sending) != 0 || s.Outbox.LastSent != nil || len(s.Outbox.Pings) != 0 {
				t.Errorf("%s: a restart touched main's bookkeeping: %+v", seat, s.Outbox)
			}
		})
	}
}

// Each refusal is the send's own and charges nothing: a worker's request, the coordinator's own
// seat, a name that is no member, a human, and a roster with no meta room. The check's name is in
// the message.
func TestRestartRefusals(t *testing.T) {
	ops := tid(t, "ops")
	noMeta := coordinatorRoster(ops)
	for name, c := range map[string]struct {
		roster proto.Roster
		seat   string
		code   string
		named  string
	}{
		"a worker sends":       {sendRoster(ops), "repo.2", exits.CodeRole, proto.RestartSenderNotCoordinator},
		"the target is self":   {restartRoster(ops), "repo.1", exits.CodeTarget, proto.RestartTargetIsSender},
		"a coordinator":        {withCoordinators(restartRoster(ops), ops), "repo.2", exits.CodeTarget, proto.RestartTargetCoordinator},
		"no such member":       {restartRoster(ops), "repo.9", exits.CodeUnknownMember, ""},
		"a human":              {restartRoster(ops), "alice", exits.CodeTarget, proto.RestartTargetMalformed},
		"the team has no meta": {noMeta, "repo.2", exits.CodeUsage, "meta"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			f := w.sendingUnder(ops, w.newStore(ops), c.roster)
			d := firstOf(w.askRestart(&ops, c.seat))
			refusedCode(t, name, d, c.code)
			if !strings.Contains(d.Error.Message, c.named) {
				t.Errorf("%s: %q does not name %q", name, d.Error.Message, c.named)
			}
			if len(f.notices.sentRooms()) != 0 || len(w.store(ops).Outbox.Sending) != 0 {
				t.Errorf("%s: a refused restart was charged or posted", name)
			}
		})
	}
}

// withCoordinators makes agent 2 a second coordinator.
func withCoordinators(r proto.Roster, id paths.TeamID) proto.Roster {
	r.Members[agent(id, 2)] = proto.RosterMember{Role: proto.RoleCoordinator, HumanText: true}
	return r
}

// A request queued for a down team is judged again against the roster at its post: it is posted
// to the meta room once the team runs, and never when this member is by then a worker.
func TestAQueuedRestartIsJudgedAgainAtItsPost(t *testing.T) {
	for name, c := range map[string]struct {
		roster proto.Roster
		posts  int
	}{
		"still the coordinator": {restartRoster(tid(t, "ops")), 1},
		"now a worker":          {sendRoster(tid(t, "ops")), 0},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.sendingUnder(ops, w.newStore(ops), restartRoster(ops))
			w.e.SetHealth(ops, team.Health{Down: true})
			if s := sentOf(t, w.askRestart(&ops, "repo.2")); !s.Queued || s.Room != proto.PurposeMeta {
				t.Fatalf("%s: the request was not queued for the meta room: %+v", name, s)
			}
			f.notices.set(c.roster)
			w.e.SetHealth(ops, up(startWall))
			w.until(w.sendsLeft(ops))
			if got := f.notices.sentRooms(); len(got) != c.posts || c.posts == 1 && got[0] != metaRoomOf() {
				t.Errorf("%s: the request went to %v, want %d post to the meta room", name, got, c.posts)
			}
		})
	}
}
