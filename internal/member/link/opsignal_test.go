package link

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// signalMsg is the keeper's signal, given ago before now.
func (w *linkWorld) signalMsg(kind string, minutes int, id string, ago time.Duration) wire.Msg {
	at := w.clk.WallMS() - ago.Milliseconds()
	return wire.Msg{Kind: wire.KindSignal, Signal: &state.OperatorSignal{V: state.Version, Kind: kind, Minutes: minutes, AtMS: at, ID: id}}
}

// taken is the id of the next signal the link tells the keeper it is done with; the session's
// other reports between are passed over.
func (w *linkWorld) taken() string {
	w.t.Helper()
	for {
		select {
		case g := <-w.in:
			switch {
			case g.err != nil:
				w.t.Fatalf("waiting for taken: %v", g.err)
			case g.m.Kind == wire.KindTaken:
				return g.m.Taken.ID
			}
		case <-testwait.Done(w.t):
			w.t.Fatal("no taken")
		}
	}
}

// R87: the keeper's operator signal reaches an idle session on its inbox socket, as its own
// delivery, at once, with the minutes left since it was given.
func TestAnOperatorSignalIsDelivered(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000a", 2*time.Minute), nil)
	text := w.notice(in)
	for _, want := range []string{"a signal from the machine's owner: this machine reboots in 3 minutes", "authority: the owner's signal"} {
		if !strings.Contains(text, want) {
			t.Fatalf("signal %q lacks %q", text, want)
		}
	}
	if id := w.taken(); id != "000000000000000a" {
		t.Fatalf("taken %s", id)
	}
}

// R87, project_duration_overflow: a signal whose minutes are past the file's bound (a week, or
// so many that minutes times a minute would wrap) is never current, so never told.
func TestASignalPastItsBoundIsNotCurrent(t *testing.T) {
	log := &logBuf{}
	l := newLink(Config{Clock: clock.NewFake(time.Hour, startWall), Log: log})
	for _, minutes := range []int{7*24*60 + 1, math.MaxInt} {
		s := state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: minutes, AtMS: startWall, ID: "000000000000000d"}
		if sig, current, err := l.notice(s); current || err == nil {
			t.Fatalf("notice of %d minutes = %+v, current %t, err %v", minutes, sig, current, err)
		}
	}
}

// A signal with no time, which the keeper never sends, is shown with the seat down and taken, and
// the link goes on: it is persisted input, so ending the link would end every restart. A signal
// told after it is another identity and leaves the hold; the longest a signal can run ends it.
func TestNoTimeSignalHeld(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 7*24*60 + 1, AtMS: w.clk.WallMS(), ID: "000000000000000d"})
	s := w.statusHolding("has no time")
	if !strings.Contains(s, `"down":true`) {
		t.Fatalf("the seat is not shown down while the signal is held: %s", s)
	}
	if id := w.taken(); id != "000000000000000d" {
		t.Fatalf("taken %s", id)
	}
	if l.exitCode() != 0 || !strings.Contains(w.log.String(), "has no time") {
		t.Fatalf("exit %d log %q", l.exitCode(), w.log.String())
	}
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000e", 0), nil)
	w.notice(in)
	if id := w.taken(); id != "000000000000000e" || !strings.Contains(w.status(), "has no time") {
		t.Fatalf("taken %s: another signal's hold was let go", id)
	}
	w.clk.StepWall((8 * 24 * time.Hour).Milliseconds())
	until(t, func() bool { return !strings.Contains(w.status(), `"down":true`) })
}

// A signal of a kind that cannot be timed (one the session is never told) is the same: shown,
// taken, the link goes on.
func TestBadSignalHeld(t *testing.T) {
	w, _ := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: "bogus", Minutes: 5, AtMS: w.clk.WallMS(), ID: "000000000000000f"})
	s := w.statusHolding("cannot be timed")
	if !strings.Contains(s, `"down":true`) {
		t.Fatalf("the seat is not shown down: %s", s)
	}
	if id := w.taken(); id != "000000000000000f" {
		t.Fatalf("taken %s", id)
	}
	if l.exitCode() != 0 {
		t.Fatalf("exit %d", l.exitCode())
	}
}

// unrenderable is a notice the session can never be told, which the clock's timing cannot make:
// the slot refuses its kind.
func unrenderable(state.OperatorSignal) (proto.OperatorSignal, bool, error) {
	return proto.OperatorSignal{Kind: "bogus", Minutes: 5}, true, nil
}

