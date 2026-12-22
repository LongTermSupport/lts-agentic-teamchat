package link

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/hooktext"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// queueSignal takes the operator's signal the keeper read from the control directory (Plan
// 00265 R87) and tells the queue's signals in the keeper's order, one goroutine at a time, so
// a withdrawal never overtakes the warning it withdraws.
func (l *link) queueSignal(ctx context.Context, s state.OperatorSignal) {
	l.signalMu.Lock()
	defer l.signalMu.Unlock()
	l.signals = append(l.signals, s)
	if l.draining {
		return
	}
	l.draining = true
	l.bg.Go(func() { l.drainSignals(ctx) })
}

func (l *link) drainSignals(ctx context.Context) {
	for {
		l.signalMu.Lock()
		if len(l.signals) == 0 {
			l.draining = false
			l.signalMu.Unlock()
			return
		}
		s := l.signals[0]
		l.signals = l.signals[1:]
		l.signalMu.Unlock()
		l.signal(ctx, s)
	}
}

// notice is s as the session is told it now: a warning with the minutes left (at least 1),
// and false for a warning whose minutes have run out, a withdrawal past state.CancelFresh, or
// a signal with no time.
func (l *link) notice(s state.OperatorSignal) (proto.OperatorSignal, bool, error) {
	now := l.cfg.Clock.WallMS()
	end, err := s.UntilMS()
	if err != nil {
		return proto.OperatorSignal{}, false, err
	}
	if now >= end {
		return proto.OperatorSignal{}, false, nil
	}
	if s.Kind == state.SignalRebootCancelled {
		return proto.OperatorSignal{Kind: s.Kind}, true, nil
	}
	minute := time.Minute.Milliseconds()
	left := int((end - now + minute - 1) / minute)
	return proto.OperatorSignal{Kind: s.Kind, Minutes: min(left, s.Minutes)}, true, nil
}

// noticeOf is notice, or the test's noticeHook.
func (l *link) noticeOf(s state.OperatorSignal) (proto.OperatorSignal, bool, error) {
	if l.noticeHook != nil {
		return l.noticeHook(s)
	}
	return l.notice(s)
}

// fixSignal is the next step for a signal the session cannot be told.
const fixSignal = "the signal is not told and is taken; once holds.json records it, this clears by itself when the signal's own time has passed; if a hold on holds.json is shown too, or to clear this sooner, remove holds.json from the run directory and restart the member"

// holdSignalErr shows a signal that can never be told, with the seat held. The caller tells the
// keeper it is taken, once, so no restart meets it again.
func (l *link) holdSignalErr(s state.OperatorSignal, what string, err error) {
	l.owedSignal.Store(nil)
	l.hold(holdKey(state.HoldSignal, s.ID), "the operator signal "+s.ID+" "+what, err, fixSignal)
	why := state.WhyUntold
	if what == whatUntimed {
		why = state.WhyUntimed
	}
	l.keep(state.Hold{Kind: state.HoldSignal, ID: s.ID, Why: why, Until: l.signalHoldEnd(s)})
}

// signal tells one signal on the inbox socket in the delivery loop's turn, as MEMBERSHIP is: a
// local fact from the owner on the host, never sent over the homeserver. One the socket did not
// take is owed to the next prompt; one told, past its time or unrenderable replaces any owed
// before it (a later signal supersedes an earlier one); one that cannot render or be timed never
// can, and the same input would end every restart, so it is shown with the seat held (a signal
// never told is a session that was not warned) and taken, until a signal is told. The keeper is
// told the signal is taken only once the session has it or it can never be told, so one owed when
// this link ends reaches the next.
func (l *link) signal(ctx context.Context, s state.OperatorSignal) {
	sig, current, err := l.noticeOf(s)
	if err != nil {
		l.holdSignalErr(s, "cannot be timed", err)
		l.taken(s.ID)
		return
	}
	if !current {
		l.logf("link: the operator signal %s (%s) is past its time; not told", s.ID, s.Kind)
		l.owedSignal.Store(nil)
		l.taken(s.ID)
		return
	}
	written, err := l.eng.SendSignal(ctx, sig)
	if se, ok := errors.AsType[*proto.SlotError](err); ok {
		l.holdSignalErr(s, "cannot be told", se)
		l.taken(s.ID)
		return
	}
	if err != nil || !written {
		l.logErr("send the operator signal", err)
		l.owedSignal.Store(&s)
		return
	}
	l.owedSignal.Store(nil)
	l.releaseSignal(s.ID)
	l.logf("link: the operator signal %s (%s) delivered", s.ID, s.Kind)
	l.taken(s.ID)
}

// owedSignalLines is the prompt's signal: the one the socket did not take, with the minutes
// left now, rendered with a fresh nonce, said once; none once its time has passed.
func (l *link) owedSignalLines() []string {
	s := l.owedSignal.Swap(nil)
	if s == nil {
		return nil
	}
	defer l.taken(s.ID)
	sig, current, err := l.noticeOf(*s)
	if err != nil {
		l.holdSignalErr(*s, "cannot be timed", err)
		return nil
	}
	if !current {
		return nil
	}
	nonce, err := newNonce()
	if err == nil {
		var text string
		text, err = sig.Render(nonce)
		if err == nil {
			l.releaseSignal(s.ID)
			return []string{hooktext.Membership(strings.Split(text, "\n"))}
		}
	}
	l.holdSignalErr(*s, "cannot be told", err)
	return nil
}

// taken tells the keeper this link is done with the signal id.
//
//startpath:out the keeper's word that a signal is taken, a message sent with nothing to log
func (l *link) taken(id string) {
	l.send(wire.Msg{Kind: wire.KindTaken, Taken: &wire.Taken{ID: id}})
}
