// Package alarm tracks one seat's liveness episode in memory: what the
// engine has delivered into the session and not seen proven, the hooks the
// session refused, and how long none of it has moved.
//
// An episode starts when something is owed and ends at a sign of life, an
// accepted hook or a proof of delivery. Within one episode the tracker yields
// at most one Report. Transcript growth and tool hooks are recorded for the
// report but are not signs of life: a session that refuses every hook still
// writes its transcript, and a tool hook skips the check that tells a
// refused hook from an accepted one.
//
// What is owed is a delivery written and not proven, or refused hooks that
// keep arriving. Refused hooks are owed only while the latest refusal is less
// than the silence window old and no hook was accepted after it: a single
// stray refusal on an idle seat that then goes quiet is owed for no longer
// than the window and is never reported, while refusals that continue up to
// the report time are. A refusal that arrives when the earlier ones are a
// window old or older starts a fresh count and a fresh silence clock.
//
// The stray-refusal rule means a deaf conversation whose refusals come
// further apart than the window is not reported by the refused-hooks path:
// hooks fire at turn boundaries, so turns longer than the window (15 minutes
// by default) space the refusals that far. Unproven deliveries cover that
// case: a delivery written and not proven is owed whatever the refusals do.
//
// A Tracker is not safe for concurrent use; the engine's state goroutine owns
// it.
package alarm

import (
	"slices"
	"time"
)

// The reasons a Report carries.
const (
	// ReasonUnacknowledged: at least one delivery is written and unproven.
	ReasonUnacknowledged = "unacknowledged"
	// ReasonHooksRefused: no delivery is unproven, only refused hooks are owed.
	ReasonHooksRefused = "hooks-refused"
)

// Report describes one silent episode.
type Report struct {
	// OldestID is the first unproven delivery, "" when none.
	OldestID string
	// Unproven counts the deliveries written and not proven.
	Unproven int
	// SilentFor is how long neither a sign of life nor a new owed state
	// has been seen.
	SilentFor time.Duration
	// TranscriptGrewAgo is the time since the transcript last grew, -1 when
	// it has not since the tracker was made.
	TranscriptGrewAgo time.Duration
	// LastHookAgo is the time since the last accepted hook, -1 when none
	// since the tracker was made.
	LastHookAgo time.Duration
	// ToolHookAgo is the time since the last tool hook, -1 when none since the tracker was made.
	ToolHookAgo time.Duration
	// Refusals counts refused hooks by kind since the last accepted one.
	Refusals map[string]int
	// Reason is ReasonUnacknowledged or ReasonHooksRefused.
	Reason string
}

// Tracker is the episode state of one session.
type Tracker struct {
	now     func() time.Duration
	silence time.Duration

	lastLife  time.Duration
	owedSince time.Duration

	order     []string
	delivered map[string]struct{}
	refusals  map[string]int

	lastHook, lastGrew     time.Duration
	haveLastHook, haveGrew bool
	reported               bool
	refusalTotal           int
	lastRefusal            time.Duration
	lastTool               time.Duration
	haveTool               bool
}

// New returns a tracker that reports after silence has passed with something
// owed. now is a monotonic clock the caller supplies; the silence clock
// starts at its current value.
func New(silence time.Duration, now func() time.Duration) *Tracker {
	return &Tracker{
		now:       now,
		silence:   silence,
		lastLife:  now(),
		delivered: map[string]struct{}{},
		refusals:  map[string]int{},
	}
}

// owed is whether anything is owed now: a delivery unproven, or refusals still arriving.
func (t *Tracker) owed() bool {
	return len(t.order) > 0 || t.refusalsOwed()
}

// refusalsOwed is whether refused hooks since the last accepted one are still arriving: the latest
// is less than the silence window old.
func (t *Tracker) refusalsOwed() bool {
	return t.refusalTotal > 0 && t.now()-t.lastRefusal < t.silence
}

// startOwed notes when the tracker went from owed-free to owed.
func (t *Tracker) startOwed() {
	if !t.owed() {
		t.owedSince = t.now()
	}
}

