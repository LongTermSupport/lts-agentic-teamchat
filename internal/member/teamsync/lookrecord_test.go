package teamsync

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
)

// lookRecord is what the search for a held sync's deadline saw, look by look, so a failure says
// in which look the gate's arrival was first counted and whether the looks outran it. It measures
// fake time and the order of events only, never real time, and changes no wait. It has no
// goroutine: each look reads the gate's arrivals itself, so no count lags a look.
type lookRecord struct {
	gate     *fakehs.Gate
	arrivals int
	firstAt  int
	lines    []string
}

// newLookRecord starts a record of the arrivals at g.
func newLookRecord(g *fakehs.Gate) *lookRecord {
	return &lookRecord{gate: g, firstAt: -1}
}

// drain counts, in look n, the arrivals the gate has seen, without waiting for one.
func (r *lookRecord) drain(n int) {
	for {
		select {
		case <-r.gate.Arrived():
			r.counted(n)
		default:
			return
		}
	}
}

// look records look n: the fake time reached, the
// sync requests the server has seen, the requests the gate has held so far, and whether a request
// deadline lay within the look (the driver then waits for that request).
func (r *lookRecord) look(n int, mono time.Duration, serverSyncs int, deadlineInReach bool,
	pending []string,
) {
	r.lines = append(r.lines, fmt.Sprintf("look %d: fake %v, sync requests at the server %d, "+
		"held at the gate %d, a request deadline within the look: %v, pending events: %v",
		n, mono, serverSyncs, r.arrivals, deadlineInReach, pending))
}

// counted counts one arrival, seen at look n.
func (r *lookRecord) counted(n int) {
	r.arrivals++
	if r.firstAt < 0 {
		r.firstAt = n
	}
}

// await blocks until the gate has held a request, which look n then counts, or until gone closes;
// it says whether the request came. It is the wait for an arrival nothing else is pending for.
func (r *lookRecord) await(n int, gone <-chan struct{}) bool {
	select {
	case <-r.gate.Arrived():
		r.counted(n)
		return true
	case <-gone:
		return false
	}
}

// text is the record on one string: the look the first arrival was counted in, then each look.
func (r *lookRecord) text() string {
	return fmt.Sprintf("gate arrival first counted at look %d (-1: never)\n  %s",
		r.firstAt, strings.Join(r.lines, "\n  "))
}

// syncRequests is how many sync requests the server has received.
func (w *world) syncRequests() int {
	n := 0
	for _, r := range w.srv.Requests() {
		if r.Method == http.MethodGet && strings.Contains(r.Path, "/sync") {
			n++
		}
	}
	return n
}
