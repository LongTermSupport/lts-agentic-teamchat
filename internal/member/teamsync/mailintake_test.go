package teamsync

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/matrix/fakehs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testwait"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mailDrainBudget is how long a test lets the seat read and take a deep backlog of mail: the test
// budget, generous on purpose. The judging of four thousand refused mail takes 26 s alone under the
// race detector and 115 s in the gate, where the packages run together, so the bound is the most any
// wait here may take, and never a guess at the work.
const mailDrainBudget = testwait.Budget

// expiresIn answers a function that says whether d has run out, counted by the test's own budget and
// not by the wall clock the fake one stands in for.
func expiresIn(tb testing.TB, d time.Duration) func() bool {
	tb.Helper()
	done := testwait.DoneWithin(tb, d)
	return func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}
}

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
// room, and answers nothing: the team is seatReadingPages's to answer.
func (w *world) seatReading() { w.seatReadingPages(mailCatchUpPages) }

// seatReadingPages is seatReading for a seat whose catch-up reads pages of mail-in's history in a
// pass, so a backlog deeper than a pass reads takes few mails to make.
func (w *world) seatReadingPages(pages int) *Team { return w.seatReadingPrepared(pages, nil) }

// seatReadingPrepared is seatReadingPages with prepare run on the team before it starts, for a test that
// puts the pager in a state a run alone does not reach.
func (w *world) seatReadingPrepared(pages int, prepare func(*Team)) *Team {
	w.t.Helper()
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	tm := w.newTeam()
	tm.mailPages = pages
	if prepare != nil {
		prepare(tm)
	}
	named := w.watchMailInNamed(tm)
	r := w.startTeam(tm)
	w.seatRun = r
	w.releaseRun(r)
	waitMailInJoined(w.t, tm)
	named.wait(w.t)
	// A test that fails stops reading the engine's batches, and the team would wait on its next
	// persist for ever: the team is let go of by reading them while it stops.
	w.t.Cleanup(func() {
		go func() {
			stop := testwait.Window(30 * time.Second)
			for {
				select {
				case <-w.eng.batches:
				case <-stop:
					return
				}
			}
		}()
	})
	return tm
}

// releaseRun reads the poll and wait announcements of a run, which hold 64 each: a test that reads
// neither would stop the team at its sixty-fifth poll.
func (w *world) releaseRun(r *running) {
	go func() {
		for {
			select {
			case <-r.polls:
			case <-r.waits:
			case <-testwait.Done(w.t):
				return
			}
		}
	}()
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
	w.seatReading()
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
	// The held count is a diagnostic that the first pass's read of the history can count again, so
	// it is at least the two held, and the mails taken are exactly the first two, in order.
	if len(taken) != 2 || taken[0] != ids[0] || taken[1] != ids[1] || held < 2 {
		t.Errorf("taken %v and held %d, want the first two %v taken in order and two held", taken, held, ids[:2])
	}
}

// The mail the cap holds is told in the team's health as a count, which the room seat's delivery
// shows as a number alone: with 62 of 64 rows pending and four mails posted, the count is above zero
// while the cap holds mail, and it is back to zero once the seat has delivered what it held and taken
// the rest.
func TestTheMailTheCapHoldsIsACountInTheHealth(t *testing.T) {
	w := newCommsWorld(t)
	tm := w.seatReadingPages(mailCatchUpPages)
	w.eng.addPending(pendingMail(state.MaxMailPending - 2)...)
	for i := range 4 {
		w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("mail %d", i)))
	}
	if !w.healthBacklog(tm, func(int64) bool {
		for _, h := range w.eng.healths() {
			if h.MailBacklog > 0 {
				return true
			}
		}
		return false
	}) {
		t.Fatalf("the health never counted the mail held; log: %s", w.log.String())
	}
	w.eng.drainMail()
	if !w.healthBacklog(tm, func(n int64) bool { return n == 0 }) {
		t.Fatalf("the health still counts %d mail held after the seat drained; log: %s", tm.healthNow().MailBacklog, w.log.String())
	}
}

// A held mail whose event is later redacted never leaves the held set by being taken, so it would hold
// `mail unread: N` above zero for good: the set is what the catch-up still has to find, and when the
// catch-up reaches the end of the room with nothing in hand, nothing is left to find.
func TestAHeldMailThatIsRedactedLeavesTheCount(t *testing.T) {
	w := newCommsWorld(t)
	// A held id whose event is gone from the server: the seat held it once, by id, and an admin has
	// since redacted it, so no read of the room will ever take it and nothing but reaching the end of
	// the room with nothing in hand can say it is not waiting.
	ghost := "$" + strings.Repeat("g", 43)
	tm := w.seatReadingPrepared(mailCatchUpPages, func(tm *Team) { tm.mailPager.hold(ghost) })
	// The seat's passes run as the fake clock moves on; a count read before the first of them is zero
	// whatever the pager holds, so the count is read after many.
	for range 40 {
		w.advanceClear(mailRecheck)
		time.Sleep(20 * time.Millisecond)
	}
	if n := tm.healthNow().MailBacklog; n != 0 {
		t.Fatalf("the health counts %d mail held for an event the room does not hold; log: %s", n, w.log.String())
	}
}

// healthBacklog polls until the team's mail backlog satisfies want, moving the fake clock on.
func (w *world) healthBacklog(tm *Team, want func(int64) bool) bool {
	w.t.Helper()
	expired := expiresIn(w.t, 15*testwait.Budget)
	for !expired() {
		w.advanceClear(mailRecheck)
		if want(tm.healthNow().MailBacklog) {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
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
	expired := expiresIn(w.t, 20*testwait.Budget)
	for len(got) < n && !expired() {
		w.advanceClear(mailRecheck)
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
		case <-time.After(testwait.Budget):
			go func() {
				for {
					select {
					case <-w.eng.batches:
					case <-w.t.Context().Done():
						return
					}
				}
			}()
			w.t.Fatalf("%d mail items taken (want %d) and %d held (want %d); log: %s", len(got), n, heldSoFar, held, w.log.String())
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

// expectNoMailAsTimePasses fails if a mail item is taken while the fake clock moves on by the recheck
// interval, many times: a seat that has mail to find asks again on every recheck, so a quiet of the
// wall clock alone is no proof it has none.
func (w *world) expectNoMailAsTimePasses() {
	w.t.Helper()
	for range 40 {
		w.advanceClear(mailRecheck)
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					w.t.Fatalf("mail %s taken again", it.Pending.ID)
				}
			}
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// drainsAsTimePasses drains the seat's mail, moves the fake clock on by the recheck interval and
// collects what is taken, over and over, until total mail items were taken after the first ones in
// got; it answers every id taken, in the order taken.
func (w *world) drainsAsTimePasses(got []string, total int) []string {
	w.t.Helper()
	expired := expiresIn(w.t, mailDrainBudget)
	for len(got) < total && !expired() {
		w.eng.drainMail()
		w.advanceClear(mailRecheck)
		select {
		case b := <-w.eng.batches:
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					got = append(got, it.Pending.ID)
				}
			}
		case <-time.After(50 * time.Millisecond):
		}
	}
	return got
}

// firstDifference is the index where got and want first differ, the length of the shorter if one is
// a prefix of the other.
func firstDifference(got, want []string) int {
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			return i
		}
	}
	return min(len(got), len(want))
}