func (t *Tracker) signOfLife() {
	t.lastLife = t.now()
	t.reported = false
}

// base is the instant the silence is measured from.
func (t *Tracker) base() time.Duration {
	return max(t.lastLife, t.owedSince)
}

// HookAccepted records an accepted hook: a sign of life that clears the
// refusals.
func (t *Tracker) HookAccepted() {
	t.signOfLife()
	t.lastHook = t.now()
	t.haveLastHook = true
	t.refusals = map[string]int{}
	t.refusalTotal = 0
}

// Proven records that delivery id was proven: a sign of life. An unknown id
// changes nothing else.
func (t *Tracker) Proven(id string) {
	t.signOfLife()
	if _, ok := t.delivered[id]; !ok {
		return
	}
	delete(t.delivered, id)
	for i, v := range t.order {
		if v == id {
			t.order = append(t.order[:i], t.order[i+1:]...)
			break
		}
	}
}

// TranscriptGrew records that the session transcript grew. It is not a sign
// of life.
func (t *Tracker) TranscriptGrew() {
	t.lastGrew = t.now()
	t.haveGrew = true
}

// Delivered records delivery id written to the session and not yet proven.
func (t *Tracker) Delivered(id string) {
	if _, ok := t.delivered[id]; ok {
		return
	}
	t.startOwed()
	t.delivered[id] = struct{}{}
	t.order = append(t.order, id)
}

// HookRefused counts a refused hook of the given kind since the last
// accepted one.
func (t *Tracker) HookRefused(kind string) {
	if !t.refusalsOwed() {
		// The earlier refusals were strays: they are no part of this episode.
		t.refusals = map[string]int{}
		t.refusalTotal = 0
	}
	t.startOwed()
	t.lastRefusal = t.now()
	t.refusals[kind]++
	t.refusalTotal++
}

// Take returns the episode's report once: when live, something is owed, the
// episode is not yet reported and the silence has reached the threshold. Any
// other call changes nothing.
func (t *Tracker) Take(live bool) (Report, bool) {
	if !live || !t.owed() || t.reported {
		return Report{}, false
	}
	silent := t.now() - t.base()
	if silent < t.silence {
		return Report{}, false
	}
	t.reported = true
	r := Report{
		Unproven:          len(t.order),
		SilentFor:         silent,
		TranscriptGrewAgo: -1,
		LastHookAgo:       -1,
		ToolHookAgo:       -1,
		Refusals:          make(map[string]int, len(t.refusals)),
		Reason:            ReasonHooksRefused,
	}
	if len(t.order) > 0 {
		r.OldestID = t.order[0]
		r.Reason = ReasonUnacknowledged
	}
	for k, v := range t.refusals {
		r.Refusals[k] = v
	}
	if t.haveGrew {
		r.TranscriptGrewAgo = t.now() - t.lastGrew
	}
	if t.haveTool {
		r.ToolHookAgo = t.now() - t.lastTool
	}
	if t.haveLastHook {
		r.LastHookAgo = t.now() - t.lastHook
	}
	return r, true
}

// NextDue is the clock value at which Take can first return true, false when
// nothing is owed or the episode is already reported.
func (t *Tracker) NextDue() (time.Duration, bool) {
	if !t.owed() || t.reported {
		return 0, false
	}
	return t.base() + t.silence, true
}

// Forget drops delivery id from what is owed because the engine no longer watches for its proof.
// It is not a sign of life; an unknown id changes nothing.
func (t *Tracker) Forget(id string) {
	if _, ok := t.delivered[id]; !ok {
		return
	}
	delete(t.delivered, id)
	t.order = slices.DeleteFunc(t.order, func(v string) bool { return v == id })
}

// ToolHook records a tool hook: its age is in the report, and it is neither a sign of life nor a
// refusal.
func (t *Tracker) ToolHook() {
	t.lastTool = t.now()
	t.haveTool = true
}
