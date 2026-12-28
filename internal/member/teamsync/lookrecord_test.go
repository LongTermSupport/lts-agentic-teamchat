package teamsync

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
)

// lookRecord is what the search for a held sync's deadline saw, look by look, so a failure says
// when each arrival came in real time and whether the driver had a request deadline to wait on.
// It is evidence for the failure of the search and changes no wait: the real time it reads is
// printed and never compared. The search counts an arrival once the goroutine below has stamped it,
// so a look can see an arrival one scheduling delay late, never early.
type lookRecord struct {
	start time.Time
	mu    sync.Mutex
	// arrivalsAt is the real time since start of each request the gate has held.
	arrivalsAt []time.Duration
	lines      []string
}

// newLookRecord counts and stamps the arrivals at g until the test ends.
func newLookRecord(t *testing.T, g *fakehs.Gate) *lookRecord {
	t.Helper()
	r := &lookRecord{start: time.Now()}
	go func() {
		for {
			select {
			case <-g.Arrived():
				r.mu.Lock()
				r.arrivalsAt = append(r.arrivalsAt, time.Since(r.start))
				r.mu.Unlock()
			case <-t.Context().Done():
				return
			}
		}
	}()
	return r
}

// arrivals is how many requests the gate has held so far.
func (r *lookRecord) arrivals() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.arrivalsAt)
}

// look records one look: its number, the real time since the search began, the fake time reached,
// the sync requests the server has seen, the requests the gate has held, and whether a request
// deadline lay within the look (the driver then waits for that request).
func (r *lookRecord) look(n int, mono time.Duration, serverSyncs int, deadlineInReach bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	line := fmt.Sprintf("look %d: real +%v, fake %v, sync requests at the server %d, "+
		"held at the gate %d, a request deadline within the look: %v",
		n, time.Since(r.start).Round(time.Millisecond), mono, serverSyncs,
		len(r.arrivalsAt), deadlineInReach)
	r.lines = append(r.lines, line)
}

// text is the record on one string: the real time of each gate arrival and the lines of the looks.
func (r *lookRecord) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := make([]string, len(r.arrivalsAt))
	for i, d := range r.arrivalsAt {
		at[i] = d.Round(time.Millisecond).String()
	}
	return fmt.Sprintf("gate arrivals at real +[%s]\n  %s",
		strings.Join(at, " "), strings.Join(r.lines, "\n  "))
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