// messagesCalls is the history reads of mail-in made since mark.
func (w *world) messagesCalls(mark int) int {
	n := 0
	for _, r := range w.srv.Requests()[mark:] {
		if r.Method == http.MethodGet && strings.Contains(r.Path, "/messages") &&
			(strings.Contains(r.Path, w.ids.MailIn) || strings.Contains(r.Path, strings.ReplaceAll(w.ids.MailIn, "!", "%21"))) {
			n++
		}
	}
	return n
}

// A backlog deeper than one pass reads still drains, in order and once each: the catch-up carries its
// paging position across passes, and the mail it has read is taken from memory as the seat drains,
// so the history is read once and not again from its head for every drain.
func TestABacklogDeeperThanOnePassReadsStillDrainsInOrder(t *testing.T) {
	w := newCommsWorld(t)
	const pages = 2
	w.seatReadingPages(pages)
	const held = (pages+1)*pageSize + 30
	posted := state.MaxMailPending + held
	var ids []string
	for i := range posted {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("mail %d", i))))
	}
	got := w.mailIDs(state.MaxMailPending)
	mark := len(w.srv.Requests())
	got = w.drainsAsTimePasses(got, posted)
	if !slices.Equal(got, ids) {
		t.Fatalf("%d mails taken, want the %d posted once each, in order; first difference at %d; log: %s", len(got), posted, firstDifference(got, ids), w.log.String())
	}
	w.expectNoMoreMail()
	if calls, most := w.messagesCalls(mark), 3*(held/pageSize+1); calls > most {
		t.Errorf("%d history reads for a backlog of %d, want at most %d: the history is read once, not from its head at every drain", calls, held, most)
	}
}

// The catch-up reads back only as far as the newest mail the store already holds: with 150 mails
// taken and a page of 100 events, the three held after them are found in the first page, which ends
// in mail already taken, so the history is read once and not on to the room's start; the mail it
// reads over is never taken again.
func TestTheCatchUpStopsAtMailTheStoreHolds(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReadingPages(1)
	const before = 150
	var ids []string
	for i := range before {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("old %d", i))))
	}
	got := w.drainsAsTimePasses(w.mailIDs(state.MaxMailPending), before)
	if !slices.Equal(got, ids) {
		t.Fatalf("the first %d mails were not taken once each, in order: %d taken, first difference at %d", before, len(got), firstDifference(got, ids))
	}
	// The seat is full again, so the next three mails are held.
	w.eng.addPending(pendingMail(state.MaxMailPending)...)
	var late []string
	for i := range 3 {
		late = append(late, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("late %d", i))))
	}
	w.expectHeld(3)
	mark := len(w.srv.Requests())
	taken := w.drainsAsTimePasses(nil, len(late))
	if !slices.Equal(taken, late) {
		t.Fatalf("after the drain %v were taken, want the three late mails %v once each, in order", taken, late)
	}
	w.expectNoMoreMail()
	if calls := w.messagesCalls(mark); calls != 1 {
		t.Errorf("the catch-up read mail-in's history %d times, want once: it ends at the mail the store holds", calls)
	}
}

// expectHeld waits until n mails were counted as held in the engine's batches.
func (w *world) expectHeld(n int64) {
	w.t.Helper()
	var held int64
	deadline := time.After(testwait.Budget)
	for held < n {
		select {
		case b := <-w.eng.batches:
			held += b.MailHeld
		case <-deadline:
			w.t.Fatalf("%d mails counted held, want %d", held, n)
		}
	}
}

// declaredOnlyFrom writes the roster as undeclared (no comms key and no mail room), which is how
// it stood before the declaration, and later as declared, so the declaration took effect at the
// second write: the seat's floor.
func (w *world) undeclareThenDeclare(between func()) {
	w.t.Helper()
	full := w.roster
	bare := full
	bare.Comms = proto.Comms{}
	bare.Rooms.MailIn, bare.Rooms.MailOut = "", ""
	w.advanceClear(time.Second)
	w.writeRoster(bare)
	w.advanceClear(time.Second)
	between()
	w.advanceClear(time.Second)
	w.writeRoster(full)
	w.advanceClear(time.Second)
}

// The floor of a room seat is the time its declaration took effect: mail the reader posted since
// then is delivered when the seat first starts, mail from before it is not, and nothing is taken
// twice. A fresh store has no mail row to stop the catch-up at, so the floor is what bounds it.
func TestMailSinceTheDeclarationIsDeliveredWhenTheSeatStarts(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() { w.sayIn(w.ids.MailIn, peer, human("from before the declaration")) })
	since := w.sayIn(w.ids.MailIn, peer, human("since the declaration"))
	tm := w.newTeam()
	w.startTeam(tm)
	waitMailInJoined(t, tm)
	got := w.mailIDs(1)
	if len(got) != 1 || got[0] != since {
		t.Fatalf("delivered %v, want only the mail posted since the declaration, %s", got, since)
	}
	w.expectNoMoreMail()
}

// A seat that restarts while mail is held finds it again: its pager is gone, its store holds the mail
// it took before, and the sync position has passed the held mail, so the first pass of the new team
// reads the history, stops at the mail the store holds, and takes the held mail once, in order.
func TestARestartedSeatFindsTheMailItHeld(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	var before []string
	for i := range 5 {
		before = append(before, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("before %d", i))))
	}
	if got := w.mailIDs(5); !slices.Equal(got, before) {
		t.Fatalf("the first five were not taken in order: %v", got)
	}
	w.eng.drainMail()
	// The seat is full, so the next three are held, then the seat stops.
	w.eng.addPending(pendingMail(state.MaxMailPending)...)
	var held []string
	for i := range 3 {
		held = append(held, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("held %d", i))))
	}
	w.expectHeld(3)
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	// The seat has drained by the time the new team starts.
	w.eng.drainMail()
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	got := w.mailIDsAsTimePasses(len(held))
	if !slices.Equal(got, held) {
		t.Fatalf("the restarted seat took %v, want the three held mails %v once each, in order", got, held)
	}
	w.expectNoMoreMail()
}

