package link

//startpath:out-file the holds table and holds.json: hold is the surfacing of a failure, told once for each distinct hold, and a record that cannot be read or written is itself shown as a hold

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
)

// msgRegistrationOwed and fixRegistrationOwed are why a seat is shown down while the link still
// owes the engine the session's facts: the engine cannot deliver to a session it was not told of
// (issue 112).
const (
	msgRegistrationOwed = "the session's registration is owed to the engine, so this seat cannot receive"
	fixRegistrationOwed = "none: the link gives it again by itself; restart the member if this stays"
)

// The holds' keys, one for each kind of thing the link cannot do, and the next step a record
// that cannot be kept names.
const (
	holdTold     = "told"
	holdRender   = "render"
	fixRecord    = "free the disk or repair the run directory; the link writes it again by itself"
	fixMoreHolds = "see holds.json in the run directory for each; they clear as the earlier ones do"

	// maxShownHolds bounds the holds status shows one by one.
	maxShownHolds = 8
)

// holds is what the link cannot do for the seat and cannot mend by trying again: a signal or
// notice that cannot be told, a record that cannot be kept. Each is kept under its key until
// something of its kind succeeds, and is shown in status as the seat down with its cause (the
// engine's SeatHolds), so the seat is never healthy while one is held and the link does not end
// for input that every restart would meet again.
type holds struct {
	mu    sync.Mutex
	by    map[string]engine.SeatHold
	dirty bool
}

// set holds h under key and is whether it is new; a hold already held with the same text changes
// nothing.
func (h *holds) set(key string, hold engine.SeatHold) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.by[key]; ok && old == hold {
		return false
	}
	if h.by == nil {
		h.by = map[string]engine.SeatHold{}
	}
	h.by[key] = hold
	h.dirty = true
	return true
}

// release lets go of key's hold, if held.
func (h *holds) release(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.by[key]; ok {
		delete(h.by, key)
		h.dirty = true
	}
}

// releasePrefix lets go of every hold whose key starts with prefix.
func (h *holds) releasePrefix(prefix string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for key := range h.by {
		if strings.HasPrefix(key, prefix) {
			delete(h.by, key)
			h.dirty = true
		}
	}
}

// list is the holds in key order.
func (h *holds) list() []engine.SeatHold {
	h.mu.Lock()
	defer h.mu.Unlock()
	keys := slices.Sorted(maps.Keys(h.by))
	out := make([]engine.SeatHold, 0, min(len(keys), maxShownHolds+1))
	for i, key := range keys {
		if i == maxShownHolds {
			out = append(out, engine.SeatHold{Cause: strconv.Itoa(len(keys)-maxShownHolds) + " more holds are held", Fix: fixMoreHolds})
			break
		}
		out = append(out, h.by[key])
	}
	return out
}

// refreshDue is whether the holds changed since it was last asked, and is no longer due.
func (h *holds) refreshDue() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	due := h.dirty
	h.dirty = false
	return due
}

// hold keeps a seat from looking healthy for cause: it is told on stderr, held under key and
// shown in status with fix, until release(key). It never ends the link. It is told once for each
// distinct hold, not on every meeting of it, so a record that stays unwritable does not fill stderr.
func (l *link) hold(key, cause string, err error, fix string) {
	if l.holds.set(key, engine.SeatHold{Cause: cause + ": " + err.Error(), Fix: fix}) {
		l.logf("link: %s: %v", cause, err)
	}
	l.debt.poke()
}

// release lets go of key's hold.
func (l *link) release(key string) {
	l.holds.release(key)
	l.debt.poke()
}

// seatHolds is what holds the seat now, for the engine's status: the registration owed, then the
// holds, those whose own time has passed let go first.
func (l *link) seatHolds() []engine.SeatHold {
	l.expireHolds()
	var out []engine.SeatHold
	if l.debt.pending() {
		out = append(out, engine.SeatHold{Cause: msgRegistrationOwed, Fix: fixRegistrationOwed})
	}
	return append(out, l.holds.list()...)
}
