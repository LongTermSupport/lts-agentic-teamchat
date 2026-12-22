package engine

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/alarm"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// silentAfter is the liveness alarm's window: the silence of a seat with something owed that is
// reported to its coordinator, unless Config.SilentAfter names another. silentPostWait bounds one
// notice's send.
const (
	silentAfter    = 15 * time.Minute
	silentPostWait = 30 * time.Second
)

// alarmState is the liveness alarm's memory (Plan 00026), the state goroutine's alone but for the
// run's context and group, set once by Run: the tracker of this link's session, in memory on the
// engine's boot clock and never stored, and the one timer armed for its next due time.
type alarmState struct {
	tr   *alarm.Tracker
	stop func() bool
	due  time.Duration
	gen  uint64
	// reported is the episode's report while the episode runs, nil once a sign of life ended
	// it; failed is each team whose notice could not be sent, and why.
	reported *alarm.Report
	failed   map[paths.TeamID]string
	// ctx and wg are Run's: a notice is sent beside the state goroutine, which makes no network call.
	ctx context.Context
	wg  *sync.WaitGroup
}

// newAlarm is the engine's tracker, its window cfg.SilentAfter or silentAfter.
func newAlarm(cfg Config) alarmState {
	window := cfg.SilentAfter
	if window <= 0 {
		window = silentAfter
	}
	return alarmState{tr: alarm.New(window, cfg.Clock.Boot), failed: map[paths.TeamID]string{}}
}

// HookObserver tells the engine each hook the link answered: accepted, or refused with its kind.
// It satisfies the link's observer interface, the link importing the engine and not the other
// way about. Each call queues its observation for the state goroutine and returns at once: a hook
// is never held by a state goroutine that is busy, and the goroutine takes the queue in order
// before its next request.
type HookObserver struct{ e *Engine }

// HookObserver is the engine's observer of the hooks the link answers.
func (e *Engine) HookObserver() HookObserver { return HookObserver{e} }

// HookAccepted is a hook the link accepted: a sign of life.
func (o HookObserver) HookAccepted() { o.e.postOp(func() { o.e.alarmHook("") }) }

// HookRefused is a hook the link refused, of the kind given.
func (o HookObserver) HookRefused(kind string) { o.e.postOp(func() { o.e.alarmHook(kind) }) }

// postOp queues f for the state goroutine and wakes it; f runs before the next request.
func (e *Engine) postOp(f func()) {
	e.hookMu.Lock()
	e.hookQ = append(e.hookQ, f)
	e.hookMu.Unlock()
	select {
	case e.hookWake <- struct{}{}:
	default:
	}
}

// drainHooks runs the queued observations in order, on the state goroutine.
func (e *Engine) drainHooks() {
	e.hookMu.Lock()
	q := e.hookQ
	e.hookQ = nil
	e.hookMu.Unlock()
	for _, f := range q {
		f()
	}
}

// alarmHook is one hook's observation: kind "" for an accepted hook.
func (e *Engine) alarmHook(kind string) {
	if kind == "" {
		e.alarm.tr.HookAccepted()
		e.alarmLife()
	} else {
		e.alarm.tr.HookRefused(kind)
	}
	e.armAlarm()
}

// alarmLife ends the shown episode: a sign of life clears what status said of it.
func (e *Engine) alarmLife() {
	e.alarm.reported = nil
	clear(e.alarm.failed)
}

// alarmDelivered notes a delivery written to the session, owed until its nonce is found.
func (e *Engine) alarmDelivered(nonce string) {
	e.alarm.tr.Delivered(nonce)
	e.armAlarm()
}

// alarmSettled notes a proof round's settled entries: a nonce found is a sign of life, and a
// missed entry that expired unfound is not watched any more, so it is not owed either. An entry
// declared missing stays owed: the tracker is told nothing of it.
func (e *Engine) alarmSettled(st roundSettled) {
	for _, a := range st.proven {
		e.alarm.tr.Proven(a.Nonce)
		e.alarmLife()
	}
	for _, m := range st.late {
		e.alarm.tr.Proven(m.Nonce)
		e.alarmLife()
	}
	for _, n := range st.expiredNonces {
		e.alarm.tr.Forget(n)
	}
	e.armAlarm()
}

// alarmLive is whether a notice can be made now: the session's socket is not found gone, and a
// held team can post, being neither stopped nor down nor removed nor refused, nor the seat parked.
func (e *Engine) alarmLive() bool {
	if e.sess.gone {
		return false
	}
	return slices.ContainsFunc(e.order(), func(id paths.TeamID) bool { return e.postable(e.teams[id]) })
}

// postable is whether h's team can post the seat's notice.
func (e *Engine) postable(h *held) bool {
	if h.removed || h.refused || h.team == nil || h.health.Down || h.shown().Stopped != "" {
		return false
	}
	roster, verified := h.team.Notices().Roster()
	return !verified || !roster.Members[h.userID].Parked
}

