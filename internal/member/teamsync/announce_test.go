package teamsync

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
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

// announced is whether exactly n announces are in the meta room, the clock advanced by a backoff at
// each look until n have been posted: the announce made before the meta room was joined waits one on
// the fake clock.
func (w *world) announced(n int) func() bool {
	return func() bool {
		if w.announcePuts() < n {
			w.clk.Advance(maxBackoff)
		}
		return len(w.announces()) == n
	}
}

// Plan 00002 Task 1.6a: a link that starts posts one kit announce in the meta room, so the host can
// tell a seat that stands in from one on an older kit.
func TestALinkAnnouncesItsKitOnce(t *testing.T) {
	w := newWorld(t)
	w.joinedOwedTeam(newFakeReceipts())
	leakcheck.Poll(t, w.announced(1))
	if got := w.announces(); len(got) != 1 || got[0] != user(me) {
		t.Fatalf("announces = %v, want one from this member", got)
	}
}

// The announce is posted again each period, so the host reads one only while it is fresh: a seat
// restarted onto a kit that posts none goes quiet and its level is unknown within the bound.
func TestTheAnnounceIsPostedAgainEachPeriod(t *testing.T) {
	w := newWorld(t)
	w.joinedOwedTeam(newFakeReceipts())
	leakcheck.Poll(t, w.announced(1))
	for n := 2; n <= 4; n++ {
		leakcheck.Poll(t, func() bool {
			if w.announcePuts() >= n {
				return true
			}
			w.clk.Advance(proto.KitAnnouncePeriod)
			return false
		})
	}
	if got := w.announces(); len(got) < 4 {
		t.Fatalf("announces = %v, want one each period", got)
	}
}

// A second run of the link is a second announce, so the host can tell this run's from an earlier
// one's.
func TestANewRunAnnouncesAgain(t *testing.T) {
	w := newWorld(t)
	w.joinedOwedTeam(newFakeReceipts())
	leakcheck.Poll(t, w.announced(1))
	tm := w.newTeam(withReceipts(newFakeReceipts()))
	w.startTeam(tm)
	waitMetaJoined(t, tm)
	leakcheck.Poll(t, w.announced(2))
}
