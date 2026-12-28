package engine

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// advanceThroughTheHold moves the fake clock the d that fires the engine's retry hold, and calls
// release, which lets the engine go on from a check the test holds, in the order the caller gives
// it. The advance comes first here and nothing waits for the hold to be armed.
func (w *world) advanceThroughTheHold(d time.Duration, release func()) {
	w.t.Helper()
	w.clk.Advance(d)
	release()
}

// A queued question whose number another question takes is dropped at its retry even when the
// engine arms its retry hold late: the fake team holds the engine between the counted check and
// the check's return, so the hold the advance is meant to fire is armed only after the test has
// let the check return. A test that advances before the hold is armed fires nothing, the hold is
// armed from the advanced time, and the post is never dropped.
func TestQX3AQueuedQuestionWhoseCheckIsHeldIsDroppedWhenItsNumberIsTaken(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.queuedQuestion(ops)
	f := w.fake(ops)
	f.setPostable(team.ErrQuestionsNotReady)
	f.holdAfterTheCheck(t)
	f = w.sendingUnder(ops, s, coordinatorRoster(ops))
	waitFor(w, func() bool { return f.postableChecks() > 0 })
	f.setPostable(&proto.RefusalError{
		Reason: proto.ReasonTarget, Detail: "Q1 is another question now",
	})
	w.advanceThroughTheHold(retryHold, f.letTheCheckReturn)
	w.until(w.sendsLeft(ops))
	if len(f.notices.sent()) != 0 || len(w.store(ops).Outbox.Sending) != 0 {
		t.Errorf("a question whose number is taken: sent %v, sending %d, want none of either",
			f.notices.sent(), len(w.store(ops).Outbox.Sending))
	}
}