// healthMailFault polls until the team's health says why the seat reads no mail, moving the fake
// clock on as time passes; it answers the fault it ended on and whether it is the one wanted.
func (w *world) healthMailFault(tm *Team, wantSet bool) (string, bool) {
	w.t.Helper()
	expired := expiresIn(w.t, 15*testwait.Budget)
	got := ""
	for !expired() {
		w.advanceClear(mailRecheck)
		if got = tm.healthNow().MailFault; (got != "") == wantSet {
			return got, true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return got, false
}

// A floor that cannot be found is a named fault of the team's health, which status shows, and not a
// silent wedge: the seat takes no mail until it is found. Here the declaration is more roster events
// back than one read goes; with the read allowed deeper it is found, and the fault clears.
func TestAFloorThatCannotBeFoundIsAHealthFaultUntilItIs(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	for range 2*pageSize + 5 {
		w.writeRoster(w.roster)
	}
	tm := w.newTeam()
	tm.floorPages.Store(1)
	w.startTeam(tm)
	waitMailInJoined(t, tm)
	fault, ok := w.healthMailFault(tm, true)
	if !ok || !strings.Contains(fault, "pages back") {
		t.Fatalf("the health names %q, want the declaration being too far back; log: %s", fault, w.log.String())
	}
	tm.floorPages.Store(mailFloorPages)
	if fault, ok = w.healthMailFault(tm, false); !ok {
		t.Fatalf("the health still names %q after the read was let go deeper; log: %s", fault, w.log.String())
	}
}

// A page of mail-in the homeserver answers with no event but with an end token is not the end of the
// history (it filtered what it scanned): the read goes on from its token, and the mail after it is
// taken. Before, such a page ended the read at a cursor that never moved.
func TestAnEmptyPageWithAnEndTokenIsNotTheEndOfMailIn(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() {})
	since := w.sayIn(w.ids.MailIn, peer, human("after an empty page"))
	w.srv.Inject(fakehs.Fault{
		Method: http.MethodGet, Path: strings.ReplaceAll(w.ids.MailIn, "!", "%21") + "/messages", Status: http.StatusOK,
		Body: []byte(`{"chunk":[],"start":"","end":"0"}`),
	})
	tm := w.newTeam()
	w.startTeam(tm)
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); len(got) != 1 || got[0] != since {
		t.Fatalf("delivered %v, want the mail after the empty page, %s", got, since)
	}
}

// The last page of mail-in, with its mail and no end token (a homeserver that names none at the head),
// is the end of the history: once its mail is taken the seat has nothing left to read, so its sync
// waits the long poll and not the recheck, and the mail the sync brings is taken directly.
func TestALastPageWithMailAndNoEndTokenIsTheEnd(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() {})
	since := w.sayIn(w.ids.MailIn, peer, human("the last page"))
	page, err := w.client(peer).Messages(t.Context(), w.ids.MailIn, matrix.MessagesRequest{
		Dir: matrix.Forward, Limit: pageSize, Types: []string{"m.room.message"}, Senders: []string{user(peer)},
	})
	check(t, err)
	body, err := json.Marshal(map[string]any{"chunk": page.Chunk, "start": ""})
	check(t, err)
	w.srv.Inject(fakehs.Fault{
		Method: http.MethodGet, Path: strings.ReplaceAll(w.ids.MailIn, "!", "%21") + "/messages", Status: http.StatusOK, Body: body,
	})
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); len(got) != 1 || got[0] != since {
		t.Fatalf("delivered %v, want the mail of the last page, %s", got, since)
	}
	w.eng.drainMail()
	leakcheck.Poll(t, func() bool {
		w.advanceClear(mailRecheck)
		syncs := w.syncTimeouts()
		return len(syncs) > 0 && syncs[len(syncs)-1] > mailRecheck.Milliseconds()
	})
}

// syncTimeouts are the long-poll timeouts, in milliseconds, of the sync requests so far, in order.
func (w *world) syncTimeouts() []int64 {
	var out []int64
	for _, r := range w.srv.Requests() {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.Path, "/sync") {
			continue
		}
		if n, err := strconv.ParseInt(r.Query.Get("timeout"), 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// seatSession is a session of the team under test as the room seat, with a client, for the floor's
// own function to be called on.
func (w *world) seatSession(tm *Team) *sess {
	w.t.Helper()
	c, pair, err := tm.current()
	check(w.t, err)
	return &sess{t: tm, c: c, a: anchorsOf(tm.cfg.Team, pair), roster: w.roster}
}

// The floor is found again when the roster the session holds changes: a roster that dropped the seat
// and named it again moves the floor to the later declaration, and the same revision keeps the floor
// it has found, with no read of the history.
func TestTheFloorMovesWithTheRoster(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() {})
	tm := w.newTeam()
	s := w.seatSession(tm)
	s.roster.Rev = 1
	ready := func(rev int64) int64 {
		t.Helper()
		s.roster.Rev = rev
		ok, err := s.mailFloorReady(t.Context(), 0)
		if err != nil || !ok {
			t.Fatalf("the floor was not found at revision %d: %v %v", rev, ok, err)
		}
		return tm.mailPager.floorMS
	}
	first := ready(1)
	w.undeclareThenDeclare(func() {})
	if got := ready(1); got != first {
		t.Errorf("the floor moved to %d at the same revision, want it kept at %d", got, first)
	}
	if got := ready(2); got <= first {
		t.Errorf("the floor is %d at the next revision, want it moved past %d", got, first)
	}
}

// The store keeps what it has delivered for a time only (its ledger rolls), so a reader or a mail-in
// room the seat read before, named again after another, would have its old mail read as new. The
// floor is the later of the seat's declaration and the roster event that first named the current
// reader and room in the unbroken run: A, then B, then A again gives the second A a floor later than
// every mail of the first.
func TestAReaderOrRoomNamedAgainHasItsFloorFromTheLaterNaming(t *testing.T) {
	for name, other := range map[string]func(r *proto.Roster, w *world){
		"another reader": func(r *proto.Roster, _ *world) { r.Comms.Reader, r.Comms.Sender = r.Comms.Sender, r.Comms.Reader },
		"another room":   func(r *proto.Roster, w *world) { r.Rooms.MailIn, r.Rooms.MailOut = w.ids.MailOut, w.ids.MailIn },
	} {
		t.Run(name, func(t *testing.T) {
			w := newCommsWorld(t)
			w.asRoomSeat()
			w.writeMirror()
			w.readerJoinsMailIn()
			w.undeclareThenDeclare(func() {})
			tm := w.newTeam()
			s := w.seatSession(tm)
			s.roster.Rev = 1
			floorAt := func(rev int64) int64 {
				t.Helper()
				s.roster.Rev = rev
				ok, err := s.mailFloorReady(t.Context(), 0)
				if err != nil || !ok {
					t.Fatalf("the floor was not found at revision %d: %v %v", rev, ok, err)
				}
				return tm.mailPager.floorMS
			}
			first := floorAt(1)
			// Unchanged, named again by a later roster of the same reader and room: the run is
			// unbroken and the floor stays at the first naming.
			w.advanceClear(time.Second)
			w.writeRoster(w.roster)
			if got := floorAt(2); got != first {
				t.Fatalf("a roster naming the same reader and room moved the floor to %d, want it kept at %d", got, first)
			}
			named := w.roster
			changed := named
			other(&changed, w)
			w.advanceClear(time.Second)
			w.writeRoster(changed)
			w.advanceClear(time.Second)
			w.writeRoster(named)
			w.advanceClear(time.Second)
			if got := floorAt(3); got <= first {
				t.Errorf("the floor of the returning one is %d, want it later than the first naming at %d", got, first)
			}
		})
	}
}

// A floor that cannot be found stops the room seat's mail and nothing else: the call answers "not
// ready" and no error, so the pass goes on (an error would fail the whole pass, main and meta with
// it); the fault is named in the health, the history is not read again before the retry is due, and
// the fault clears when the floor is found.
func TestAFloorFaultStopsOnlyTheMail(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	for range 2*pageSize + 5 {
		w.writeRoster(w.roster)
	}
	tm := w.newTeam()
	tm.floorPages.Store(1)
	s := w.seatSession(tm)
	s.roster.Rev = 1
	ready := func(now int64) bool {
		t.Helper()
		ok, err := s.mailFloorReady(t.Context(), now)
		if err != nil {
			t.Fatalf("an unreadable floor failed the pass: %v", err)
		}
		return ok
	}
	if ready(0) || !strings.Contains(tm.healthNow().MailFault, "pages back") {
		t.Fatalf("ready, or no fault named: %q", tm.healthNow().MailFault)
	}
	reads := len(w.srv.Requests())
	if ready(1_000) || len(w.srv.Requests()) != reads {
		t.Errorf("the history was read again before the retry was due")
	}
	if ready(mailFloorRetryMS+1) || len(w.srv.Requests()) == reads {
		t.Errorf("the retry did not read the history, or found a floor it cannot")
	}
	tm.floorPages.Store(mailFloorPages)
	if !ready(2*mailFloorRetryMS+2) || tm.healthNow().MailFault != "" {
		t.Errorf("the floor was not found when it could be, or the fault stands: %q", tm.healthNow().MailFault)
	}
}

// A sync the homeserver answers late holds more mail than its timeline shows: the answer is limited
// and its window is the newest of the events, so mail before the window is a gap in the sync. A gap is
// a silent loss unless it makes the seat read the history, so every mail posted while a sync waited
// is taken, once each and in order.
func TestAMailGapInALimitedSyncAnswerIsNotLost(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReadingPages(8)
	first := w.sayIn(w.ids.MailIn, peer, human("first"))
	got := w.mailIDs(1)
	if !slices.Equal(got, []string{first}) {
		t.Fatalf("the first mail was not taken: %v", got)
	}
	w.eng.drainMail()
	// The next sync waits at the homeserver while the mail is posted, and is answered after it.
	g := w.srv.Gate(http.MethodGet, "/sync")
	// The gate keeps that sync from the homeserver's hold, so no step waits for it to be held.
	w.syncAway = true
	arrived := false
	for expired := expiresIn(t, 10*testwait.Budget); !arrived && !expired(); {
		w.advanceClear(longPoll)
		select {
		case <-g.Arrived():
			arrived = true
		case <-time.After(50 * time.Millisecond):
		}
	}
	if !arrived {
		t.Fatalf("the seat sent no sync to hold; log: %s", w.log.String())
	}
	const posted = 2*pageSize + 30
	var ids []string
	for i := range posted {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("gap %d", i))))
	}
	g.Open()
	w.syncAway = false
	got = w.drainsAsTimePasses(nil, posted)
	if !slices.Equal(got, ids) {
		t.Fatalf("%d mails taken, want the %d posted while the sync waited, once each, in order; first difference at %d; log: %s", len(got), posted, firstDifference(got, ids), w.log.String())
	}
	w.expectNoMoreMail()
}