// armAlarm arms the one timer for the tracker's next due time, or disarms it when nothing is due
// or no notice could be made; publish calls it, so a seat that becomes live is armed at once.
func (e *Engine) armAlarm() {
	a := &e.alarm
	due, ok := a.tr.NextDue()
	if !ok || !e.alarmLive() {
		e.disarmAlarm()
		return
	}
	if a.stop != nil && a.due == due {
		return
	}
	e.disarmAlarm()
	a.gen++
	gen := a.gen
	a.due = due
	a.stop = e.cfg.Clock.AfterFunc(max(due-e.cfg.Clock.Boot(), 0), func() { e.onGoroutine(func() { e.alarmDue(gen) }) })
}

func (e *Engine) disarmAlarm() {
	if a := &e.alarm; a.stop != nil {
		a.stop()
		a.stop = nil
	}
}

// alarmDue is the timer's fire: the tracker's report, if one is due, is sent.
func (e *Engine) alarmDue(gen uint64) {
	a := &e.alarm
	if gen != a.gen || a.stop == nil {
		return
	}
	a.stop = nil
	rep, ok := a.tr.Take(e.alarmLive())
	if !ok {
		e.armAlarm()
		return
	}
	a.reported = &rep
	e.sendSilent(rep)
}

// sendSilent posts the report's notice for each team that can, beside the state goroutine; a
// failed send is logged and shown in status until the next sign of life.
func (e *Engine) sendSilent(rep alarm.Report) {
	type job struct {
		id paths.TeamID
		n  team.Notices
	}
	var jobs []job
	for _, id := range e.order() {
		if h := e.teams[id]; e.postable(h) {
			jobs = append(jobs, job{id, h.team.Notices()})
		}
	}
	s := team.SilentNotice{Reason: rep.Reason, Text: silentText(rep), EpisodeMS: e.cfg.Clock.WallMS() - rep.SilentFor.Milliseconds()}
	ends, ctx := e.ends, e.alarm.ctx
	e.alarm.wg.Go(func() {
		for _, j := range jobs {
			sendCtx, cancel := context.WithTimeout(ctx, silentPostWait)
			err := ends.Silent(sendCtx, j.id, j.n, s)
			cancel()
			if err == nil {
				continue
			}
			if doErr := e.do(ctx, func() {
				e.alarm.failed[j.id] = err.Error()
				e.logf("team %s: the silent notice was not sent: %v", j.id, err)
			}); doErr != nil {
				return
			}
		}
	})
}

// silentText is a notice's body after the member's handle: anonymous plain text of what the
// episode was, in whole minutes.
func silentText(r alarm.Report) string {
	parts := []string{"no sign of life for " + minutes(r.SilentFor)}
	switch {
	case r.Unproven == 0:
		parts = append(parts, "no delivery unproven")
	case r.Unproven == 1:
		parts = append(parts, "1 delivery unproven (oldest "+r.OldestID+")")
	default:
		parts = append(parts, fmt.Sprintf("%d deliveries unproven (oldest %s)", r.Unproven, r.OldestID))
	}
	if r.TranscriptGrewAgo < 0 {
		parts = append(parts, "transcript growth not seen since the link started")
	} else {
		parts = append(parts, "transcript last grew "+minutes(r.TranscriptGrewAgo)+" ago")
	}
	if r.LastHookAgo < 0 {
		parts = append(parts, "no hook accepted since the link started")
	} else {
		parts = append(parts, "last accepted hook "+minutes(r.LastHookAgo)+" ago")
	}
	if len(r.Refusals) == 0 {
		parts = append(parts, "no refused hooks")
	} else {
		var kinds []string
		for _, k := range slices.Sorted(maps.Keys(r.Refusals)) {
			kinds = append(kinds, fmt.Sprintf("%s %d", k, r.Refusals[k]))
		}
		parts = append(parts, "refused hooks: "+strings.Join(kinds, ", "))
	}
	return strings.Join(parts, "; ")
}

// minutes is d in whole minutes.
func minutes(d time.Duration) string { return fmt.Sprintf("%d min", int64(d/time.Minute)) }

// alarmProblems are the alarm's own state as status shows it, each with its next step: a seat
// reported silent, a notice that could not be sent, and a check that cannot tell, socket
// delivery told with no transcript to prove a delivery by.
func (e *Engine) alarmProblems() []records.TeamProblem {
	var out []records.TeamProblem
	if r := e.alarm.reported; r != nil {
		out = append(out, records.TeamProblem{
			What: "this seat is silent: no sign of life for " + minutes(r.SilentFor) + " with something owed, and its coordinator was told",
			Fix:  "look at the session; this clears at its next accepted hook or proven delivery",
		})
	}
	ids := slices.SortedFunc(maps.Keys(e.alarm.failed), func(a, b paths.TeamID) int { return strings.Compare(a.String(), b.String()) })
	for _, id := range ids {
		out = append(out, records.TeamProblem{
			What: "the silent notice to team " + id.String() + " was not sent: " + e.alarm.failed[id],
			Fix:  "check the team's connection; the notice is not sent again until a sign of life ends this episode",
		})
	}
	if e.cfg.Delivery == "socket" && e.sess.socket != "" && e.sess.transcript == "" {
		out = append(out, records.TeamProblem{
			What: "the liveness alarm cannot tell whether deliveries are answered: the session told a socket and no transcript, so no delivery can be proven",
			Fix:  "restart the session; the hook that tells the transcript has not been accepted",
		})
	}
	return out
}
