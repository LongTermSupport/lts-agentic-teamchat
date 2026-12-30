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
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// silentAfter is the liveness alarm's window: the silence of a seat with something owed that is
// reported to its coordinator, unless Config.SilentAfter names another. silentPostWait bounds one
// notice's send.
const (
	silentAfter    = 15 * time.Minute
	silentPostWait = 30 * time.Second
)

// A notice that could not be sent is sent again after retryFirst, the delay doubling to retryCap.
const (
	retryFirst = time.Minute
	retryCap   = 15 * time.Minute
)

// retryDelay is the wait after n failed sends of one team's notice (n from 1).
func retryDelay(n int) time.Duration {
	d := retryFirst
	for range n - 1 {
		d *= 2
		if d >= retryCap {
			return retryCap
		}
	}
	return min(d, retryCap)
}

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
	// notice is the episode's notice, sent unchanged to each team and again to a team whose send
	// failed, so one episode is one transaction; retry is each such team's timer and failure count;
	// epoch numbers the episodes, so a send or a timer of an episode that ended does nothing.
	notice team.SilentNotice
	retry  map[paths.TeamID]*retrying
	epoch  uint64
	// ctx and wg are Run's: a notice is sent beside the state goroutine, which makes no network call.
	ctx context.Context
	wg  *sync.WaitGroup
}

// retrying is one team's retry of its notice: the timer armed for the next attempt and how many
// attempts have failed.
type retrying struct {
	stop func() bool
	n    int
}

// newAlarm is the engine's tracker, its window cfg.SilentAfter or silentAfter.
func newAlarm(cfg Config) alarmState {
	window := cfg.SilentAfter
	if window <= 0 {
		window = silentAfter
	}
	return alarmState{tr: alarm.New(window, cfg.Clock.Boot), failed: map[paths.TeamID]string{}, retry: map[paths.TeamID]*retrying{}}
}

// HookObserver tells the engine each hook the link answered: accepted, refused with its kind, or a
// tool hook. It satisfies the link's observer interface, the link importing the engine and not the
// other way about. Each call queues its observation for the state goroutine and returns at once: a
// hook is never held by a state goroutine that is busy, and the goroutine takes the queue before
// its next request.
type HookObserver struct{ e *Engine }

// HookObserver is the engine's observer of the hooks the link answers.
func (e *Engine) HookObserver() HookObserver { return HookObserver{e} }

// hookQueue is the observations waiting for the state goroutine, coalesced so a flood of hooks
// holds one entry per kind: the refusals by kind with their counts and the order their kinds first
// came, whether a hook was accepted since the last take, and whether a tool hook ran. An accepted
// hook ends every refusal before it, so it drops them.
type hookQueue struct {
	mu       sync.Mutex
	accepted bool
	tool     bool
	kinds    []string
	counts   map[string]int
}

// HookAccepted is a hook the link accepted: a sign of life.
func (o HookObserver) HookAccepted() {
	q := &o.e.hookQ
	q.mu.Lock()
	q.accepted, q.kinds, q.counts = true, nil, nil
	q.mu.Unlock()
	o.e.wakeHooks()
}

// HookRefused is a hook the link refused, of the kind given.
func (o HookObserver) HookRefused(kind string) {
	q := &o.e.hookQ
	q.mu.Lock()
	if q.counts == nil {
		q.counts = map[string]int{}
	}
	if q.counts[kind] == 0 {
		q.kinds = append(q.kinds, kind)
	}
	q.counts[kind]++
	q.mu.Unlock()
	o.e.wakeHooks()
}

// ToolHook is a tool hook the link answered: its age is in the notice, and it is no sign of life.
func (o HookObserver) ToolHook() {
	q := &o.e.hookQ
	q.mu.Lock()
	q.tool = true
	q.mu.Unlock()
	o.e.wakeHooks()
}

// wakeHooks wakes the state goroutine to take the queue.
func (e *Engine) wakeHooks() {
	select {
	case e.hookWake <- struct{}{}:
	default:
	}
}

// hookBacklog is how many entries the queue holds.
func (e *Engine) hookBacklog() int {
	q := &e.hookQ
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.kinds)
	if q.accepted {
		n++
	}
	if q.tool {
		n++
	}
	return n
}

// drainHooks gives the tracker what was queued, on the state goroutine: an accepted hook first,
// then the refusals since it in the order their kinds came, then a tool hook.
func (e *Engine) drainHooks() {
	q := &e.hookQ
	q.mu.Lock()
	accepted, tool, kinds, counts := q.accepted, q.tool, q.kinds, q.counts
	q.accepted, q.tool, q.kinds, q.counts = false, false, nil, nil
	q.mu.Unlock()
	if !accepted && !tool && len(kinds) == 0 {
		return
	}
	tr := e.alarm.tr
	if accepted {
		tr.HookAccepted()
		e.alarmLife()
	}
	for _, k := range kinds {
		for range counts[k] {
			tr.HookRefused(k)
		}
	}
	if tool {
		tr.ToolHook()
	}
	e.armAlarm()
}

