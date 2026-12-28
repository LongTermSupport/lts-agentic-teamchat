package teamsync

import (
	"errors"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// lateAnswer is how long, in real time, the fake homeserver answers a held sync after the fake
// clock has ended its long poll: far more than the real time the looks of a verdict loop take, so
// the sync the member sends next arrives after any count of looks that does not wait for it.
const lateAnswer = 1500 * time.Millisecond

// lateHold is clock.Fake's Hold for the fake homeserver's held syncs, with the channel firing
// lateBy of real time after the fake clock has fired the hold.
func lateHold(clk *clock.Fake, lateBy time.Duration) func(time.Duration) (<-chan time.Time, func() bool) {
	return func(d time.Duration) (<-chan time.Time, func() bool) {
		fired, stopFake := clk.Hold(d)
		out := make(chan time.Time, 1)
		done := make(chan struct{})
		go func() {
			select {
			case at := <-fired:
				select {
				case <-time.After(lateBy):
					out <- at
				case <-done:
				}
			case <-done:
			}
		}()
		return out, func() bool {
			select {
			case <-done:
			default:
				close(done)
			}
			return stopFake()
		}
	}
}

// A held sync that reaches the homeserver late in real time is still reached by the search for its
// deadline: the search waits for the arrival by the event and not by a count of looks, which a
// runner can run through before the member has sent its next sync. The fixture answers the sync
// before it late in real time, so the next sync arrives long after any look count the helper
// had given itself.
func TestAHeldSyncThatArrivesLateInRealTimeIsReached(t *testing.T) {
	w := newLateWorld(t, lateAnswer)
	unreadable := func() (*state.Verdict, error) {
		return nil, errors.New("the verdict file could not be read")
	}
	w.startVerdictTeam(t, unreadable)
	g := w.holdTheNextSync()
	w.lookToTheHeldDeadline(t, g)
	g.Open()
}
