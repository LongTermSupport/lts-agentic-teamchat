package link

import (
	"context"
	"errors"
	"sync"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// owed is what the link owes the engine and hands it off any request's deadline (issue 73): the
// latest session facts and unusable counts not yet taken, which applyOwed gives the engine on
// the link's run context, waiting as long as the state goroutine is busy. A hook only fills the
// slot, so its answer never waits for the engine and a busy engine loses nothing.
type owed struct {
	mu       sync.Mutex
	seq      int64
	given    int64
	facts    *engine.SessionFacts
	unusable *state.Unusable
	// second is the latest refused second Claude Code not yet taken (issue 183).
	second *state.RefusedClaude
	wake   chan struct{}
}

// secondClaude owes r, which replaces any refusal owed: the latest holds the count of every
// earlier one.
func (o *owed) secondClaude(r state.RefusedClaude) {
	o.mu.Lock()
	o.second = &r
	o.mu.Unlock()
	o.poke()
}

// takeSecond empties the refusal slot: the refusal owed, nil for none.
func (o *owed) takeSecond() *state.RefusedClaude {
	o.mu.Lock()
	defer o.mu.Unlock()
	r := o.second
	o.second = nil
	return r
}

// restoreSecond owes r again after a failed give, unless a newer refusal was owed meanwhile.
func (o *owed) restoreSecond(r *state.RefusedClaude) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.second == nil {
		o.second = r
	}
}

// session owes f, numbered after every fact owed before it; a field f leaves empty keeps the
// value of facts owed and not yet taken. It is the facts now owed.
func (o *owed) session(f engine.SessionFacts) engine.SessionFacts {
	o.mu.Lock()
	o.seq++
	f.Seq = o.seq
	if old := o.facts; old != nil {
		f.Socket = cmpOr(f.Socket, old.Socket)
		f.Token = cmpOr(f.Token, old.Token)
		f.Transcript = cmpOr(f.Transcript, old.Transcript)
	}
	o.facts = &f
	o.mu.Unlock()
	o.poke()
	return f
}

// taken is the engine's word that it took the facts numbered seq (and every one before it), on its
// state goroutine: what is owed is then no longer owed, whatever is still to be given again.
func (o *owed) taken(seq int64) {
	o.mu.Lock()
	o.given = max(o.given, seq)
	o.mu.Unlock()
}

// pending is whether facts numbered are not yet taken by the engine: a seat that cannot receive
// until they are.
func (o *owed) pending() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.seq > o.given
}

// restore owes again what a failed give took, unless something newer was owed meanwhile.
func (o *owed) restore(f *engine.SessionFacts, u *state.Unusable) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if f != nil && o.facts == nil {
		o.facts = f
	}
	if u != nil && o.unusable == nil {
		o.unusable = u
	}
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// unusableCounts owes u, which replaces any counts owed: they are session.json's, so the latest
// holds every earlier one.
func (o *owed) unusableCounts(u state.Unusable) {
	o.mu.Lock()
	o.unusable = &u
	o.mu.Unlock()
	o.poke()
}

func (o *owed) poke() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// take empties the slot: the facts and counts owed, nil for none.
func (o *owed) take() (*engine.SessionFacts, *state.Unusable) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, u := o.facts, o.unusable
	o.facts, o.unusable = nil, nil
	return f, u
}

// oweSession owes the engine the session's facts, and is them, numbered.
func (l *link) oweSession(f engine.SessionFacts) engine.SessionFacts { return l.debt.session(f) }

// oweUnusable owes the engine the unusable counts.
func (l *link) oweUnusable(u state.Unusable) { l.debt.unusableCounts(u) }

// oweSecondClaude owes the engine the refused second Claude Code.
func (l *link) oweSecondClaude(r state.RefusedClaude) { l.debt.secondClaude(r) }

// applyOwed gives the engine what is owed each time something is, until the link ends: on the
// run context, so a call waits for a busy state goroutine and fails only when the engine has ended
// or the link is ending. No retry mends either, so a failure ends the link (a seat that cannot
// register is not left looking healthy); one on a context that has ended is the link ending
// already. Facts a hook's view already gave are given again; the engine keeps the newest by number.
func (l *link) applyOwed(ctx context.Context) {
	for {
		select {
		case <-l.quit:
			return
		case <-ctx.Done():
			return
		case <-l.debt.wake:
		}
		if !l.giveAndRefresh(ctx) {
			return
		}
	}
}

// giveAndRefresh gives the engine what is owed and then shows the holds that changed, and is
// whether the loop goes on. A failure to give ends the link; a refresh that finds the engine
// stopped does not, for a hold made as the link ends has no status left to show in and the link is
// ending already (ErrStopped is that and nothing else: any other error of a refresh fails).
func (l *link) giveAndRefresh(ctx context.Context) bool {
	err := l.giveOwed(ctx)
	if err == nil && l.holds.refreshDue() {
		err = l.eng.Refresh(ctx)
		if errors.Is(err, engine.ErrStopped) {
			return false
		}
	}
	if err != nil {
		if ctx.Err() == nil {
			l.fail("the session's facts are not given the engine", err)
		}
		return false
	}
	return true
}

// giveOwed gives the engine the facts and counts owed; a failure owes them again.
func (l *link) giveOwed(ctx context.Context) error {
	facts, unusable := l.debt.take()
	if facts != nil {
		if err := l.eng.SetSession(ctx, *facts); err != nil {
			l.debt.restore(facts, unusable)
			return err
		}
	}
	if unusable != nil {
		if err := l.eng.SetUnusable(ctx, *unusable); err != nil {
			l.debt.restore(nil, unusable)
			return err
		}
	}
	if second := l.debt.takeSecond(); second != nil {
		if err := l.eng.SetSecondClaude(ctx, *second); err != nil {
			l.debt.restoreSecond(second)
			return err
		}
	}
	return nil
}