// A mail pending after a restart has lost its content, which the engine fetches again by the event id:
// the room seat's refetch of a mail-in event judges it as the intake did and gives the reader's text.
func TestARestoredMailIsFetchedAgainFromMailIn(t *testing.T) {
	w := newCommsWorld(t)
	tm := w.seatReadingPages(1)
	id := w.sayIn(w.ids.MailIn, peer, human("lunch at noon"))
	if got := w.mailIDs(1); !slices.Equal(got, []string{id}) {
		t.Fatalf("the mail was not taken: %v", got)
	}
	v, err := tm.Refetch(t.Context(), proto.PurposeMailIn, id)
	if err != nil {
		t.Fatalf("the refetch of a mail: %v", err)
	}
	if v.Outcome != proto.Deliver || v.Kind != proto.KindMail || v.MailBody != "lunch at noon" {
		t.Errorf("the refetched mail is %+v, want a delivery of kind %s with its body", v, proto.KindMail)
	}
}

// The floor is read from roster events in main's history, and only the admin's counts. The homeserver
// refuses a member's roster-typed event, so the check is defence in depth, held on the events as the
// floor reads them: a roster-typed event another sender posted is skipped, whatever it names, neither
// moving the floor nor ending the run of declarations; the admin's naming the seat is a declaration.
func TestOnlyTheAdminsRosterEventsAreDeclarations(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	tm := w.newTeam()
	_, pair, err := tm.current()
	check(t, err)
	s := &sess{t: tm, a: anchorsOf(tm.cfg.Team, pair), roster: w.roster}
	full := w.roster
	bare := full
	bare.Comms = proto.Comms{}
	bare.Rooms.MailIn, bare.Rooms.MailOut = "", ""
	event := func(sender string, r proto.Roster) json.RawMessage {
		raw, err := json.Marshal(map[string]any{
			"type": proto.RosterType, "sender": sender, "origin_server_ts": 1_000, "event_id": "$" + strings.Repeat("r", 43),
			"state_key": "", "content": json.RawMessage(r.Encode().Compact()),
		})
		check(t, err)
		return raw
	}
	adminID := proto.AdminID(s.a.Server)
	for name, tc := range map[string]struct {
		raw  json.RawMessage
		want rosterFloor
	}{
		"the admin names the seat":         {event(adminID, full), floorDeclared},
		"the admin's roster names none":    {event(adminID, bare), floorEnded},
		"another sender names the seat":    {event(user(deaf), full), floorSkipped},
		"another sender names no seat":     {event(user(deaf), bare), floorSkipped},
		"an event that does not parse":     {json.RawMessage(`{"type":"x"`), floorUnreadable},
		"an admin event with no content":   {json.RawMessage(`{"type":"` + proto.RosterType + `","sender":"` + adminID + `"}`), floorUnreadable},
		"an admin event that is no roster": {json.RawMessage(`{"type":"` + proto.RosterType + `","sender":"` + adminID + `","content":{"not":"a roster"}}`), floorUnreadable},
	} {
		_, got, readErr := s.rosterFloorEvent(tc.raw)
		if got != tc.want {
			t.Errorf("%s: classified %v, want %v", name, got, tc.want)
		}
		if (readErr != nil) != (tc.want == floorUnreadable) {
			t.Errorf("%s: error %v, want one exactly for an event that cannot be read", name, readErr)
		}
	}
}

// Mail the judge refuses is never delivered and never becomes a row the store holds, so a read that
// stops at the newest mail taken meets it again every time. A flood of it must not wedge the seat: the
// mail after 4097 refused events is taken, because the read goes forward from where it was and holds
// no more than a page.
func TestMailAfterAFloodOfRefusedMailIsStillTaken(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReadingPages(8)
	const junk = 4097
	for i := range junk {
		w.sayIn(w.ids.MailIn, peer, map[string]any{"msgtype": "m.text", "body": fmt.Sprintf("junk %d", i), "typed": i})
	}
	good := w.sayIn(w.ids.MailIn, peer, human("the one that matters"))
	got := w.drainsAsTimePasses(nil, 1)
	if !slices.Equal(got, []string{good}) {
		t.Fatalf("taken %v after %d refused mails, want only %s; log: %s", got, junk, good, w.log.String())
	}
	w.expectNoMoreMail()
}

