package teamsync

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mailItems waits for batches until one holds at least want mail items, and answers the mail items
// of every batch it read; it fails the test when none does.
func (w *world) mailItems(want int) []team.Item {
	w.t.Helper()
	var items []team.Item
	for len(items) < want {
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					items = append(items, it)
				}
			}
		case <-testwait.Done(w.t):
			w.t.Fatalf("%d mail items arrived, want %d", len(items), want)
		}
	}
	return items
}

// namedMailIn is a watch on the sync filters a team sends: it is done once one names mail-in.
type namedMailIn struct {
	mu   sync.Mutex
	done bool
}

// watchMailInNamed records whether a filter of tm has named mail-in; it replaces tm's filter seam.
func (w *world) watchMailInNamed(tm *Team) *namedMailIn {
	n := &namedMailIn{}
	tm.onFilter = func(f json.RawMessage) {
		if strings.Contains(string(f), w.ids.MailIn) {
			n.mu.Lock()
			n.done = true
			n.mu.Unlock()
		}
	}
	return n
}

// wait waits for a filter that names mail-in.
func (n *namedMailIn) wait(t *testing.T) {
	t.Helper()
	leakcheck.Poll(t, func() bool {
		n.mu.Lock()
		defer n.mu.Unlock()
		return n.done
	})
}

// readerJoinsMailIn puts the declared reader in mail-in, where the converge rule invited it, so it can
// post there as the proxy does.
func (w *world) readerJoinsMailIn() {
	w.t.Helper()
	if _, err := w.client(peer).Join(w.t.Context(), w.ids.MailIn); err != nil {
		w.t.Fatalf("the reader joins mail-in: %v", err)
	}
}

// Plan 00024 Task 1.6: the declared reader's post in mail-in, read by the room seat once the room
// is joined and trusted, is one pending item of kind mail in the room mail-in, from the reader, whose
// verdict holds the text as data. Nothing is posted in answer: no receipt is owed for mail.
func TestTheRoomSeatTakesTheReadersMailAsAPendingRow(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	tm := w.newTeam()
	named := w.watchMailInNamed(tm)
	w.startTeam(tm)
	waitMailInJoined(t, tm)
	named.wait(t)
	id := w.sayIn(w.ids.MailIn, peer, map[string]any{"msgtype": "m.text", "body": "lunch at noon"})
	items := w.mailItems(1)
	if len(items) != 1 {
		t.Fatalf("%d mail items, want 1", len(items))
	}
	p := items[0].Pending
	if p.ID != id || p.Room != proto.PurposeMailIn || p.From != user(peer) {
		t.Errorf("the pending row is %+v, want event %s in mail-in from the reader", p, id)
	}
	if items[0].Verdict.MailBody != "lunch at noon" || items[0].Verdict.Kind != proto.KindMail {
		t.Errorf("the verdict holds %q as %q, want the text as MAIL", items[0].Verdict.MailBody, items[0].Verdict.Kind)
	}
	if strings.Contains(w.log.String(), "lunch at noon") {
		t.Errorf("the mail's words reached the log: %q", w.log.String())
	}
}

// addPending puts rows in the engine's store as if an earlier pass had taken them.
func (e *fakeEngine) addPending(rows ...state.Pending) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store.Pending = append(e.store.Pending, rows...)
}

// seatReading starts the room seat with mail-in joined and named in its filter, the reader in the
// room, and answers the world and the team.
func (w *world) seatReading() *Team {
	w.t.Helper()
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	tm := w.newTeam()
	named := w.watchMailInNamed(tm)
	w.startTeam(tm)
	waitMailInJoined(w.t, tm)
	named.wait(w.t)
	return tm
}

// pendingMail is n pending mail rows, as an earlier pass left them.
func pendingMail(n int) []state.Pending {
	rows := make([]state.Pending, 0, n)
	for i := range n {
		rows = append(rows, state.Pending{
			ID: "$" + strings.Repeat("p", 20) + fmt.Sprintf("%023d", i), Room: proto.PurposeMailIn, Item: records.KindMail,
			SentMS: int64(i + 1), From: user(peer),
		})
	}
	return rows
}

// The cap leaves room for 64 pending mail rows: with 62 pending, the first two of four new mails are
// taken, in the order they were posted, and the other two are held, counted in the batch, and are not
// skipped in favour of a later one.
func TestTheCapTakesMailInOrderAndHoldsTheRest(t *testing.T) {
	w := newCommsWorld(t)
	tm := w.seatReading()
	_ = tm
	w.eng.addPending(pendingMail(state.MaxMailPending - 2)...)
	var ids []string
	for i := range 4 {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("mail %d", i))))
	}
	var taken []string
	var held int64
	for len(taken) < 2 || held < 2 {
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					taken = append(taken, it.Pending.ID)
				}
			}
			held += b.MailHeld
		case <-testwait.Done(t):
			t.Fatalf("taken %v and held %d, want two taken and two held", taken, held)
		}
	}
	if len(taken) != 2 || taken[0] != ids[0] || taken[1] != ids[1] || held != 2 {
		t.Errorf("taken %v and held %d, want the first two %v taken in order and two held", taken, held, ids[:2])
	}
}

