package engine

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/hooktext"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

func (w *world) hookView() HookView {
	w.t.Helper()
	v, err := w.e.HookView(w.t.Context())
	check(w.t, err)
	return v
}

func kindItem(id paths.TeamID, n int, kind string) team.Item {
	it := peerItem(id, n, startWall+int64(n), "x")
	it.Pending.Item = kind
	if kind == records.KindPing {
		// n3d-D30: a ping's pending entry carries its verb, which Persist takes from the verdict.
		it.Verdict.Content.Ping.Verb = proto.VerbCheck
	}
	return it
}

// HK1: in wait mode nothing is pushed, so every pending item is counted by its kind, with the
// team's handle, role, coordinator and description from memory.
func TestTheHookViewCountsWhatIsNotPushed(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	a := tid(t, "alpha")
	w.held(a)
	coord, about := "repo.2+site.podman", "Release work."
	w.e.SetHealth(a, team.Health{Role: proto.RoleWorker, Coordinator: &coord, Description: &about, Verified: true})
	w.persist(a, humanItem(a, 1, startWall, "hi"), kindItem(a, 2, records.KindPeer), kindItem(a, 3, records.KindPing),
		kindItem(a, 4, records.KindNotice))
	v := w.hookView()
	if v.Live || v.Stalled || v.Waiting || v.Delivery != state.DeliveryWait || v.Desired.State != state.DesiredApplied {
		t.Fatalf("view %+v", v)
	}
	if len(v.Teams) != 1 {
		t.Fatalf("teams %+v", v.Teams)
	}
	ht := v.Teams[0]
	want := hooktext.Counts{Total: 4, Humans: 1, Agents: 1, Pings: 1, Notices: 1}
	if ht.Counts != want || len(ht.NotPushed) != 4 || ht.Missing != 0 || ht.Down || ht.Failed != nil {
		t.Fatalf("team %+v", ht)
	}
	if wantTeam := (TeamRole{Team: a, Role: proto.RoleWorker, Handle: "repo.1+site.podman", Coordinator: coord, Description: about, Current: true}); (TeamRole{
		Team: ht.Team, Role: ht.Role, Handle: ht.Handle, Coordinator: ht.Coordinator, Description: ht.Description, Current: ht.Current,
	}) != wantTeam {
		t.Fatalf("team %+v", ht)
	}
}

// Issue 192, class 1: a team's role and coordinator are current only from a verification this
// link made of a team still running: before the first one, and while the team is stopped (its
// record untrusted, its token refused), they are not, whatever Health still holds. A server
// that cannot be reached leaves the last verification standing (its own line says so).
func TestTheHookViewSaysWhetherTheRoleIsCurrent(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	a := tid(t, "alpha")
	w.held(a)
	coord := "repo.2+site.podman"
	for _, c := range []struct {
		name string
		h    team.Health
		want bool
	}{
		{"not verified yet", team.Health{}, false},
		{"verified, a coordinator", team.Health{Role: proto.RoleWorker, Coordinator: &coord, Verified: true}, true},
		{"verified, none", team.Health{Role: proto.RoleWorker, Verified: true}, true},
		{"down", team.Health{Role: proto.RoleWorker, Coordinator: &coord, Down: true, Verified: true}, true},
		{"untrusted", team.Health{Role: proto.RoleWorker, Coordinator: &coord, Stopped: exits.CodeUntrusted}, false},
		{"token refused", team.Health{Role: proto.RoleWorker, Stopped: exits.CodeToken}, false},
		{"restarted after a stop, not verified again", team.Health{Role: proto.RoleWorker, Coordinator: &coord}, false},
	} {
		w.e.SetHealth(a, c.h)
		if got := w.hookView().Teams[0].Current; got != c.want {
			t.Errorf("%s: current %t, want %t", c.name, got, c.want)
		}
	}
}

