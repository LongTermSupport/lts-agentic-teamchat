package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The windows' values (Plan 00267 Tasks 7.1, 7.5): an agent burst settles 2 s after its last
// item, capped 10 s after its first; a human's posts settle 3 s after the last, capped 10 s after
// the first; New gives every engine these.
func TestTheWindowsAreTheAgreedValues(t *testing.T) {
	want := window{quiet: 2 * time.Second, ceiling: 10 * time.Second, settle: 3 * time.Second, settleCeiling: 10 * time.Second, typingCap: 60 * time.Second}
	if coalesce != want {
		t.Fatalf("coalesce = %+v, want %+v", coalesce, want)
	}
	e, err := New(newWorld(t, state.DeliverySocket).config(state.DeliverySocket))
	check(t, err)
	if e.coalescing != coalesce {
		t.Fatalf("New's hold = %+v", e.coalescing)
	}
}

// Plan 00008 Task 2.2: a team's roster limits set its windows; a limit the roster does not carry
// (zero) is the engine's, a ceiling never falls under its settle, and an engine that holds nothing
// holds nothing whatever the roster says.
func TestTheWindowsFollowTheTeamsLimits(t *testing.T) {
	s := time.Second
	e := &Engine{coalescing: coalesce}
	h := &held{roster: &proto.Roster{Limits: proto.Limits{
		HumanSettleS: 7, HumanCeilingS: 20, TypingCapS: 90, CoalesceQuietS: 4, CoalesceCeilingS: 30,
	}}}
	want := window{quiet: 4 * s, ceiling: 30 * s, settle: 7 * s, settleCeiling: 20 * s, typingCap: 90 * s}
	if got := e.windowOf(h); got != want {
		t.Errorf("windowOf = %+v, want %+v", got, want)
	}
	if got := e.windowOf(&held{roster: &proto.Roster{}}); got != coalesce {
		t.Errorf("a roster with no limits = %+v, want the engine's %+v", got, coalesce)
	}
	if got := e.windowOf(&held{}); got != coalesce {
		t.Errorf("no roster yet = %+v, want the engine's %+v", got, coalesce)
	}
	low := &held{roster: &proto.Roster{Limits: proto.Limits{HumanSettleS: 30, HumanCeilingS: 10, CoalesceQuietS: 20, CoalesceCeilingS: 5}}}
	if got := e.windowOf(low); got.settleCeiling != 30*s || got.ceiling != 20*s {
		t.Errorf("a ceiling under its settle = %+v, want the settle as the ceiling", got)
	}
	if got := (&Engine{}).windowOf(h); got != (window{}) {
		t.Errorf("an engine that holds nothing = %+v", got)
	}
}

// dueAt is the window's rule on its own: a halt ping goes now; with a HUMAN item the human
// settle decides (the agent window is skipped); else the agent window.
func TestDueAt(t *testing.T) {
	s := time.Second
	agent := func(at time.Duration) arrival { return arrival{at: at} }
	human := func(at time.Duration) arrival { return arrival{human: true, at: at} }
	for name, tc := range map[string]struct {
		items []arrival
		want  time.Duration
	}{
		"nothing":              {nil, 0},
		"one agent item":       {[]arrival{agent(5 * s)}, 7 * s},
		"a burst restarts":     {[]arrival{agent(5 * s), agent(6 * s), agent(7 * s)}, 9 * s},
		"the agent ceiling":    {[]arrival{agent(5 * s), agent(9 * s), agent(14 * s)}, 15 * s},
		"one human item":       {[]arrival{human(5 * s)}, 8 * s},
		"a human restarts":     {[]arrival{human(5 * s), human(7 * s)}, 10 * s},
		"the human ceiling":    {[]arrival{human(5 * s), human(9 * s), human(13 * s)}, 15 * s},
		"a human skips agents": {[]arrival{agent(5 * s), human(5 * s), agent(7 * s)}, 8 * s},
		"a halt goes now":      {[]arrival{agent(5 * s), {halt: true, at: 6 * s}, human(6 * s)}, 0},
	} {
		if got := coalesce.dueAt(tc.items); got != tc.want {
			t.Errorf("%s: due at %s, want %s", name, got, tc.want)
		}
	}
	if got := (window{}).dueAt([]arrival{agent(5 * s), human(6 * s)}); got > 6*s {
		t.Errorf("no window holds until %s", got)
	}
}

