package teamsync

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// announces are the senders of the kit announces in the meta room, read as the coordinator.
func (w *world) announces() []string {
	w.t.Helper()
	c := w.client(coord)
	_, err := c.Join(w.t.Context(), w.ids.Meta)
	check(w.t, err)
	page, err := c.Messages(w.t.Context(), w.ids.Meta, matrix.MessagesRequest{Dir: matrix.Backward, Limit: 1 << 10})
	check(w.t, err)
	var from []string
	for _, ev := range page.Chunk {
		if !strings.Contains(string(ev), `"teamchat.kit_announce"`) {
			continue
		}
		var e struct {
			Sender string `json:"sender"`
		}
		check(w.t, json.Unmarshal(ev, &e))
		from = append(from, e.Sender)
	}
	return from
}

// announcePuts are the announce posts fakehs received, by their transaction ID's prefix.
func (w *world) announcePuts() int {
	n := 0
	for _, r := range w.srv.Requests() {
		if r.Method == http.MethodPut && strings.Contains(r.Path, "/send/") && strings.Contains(r.Path, "kitannounce") {
			n++
		}
	}
	return n
}

// announceWindow is how many yields a post is waited for after an advance before the clock is
// advanced again, announceLooks how many times the meta room is read for it once it is known to have
// been tried, and announceSteps the most advances before the test fails.
const (
	announceWindow = 50000
	announceLooks  = 200
	announceSteps  = 500
	// announceRetries is the most retry waits announceLands moves the clock on by: a spurious one, with
	// the answer only slow, must stay far short of the announce period.
	announceRetries = 60
	// announceRetryWait is the wait of a client's retry of a lost send, which the matrix package holds as
	// one second; an advance of at least that fires it.
	announceRetryWait = time.Second
)

// announceLanded is whether n announces are in the meta room, read announceLooks times: a request
// the server has received may still be answering. The count of requests is not the count of announces:
// a request whose answer is lost (a timeout on a loaded host) is counted and is not in the room until
// the client's retry, which waits on the fake clock (issue 104).
func (w *world) announceLanded(n int) bool {
	for range announceLooks {
		if len(w.announces()) >= n {
			return true
		}
		runtime.Gosched()
	}
	return false
}

// announceLands waits, with the clock still, for n announces to be in the meta room; one whose request
// was received and whose announce is not in the room is a lost answer, and the client's retry waits
// announceRetryWait on the fake clock, so the clock is moved on by that and no more.
func (w *world) announceLands(t *testing.T, n int) {
	t.Helper()
	for looks, retries := 0, 0; ; {
		if w.announcePuts() < n {
			// Not tried yet: the wait is the post's own, with the clock still, and bounded, so a
			// request that never comes fails this test by name and not the package at its watchdog.
			if looks == announceSteps {
				t.Fatalf("no request for the announce after %d looks of %d yields", looks, announceWindow)
			}
			looks++
			for i := 0; i < announceWindow && w.announcePuts() < n; i++ {
				runtime.Gosched()
			}
			continue
		}
		if w.announceLanded(n) {
			return
		}
		if retries == announceRetries {
			t.Fatalf("%d announces in the meta room after %d retries, want %d", len(w.announces()), retries, n)
		}
		retries++
		w.clk.Advance(announceRetryWait)
	}
}

// announceTo advances the clock by maxBackoff until a request for n announces has been seen, and then
// waits for them to be in the meta room (announceLands). After each advance the post is given a window
// with the clock still: an advance fires every wait the team has armed, the session's stall waits
// among them, so advancing at every look ends each session before the announce is posted, and one
// made before the announce has armed its wait is lost and made again.
func (w *world) announceTo(t *testing.T, n int) {
	t.Helper()
	for steps := 0; w.announcePuts() < n; steps++ {
		if steps == announceSteps {
			t.Fatalf("%d announces requested after %d advances of %s, want %d", w.announcePuts(), steps, maxBackoff, n)
		}
		w.clk.Advance(maxBackoff)
		for i := 0; i < announceWindow && w.announcePuts() < n; i++ {
			runtime.Gosched()
		}
	}
	w.announceLands(t, n)
}

// Plan 00002 Task 1.6a: a link that starts posts one kit announce in the meta room, so the host can
// tell a seat that stands in from one on an older kit.
func TestALinkAnnouncesItsKitOnce(t *testing.T) {
	w := newWorld(t)
	w.joinedOwedTeam(newFakeReceipts())
	w.announceTo(t, 1)
	if got := w.announces(); len(got) != 1 || got[0] != user(me) {
		t.Fatalf("announces = %v, want one from this member", got)
	}
}

// The announce is posted again each period, so the host reads one only while it is fresh: a seat
// restarted onto a kit that posts none goes quiet and its level is unknown within the bound.
func TestTheAnnounceIsPostedAgainEachPeriod(t *testing.T) {
	w := newWorld(t)
	tm := w.newTeam(withReceipts(newFakeReceipts()))
	r := w.startTeam(tm)
	w.batch()
	r.poll(t)
	waitMetaJoined(t, tm)
	// Each advance fires every wait the team has armed, and the session reports each wait and each
	// poll on a channel of 64: read them, or the session blocks on a report and the announce is
	// never posted again.
	go func() {
		for {
			select {
			case <-r.waits:
			case <-r.polls:
			case <-testwait.Done(t):
				return
			}
		}
	}()
	// The first announce is posted when the meta room is joined, with the clock still, so the wait
	// it arms next is due exactly one period from now, and each advance below is of the wait the
	// announce itself armed, never of the time a post takes.
	w.announceLands(t, 1)
	for n := 2; n <= 4; n++ {
		check(t, w.clk.AwaitDueFrom(t.Context(), proto.KitAnnouncePeriod, "announce"))
		w.clk.Advance(proto.KitAnnouncePeriod)
		w.announceLands(t, n)
	}
	if got := w.announces(); len(got) < 4 {
		t.Fatalf("announces = %v, want one each period", got)
	}
}

// A post whose request is lost (the connection closed before the server handled it, as a request that
// timed out on a loaded host is) is made again after the client's wait of one second on the fake clock,
// so the helper that waits for the announce must move the clock on, not count the request it saw (issue
// 104): the lost request is one the server received, and the announce is not yet in the room.
func TestAnAnnounceWhoseRequestIsLostIsPostedAfterTheRetryWait(t *testing.T) {
	w := newWorld(t)
	w.srv.Inject(fakehs.Fault{Method: http.MethodPut, Path: "kitannounce", Drop: true})
	w.joinedOwedTeam(newFakeReceipts())
	w.announceTo(t, 1)
	if got := w.announces(); len(got) != 1 || got[0] != user(me) {
		t.Fatalf("announces = %v, want one from this member", got)
	}
}

// A second run of the link is a second announce, so the host can tell this run's from an earlier
// one's.
func TestANewRunAnnouncesAgain(t *testing.T) {
	w := newWorld(t)
	w.joinedOwedTeam(newFakeReceipts())
	w.announceTo(t, 1)
	// A run's first announce is under a transaction ID taken from the wall clock when it starts, so
	// the second run starts a wall later, as one never starts in the same millisecond as the first.
	w.clk.StepWall(1000)
	tm := w.newTeam(withReceipts(newFakeReceipts()))
	w.startTeam(tm)
	waitMetaJoined(t, tm)
	w.announceTo(t, 2)
}