// A live socket pushes its pending items, so only those held as missing are counted; a handed
// item is not pending for the hooks.
func TestALiveSocketCountsOnlyTheHeld(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	s := dw.newStore(a)
	s.Pending = []state.Pending{{ID: evID(9), Room: proto.PurposeMain, Item: records.KindHuman, SentMS: startWall, From: alice(a), Held: true, Repeat: true}}
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(a))
	dw.persist(a, humanItem(a, 1, startWall, "pushed"))
	dw.facts(false)
	dw.next()
	dw.until(func() bool { return len(dw.e.teams[a].store.Awaiting) == 1 })
	v := dw.hookView()
	if !v.Live || len(v.Teams) != 1 {
		t.Fatalf("view %+v", v)
	}
	if ht := v.Teams[0]; !slices.Equal(ht.NotPushed, []string{evID(9)}) || ht.Missing != 1 || ht.Counts.Total != 1 || ht.Counts.Humans != 1 {
		t.Fatalf("team %+v", ht)
	}
}

// 15a major 4: while stalled, delivery is not live for the hooks and every pending item is not
// pushed.
func TestAStallIsNotLiveForTheHooks(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliveryWait)
	a := tid(t, "alpha")
	dw.held(a)
	dw.persist(a, humanItem(a, 1, startWall, "x"))
	dw.local(func() { dw.e.stall.stalled = true })
	v := dw.hookView()
	if v.Live || !v.Stalled || len(v.Teams[0].NotPushed) != 1 {
		t.Fatalf("view %+v", v)
	}
}

// OF1: a down team and a failed one beside a running one, each shown for what it is.
func TestADownAndAFailedTeamInTheView(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	a, b, c := tid(t, "alpha"), tid(t, "bravo"), tid(t, "charlie")
	w.held(a)
	w.held(b)
	w.held(c)
	w.e.SetHealth(b, team.Health{Down: true})
	w.e.SetHealth(c, team.Health{Stopped: exits.CodeToken})
	v := w.hookView()
	if len(v.Teams) != 3 || v.Teams[0].Down || v.Teams[0].Failed != nil || !v.Teams[1].Down || v.Teams[1].Failed != nil ||
		v.Teams[2].Failed == nil || *v.Teams[2].Failed != state.FailedUnauthorized {
		t.Fatalf("teams %+v", v.Teams)
	}
}

// n3c-D23: the desired membership's refusal and a refused add reach the view.
func TestTheRefusalsReachTheView(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	b := tid(t, "bravo")
	code := "schema"
	check(t, w.e.SetDesired(t.Context(), state.ReportDesired{Generation: 3, State: state.DesiredRefused, Code: &code}))
	check(t, w.e.Refuse(t.Context(), b, w.run))
	v := w.hookView()
	if v.Desired.State != state.DesiredRefused || v.Desired.Code == nil || *v.Desired.Code != code || v.Desired.Generation != 3 ||
		!slices.Equal(v.Refused, []paths.TeamID{b}) {
		t.Fatalf("view %+v", v)
	}
}

// HK2's no-waker: Waiting holds exactly while a wait request runs.
func TestWaitingWhileAWaitRuns(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	w.held(tid(t, "alpha"))
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		w.serve(ctx, wire.OpWait, wire.WaitArgs{})
	}()
	for !w.hookView().Waiting {
		if t.Context().Err() != nil {
			t.Fatal("never waiting")
		}
	}
	cancel()
	<-ended
	if w.hookView().Waiting {
		t.Fatal("waiting after the wait ended")
	}
}

type teamsSeen struct {
	mu   sync.Mutex
	seen [][]TeamRole
}

func (s *teamsSeen) record(r []TeamRole) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, r)
}