// Only the reader can post in mail-in (the room's power levels forbid the humans), so the flood an
// outsider can cause is the reader steered into posting what the judge refuses: each such post is
// counted as a drop for its schema, is never an item and owes no bounce, and a pass over many of
// them is one log line, not one each; the one real mail among them is still taken.
func TestAFloodOfRefusedMailIsCountedAndLoggedOncePerPass(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	const posts = 60
	for i := range posts {
		w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("secret-flood-%d\u200b", i)))
	}
	w.sayIn(w.ids.MailIn, peer, human("the one real mail"))
	dropped := int64(0)
	var items int
	for items < 1 {
		select {
		case b := <-w.eng.batches:
			dropped += b.Counts.DroppedBy[proto.ReasonSchema]
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					items++
				}
			}
			if len(b.Bounces) != 0 {
				t.Fatalf("a post in mail-in owes a bounce: %+v", b.Bounces)
			}
		case <-testwait.Done(t):
			t.Fatalf("%d mail items, %d drops, want the one real mail", items, dropped)
		}
	}
	if dropped == 0 {
		t.Errorf("no refused mail was counted as a drop")
	}
	if lines := w.log.count("mail-in:"); lines > posts/4 {
		t.Errorf("%d posts made %d mail-in log lines, want a line per pass and not one each", posts, lines)
	}
	if strings.Contains(w.log.String(), "secret-flood") {
		t.Errorf("an outsider's words reached the log")
	}
}

// drainMail moves every pending mail row to the ledger, as the seat's delivery of them does.
func (e *fakeEngine) drainMail() {
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := e.store.Pending[:0]
	for _, p := range e.store.Pending {
		if p.Item != records.KindMail {
			kept = append(kept, p)
			continue
		}
		e.store.Ledger = append(e.store.Ledger, state.Ledger{ID: p.ID, Room: p.Room, Item: p.Item, From: p.From, AtMS: p.SentMS})
	}
	e.store.Pending = kept
}

// Mail past the cap is held, never lost: 70 mails posted, 64 taken, the seat drains, and the other 6
// are taken once each, in the order they were posted, so none is delivered twice and none is missing.
func TestMailPastTheCapIsHeldAndTakenOnceTheSeatDrains(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	const posted = 70
	var ids []string
	for i := range posted {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("mail %d", i))))
	}
	first := w.mailIDsHeld(state.MaxMailPending, posted-state.MaxMailPending)
	if !slices.Equal(first, ids[:state.MaxMailPending]) {
		t.Fatalf("the first %d taken are not the first posted, in order: %v", state.MaxMailPending, first)
	}
	w.eng.drainMail()
	rest := w.mailIDsAsTimePasses(posted - state.MaxMailPending)
	if !slices.Equal(rest, ids[state.MaxMailPending:]) {
		t.Errorf("after the drain %v were taken, want the other %d once each, in order: %v", rest, posted-state.MaxMailPending, ids[state.MaxMailPending:])
	}
	w.expectNoMoreMail()
}

// mailIDs waits for n further mail items to be taken and answers their ids in the order taken.
func (w *world) mailIDs(n int) []string { return w.mailIDsHeld(n, 0) }

// mailIDsAsTimePasses is mailIDs for a seat whose sync waits on the fake clock: the clock moves on
// by the recheck interval until the n items are taken.
func (w *world) mailIDsAsTimePasses(n int) []string {
	w.t.Helper()
	var got []string
	deadline := time.Now().Add(20 * time.Second)
	for len(got) < n && time.Now().Before(deadline) {
		w.clk.Advance(mailRecheck)
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					got = append(got, it.Pending.ID)
				}
			}
		case <-time.After(100 * time.Millisecond):
		}
	}
	if len(got) < n {
		w.t.Fatalf("%d mail items taken, want %d; log: %s", len(got), n, w.log.String())
	}
	return got
}

// mailIDsHeld waits for n mail items to be taken and held further mail to be counted as held, and
// answers the ids taken in the order taken.
func (w *world) mailIDsHeld(n int, held int64) []string {
	w.t.Helper()
	var got []string
	var heldSoFar int64
	for len(got) < n || heldSoFar < held {
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					got = append(got, it.Pending.ID)
				}
			}
			heldSoFar += b.MailHeld
		case <-time.After(15 * time.Second):
			w.t.Fatalf("%d mail items taken, want %d; log: %s", len(got), n, w.log.String())
		}
	}
	return got
}

// expectNoMoreMail fails if a mail item is taken in the quiet that follows.
func (w *world) expectNoMoreMail() {
	w.t.Helper()
	select {
	case b := <-w.eng.batches:
		for _, it := range b.Items {
			if it.Pending.Item == records.KindMail {
				w.t.Errorf("mail %s taken again", it.Pending.ID)
			}
		}
	case <-time.After(300 * time.Millisecond):
	}
}
