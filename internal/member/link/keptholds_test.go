package link

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00012 Task 2.7: what the link holds a seat for outlives the link. A restart of it over the
// same run directory still shows the hold, from the identity kept in holds.json, until the session
// is warned or the input is fixed; it does not meet the input again, and keeps none of its text.

// restarted is a second link over w's run directory, built as the keeper's launch builds it: the
// link a restart makes. It is not run.
func restarted(t *testing.T, w *linkWorld) *link {
	t.Helper()
	l := newLink(w.cfg)
	launch := wire.Launch{Run: w.run, Kind: state.KindCCY, Launch: state.LaunchClaude, Inbound: state.InboundAccept, Cwd: "/work", Seats: 1}
	if code := l.build(launch); code != 0 {
		t.Fatalf("build = %d: %s", code, w.log.String())
	}
	return l
}

func holdCauses(l *link) string {
	var all []string
	for _, h := range l.seatHolds() {
		all = append(all, h.Cause+" | "+h.Fix)
	}
	return strings.Join(all, "\n")
}

// holdsID is the identity i of a hold in holds.json.
func holdsID(i int) string {
	const digits = "0123456789abcdef"
	return "00000000000000" + string(digits[i/16]) + string(digits[i%16])
}

func TestASignalHoldSurvivesARestart(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.noticeHook = unrenderable
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 5, AtMS: w.clk.WallMS(), ID: "00000000000000a1"})
	if id := w.taken(); id != "00000000000000a1" || len(in.Frames()) != 0 {
		t.Fatalf("taken %s frames %+v", id, in.Frames())
	}
	data, err := os.ReadFile(w.layout.Run(w.run).Holds())
	check(t, err)
	if !strings.Contains(string(data), "00000000000000a1") || strings.Contains(string(data), "bogus") || strings.Contains(string(data), "slot") {
		t.Fatalf("holds.json is not the identity alone: %s", data)
	}
	again := restarted(t, w)
	if got := holdCauses(again); !strings.Contains(got, "00000000000000a1") || !strings.Contains(got, "cannot be told") {
		t.Fatalf("the restarted link shows %q", got)
	}
	if again.exitCode() != 0 {
		t.Fatalf("the restarted link failed: %d", again.exitCode())
	}
}

func TestASignalToldLetsTheKeptHoldGo(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 7*24*60 + 1, AtMS: w.clk.WallMS(), ID: "00000000000000a2"})
	if id := w.taken(); id != "00000000000000a2" {
		t.Fatalf("taken %s", id)
	}
	if got := holdCauses(restarted(t, w)); !strings.Contains(got, "cannot be timed") {
		t.Fatalf("not kept: %q", got)
	}
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "00000000000000a3", 0), nil)
	w.notice(in)
	until(t, func() bool { return len(l.holds.list()) == 0 })
	if got := holdCauses(restarted(t, w)); got != "" {
		t.Fatalf("a signal told left a hold after a restart: %q", got)
	}
}

func TestANoticeHoldSurvivesARestart(t *testing.T) {
	a, b := tid(t, "alpha"), tid(t, "bravo")
	w, in := toldWorld(t, a)
	l := w.link()
	l.mem.mu.Lock()
	l.mem.teams = []engine.TeamRole{{Team: a, Role: proto.RoleWorker, Coordinator: coordA, Current: true}, {Team: b, Role: proto.RoleWorker, Handle: "not a handle SECRETTEXT", Current: true}}
	l.mem.known = true
	l.mem.mu.Unlock()
	l.announce(t.Context())
	data, err := os.ReadFile(w.layout.Run(w.run).Holds())
	check(t, err)
	if strings.Contains(string(data), "SECRETTEXT") || strings.Contains(string(data), "not a handle") || len(in.Frames()) != 0 {
		t.Fatalf("holds.json carries the notice's text: %s", data)
	}
	if got := holdCauses(restarted(t, w)); !strings.Contains(got, "membership notice") {
		t.Fatalf("the restarted link shows %q", got)
	}
}

// A notice is the same input whatever words it carries, and another when it names other teams.
func TestANoticeIsKeyedByItsTeamsNotItsText(t *testing.T) {
	a := proto.Membership{Joined: []proto.MembershipTeam{{Team: "alpha", Handle: "one"}}, Left: []proto.MembershipLeft{{Team: "bravo", Reason: "x"}}}
	b := proto.Membership{Joined: []proto.MembershipTeam{{Team: "alpha", Handle: "two"}}, Left: []proto.MembershipLeft{{Team: "bravo", Reason: "y"}}}
	c := proto.Membership{Joined: []proto.MembershipTeam{{Team: "charlie", Handle: "one"}}}
	if noticeID(a) != noticeID(b) || noticeID(a) == noticeID(c) || state.SignalIDRule(noticeID(a)) != "" {
		t.Fatalf("ids %q %q %q", noticeID(a), noticeID(b), noticeID(c))
	}
}

// A record that cannot be read is shown, never taken for no holds.
func TestAnUnreadableHoldRecordIsShown(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	check(t, os.WriteFile(w.layout.Run(w.run).Holds(), []byte("not json SECRETTEXT"), 0o600))
	l := restarted(t, w)
	got := holdCauses(l)
	if !strings.Contains(got, "holds.json") || strings.Contains(got, "SECRETTEXT") || l.exitCode() != 0 || len(in.Frames()) != 0 {
		t.Fatalf("shown %q exit %d", got, l.exitCode())
	}
}

// The list is closed: a hold the file has no room for is shown with the closed reason, and the
// link goes on.
func TestAFullHoldRecordIsShown(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	var h state.Holds
	for i := range 16 {
		check(t, h.Keep(state.HoldSignal, holdsID(i), state.WhyUntold))
	}
	check(t, state.Write(w.root, w.layout.Run(w.run).Holds(), h))
	l := restarted(t, w)
	l.holdSignalErr(state.OperatorSignal{ID: "00000000000000ff"}, "cannot be told", errors.New("x"))
	if got := holdCauses(l); !strings.Contains(got, "held list is full") || l.exitCode() != 0 || len(in.Frames()) != 0 {
		t.Fatalf("shown %q exit %d", got, l.exitCode())
	}
}
