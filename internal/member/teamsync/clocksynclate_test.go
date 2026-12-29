package teamsync

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00035 Task 3.1: the member's sync can reach the homeserver some looks after it was sent. The
// homeserver's hold of it starts at its arrival and the client's limit at its sending, so a sync
// that arrives lateArrival or more after it was sent is answered no sooner than its limit, unless
// the looks wait for the homeserver to hold it.

const (
	// lateArrival is the fake time past the sync's arrival after which its hold would end no sooner
	// than the client's limit.
	lateArrival = requestDeadline - longPoll + verdictLook
	// openAfter is the real time the sync is kept from the homeserver when the looks do not move.
	openAfter = 2 * time.Second
)

// openLate lets the held sync through once the fake clock is lateArrival past its arrival, or once
// openAfter of real time has passed with the clock not there; over ends the wait for an arrival.
func (w *world) openLate(g *fakehs.Gate, over <-chan struct{}) {
	select {
	case <-g.Arrived():
	case <-over:
		return
	}
	late := w.clk.Mono() + lateArrival
	stopped := time.After(openAfter)
	for w.clk.Mono() < late {
		select {
		case <-stopped:
			g.Open()
			return
		case <-time.After(time.Millisecond):
		}
	}
	g.Open()
}

func TestALookWaitsForTheHomeserverToHoldTheMembersSync(t *testing.T) {
	w := newWorld(t)
	w.startVerdictTeam(t, func() (*state.Verdict, error) { return nil, state.ErrNoVerdict })
	g := w.holdTheNextSync()
	over := testwait.DoneWithin(t, clockWaitBound)
	opened := make(chan struct{})
	go func() {
		defer close(opened)
		w.openLate(g, over)
	}()
	t.Cleanup(func() { <-opened })
	// The looks carry the clock past the first long poll and past the limit of the sync after it.
	w.driveLooks(t, verdictLook, int((longPoll+requestDeadline+longPoll)/verdictLook), nil)
}