func (s *teamsSeen) all() [][]TeamRole {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

// DV6: OnTeams is told the held teams whenever one is added, removed or changes its role, and
// not again for a change that leaves them as they were.
func TestOnTeamsIsToldEachChange(t *testing.T) {
	seen := &teamsSeen{}
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.OnTeams = seen.record }, func(*Engine) {})
	a := tid(t, "alpha")
	w.held(a)
	w.e.SetHealth(a, team.Health{Role: proto.RoleWorker, Verified: true})
	w.e.SetHealth(a, team.Health{Role: proto.RoleWorker, LastSyncOKMS: startWall, Verified: true})
	_, err := w.e.Remove(t.Context(), a)
	check(t, err)
	got := seen.all()
	want := [][]TeamRole{
		{},
		{{Team: a, Handle: "repo.1+site.podman"}},
		{{Team: a, Role: proto.RoleWorker, Handle: "repo.1+site.podman", Current: true}},
		{},
	}
	if len(got) != len(want) {
		t.Fatalf("told %+v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("told %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// Plan 00002 Task 1.8a: whom a seat stands in for, and that the primary is returning, reach OnTeams
// beside the role, each change told once, and the hook view's team carries them for the frame.
func TestOnTeamsIsToldWhoASeatStandsInFor(t *testing.T) {
	seen := &teamsSeen{}
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.OnTeams = seen.record }, func(*Engine) {})
	a := tid(t, "alpha")
	w.held(a)
	primary := "repo.2+site.podman"
	lead := team.Health{Role: proto.RoleCoordinator, Verified: true}
	w.e.SetHealth(a, lead)
	lead.StandingFor = &primary
	w.e.SetHealth(a, lead)
	lead.Returning = true
	w.e.SetHealth(a, lead)
	got := seen.all()
	role := TeamRole{Team: a, Role: proto.RoleCoordinator, Handle: "repo.1+site.podman", Current: true}
	standing := role
	standing.StandingFor = primary
	returning := standing
	returning.Returning = true
	want := [][]TeamRole{{}, {{Team: a, Handle: "repo.1+site.podman"}}, {role}, {standing}, {returning}}
	if len(got) != len(want) {
		t.Fatalf("told %+v", got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("told %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if ht := w.hookView().Teams[0]; ht.StandingFor != primary || !ht.Returning {
		t.Fatalf("the hook view's team %+v", ht)
	}
}

// 15a major 3: the hook-stdin count reaches status.json and status's runtime record.
func TestTheUnusableCountsReachStatus(t *testing.T) {
	first := state.UnusableHook{Event: state.HookStop, Reason: state.UnusableJSON, Bytes: 7}
	w := newWorldWith(t, state.DeliveryWait, func(c *Config) { c.Unusable = state.Unusable{HookStdin: 1, Render: 2, HookLast: &first} }, func(*Engine) {})
	if got := w.status(); got.UnusableHookStdin != 1 || got.UnusableHookLast == nil || *got.UnusableHookLast != first {
		t.Fatalf("status.json unusable_hook_stdin %d, last %+v at the start", got.UnusableHookStdin, got.UnusableHookLast)
	}
	// Issue 394: the last unusable hook input travels with its count.
	last := state.UnusableHook{Event: state.HookPrompt, Reason: state.UnusableSize, Bytes: state.MaxHookStdin + 1}
	check(t, w.e.SetUnusable(t.Context(), state.Unusable{HookStdin: 3, Render: 99, HookLast: &last}))
	if got := w.status(); got.UnusableHookStdin != 3 || got.UnusableHookLast == nil || *got.UnusableHookLast != last {
		t.Fatalf("status.json unusable_hook_stdin %d, last %+v", got.UnusableHookStdin, got.UnusableHookLast)
	}
	_, out := w.serve(t.Context(), wire.OpStatus, wire.TeamsArgs{})
	rt, ok := out.recs[len(out.recs)-1].(records.Runtime)
	if !ok || rt.Unusable != (records.Unusable{HookStdin: 3, Render: 2}) {
		t.Fatalf("runtime record %+v", out.recs)
	}
}

// 15c: under -race on the fake clock, a failed slot completes and its count reaches status.
func TestAFailedSlotsCountReachesStatus(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	dw.live(a)
	bad := humanItem(a, 1, startWall, "edited")
	bad.Verdict.Human.Revises = "not an event id"
	dw.persist(a, bad)
	dw.facts(false)
	dw.next()
	dw.until(func() bool { return dw.e.unusable.Render == 1 })
	_, out := dw.serve(t.Context(), wire.OpStatus, wire.TeamsArgs{})
	if rt, ok := out.recs[len(out.recs)-1].(records.Runtime); !ok || rt.Unusable.Render != 1 {
		t.Fatalf("runtime record %+v", out.recs)
	}
}

func TestATimeoutIsCountedAsOne(t *testing.T) {
	var c hooktext.Counts
	count(&c, records.KindTimeout)
	count(&c, "unknown")
	if c != (hooktext.Counts{Total: 2, Timeouts: 1}) {
		t.Fatalf("counts %+v", c)
	}
}

func TestAnEndedEngineHasNoHookView(t *testing.T) {
	w := newWorld(t, state.DeliveryWait)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.e.HookView(ctx); err == nil {
		t.Fatal("a view on an ended context")
	}
	if err := w.e.SetUnusable(ctx, state.Unusable{}); err == nil {
		t.Fatal("unusable set on an ended context")
	}
}

// Plan 00004 Task 4.3: the hooks' view says, per team and per call, whether the team's verified
// roster has a liaison that is not parked; nothing is cached, so a roster that changes changes it.
func TestHookTeamSaysWhetherALiaisonIsActive(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := coordinatorRoster(ops)
	f := w.sendingUnder(ops, w.newStore(ops), r)
	if w.hookTeam(ops).LiaisonActive {
		t.Fatal("a team with no liaison reads as having one")
	}
	r.Members[agent(ops, 4)] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true}
	f.notices.set(r)
	if !w.hookTeam(ops).LiaisonActive {
		t.Fatal("a team with a liaison reads as having none")
	}
	r.Members[agent(ops, 4)] = proto.RosterMember{Role: proto.RoleLiaison, HumanText: true, Parked: true}
	f.notices.set(r)
	if w.hookTeam(ops).LiaisonActive {
		t.Fatal("a parked liaison reads as active")
	}
}

// Plan 00024 Task 1.6: the hooks' view says this seat is a team's comms room seat only when the team's
// VERIFIED roster names it so. A bundle that claims the kind while the roster does not, a roster that
// names another seat, and a roster not verified this run all frame no room seat: the frame is the one
// place the seat is told what to do, and it takes the server's word, not the file's.
func TestHookTeamSaysWhetherTheRosterNamesTheSeatTheRoomSeat(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := coordinatorRoster(ops)
	f := w.sendingUnder(ops, w.newStore(ops), r)
	w.local(func() { w.e.teams[ops].commsKind = proto.KindRoomSeat })
	if w.hookTeam(ops).RoomSeat {
		t.Fatal("a bundle that says room seat, with a roster that names none, frames a room seat")
	}
	r.Comms.RoomSeat = agent(ops, 3)
	f.notices.set(r)
	if w.hookTeam(ops).RoomSeat {
		t.Fatal("a roster naming another seat frames this one as the room seat")
	}
	r.Comms.RoomSeat = agent(ops, 1)
	f.notices.set(r)
	if !w.hookTeam(ops).RoomSeat {
		t.Fatal("a verified roster naming this seat does not frame it as the room seat")
	}
	w.local(func() { w.e.teams[ops].commsKind = "" })
	if !w.hookTeam(ops).RoomSeat {
		t.Fatal("the room seat is not the roster's, with no bundle kind")
	}
	f.notices.mu.Lock()
	f.notices.verified = false
	f.notices.mu.Unlock()
	if w.hookTeam(ops).RoomSeat {
		t.Fatal("a roster not verified this run frames a room seat")
	}
}

// Plan 00024 Task 1.6: the seat is locked from the add on by its bundle's kind, before any roster
// names it, so no call of its passes while its team is not yet verified.
func TestTheHookViewLocksARoomSeatByItsBundle(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	w.mailSeat(a, proto.KindRoomSeat)
	w.held(a)
	if !w.hookTeam(a).RoomSeatLocked {
		t.Fatal("a room seat's bundle does not lock it")
	}
}

func TestTheHookViewLocksNoOrdinarySeat(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	w.held(a)
	if w.hookTeam(a).RoomSeatLocked {
		t.Fatal("an ordinary seat is locked")
	}
}