// alarmLife ends the shown episode: a sign of life clears what status said of it and stops the
// retries of its notice.
func (e *Engine) alarmLife() {
	e.alarm.reported = nil
	clear(e.alarm.failed)
	e.alarm.epoch++
	e.stopRetries()
}

// stopRetries stops every team's retry timer.
func (e *Engine) stopRetries() {
	for id, r := range e.alarm.retry {
		if r.stop != nil {
			r.stop()
		}
		delete(e.alarm.retry, id)
	}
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
	a.epoch++
	a.notice = team.SilentNotice{
		Reason: rep.Reason, Text: silentText(rep), Detail: silentDetail(rep),
		EpisodeMS: e.cfg.Clock.WallMS() - rep.SilentFor.Milliseconds(),
	}
	e.sendSilent(e.order(), a.epoch)
}

// silentDetail is the report's structured detail, its ages in whole minutes.
func silentDetail(r alarm.Report) *proto.SilentDetail {
	age := func(d time.Duration) int64 {
		if d < 0 {
			return proto.NotSeen
		}
		return min(int64(d/time.Minute), proto.MaxSilentMin)
	}
	return &proto.SilentDetail{
		Oldest: r.OldestID, Unproven: int64(r.Unproven), SilentMin: age(r.SilentFor),
		GrewMin: age(r.TranscriptGrewAgo), HookMin: age(r.LastHookAgo), ToolMin: age(r.ToolHookAgo),
	}
}

// sendSilent posts the episode's notice for each of the teams that can, beside the state goroutine,
// each send's outcome taken back by the state goroutine: a failed send is logged, shown in status
// and sent again to that team (armRetry). A held team that cannot post now is sent it again too,
// at the same back-off, so it is told once it can.
func (e *Engine) sendSilent(ids []paths.TeamID, epoch uint64) {
	type job struct {
		id paths.TeamID
		n  team.Notices
	}
	var jobs []job
	for _, id := range ids {
		h := e.teams[id]
		switch {
		case h == nil || h.removed:
		case e.postable(h):
			jobs = append(jobs, job{id, h.team.Notices()})
		default:
			e.stopRetry(id)
			e.armRetry(id, epoch)
		}
	}
	s := e.alarm.notice
	ends, ctx := e.ends, e.alarm.ctx
	e.alarm.wg.Go(func() {
		for _, j := range jobs {
			sendCtx, cancel := context.WithTimeout(ctx, silentPostWait)
			err := ends.Silent(sendCtx, j.id, j.n, s)
			cancel()
			if doErr := e.do(ctx, func() { e.alarmSent(j.id, epoch, err) }); doErr != nil {
				return
			}
		}
	})
}

// alarmSent is one team's send of the notice done: a failure is shown and armed to be retried, so
// long as the episode it was for is still the shown one.
func (e *Engine) alarmSent(id paths.TeamID, epoch uint64, err error) {
	a := &e.alarm
	if epoch != a.epoch || a.reported == nil {
		return
	}
	if err == nil {
		delete(a.failed, id)
		e.stopRetry(id)
		return
	}
	a.failed[id] = err.Error()
	e.logf("team %s: the silent notice was not sent: %v", id, err)
	e.armRetry(id, epoch)
}

func (e *Engine) stopRetry(id paths.TeamID) {
	if r := e.alarm.retry[id]; r != nil && r.stop != nil {
		r.stop()
	}
	delete(e.alarm.retry, id)
}

// armRetry arms team id's next attempt at the delay its failures so far give.
func (e *Engine) armRetry(id paths.TeamID, epoch uint64) {
	a := &e.alarm
	r := a.retry[id]
	if r == nil {
		r = &retrying{}
		a.retry[id] = r
	}
	r.n++
	r.stop = e.cfg.Clock.AfterFunc(retryDelay(r.n), func() { e.onGoroutine(func() { e.alarmRetry(id, epoch) }) })
}

// alarmRetry is a retry timer's fire: the notice is sent again to the team when it can post, and
// the wait grows when it cannot; it never gives up while the episode lasts.
func (e *Engine) alarmRetry(id paths.TeamID, epoch uint64) {
	a := &e.alarm
	if epoch != a.epoch || a.reported == nil {
		return
	}
	if h := e.teams[id]; h == nil || !e.alarmLive() || !e.postable(h) {
		e.armRetry(id, epoch)
		return
	}
	e.sendSilent([]paths.TeamID{id}, epoch)
}

// silentText is a notice's body after the member's handle: anonymous plain text of what the
// episode was, in whole minutes.
func silentText(r alarm.Report) string {
	parts := []string{"no sign of life for " + minutes(r.SilentFor)}
	switch r.Unproven {
	case 0:
		parts = append(parts, "no delivery unproven")
	case 1:
		parts = append(parts, "1 delivery unproven (oldest "+r.OldestID+")")
	default:
		parts = append(parts, fmt.Sprintf("%d deliveries unproven (oldest %s)", r.Unproven, r.OldestID))
	}
	if r.TranscriptGrewAgo < 0 {
		parts = append(parts, "no transcript growth recorded since the link started")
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
			Fix:  "check the team's connection; the notice is sent again at 1 minute, then at doubling intervals up to 15 minutes, until it is sent or the seat gives a sign of life",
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