// A redaction in mail-in changes nothing the seat holds. The reader cannot redact (the homeserver
// refuses it), so the only redaction there can be is the admin's, and it neither withdraws a mail
// already delivered nor reaches the batch as a redaction; the mail posted after it is taken in order as
// usual. (An edit carries a typed key and is the schema drop.)
func TestARedactionOfADeliveredMailChangesNothing(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReadingPages(1)
	first := w.sayIn(w.ids.MailIn, peer, human("to be redacted"))
	if got := w.mailIDs(1); !slices.Equal(got, []string{first}) {
		t.Fatalf("the first mail was not taken: %v", got)
	}
	// The homeserver gives the reader no power to redact, even its own mail; the admin has it.
	if _, err := w.client(peer).Redact(t.Context(), w.ids.MailIn, first, "", "changed my mind"); !errors.Is(err, matrix.ErrForbidden) {
		t.Fatalf("the reader's redaction answered %v, want it forbidden", err)
	}
	if _, err := w.admin().Redact(t.Context(), w.ids.MailIn, first, "", "removed"); err != nil {
		t.Fatalf("the admin redacts the mail: %v", err)
	}
	next := w.sayIn(w.ids.MailIn, peer, human("after the redaction"))
	var redacts []string
	var taken []string
	for len(taken) < 1 {
		select {
		case b := <-w.eng.batches:
			redacts = append(redacts, b.Redacts...)
			for _, it := range b.Items {
				if it.Pending.Item == records.KindMail {
					taken = append(taken, it.Pending.ID)
				}
			}
		case <-testwait.Done(t):
			t.Fatalf("the mail after the redaction was not taken; log: %s", w.log.String())
		}
	}
	if !slices.Equal(taken, []string{next}) || len(redacts) != 0 {
		t.Errorf("taken %v and redacted %v, want only %s taken and nothing redacted", taken, redacts, next)
	}
	w.expectNoMoreMail()
}

// takeMail answers a redaction verdict of mail-in with a count and nothing else: it never withdraws
// the mail it names, delivered or not, and never reaches the batch as an admin's redaction of an item.
func TestTakeMailCountsARedactionAndAppliesNone(t *testing.T) {
	s := &sess{t: &Team{}}
	j := &judged{}
	gone := "$" + strings.Repeat("r", 43)
	s.t.mailPager.hold(gone)
	jr := roomJudged{
		lk: &memLookup{view: team.View{}},
		vs: []proto.Verdict{{Outcome: proto.Redact, Redacts: gone}},
	}
	if held := s.takeMail(j, jr, true); held != 0 {
		t.Errorf("a redaction held %d mail", held)
	}
	if n := len(s.t.mailPager.held); n != 0 {
		t.Errorf("a redacted mail is still counted held (%d held ids)", n)
	}
	if len(j.batch.Redacts) != 0 || len(j.batch.Items) != 0 || j.batch.Counts.Redacted != 1 {
		t.Errorf("the batch after a redaction: redacts %v, items %d, counted %d; want none applied and one counted",
			j.batch.Redacts, len(j.batch.Items), j.batch.Counts.Redacted)
	}
}