// Plan 00008 Task 1.3: a human who is typing holds the HUMAN items back past the settle and the
// ceiling, to a cap from the first of them; typing that has ended extends the settle from its end,
// to the same cap. Typing holds nothing for agent items, and a halt ping still goes at once.
func TestDueAtWithTyping(t *testing.T) {
	s := time.Second
	agent := func(at time.Duration) arrival { return arrival{at: at} }
	human := func(at time.Duration) arrival { return arrival{human: true, at: at} }
	for _, tc := range []struct {
		name  string
		items []arrival
		ty    typing
		want  time.Duration
	}{
		{"nobody typing is the settle", []arrival{human(5 * s)}, typing{}, 8 * s},
		{"typing now holds to the cap", []arrival{human(5 * s)}, typing{active: true}, 65 * s},
		{"typing now, a later post", []arrival{human(5 * s), human(40 * s)}, typing{active: true}, 65 * s},
		{"typing ended extends the settle", []arrival{human(5 * s)}, typing{ended: 20 * s}, 23 * s},
		{"typing ended before the post", []arrival{human(5 * s)}, typing{ended: 2 * s}, 8 * s},
		{"typing ended past the cap", []arrival{human(5 * s)}, typing{ended: 100 * s}, 65 * s},
		{"typing holds no agent item", []arrival{agent(5 * s)}, typing{active: true}, 7 * s},
		{"a halt goes now while typing", []arrival{human(5 * s), {halt: true, at: 6 * s}}, typing{active: true}, 0},
	} {
		if got := coalesce.dueAtTyping(tc.items, tc.ty); got != tc.want {
			t.Errorf("%s: due at %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := (window{settle: 3 * s, settleCeiling: 10 * s}).dueAtTyping([]arrival{human(5 * s)}, typing{active: true}); got != 8*s {
		t.Errorf("a window with no typing cap holds nothing extra: due at %s", got)
	}
}

// newHeldWorld is a delivery world whose engine holds deliveries by the production windows.
func newHeldWorld(t *testing.T) *dworld {
	t.Helper()
	leakcheck.Check(t)
	dw := &dworld{dial: newFakeDialer()}
	dw.world = buildWorld(t, state.DeliverySocket, func(c *Config) { c.Inbox = dw.dial }, func(e *Engine) { e.coalescing = coalesce })
	dw.transcript = filepath.Join(t.TempDir(), "session.jsonl")
	check(t, os.WriteFile(dw.transcript, []byte("{\"type\":\"user\"}\n"), 0o600))
	return dw
}

func haltItem(id paths.TeamID, n int, sent int64) team.Item {
	verb := proto.VerbHalt
	return team.Item{
		Pending: state.Pending{ID: evID(n), Room: proto.PurposeMain, Item: records.KindPing, SentMS: sent, From: agent(id, 2), Verb: &verb},
		Verdict: proto.Verdict{
			Outcome: proto.Deliver, Event: proto.Event{ID: evID(n), OriginTs: sent},
			Content: proto.Content{Ping: proto.Ping{Verb: verb, To: []string{agent(id, 1)}}},
		},
	}
}

// noDial fails the test if any connection was made.
func (dw *dworld) noDial() {
	dw.t.Helper()
	dw.settle()
	if n := dw.dial.dialCount(); n != 0 {
		dw.t.Fatalf("%d dials inside the window", n)
	}
}

// carries fails the test unless text holds every item n.
func carries(t *testing.T, text string, ns ...int) {
	t.Helper()
	for _, n := range ns {
		if !strings.Contains(text, evID(n)) {
			t.Fatalf("the delivery does not carry item %d:\n%s", n, text)
		}
	}
}

// Task 7.1: an agent burst arrives as one delivery: each item restarts the 2 s quiet bound, and
// nothing goes until the burst is quiet for it.
func TestAnAgentBurstIsOneDelivery(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	dw.persist(a, peerItem(a, 1, startWall, "one"))
	dw.short(coalesceQuiet, time.Second)
	dw.persist(a, peerItem(a, 2, startWall+1000, "two"))
	dw.short(coalesceQuiet, time.Second)
	dw.persist(a, peerItem(a, 3, startWall+2000, "three"))
	dw.short(coalesceQuiet, coalesceQuiet-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	ev := dw.next()
	carries(t, ev.text, 1, 2, 3)
	if !strings.Contains(ev.text, "3 messages on alpha") {
		t.Fatalf("not one delivery of three: %q", ev.text)
	}
}

// Task 7.1: the ceiling bounds the wait: items that keep arriving inside the quiet bound go 10 s
// after the first, however many follow.
func TestTheCeilingBoundsAnAgentBurst(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	step := 1500 * time.Millisecond
	for n := 1; n <= 7; n++ {
		dw.persist(a, peerItem(a, n, startWall+int64(n), "burst"))
		if n < 7 {
			dw.short(coalesceQuiet, step)
		}
	}
	// 9 s have passed: the ceiling, not the quiet bound, is the timer now.
	dw.short(coalesceCeiling-6*step, coalesceCeiling-6*step-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	carries(t, dw.next().text, 1, 2, 3, 4, 5, 6, 7)
}

// Task 7.5: a human's quick posts settle into one delivery: each restarts the 3 s settle, and an
// agent item beside them waits for the human window, not its own.
func TestAHumansPostsSettleIntoOneDelivery(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	dw.persist(a, humanItem(a, 1, startWall, "first thought"))
	dw.short(humanSettle, 2*time.Second)
	dw.persist(a, peerItem(a, 2, startWall+1, "an agent beside it"), humanItem(a, 3, startWall+2000, "second thought"))
	dw.short(humanSettle, humanSettle-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	carries(t, dw.next().text, 1, 2, 3)
}

// Task 7.5: the 10 s cap bounds how late a human's first post can be.
func TestTheHumanCeiling(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	step := 2500 * time.Millisecond
	for n := 1; n <= 4; n++ {
		dw.persist(a, humanItem(a, n, startWall+int64(n), "post"))
		if n < 4 {
			dw.short(humanSettle, step)
		}
	}
	dw.short(humanCeiling-3*step, humanCeiling-3*step-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	carries(t, dw.next().text, 1, 2, 3, 4)
}

// Plan 00008 Task 1.4: while a human types, their post is held past the settle and the ceiling;
// when the typing stops, the settle runs from its end, and the post goes with the typing's last
// word.
func TestAHumansTypingHoldsTheirPostUntilItStops(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	room := "!room:example.org"
	dw.live(a)
	dw.facts(false)
	dw.persist(a, humanItem(a, 1, startWall, "first thought"))
	check(t, dw.e.SetTyping(t.Context(), a, room, []string{alice(a)}))
	dw.short(typingCap, humanCeiling+time.Second)
	dw.noDial()
	check(t, dw.e.SetTyping(t.Context(), a, room, nil))
	dw.short(humanSettle, humanSettle-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	carries(t, dw.next().text, 1)
}

// Plan 00008 Task 1.4: a typing flag that never clears holds a post to the cap and no longer.
func TestAStuckTypingFlagHoldsOnlyToTheCap(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	dw.persist(a, humanItem(a, 1, startWall, "first thought"))
	check(t, dw.e.SetTyping(t.Context(), a, "!room:example.org", []string{alice(a)}))
	dw.short(typingCap, typingCap-time.Millisecond)
	dw.noDial()
	dw.advance(time.Millisecond)
	carries(t, dw.next().text, 1)
}

// Tasks 7.1, 7.5: a halt ping passes straight through both windows, and takes what is pending
// with it.
func TestAHaltPingGoesAtOnce(t *testing.T) {
	dw := newHeldWorld(t)
	a := tid(t, "alpha")
	dw.live(a)
	dw.facts(false)
	dw.persist(a, humanItem(a, 1, startWall, "a human, settling"), peerItem(a, 2, startWall+1, "an agent"))
	dw.short(humanSettle, time.Second)
	dw.persist(a, haltItem(a, 3, startWall+2))
	carries(t, dw.next().text, 1, 2, 3)
}
