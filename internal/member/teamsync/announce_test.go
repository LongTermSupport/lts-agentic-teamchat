package teamsync

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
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

// announcePuts are the announce posts fakehs received, by their transaction ID's prefix: the count
// the server raises as each arrives (world.puts).
func (w *world) announcePuts() int { return w.puts.Count() }

const (
	// announceSlice is how long a post is waited for after an advance before the clock is advanced
	// again: an event wait with the clock still, not a count of yields.
	announceSlice = 250 * time.Millisecond
	// announceAnswer is how long the meta room is read for an announce once its request is known to
	// have been tried, announcePoll apart.
	announceAnswer = 2 * time.Second
	announcePoll   = 10 * time.Millisecond
	// announceRetries is the most retry waits announceLands moves the clock on by: a spurious one, with
	// the answer only slow, must stay far short of the announce period.
	announceRetries = 60
	// announceRetryWait is the wait of a client's retry of a lost send, which the matrix package holds as
	// one second; an advance of at least that fires it.
	announceRetryWait = time.Second
	// announceWithin is how long the wait for a post may last: far past the work of the post, and
	// below the watchdog of the world, so a post that never comes fails the test by name.
	announceWithin = 2 * time.Minute
)

// announceLanded is whether n announces are in the meta room within announceAnswer: a request the
// server has received may still be answering. The count of requests is not the count of announces:
// a request whose answer is lost (a timeout on a loaded host) is counted and is not in the room until
// the client's retry, which waits on the fake clock (issue 104).
func (w *world) announceLanded(t *testing.T, n int) bool {
	t.Helper()
	over := testwait.DoneWithin(t, announceAnswer)
	for {
		if len(w.announces()) >= n {
			return true
		}
		select {
		case <-over:
			return false
		case <-time.After(announcePoll):
		}
	}
}

// announceStateNamed names the state a failed wait for a post leaves: each health's session error,
// or that there is none, and then the last n lines of the team's log. It says what is there and
// not why the post did not come.
func announceStateNamed(hs []team.Health, teamLog string) string {
	var b strings.Builder
	b.WriteString("the healths' session errors: ")
	named := 0
	for i, h := range hs {
		if h.SessionErr == "" {
			continue
		}
		if named > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "health %d: session error %q", i, h.SessionErr)
		named++
	}
	switch {
	case len(hs) == 0:
		b.WriteString("no health has been reported")
	case named == 0:
		b.WriteString("no health has a session error")
	}
	b.WriteString("; ")
	b.WriteString(teamLogNamed(teamLog, teamLogShown))
	return b.String()
}

// announceLands waits, with the clock still, for n announces to be in the meta room; one whose request
// was received and whose announce is not in the room is a lost answer, and the client's retry waits
// announceRetryWait on the fake clock, so the clock is moved on by that and no more.
func (w *world) announceLands(t *testing.T, n int) {
	t.Helper()
	for retries := 0; ; {
		// Not tried yet: the wait is the post's own, with the clock still, on the event the server
		// raises when the request arrives, up to a real bound, so a request that never comes fails
		// this test by name and not the package at its watchdog.
		if !w.puts.Await(t, n, announceWithin) {
			t.Errorf("the wait for the post failed; %s",
				announceStateNamed(w.eng.healths(), w.log.String()))
			t.FailNow()
		}
		if w.announceLanded(t, n) {
			return
		}
		if retries == announceRetries {
			t.Fatalf("%d announces in the meta room after %d retries, want %d", len(w.announces()), retries, n)
		}
		retries++
		w.advanceClear(announceRetryWait)
	}
}

// announceTo advances the clock by maxBackoff until a request for n announces has been seen, and then
// waits for them to be in the meta room (announceLands). After each advance the post is given a window
// with the clock still: an advance fires every wait the team has armed, the session's stall waits
// among them, so advancing at every look ends each session before the announce is posted, and one
// made before the announce has armed its wait is lost and made again.
func (w *world) announceTo(t *testing.T, n int) {
	t.Helper()
	over := testwait.Done(t)
	for steps := 0; w.announcePuts() < n; steps++ {
		select {
		case <-over:
			t.Fatalf("%d announces requested after %d advances of %s, want %d", w.announcePuts(), steps, maxBackoff, n)
		default:
		}
		w.advanceClear(maxBackoff)
		w.puts.Within(n, announceSlice)
	}
	w.announceLands(t, n)
}

// awaitAnnounceWait is the wait for the announce loop's period timer. An advance of a whole period
// also passes the deadline of the sync in flight, and ends the session when the fake clock gets
// there before the answer does (issue 218): the announce loop ends with it, and only the next
// session's arms the timer, after a backoff that this moves the clock through.
func (w *world) awaitAnnounceWait(t *testing.T) {
	t.Helper()
	over := testwait.DoneWithin(t, announceWithin)
	for awaitDueWithin(w.clk, announceSlice, proto.KitAnnouncePeriod, "announce") != nil {
		w.passBackoff()
		select {
		case <-over:
			t.Fatalf("no announce wait was armed within %v; %s", announceWithin,
				announceStateNamed(w.eng.healths(), w.log.String()))
		default:
		}
	}
}

// passBackoff moves the clock through the backoff before the next session, when one is waited for.
func (w *world) passBackoff() {
	if awaitDueWithin(w.clk, announceSlice, firstBackoff, "backoff") == nil {
		w.clk.Advance(firstBackoff)
	}
}

// announcePeriodPosted advances a whole period and waits for one announce more than the room
// holds, whatever number earlier sessions posted. A session the advance ended posts from the next
// one, after a backoff.
func (w *world) announcePeriodPosted(t *testing.T) {
	t.Helper()
	n := len(w.announces()) + 1
	w.clk.Advance(proto.KitAnnouncePeriod)
	over := testwait.DoneWithin(t, announceWithin)
	for !w.puts.Within(n, announceSlice) {
		w.passBackoff()
		select {
		case <-over:
			t.Fatalf("no announce %d within %v; %s", n, announceWithin, announceStateNamed(w.eng.healths(), w.log.String()))
		default:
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
	for range 3 {
		w.awaitAnnounceWait(t)
		w.announcePeriodPosted(t)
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