// The floor keeps out mail posted before the seat was declared. A page already in hand was kept under
// the floor of the earlier revision: when the roster is re-declared and the floor moves later, mail in
// hand from before the new floor must go, or the seat takes text the floor was to keep out.
func TestAFloorThatMovesLaterDropsTheMailInHandFromBeforeIt(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() {})
	tm := w.newTeam()
	s := w.seatSession(tm)
	s.roster.Rev = 1
	if ok, err := s.mailFloorReady(t.Context(), 0); err != nil || !ok {
		t.Fatalf("the first floor was not found: %v %v", ok, err)
	}
	first := tm.mailPager.floorMS
	mail := func(id string, ts int64) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"type":"m.room.message","event_id":%q,"sender":%q,"origin_server_ts":%d,"content":{"msgtype":"m.text","body":"hi"}}`,
			id, w.roster.Comms.Reader, ts))
	}
	old := "$" + strings.Repeat("o", 43)
	tm.mailPager.ready = []json.RawMessage{mail(old, first)}
	w.undeclareThenDeclare(func() {})
	s.roster.Rev = 2
	if ok, err := s.mailFloorReady(t.Context(), 0); err != nil || !ok {
		t.Fatalf("the later floor was not found: %v %v", ok, err)
	}
	if tm.mailPager.floorMS <= first {
		t.Fatalf("the floor is %d, want it moved past %d", tm.mailPager.floorMS, first)
	}
	if n := len(tm.mailPager.ready); n != 0 {
		t.Errorf("%d mail from before the new floor are still in hand, want none", n)
	}
}

// The cursor reads one reader's posts in one room. A roster that names another reader, or another
// mail-in room, makes what the cursor passed no measure of what the new reader or room holds, so the
// pager starts again; a roster that names the same ones leaves it where it is.
func TestThePagerStartsAgainWhenTheReaderOrTheRoomChanges(t *testing.T) {
	held := func() mailPager {
		p := mailPager{reader: "@reader:a", room: "!room:a"}
		p.from, p.caught, p.markKnown, p.floorKnown, p.floorMS, p.arrived = "tok", true, true, true, 5, 2
		p.ready = []json.RawMessage{json.RawMessage(`{}`)}
		p.hold("$held")
		return p
	}
	same := held()
	same.follow("@reader:a", "!room:a")
	if same.from != "tok" || len(same.ready) != 1 || !same.floorKnown {
		t.Errorf("the same reader and room reset the pager: %+v", same)
	}
	for name, change := range map[string]func(*mailPager){
		"another reader": func(p *mailPager) { p.follow("@other:a", "!room:a") },
		"another room":   func(p *mailPager) { p.follow("@reader:a", "!other:a") },
	} {
		p := held()
		change(&p)
		// The store's mail mark is the old reader's or the old room's place: the pager does not jump to
		// it again (markKnown with no mark), or the new reader's earlier posts, or the new room's, would
		// be passed unread. Mail already taken is not taken twice: it is held in the store by id.
		if p.from != "" || len(p.ready) != 0 || p.caught || !p.markKnown || p.mark != nil || p.floorKnown || p.arrived != 0 || len(p.held) != 0 {
			t.Errorf("%s: the pager was not started again: %+v", name, p)
		}
	}
}

// A pager that has caught up has nothing waiting, so the pass does not go on into the catch-up: the
// start again for another reader belongs to the intake's entry, where the room is first known, or a
// caught pager would keep the old cursor until a restart. One pass with an empty answer is enough.
func TestACaughtPagerStartsAgainInAPassWithNothingToRead(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	tm := w.newTeam()
	s := w.seatSession(tm)
	tm.mu.Lock()
	tm.verified, tm.roster = true, w.roster
	tm.mailIn.found = reportsState{state: team.ReportsJoined, room: w.roster.Rooms.MailIn}
	tm.mu.Unlock()
	tm.mailPager = mailPager{reader: "@an-earlier-reader:a", room: w.roster.Rooms.MailIn, caught: true, from: "tok", markKnown: true}
	if tm.mailPager.waiting() != 0 {
		t.Fatalf("the pager under test is not one that has caught up: %d waiting", tm.mailPager.waiting())
	}
	// Started again, the pager has the new reader's room to read from its beginning, so the pass goes
	// on into the catch-up; this world's homeserver refuses that read to the seat's session, and the
	// pass says so. What the case holds is the pager's state, whatever the read answered.
	if err := s.mailJudge(t.Context(), &judged{}, answer{}); err != nil && !strings.Contains(err.Error(), "M_FORBIDDEN") {
		t.Fatalf("the pass: %v", err)
	}
	if p := tm.mailPager; p.from != "" || p.reader != w.roster.Comms.Reader {
		t.Errorf("a caught pager kept the old reader's cursor: from %q, reader %q; want it started again for %q",
			p.from, p.reader, w.roster.Comms.Reader)
	}
}

// A roster event of the admin's that cannot be read is neither a naming of the seat nor a leaving of
// it: in the middle of the run of declarations it must not end the run as a leaving would, which moves
// the floor to the later declaration and loses the mail posted between. The floor is a named fault
// instead, the mail is not read, and nothing is lost.
func TestARosterEventThatCannotBeReadIsAFloorFaultNotTheEndOfTheRun(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.clk.Advance(time.Second)
	w.writeRoster(w.roster)
	w.clk.Advance(time.Second)
	if _, err := w.admin().PutState(t.Context(), w.main, proto.RosterType, "", json.RawMessage(`{"not":"a roster"}`)); err != nil {
		t.Fatalf("the unreadable roster event: %v", err)
	}
	w.clk.Advance(time.Second)
	w.writeRoster(w.roster)
	tm := w.newTeam()
	s := w.seatSession(tm)
	ok, err := s.mailFloorReady(t.Context(), 0)
	if err != nil {
		t.Fatalf("an unreadable event failed the pass: %v", err)
	}
	if ok || !strings.Contains(tm.healthNow().MailFault, "cannot be read") {
		t.Errorf("ready %v, fault %q: want no floor, and the fault naming the event that cannot be read", ok, tm.healthNow().MailFault)
	}
}

// A page in hand is cut only once the judge has answered: a pass whose judge fails is retried, and
// the retry must find the same mail in hand, not a pager that has already let it go.
func TestAMailTheJudgeFailedOnIsStillInHandForTheRetry(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	tm := w.newTeam()
	s := w.seatSession(tm)
	id := "$" + strings.Repeat("d", 43)
	raw := json.RawMessage(fmt.Sprintf(`{"type":"m.room.message","event_id":%q,"sender":%q,"origin_server_ts":%d,"content":{"msgtype":"m.text","body":"hi"}}`,
		id, w.roster.Comms.Reader, 1))
	tm.mailPager.ready = []json.RawMessage{raw}
	w.eng.mu.Lock()
	w.eng.viewErr = errors.New("the engine's view failed")
	w.eng.mu.Unlock()
	if err := s.mailTakeChunk(t.Context(), &judged{}, w.ids.MailIn, 1); err == nil {
		t.Fatal("the judge's failure was not returned")
	}
	if n := len(tm.mailPager.ready); n != 1 {
		t.Fatalf("after the judge failed %d mail are in hand, want the 1 it failed on, for the retry", n)
	}
	j := &judged{}
	if err := s.mailTakeChunk(t.Context(), j, w.ids.MailIn, 1); err != nil {
		t.Fatalf("the retry: %v", err)
	}
	if n := len(tm.mailPager.ready); n != 0 {
		t.Errorf("after the retry %d mail are still in hand, want none", n)
	}
}

// An outcome the judge may grow and takeMail does not name is a fault of the room, counted once by
// its event id, and never taken, held or lost without a count.
func TestAnOutcomeTakeMailDoesNotNameIsCountedAsAFault(t *testing.T) {
	s := &sess{t: &Team{mailRefused: newBounded[struct{}](memorySize)}}
	j := &judged{}
	id := "$" + strings.Repeat("u", 43)
	jr := roomJudged{
		lk: &memLookup{view: team.View{}},
		vs: []proto.Verdict{{Outcome: proto.Fact + 1, Event: proto.Event{ID: id}}, {Outcome: proto.Fact + 1, Event: proto.Event{ID: id}}},
	}
	if held := s.takeMail(j, jr, true); held != 0 {
		t.Errorf("an unnamed outcome held %d mail", held)
	}
	if j.mailFaulted != 1 || len(j.batch.Items) != 0 {
		t.Errorf("an unnamed outcome: %d faulted (want 1, once by its id), %d items taken (want 0)", j.mailFaulted, len(j.batch.Items))
	}
}

// The outcomes of the other rooms' judgements are named in takeMail, so the exhaustive check sees a
// new one; named or not, each is a fault of the room, counted once by its id and never taken.
func TestEveryOutcomeOfAnotherRoomIsCountedOnceAsAFaultOfTheRoom(t *testing.T) {
	for name, outcome := range map[string]proto.Outcome{
		"a fault": proto.Fault, "a record": proto.Record, "an index": proto.Index, "a fact": proto.Fact,
	} {
		s := &sess{t: &Team{mailRefused: newBounded[struct{}](memorySize)}}
		j := &judged{}
		id := "$" + strings.Repeat("v", 43)
		v := proto.Verdict{Outcome: outcome, Event: proto.Event{ID: id}}
		if held := s.takeMail(j, roomJudged{lk: &memLookup{view: team.View{}}, vs: []proto.Verdict{v, v}}, true); held != 0 {
			t.Errorf("%s held %d mail", name, held)
		}
		if j.mailFaulted != 1 || len(j.batch.Items) != 0 {
			t.Errorf("%s: %d faulted (want 1, once by its id), %d items taken (want 0)", name, j.mailFaulted, len(j.batch.Items))
		}
	}
}

// The floor fault of an event that cannot be read wraps both what says the floor cannot be found and
// the cause of the unreadable event, so the pass tells them apart and the status shows the cause.
func TestTheFloorFaultOfAnUnreadableEventWrapsItsCause(t *testing.T) {
	w := newCommsWorld(t)
	w.asRoomSeat()
	w.writeMirror()
	w.readerJoinsMailIn()
	w.undeclareThenDeclare(func() {})
	if _, err := w.admin().PutState(t.Context(), w.main, proto.RosterType, "", json.RawMessage(`{"not":"a roster"}`)); err != nil {
		t.Fatalf("the unreadable roster event was not written: %v", err)
	}
	w.writeRoster(w.roster)
	tm := w.newTeam()
	s := w.seatSession(tm)
	_, err := s.mailFloor(t.Context())
	if !errors.Is(err, errMailFloor) {
		t.Fatalf("the floor fault is %v, want it to wrap errMailFloor", err)
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 2 || joined.Unwrap()[1] == nil {
		t.Errorf("the floor fault %v does not wrap the cause of the unreadable event beside errMailFloor", err)
	}
}

// A mail is taken once in a pass, however many ways reach it: the same delivery offered twice (the
// sync's direct take and the catch-up's page, a page read again from the same cursor) is one item, and
// the cap's room is spent once. The property is held in takeMail, not by the control flow around it.
func TestTheSameMailOfferedTwiceInAPassIsTakenOnce(t *testing.T) {
	s := &sess{t: &Team{mailRefused: newBounded[struct{}](memorySize)}}
	id := "$" + strings.Repeat("m", 43)
	offer := roomJudged{
		lk: &memLookup{view: team.View{}},
		vs: []proto.Verdict{{Outcome: proto.Deliver, Event: proto.Event{ID: id, Sender: user(peer)}, MailBody: "once"}},
	}
	j := &judged{}
	s.takeMail(j, offer, true)
	s.takeMail(j, offer, true)
	if got := mailTaken(j.batch); got != 1 {
		t.Errorf("the same mail offered twice in a pass was taken %d times, want once", got)
	}
}

// A refused mail is counted once, however often the intake meets it again: the sync brings it, the
// catch-up reads over it later, and the figure the log and the counts hold is of mail, not of reads.
func TestARefusedMailIsCountedOnceWhereverItIsMetAgain(t *testing.T) {
	s := &sess{t: &Team{mailRefused: newBounded[struct{}](memorySize)}}
	id := "$" + strings.Repeat("d", 43)
	drop := roomJudged{
		lk: &memLookup{view: team.View{}},
		vs: []proto.Verdict{{Outcome: proto.Drop, Reason: proto.ReasonSchema, Event: proto.Event{ID: id}}},
	}
	j := &judged{}
	s.takeMail(j, drop, true)
	s.takeMail(j, drop, true)
	if j.mailDropped != 1 {
		t.Errorf("one refused mail met twice counted %d times in the log's count, want 1", j.mailDropped)
	}
	fault := roomJudged{
		lk: &memLookup{view: team.View{}},
		vs: []proto.Verdict{{Outcome: proto.Fault, Event: proto.Event{ID: "$" + strings.Repeat("f", 43)}}},
	}
	s.takeMail(j, fault, true)
	s.takeMail(j, fault, true)
	if j.mailFaulted != 1 {
		t.Errorf("one faulted mail met twice counted %d times, want 1", j.mailFaulted)
	}
}

// forgetLedger is the ledger let go of what it held: the store's window of acknowledged items is
// bounded, and the mail mark must outlast it.
func (e *fakeEngine) forgetLedger() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store.Ledger = []state.Ledger{}
}

// A mail delivered and acknowledged does not come back after a restart, however long ago: the store
// keeps the newest mail taken as a mark that outlasts the ledger's window, and a fresh pager starts
// after it, so the five mails the ledger has forgotten are not delivered again and the mail posted
// since is, once.
func TestAnAcknowledgedMailDoesNotComeBackAfterARestart(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	var before []string
	for i := range 5 {
		before = append(before, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("before %d", i))))
	}
	if got := w.mailIDs(5); !slices.Equal(got, before) {
		t.Fatalf("the first five were not taken in order: %v", got)
	}
	w.eng.drainMail()
	w.eng.forgetLedger()
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	after := w.sayIn(w.ids.MailIn, peer, human("after the restart"))
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); !slices.Equal(got, []string{after}) {
		t.Fatalf("the restarted seat took %v, want only the mail posted since, %v", got, after)
	}
	w.expectNoMailAsTimePasses()
}

// A mail taken and not yet acknowledged is a pending row in the store, and the mark was raised with it
// in the same write: a restart finds the row, takes nothing again, and the mail waits for its delivery.
func TestAMailTakenAndNotAcknowledgedIsNotTakenAgainAfterARestart(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	var before []string
	for i := range 3 {
		before = append(before, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("unacknowledged %d", i))))
	}
	if got := w.mailIDs(3); !slices.Equal(got, before) {
		t.Fatalf("the mail were not taken in order: %v", got)
	}
	w.eng.forgetLedger() // the ledger holds nothing of them: only their pending rows and the mark are left
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	w.expectNoMailAsTimePasses()
	if n := w.eng.mailRows(); n != 3 {
		t.Fatalf("the store holds %d pending mail after the restart, want the 3 taken before it", n)
	}
}

// mailInWalks is how many of the member's /messages reads of mail-in, from request number from on, start
// at the room's beginning (carry no from token): the walk a restart makes when it has no place to jump to.
func (w *world) mailInWalks(from int) int {
	n := 0
	for _, r := range w.srv.Requests()[from:] {
		if r.Method == http.MethodGet && strings.Contains(r.Path, strings.TrimPrefix(w.ids.MailIn, "!")+"/messages") && r.Query.Get("from") == "" {
			n++
		}
	}
	return n
}

// A restart with a mark does not read mail-in from the room's beginning: it looks the mark's event up
// and reads on from it, so a room with a long history costs one lookup and not the history (Plan 00024
// Task 1.6, the context lookup). The mail posted since is still found, once.
func TestARestartJumpsToTheMarkAndDoesNotWalkTheRoom(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	var before []string
	for i := range 3 {
		before = append(before, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("before %d", i))))
	}
	if got := w.mailIDs(3); !slices.Equal(got, before) {
		t.Fatalf("the first three were not taken in order: %v", got)
	}
	w.eng.drainMail()
	w.eng.forgetLedger()
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	after := w.sayIn(w.ids.MailIn, peer, human("after the restart"))
	mark := len(w.srv.Requests())
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); !slices.Equal(got, []string{after}) {
		t.Fatalf("the restarted seat took %v, want only the mail posted since, %v", got, after)
	}
	if n := w.mailInWalks(mark); n != 0 {
		t.Fatalf("the restart read mail-in from the room's beginning %d times, want it to read on from the mark", n)
	}
}

// A mark whose event the room does not hold (it was never there, or the room was rebuilt) cannot be jumped
// to: the restart walks the room as before and the mark's time says where it was, so the mail sent after
// it is taken and what was sent before it is not.
func TestARestartWithAMarkTheRoomDoesNotHoldWalksByTime(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	first := w.sayIn(w.ids.MailIn, peer, human("older"))
	w.clk.StepWall(1000) // a mail of the same millisecond as a gone mark is read as behind it (behindMark)
	second := w.sayIn(w.ids.MailIn, peer, human("newer"))
	if got := w.mailIDs(2); !slices.Equal(got, []string{first, second}) {
		t.Fatalf("the first run took %v, want both mail in order", got)
	}
	w.eng.drainMail()
	w.eng.forgetLedger()
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	w.eng.setMailMark(&state.MailMark{ID: "$" + strings.Repeat("g", 43), MS: w.mailTs(first)})
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); !slices.Equal(got, []string{second}) {
		t.Fatalf("the restarted seat took %v, want only the mail after the gone mark's time, %v", got, second)
	}
}

// mailTs is the origin time fakehs gave a mail-in event, read as the account that posted it.
func (w *world) mailTs(id string) int64 {
	w.t.Helper()
	raw, err := w.client(peer).GetEvent(w.t.Context(), w.ids.MailIn, id)
	check(w.t, err)
	v, err := proto.Parse(raw)
	check(w.t, err)
	return originTs(v)
}

// setMailMark sets the store's mail mark, as a store from an earlier run holds it.
func (e *fakeEngine) setMailMark(m *state.MailMark) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.store.MailMark = m
}

// The cap holds older mail, a fresh mail arrives while it is held, and the seat restarts with the same
// store: the mark is the newest mail taken in order, so the held mail and the fresh one are both found,
// once each, in the room's order. A mark raised by the fresh mail would skip the older held mail for good.
func TestAMailTakenWhileOlderMailIsHeldDoesNotHideTheHeldMailAfterARestart(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	const extra = 3
	var ids []string
	for i := range state.MaxMailPending + extra {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("m %d", i))))
	}
	if got := w.mailIDs(state.MaxMailPending); !slices.Equal(got, ids[:state.MaxMailPending]) {
		t.Fatalf("the cap's worth was not taken in order: %v", got)
	}
	// One acknowledgement frees one slot while three older mail are held, and a fresh mail arrives:
	// the slot is the oldest held mail's, never the fresh one's.
	w.eng.drainOneMail()
	fresh := w.sayIn(w.ids.MailIn, peer, human("fresh while the older are held"))
	if got := w.mailIDsAsTimePasses(1); !slices.Equal(got, ids[state.MaxMailPending:state.MaxMailPending+1]) {
		t.Fatalf("the freed slot went to %v, want the oldest held mail %v", got, ids[state.MaxMailPending])
	}
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	w.eng.drainMail()
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	want := append(slices.Clone(ids[state.MaxMailPending+1:]), fresh)
	if got := w.mailIDsAsTimePasses(len(want)); !slices.Equal(got, want) {
		t.Fatalf("the restarted seat took %v, want the rest of the held mail and then the fresh one, %v", got, want)
	}
	w.expectNoMailAsTimePasses()
}

// mailRows is how many mail rows the store holds pending.
func (e *fakeEngine) mailRows() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, p := range e.store.Pending {
		if p.Item == records.KindMail {
			n++
		}
	}
	return n
}

// drainOneMail moves the oldest pending mail row to the ledger, as the seat's delivery of one does.
func (e *fakeEngine) drainOneMail() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, p := range e.store.Pending {
		if p.Item == records.KindMail {
			e.store.Ledger = append(e.store.Ledger, state.Ledger{ID: p.ID, Room: p.Room, Item: p.Item, From: p.From, AtMS: p.SentMS})
			e.store.Pending = slices.Delete(e.store.Pending, i, i+1)
			return
		}
	}
}

// More mail acknowledged than the ledger's window holds is the same: the mark is the newest taken,
// whatever the ledger kept, so the oldest of a long history is not read as new.
func TestMoreAcknowledgedMailThanTheLedgerHoldsStaysGone(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	const posted = 3 * state.MaxMailPending
	var ids []string
	for i := range posted {
		ids = append(ids, w.sayIn(w.ids.MailIn, peer, human(fmt.Sprintf("old %d", i))))
		if (i+1)%state.MaxMailPending == 0 {
			if got := w.mailIDs(state.MaxMailPending); !slices.Equal(got, ids[i+1-state.MaxMailPending:]) {
				t.Fatalf("the mails up to %d were not taken in order: %v", i+1, got)
			}
			w.eng.drainMail()
			w.eng.forgetLedger()
		}
	}
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	w.expectNoMailAsTimePasses()
}

// A read that starts from a token the server gave for the mark's event may or may not hold that event,
// the specification not saying whether such a token excludes it: the mark's own event is behind the
// mark either way, so it is never taken again, and the event after it is.
func TestTheMarksOwnEventIsNeverTakenAgainWhateverTheTokenHolds(t *testing.T) {
	mark := &state.MailMark{ID: "$b", MS: 200}
	p := &mailPager{mark: mark, markKnown: true, markPassed: true}
	for _, tc := range []struct {
		id     string
		behind bool
	}{{"$b", true}, {"$c", false}} {
		if got := p.behindMark(rawMailEvent(tc.id, 300), tc.id); got != tc.behind {
			t.Errorf("after a jump, %s behind the mark = %v, want %v", tc.id, got, tc.behind)
		}
	}
}

// A server's context answer the client cannot use (no end token) means the seat cannot jump: it says so
// once and reads the room from its beginning, passing the mark by time, as for an event the room does not
// hold. It must not stop reading mail-in.
func TestARestartWhoseContextAnswerHasNoEndWalksTheRoom(t *testing.T) {
	w := newCommsWorld(t)
	w.seatReading()
	first := w.sayIn(w.ids.MailIn, peer, human("older"))
	w.clk.StepWall(1000)
	second := w.sayIn(w.ids.MailIn, peer, human("newer"))
	if got := w.mailIDs(2); !slices.Equal(got, []string{first, second}) {
		t.Fatalf("the first run took %v", got)
	}
	w.seatRun.stop()
	err := <-w.seatRun.done
	w.seatRun.done <- err // the run's own cleanup reads it again
	if err != nil {
		t.Fatalf("the first run ended with %v", err)
	}
	w.eng.drainMail()
	w.eng.forgetLedger()
	third := w.sayIn(w.ids.MailIn, peer, human("after"))
	w.srv.Inject(fakehs.Fault{Method: http.MethodGet, Path: "/context/", Status: http.StatusOK, Body: []byte(`{"start":"s","event":{"event_id":"x"}}`), Times: 100})
	mark := len(w.srv.Requests())
	tm := w.newTeam()
	w.releaseRun(w.startTeam(tm))
	waitMailInJoined(t, tm)
	if got := w.mailIDsAsTimePasses(1); !slices.Equal(got, []string{third}) {
		t.Fatalf("the restarted seat took %v, want only the mail posted since, %v", got, third)
	}
	if n := w.mailInWalks(mark); n == 0 {
		t.Fatalf("the seat did not walk the room when it could not jump")
	}
	if n := w.log.count("cannot jump"); n != 1 {
		t.Errorf("the log says the seat cannot jump %d times, want once", n)
	}
}

// rawMailEvent is a mail-in event of the reader, as the homeserver gives it.
func rawMailEvent(id string, ts int64) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"event_id":%q,"type":"m.room.message","sender":"@r:s","origin_server_ts":%d,"content":{"msgtype":"m.text","body":"x"}}`, id, ts))
}

