package link

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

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
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "00000000000000a2", 0), nil)
	w.notice(in)
	if id := w.taken(); id != "00000000000000a2" || len(l.holds.list()) != 0 {
		t.Fatalf("taken %s, holds %q", id, holdCauses(l))
	}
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

// quietWorld is a told world whose session has been sent nothing.
func quietWorld(t *testing.T) *linkWorld {
	t.Helper()
	w, in := toldWorld(t, tid(t, "alpha"))
	if n := len(in.Frames()); n != 0 {
		t.Fatalf("%d frames", n)
	}
	return w
}

// held is the signal id held as one the session cannot be told, ending after minutes.
func (w *linkWorld) held(l *link, id string, minutes int) {
	w.t.Helper()
	l.holdSignalErr(state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: minutes, AtMS: w.clk.WallMS(), ID: id}, "cannot be told", errors.New("x"))
}

func readHolds(t *testing.T, w *linkWorld) state.Holds {
	t.Helper()
	h, err := state.Read(w.root, w.layout.Run(w.run).Holds(), state.MaxHolds, state.DecodeHolds)
	check(t, err)
	return h
}

// A record that cannot be read stays a hold until the file is deliberately removed: a hold kept or
// let go meanwhile never writes over it.
func TestUnreadableRecordKept(t *testing.T) {
	w := quietWorld(t)
	const junk = "not json SECRETTEXT"
	path := w.layout.Run(w.run).Holds()
	check(t, os.WriteFile(path, []byte(junk), 0o600))
	l := restarted(t, w)
	w.held(l, "00000000000000a1", 5)
	l.releaseKept(state.HoldSignal, "00000000000000a1")
	w.held(l, "00000000000000a2", 5)
	data, err := os.ReadFile(path)
	check(t, err)
	got := holdCauses(l)
	if string(data) != junk || !strings.Contains(got, "cannot be read") || !strings.Contains(got, "remove holds.json from the run directory, then restart") {
		t.Fatalf("file %q, shown %q", data, got)
	}
	check(t, os.Remove(path))
	if got := holdCauses(restarted(t, w)); got != "" {
		t.Fatalf("a removed record left %q", got)
	}
}

// The 17th hold is recorded as an overflow, which a restart shows and a later release does not
// clear; only the file removed does.
func TestAFullHoldRecordKeepsItsOverflow(t *testing.T) {
	w := quietWorld(t)
	var h state.Holds
	for i := range 16 {
		check(t, h.Keep(state.Hold{Kind: state.HoldSignal, ID: holdsID(i), Why: state.WhyUntold}))
	}
	check(t, state.Write(w.root, w.layout.Run(w.run).Holds(), h))
	l := restarted(t, w)
	w.held(l, "00000000000000ff", 5)
	if got := holdCauses(l); !strings.Contains(got, "held list is full") || l.exitCode() != 0 {
		t.Fatalf("shown %q exit %d", got, l.exitCode())
	}
	if back := readHolds(t, w); !back.Overflow || len(back.Held) != 16 {
		t.Fatalf("the file %+v", back)
	}
	l.releaseKept(state.HoldSignal, holdsID(0))
	if got := holdCauses(l); !strings.Contains(got, "held list is full") {
		t.Fatalf("a release cleared the overflow: %q", got)
	}
	if got := holdCauses(restarted(t, w)); !strings.Contains(got, "held list is full") || strings.Contains(got, "00000000000000ff") {
		t.Fatalf("the restart shows %q", got)
	}
	check(t, os.Remove(w.layout.Run(w.run).Holds()))
	if got := holdCauses(restarted(t, w)); got != "" {
		t.Fatalf("a removed record left %q", got)
	}
}

// Two identities of one kind are two holds: each shown, after a restart too, and each let go alone.
func TestHoldsOfOneKindAlone(t *testing.T) {
	w := quietWorld(t)
	l := w.link()
	w.held(l, "00000000000000a1", 5)
	w.held(l, "00000000000000a2", 5)
	for _, x := range []*link{l, restarted(t, w)} {
		if got := holdCauses(x); !strings.Contains(got, "00000000000000a1") || !strings.Contains(got, "00000000000000a2") {
			t.Fatalf("shown %q", got)
		}
	}
	l.releaseKept(state.HoldSignal, "00000000000000a1")
	for _, x := range []*link{l, restarted(t, w)} {
		if got := holdCauses(x); strings.Contains(got, "00000000000000a1") || !strings.Contains(got, "00000000000000a2") {
			t.Fatalf("after one let go: %q", got)
		}
	}
}

// Many holds are shown within a bound, with a count of the rest.
func TestManyHoldsAreShownWithinABound(t *testing.T) {
	w := quietWorld(t)
	l := w.link()
	for i := range 12 {
		w.held(l, holdsID(i), 5)
	}
	got := l.seatHolds()
	if len(got) != maxShownHolds+1 || !strings.Contains(got[len(got)-1].Cause, "more") {
		t.Fatalf("%d shown, last %+v", len(got), got[len(got)-1])
	}
}