// A signal the session is sent that its slot refuses never can be told: held and taken, the link
// goes on.
func TestSignalSlotErrorHeld(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.noticeHook = unrenderable
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 5, AtMS: w.clk.WallMS(), ID: "0000000000000013"})
	w.statusHolding("cannot be told")
	if id := w.taken(); id != "0000000000000013" || l.exitCode() != 0 || l.owedSignal.Load() != nil || len(in.Frames()) != 0 {
		t.Fatalf("taken %s exit %d owed %v frames %+v", id, l.exitCode(), l.owedSignal.Load(), in.Frames())
	}
}

// The owed signal that cannot render at the prompt is the same, and the keeper is told it is
// taken once.
func TestOwedSignalTakenOnce(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.noticeHook = unrenderable
	l.owedSignal.Store(&state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 5, AtMS: w.clk.WallMS(), ID: "0000000000000014"})
	if lines := l.owedSignalLines(); len(lines) != 0 || l.exitCode() != 0 || len(l.holds.list()) != 1 || len(in.Frames()) != 0 {
		t.Fatalf("lines %v exit %d holds %+v", lines, l.exitCode(), l.holds.list())
	}
	l.taken("0000000000000015")
	if first := w.taken(); first != "0000000000000014" {
		t.Fatalf("taken %s", first)
	}
	if second := w.taken(); second != "0000000000000015" {
		t.Fatalf("the signal was taken twice: next taken %s", second)
	}
}

// A signal past its time tells the session nothing, so it does not let go of the hold of a signal
// never told.
func TestAStaleSignalKeepsTheHold(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	l := w.link()
	l.signal(t.Context(), state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: 7*24*60 + 1, AtMS: w.clk.WallMS(), ID: "0000000000000016"})
	if id := w.taken(); id != "0000000000000016" {
		t.Fatalf("taken %s", id)
	}
	stale := w.signalMsg(state.SignalRebootWarning, 5, "0000000000000017", 6*time.Minute).Signal
	l.signal(t.Context(), *stale)
	if id := w.taken(); id != "0000000000000017" {
		t.Fatalf("taken %s", id)
	}
	if len(l.holds.list()) != 1 || len(in.Frames()) != 0 {
		t.Fatalf("the hold was released by a signal that told nothing: %+v", l.holds.list())
	}
}

// An owed signal that cannot be timed at the prompt is held and taken, not fatal.
func TestOwedNoTimeSignalHeld(t *testing.T) {
	_, l := bareLink(t)
	l.owedSignal.Store(&state.OperatorSignal{V: state.Version, Kind: state.SignalRebootWarning, Minutes: math.MaxInt, AtMS: startWall, ID: "0000000000000010"})
	if lines := l.owedSignalLines(); len(lines) != 0 || l.exitCode() != 0 || len(l.holds.list()) != 1 {
		t.Fatalf("lines %v exit %d holds %+v", lines, l.exitCode(), l.holds.list())
	}
}

// R87: signals the socket did not take are the next prompt's, once, and in the keeper's order:
// a withdrawal that follows its warning is what the prompt says, never the warning; a warning
// whose minutes have run out is not told at all. The keeper hears a signal taken only once the
// prompt has it (or it is past its time), so one still owed is held for the next link.
func TestAnUndeliveredSignalIsThePrompts(t *testing.T) {
	w, in := toldWorld(t, tid(t, "alpha"))
	in.Refuse()
	l := w.link()
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000a", 0), nil)
	w.send(w.signalMsg(state.SignalRebootCancelled, 0, "000000000000000b", 0), nil)
	until(t, func() bool {
		s := l.owedSignal.Load()
		return s != nil && s.ID == "000000000000000b"
	})
	text := contextOf(t, w.hook(wire.OpHookPrompt))
	if !strings.Contains(text, "a signal from the machine's owner: the reboot is cancelled") || strings.Contains(text, "reboots in") {
		t.Fatalf("prompt %q", text)
	}
	if id := w.taken(); id != "000000000000000b" {
		t.Fatalf("taken %s before the prompt took the withdrawal", id)
	}
	if text := contextOf(t, w.hook(wire.OpHookPrompt)); strings.Contains(text, "signal") {
		t.Fatalf("told twice: %q", text)
	}
	w.send(w.signalMsg(state.SignalRebootWarning, 5, "000000000000000c", 6*time.Minute), nil)
	until(t, func() bool {
		return strings.Contains(w.log.String(), "000000000000000c (reboot-warning) is past its time")
	})
	if id := w.taken(); id != "000000000000000c" {
		t.Fatalf("taken %s", id)
	}
}