// The mark's place is by the room's order: every event up to the one it names is behind it, and the
// next is not. A mark whose event is gone is not seen at all: the time says where it was, so the first
// event sent after that time ends the skipping, and a mark that points at nothing holds no mail back.
func TestTheMailMarkIsPassedByPositionAndByTimeWhenItsEventIsGone(t *testing.T) {
	const a, b, c, d = "$a", "$b", "$c", "$d"
	mark := &state.MailMark{ID: b, MS: 200}
	cases := map[string]struct {
		events []json.RawMessage
		behind []bool
	}{
		"the mark's event is seen": {
			[]json.RawMessage{rawMailEvent(a, 100), rawMailEvent(b, 200), rawMailEvent(c, 200), rawMailEvent(d, 300)},
			[]bool{true, true, false, false},
		},
		"the mark's event is gone": {
			[]json.RawMessage{rawMailEvent(a, 100), rawMailEvent(c, 200), rawMailEvent(d, 300)},
			[]bool{true, true, false},
		},
		"no mark takes everything": {
			[]json.RawMessage{rawMailEvent(a, 100), rawMailEvent(b, 200)},
			[]bool{false, false},
		},
	}
	for name, tc := range cases {
		p := &mailPager{mark: mark}
		if name == "no mark takes everything" {
			p.mark = nil
		}
		for i, raw := range tc.events {
			if got := p.behindMark(raw, eventID(raw)); got != tc.behind[i] {
				t.Errorf("%s: event %d behind the mark = %v, want %v", name, i, got, tc.behind[i])
			}
		}
	}
}