// A signal hold ends by itself when the signal's own time has passed, and one whose time cannot be
// known when the longest a signal can run has.
func TestASignalHoldEndsWithItsTime(t *testing.T) {
	w := quietWorld(t)
	l := w.link()
	w.held(l, "00000000000000a1", 5)
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 7*24*60 + 1, AtMS: w.clk.WallMS(), ID: "00000000000000a2"})
	if id := w.taken(); id != "00000000000000a2" {
		t.Fatalf("taken %s", id)
	}
	if got := holdCauses(l); !strings.Contains(got, "a1") || !strings.Contains(got, "a2") {
		t.Fatalf("shown %q", got)
	}
	w.clk.Advance(6 * time.Minute)
	if got := holdCauses(l); strings.Contains(got, "a1") || !strings.Contains(got, "a2") {
		t.Fatalf("after the timed signal's end: %q", got)
	}
	if got := holdCauses(restarted(t, w)); strings.Contains(got, "a1") || !strings.Contains(got, "a2") {
		t.Fatalf("restart after the timed signal's end: %q", got)
	}
	w.clk.Advance(8 * 24 * time.Hour)
	if got := holdCauses(l); got != "" {
		t.Fatalf("after the longest a signal runs: %q", got)
	}
	if h := readHolds(t, w); len(h.Held) != 0 {
		t.Fatalf("the file keeps %+v", h)
	}
}

// The file is the truth: a hold is let go from memory only once the file says so, and a file that
// cannot be written keeps the hold shown.
func TestAHoldIsLetGoOnlyOnceTheFileSaysSo(t *testing.T) {
	w := quietWorld(t)
	l := w.link()
	w.held(l, "00000000000000a1", 5)
	path := w.layout.Run(w.run).Holds()
	check(t, os.Remove(path))
	check(t, os.Mkdir(path, 0o700))
	l.releaseKept(state.HoldSignal, "00000000000000a1")
	got := holdCauses(l)
	if !strings.Contains(got, "00000000000000a1") || !strings.Contains(got, "holds.json") {
		t.Fatalf("a failed write let the hold go: %q", got)
	}
}

// A hold whose write failed is still carried: the next write that succeeds records it too, and
// only then is the record's own hold let go.
func TestFailedWriteIsCarried(t *testing.T) {
	w := quietWorld(t)
	l := w.link()
	w.held(l, "00000000000000a1", 5)
	path := w.layout.Run(w.run).Holds()
	check(t, os.Remove(path))
	check(t, os.Mkdir(path, 0o700))
	w.held(l, "00000000000000a2", 5)
	if got := holdCauses(l); !strings.Contains(got, "cannot be recorded") {
		t.Fatalf("a failed write is not shown: %q", got)
	}
	check(t, os.Remove(path))
	w.held(l, "00000000000000a3", 5)
	if h := readHolds(t, w); len(h.Held) != 3 {
		t.Fatalf("the file carries %+v", h)
	}
	if got := holdCauses(restarted(t, w)); !strings.Contains(got, "a2") || strings.Contains(got, "cannot be recorded") {
		t.Fatalf("the restart shows %q", got)
	}
}

// A notice hold is let go by any later notice told: its input is fixed, whatever teams it names.
func TestLaterNoticeLetsNoticeHoldGo(t *testing.T) {
	a, b := tid(t, "alpha"), tid(t, "bravo")
	w, in := toldWorld(t, a)
	l := w.link()
	l.mem.mu.Lock()
	l.mem.teams = []engine.TeamRole{{Team: a, Role: proto.RoleWorker, Coordinator: coordA, Current: true}, {Team: b, Role: proto.RoleWorker, Handle: "not a handle", Current: true}}
	l.mem.known = true
	l.mem.mu.Unlock()
	l.announce(t.Context())
	if got := holdCauses(restarted(t, w)); !strings.Contains(got, "membership notice") {
		t.Fatalf("not held: %q", got)
	}
	l.mem.mu.Lock()
	l.mem.teams = []engine.TeamRole{{Team: a, Role: proto.RoleWorker, Coordinator: coordB, Current: true}, {Team: b, Role: proto.RoleWorker, Coordinator: coordB, Current: true}}
	l.mem.mu.Unlock()
	l.announce(t.Context())
	check(t, in.Await(t.Context(), 2))
	if got := holdCauses(l); strings.Contains(got, "membership notice") {
		t.Fatalf("a later notice told left the hold: %q", got)
	}
	if got := holdCauses(restarted(t, w)); got != "" {
		t.Fatalf("the restart shows %q", got)
	}
}

// What clears a hold that only memory has is said by its next step.
func TestNextStepsNameWhatClears(t *testing.T) {
	for _, fix := range []string{fixSignal, fixNotice, fixKeptUnreadable, fixKeptOverflow} {
		if !strings.Contains(fix, "remove holds.json") && !strings.Contains(fix, "notice told") {
			t.Errorf("a next step names no clearing action: %q", fix)
		}
	}
}

func TestRestoredHoldsAreToldOnStderr(t *testing.T) {
	w := quietWorld(t)
	w.held(w.link(), "00000000000000a1", 5)
	restarted(t, w)
	if !strings.Contains(w.log.String(), "restored") {
		t.Fatalf("log %q", w.log.String())
	}
}
