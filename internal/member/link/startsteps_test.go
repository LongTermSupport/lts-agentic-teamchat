package link

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00012: a start-up step whose failure is logged and passed over leaves a seat that looks
// healthy (issue 112). These tests are of the steps that now end the link, return the error or
// show it in status.

// bareLink is a link built as the keeper's launch builds it, its engine made and not running, so
// a call on a context that has ended fails at once and no other can finish. Its control socket and
// the keeper's end are closed with the test.
func bareLink(t *testing.T) (*linkWorld, *link) {
	t.Helper()
	return bareLinkIn(t, newLinkWorld(t))
}

// bareLinkIn is bareLink in the world w, which the caller may have set up.
func bareLinkIn(t *testing.T, w *linkWorld) (*linkWorld, *link) {
	t.Helper()
	t.Cleanup(func() {
		check(t, w.cfg.Control.Close())
		if err := w.conn.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	l := newLink(w.cfg)
	l.parent = w.parent
	launch := wire.Launch{Run: w.run, Kind: state.KindCCY, Launch: state.LaunchClaude, Inbound: state.InboundAccept, Cwd: "/work", Seats: 1}
	if code := l.build(launch); code != 0 {
		t.Fatalf("build = %d: %s", code, w.log.String())
	}
	return w, l
}

func ended(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

// badSeat is a descriptor that is not the seat's lock: the adopt fails.
func badSeat(t *testing.T, w *linkWorld) *os.File {
	t.Helper()
	f, err := os.Open(w.dir)
	check(t, err)
	return f
}

// takenFacts is the facts the debt gives, which must owe no counts.
func takenFacts(t *testing.T, o *owed) *engine.SessionFacts {
	t.Helper()
	facts, counts := o.take()
	if counts != nil {
		t.Fatalf("counts owed %+v", counts)
	}
	return facts
}

// The debt is pending from the facts' numbering until the engine says it took them, and a later
// number taken is not an earlier one's.
func TestTheDebtIsPendingUntilTheEngineTakesTheFacts(t *testing.T) {
	o := owed{wake: make(chan struct{}, 1)}
	if o.pending() {
		t.Fatal("pending before any facts were owed")
	}
	first := o.session(engine.SessionFacts{Socket: "/a.sock"})
	second := o.session(engine.SessionFacts{Idle: true})
	if !o.pending() {
		t.Fatal("not pending with facts owed")
	}
	o.taken(first.Seq)
	if !o.pending() {
		t.Fatal("pending ended with the first facts taken, the second still owed")
	}
	o.taken(second.Seq)
	if o.pending() {
		t.Fatal("still pending once both were taken")
	}
	o.taken(1)
	if o.pending() {
		t.Fatal("an earlier number taken made it pending again")
	}
}

// A restored debt gives back what a failed give took, never over newer facts.
func TestARestoredDebtKeepsNewerFacts(t *testing.T) {
	o := owed{wake: make(chan struct{}, 1)}
	o.session(engine.SessionFacts{Socket: "/a.sock"})
	o.restore(takenFacts(t, &o), nil)
	again := takenFacts(t, &o)
	if again == nil || again.Socket != "/a.sock" {
		t.Fatalf("restored %+v", again)
	}
	o.session(engine.SessionFacts{Socket: "/b.sock"})
	o.restore(again, nil)
	if newest := takenFacts(t, &o); newest.Socket != "/b.sock" {
		t.Fatalf("the restore replaced newer facts: %+v", newest)
	}
}

// Task 2.1: a registration given on a context that has ended fails and stays owed, then the next try
// gives it: the seat is registered. Nothing is lost between them.
func TestACancelledGiveIsOwedThenGiven(t *testing.T) {
	_, l := bareLink(t)
	l.oweSession(engine.SessionFacts{Socket: "/a.sock", Token: heldToken, Transcript: "/a.jsonl"})
	if err := l.giveOwed(ended(t)); !errors.Is(err, context.Canceled) {
		t.Fatalf("giveOwed on an ended context = %v", err)
	}
	if !l.debt.pending() {
		t.Fatal("the failed registration is not owed any more")
	}
	run, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- l.eng.Run(run) }()
	t.Cleanup(func() {
		cancel()
		check(t, <-done)
	})
	check(t, l.giveOwed(t.Context()))
	if l.debt.pending() {
		t.Fatal("still owed once the engine took the facts")
	}
	until(t, l.eng.Live)
}

// A registration that keeps failing is a link that ends, never a seat that looks healthy: the
// failure is the engine's having ended, which no retry mends. A link whose own context ended is
// ending anyway and is not a failure.
func TestAGiveThatCannotEndsTheLink(t *testing.T) {
	w, l := bareLink(t)
	l.oweSession(engine.SessionFacts{Socket: "/a.sock"})
	l.applyOwed(ended(t))
	if l.exitCode() != 0 {
		t.Fatalf("a link whose context ended is failed: %d", l.exitCode())
	}
	run, cancel := context.WithCancel(t.Context())
	cancel()
	check(t, l.eng.Run(run))
	l.oweSession(engine.SessionFacts{Socket: "/b.sock"})
	l.applyOwed(t.Context())
	if l.exitCode() != exits.ExitInternal {
		t.Fatalf("exit code = %d, want %d", l.exitCode(), exits.ExitInternal)
	}
	if !strings.Contains(w.log.String(), "the session's facts are not given the engine") {
		t.Fatalf("link.log = %q", w.log.String())
	}
	select {
	case <-l.failed:
	default:
		t.Fatal("the link was not told it failed")
	}
}

// A hold made once the engine has stopped cannot be shown in status, and the engine ending is the
// link ending, not a failure of its own: the exit stays clean.
func TestAHoldAtShutdownIsClean(t *testing.T) {
	_, l := bareLink(t)
	run, cancel := context.WithCancel(t.Context())
	cancel()
	check(t, l.eng.Run(run))
	l.hold(holdRender, "the render count cannot be recorded in session.json", errors.New("disk full"), fixRecord)
	l.applyOwed(t.Context())
	if l.exitCode() != 0 {
		t.Fatalf("a hold during shutdown ended the link with %d", l.exitCode())
	}
}

// The same hold, made again, is logged once: a record that cannot be written is met on every
// prompt and must not fill stderr.
func TestAnIdenticalHoldIsLoggedOnce(t *testing.T) {
	w, l := bareLink(t)
	for range 3 {
		l.hold(holdTold, "the membership told cannot be recorded in session.json", errors.New("disk full"), fixRecord)
	}
	if n := strings.Count(w.log.String(), "cannot be recorded in session.json"); n != 1 {
		t.Fatalf("logged %d times: %q", n, w.log.String())
	}
	l.hold(holdTold, "the membership told cannot be recorded in session.json", errors.New("read-only"), fixRecord)
	if n := strings.Count(w.log.String(), "cannot be recorded in session.json"); n != 2 {
		t.Fatalf("a changed hold is not logged: %d: %q", n, w.log.String())
	}
}

// The first failure is the link's cause; later ones are logged and do not replace it.
func TestTheFirstFailureIsTheLinksExit(t *testing.T) {
	w, l := bareLink(t)
	l.fail("the first", errors.New("one"))
	l.fail("the second", errors.New("two"))
	if l.exitCode() != exits.ExitInternal {
		t.Fatalf("exit = %d", l.exitCode())
	}
	if log := w.log.String(); !strings.Contains(log, "the first: one") || !strings.Contains(log, "the second: two") {
		t.Fatalf("link.log = %q", log)
	}
}

// A hook whose request ended before the engine took its facts (issue 112) still answers the
// frame, says what failed, and the facts are given on the link's own context: the seat registers.
func TestAHookEndedStillRegisters(t *testing.T) {
	a := tid(t, "alpha")
	w := newHookWorld(t, a)
	l := w.link()
	ans, err := l.answerHook(ended(t), wire.OpHookSessionStart, w.args(wire.OpHookSessionStart), true, os.Getpid())
	if !strings.Contains(string(ans.Line), "team alpha") {
		t.Fatalf("the hook was not answered with the frame: %s", ans.Line)
	}
	if err == nil || !strings.Contains(err.Error(), "owed to the engine") {
		t.Fatalf("the failure is not returned: %v", err)
	}
	until(t, func() bool { return l.eng.Live() && !l.debt.pending() })
}

// Add: a seat whose descriptor is not its lock is shown down in status, and the link goes on.
func TestAnAddNotAdoptedIsDown(t *testing.T) {
	w := newLinkWorld(t)
	a, b := tid(t, "alpha"), tid(t, "beta")
	w.ready(b)
	m, fd := w.seat(a)
	check(t, fd.Close())
	w.send(m, badSeat(t, w))
	s := w.statusHolding(a.String())
	if !strings.Contains(s, `"down":true`) {
		t.Fatalf("status %q", s)
	}
	if code := w.link().exitCode(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

// Add on a context that has ended: the failure to show the team is returned, which ends the link.
func TestAnAddThatCannotBeShownIsReturned(t *testing.T) {
	w, l := bareLink(t)
	err := l.add(ended(t), addOf(tid(t, "alpha")).Add, badSeat(t, w))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("add = %v", err)
	}
	if !strings.Contains(w.log.String(), "adopt the seat") {
		t.Fatalf("link.log = %q", w.log.String())
	}
}

// Dispatch ends the link, and says so, when the engine cannot take a message the keeper sent.
func TestDispatchEndsOnEngineFail(t *testing.T) {
	a := tid(t, "alpha")
	cases := map[string]func(t *testing.T, w *linkWorld) received{
		"add": func(t *testing.T, w *linkWorld) received {
			t.Helper()
			return received{m: addOf(a), fd: badSeat(t, w)}
		},
		"desired": func(*testing.T, *linkWorld) received {
			return received{m: wire.Msg{Kind: wire.KindDesired, Desired: &state.ReportDesired{State: state.DesiredApplied}}}
		},
		"refused": func(_ *testing.T, w *linkWorld) received {
			return received{m: wire.Msg{Kind: wire.KindRefused, Refused: &wire.Refused{Team: a, HolderRun: w.run}}}
		},
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			w, l := bareLink(t)
			if !l.dispatch(ended(t), msg(t, w)) {
				t.Fatal("the link goes on")
			}
			if !strings.Contains(w.log.String(), "the session ends") {
				t.Fatalf("link.log = %q", w.log.String())
			}
		})
	}
}

// Dispatch ends the link on a keeper that is gone, an end it was sent, and a message the protocol
// refuses (which is a failure); it goes on for a message that is not the keeper's.
func TestDispatchKeeperEnd(t *testing.T) {
	w, l := bareLink(t)
	ctx, gone := t.Context(), ended(t)
	if l.dispatch(ctx, received{m: wire.Msg{Kind: wire.KindToken, Token: &wire.Token{Token: heldToken}}}) {
		t.Fatal("a token ends the link")
	}
	if l.dispatch(ctx, received{m: wire.Msg{Kind: wire.KindStarted, Started: &wire.Started{}}}) {
		t.Fatal("a message that is not the keeper's ends the link")
	}
	if !strings.Contains(w.log.String(), "is not the keeper's to send") {
		t.Fatalf("link.log = %q", w.log.String())
	}
	if !l.dispatch(gone, received{m: wire.Msg{Kind: wire.KindEnd, End: &wire.End{How: wire.EndStop}}}) {
		t.Fatal("an end does not end the link")
	}
	if !l.dispatch(gone, received{err: errKeeperExited}) {
		t.Fatal("a keeper that is gone does not end the link")
	}
	if l.exitCode() != 0 {
		t.Fatalf("exit %d for a keeper that ended", l.exitCode())
	}
	if !l.dispatch(gone, received{err: wire.ErrProtocol}) {
		t.Fatal("a message the protocol refuses does not end the link")
	}
	if l.exitCode() != exits.ExitInternal {
		t.Fatalf("exit %d for a protocol failure", l.exitCode())
	}
}

// The adds' wait returns what ends the link: the failure to show a team, a message the protocol
// refuses, and the link's own failure.
func TestTheAddsWaitReturnsWhatEndsTheLink(t *testing.T) {
	w, l := bareLink(t)
	l.msgs = make(chan received, 1)
	hold := make(chan time.Time)
	l.msgs <- received{m: addOf(tid(t, "alpha")), fd: badSeat(t, w)}
	got := l.awaitAdds(ended(t), hold, 1)
	if got == nil || !errors.Is(got.err, context.Canceled) {
		t.Fatalf("awaitAdds = %+v", got)
	}
	l.msgs <- received{err: wire.ErrProtocol}
	got = l.awaitAdds(t.Context(), hold, 1)
	if got == nil || !errors.Is(got.err, wire.ErrProtocol) {
		t.Fatalf("awaitAdds on a refused message = %+v", got)
	}
	l.fail("a test", errors.New("boom"))
	got = l.awaitAdds(t.Context(), hold, 1)
	if got == nil || !errors.Is(got.err, errLinkFailed) {
		t.Fatalf("awaitAdds on a failed link = %+v", got)
	}
}

// A launch's wait ends on a message the protocol refuses, naming it, and does not go on.
func TestLaunchWaitProtocol(t *testing.T) {
	w := newLinkWorld(t)
	l := newLink(w.cfg)
	l.parent = w.parent
	t.Cleanup(func() {
		check(t, w.cfg.Control.Close())
		if err := w.conn.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	l.msgs = make(chan received, 1)
	l.msgs <- received{err: wire.ErrProtocol}
	_, code, ok := l.awaitLaunch(make(chan time.Time))
	if ok || code != exits.ExitConfig {
		t.Fatalf("awaitLaunch = %d, %v", code, ok)
	}
	if !strings.Contains(w.log.String(), wire.ErrProtocol.Error()) {
		t.Fatalf("link.log = %q", w.log.String())
	}
}

// breakSession makes session.json unwritable (a directory stands where the file is) and returns
// the repair.
func breakSession(t *testing.T, w *linkWorld) (repair func()) {
	t.Helper()
	session := w.layout.Run(w.run).Session()
	exists, err := w.root.Exists(session)
	check(t, err)
	if exists {
		check(t, w.root.Unlink(session))
	}
	check(t, w.root.Mkdir(session))
	return func() { check(t, w.root.RemoveTree(session)) }
}

// build wires the engine's holds and its taken notice to the link's debt: a registration owed is a
// hold the engine shows, and the engine's taking the facts lets it go.
func TestBuildWiresDebt(t *testing.T) {
	w := newLinkWorld(t)
	made := w.engineConfig()
	_, l := bareLinkIn(t, w)
	cfg := <-made
	if cfg.SeatHolds == nil || cfg.SessionTaken == nil {
		t.Fatalf("the engine is made without the debt: holds %t taken %t", cfg.SeatHolds != nil, cfg.SessionTaken != nil)
	}
	if len(cfg.SeatHolds()) != 0 {
		t.Fatalf("held with nothing owed: %+v", cfg.SeatHolds())
	}
	owed := l.oweSession(engine.SessionFacts{Socket: "/a.sock"})
	if got := cfg.SeatHolds(); len(got) != 1 || !strings.Contains(got[0].Cause, "cannot receive") {
		t.Fatalf("holds %+v with the registration owed", got)
	}
	cfg.SessionTaken(owed.Seq)
	if got := cfg.SeatHolds(); len(got) != 0 {
		t.Fatalf("holds %+v once the engine took the facts", got)
	}
}

// A session.json that cannot be written for the told membership is shown with the seat held and
// owed again, never the link's end: the next write that works lets it go.
func TestToldWriteHeld(t *testing.T) {
	w, l := bareLink(t)
	repair := breakSession(t, w)
	l.recordTold(change{told: newTold(1)})
	if l.exitCode() != 0 || !l.mem.owed.Load() || len(l.holds.list()) != 1 {
		t.Fatalf("exit %d owed %t holds %+v", l.exitCode(), l.mem.owed.Load(), l.holds.list())
	}
	repair()
	l.recordTold(change{told: newTold(1)})
	if l.mem.owed.Load() || len(l.holds.list()) != 0 {
		t.Fatalf("owed %t holds %+v after the write worked", l.mem.owed.Load(), l.holds.list())
	}
}

// The render count that cannot be written is shown with the seat held and written again at the
// next try; the link goes on.
func TestRenderWriteHeld(t *testing.T) {
	w, l := bareLink(t)
	l.onUnusable(state.Unusable{Render: 3})
	repair := breakSession(t, w)
	l.writeRender()
	if l.exitCode() != 0 || len(l.holds.list()) != 1 || !l.renderDirty {
		t.Fatalf("exit %d holds %+v dirty %t", l.exitCode(), l.holds.list(), l.renderDirty)
	}
	repair()
	l.writeRender()
	if len(l.holds.list()) != 0 || w.sessionFile().Unusable.Render != 3 {
		t.Fatalf("holds %+v render %d after the write worked", l.holds.list(), w.sessionFile().Unusable.Render)
	}
}

// A link that failed before the keeper's launch came ends the wait at once, with the internal
// failure, rather than waiting out the launch's time.
func TestTheLaunchWaitEndsOnAFailedLink(t *testing.T) {
	w := newLinkWorld(t)
	l := newLink(w.cfg)
	l.parent = w.parent
	t.Cleanup(func() {
		check(t, w.cfg.Control.Close())
		if err := w.conn.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
	})
	l.fail("a test", errors.New("boom"))
	_, code, ok := l.awaitLaunch(make(chan time.Time))
	if ok || code != exits.ExitInternal {
		t.Fatalf("awaitLaunch = %d, %v", code, ok)
	}
}
