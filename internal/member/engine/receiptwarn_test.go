package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// warnMS is the default receipt_warn_s limit, in milliseconds.
var warnMS = proto.DefaultLimits().ReceiptWarnS * 1000

// warnArmed is whether the engine's one receipt warning timer is armed, read on the state
// goroutine.
func (w *world) warnArmed() bool {
	w.t.Helper()
	var armed bool
	w.local(func() { armed = w.e.warn != nil })
	return armed
}

// noReceipts are the warnings team id holds for its next delivery.
func (w *world) noReceipts(id paths.TeamID) []proto.NoReceipt {
	w.t.Helper()
	var out []proto.NoReceipt
	w.local(func() { out = slices.Clone(w.e.teams[id].delivery.noReceipt) })
	return out
}

// heardOf is a receipt of item id from member n of team tm, delivered at at.
func heardOf(tm paths.TeamID, id string, n int, at int64) state.Heard {
	return state.Heard{Of: id, From: agent(tm, n), State: proto.ReceiptDelivered, AtMS: at}
}

// A row is owed a warning from the limit until openReadMS after it: before that it is not due,
// after that it is history, and a warned row is never owed another.
func TestWarnableIsTheWindowAfterTheLimit(t *testing.T) {
	const at, after = 1_000_000, 600_000
	cases := []struct {
		name   string
		now    int64
		warned int64
		want   bool
	}{
		{"before the limit", at + after - 1, 0, false},
		{"at the limit", at + after, 0, true},
		{"at the end of the window", at + after + openReadMS, 0, true},
		{"past the window", at + after + openReadMS + 1, 0, false},
		{"already warned", at + after, at + after, false},
	}
	for _, c := range cases {
		r := state.Sent{AtMS: at, WarnedMS: c.warned}
		if got := warnable(r, after, c.now); got != c.want {
			t.Errorf("%s: warnable is %v, want %v", c.name, got, c.want)
		}
	}
}

// sentOf is the sent rows of item id in team id's store file; the store is held in a variable
// because SentOf has a pointer receiver.
func (w *world) sentOf(id paths.TeamID, item string) []state.Sent {
	w.t.Helper()
	s := w.store(id)
	return s.SentOf(item)
}

// A send with no receipt at the limit is warned once, at the limit and not before it, the row
// stamped in the store and the warning held for the next delivery.
func TestWarnOnceAtN(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	w.advanceTo(at + warnMS - 1)
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Fatalf("warned before the limit: %+v", got)
	}
	w.advanceTo(at + warnMS)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	want := []proto.NoReceipt{{ID: id, To: "repo.2+site.podman", Minutes: 10}}
	if got := w.noReceipts(ops); !slices.Equal(got, want) {
		t.Fatalf("warnings %+v, want %+v", got, want)
	}
	if row := w.sentOf(ops, id)[0]; row.WarnedMS < at+warnMS {
		t.Errorf("the row is %+v, want it stamped warned at the limit", row)
	}
	w.advanceTo(at + 3*warnMS)
	if got := w.noReceipts(ops); len(got) != 1 {
		t.Errorf("warned again: %+v", got)
	}
	if w.warnArmed() {
		t.Error("the timer is armed with every open row warned")
	}
}

// A receipt in the meta room that the sender has not read yet is read before the warning is made,
// and it suppresses the warning.
func TestWarnReadsTheRoomFirst(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	f.mu.Lock()
	f.receipts = []state.Heard{heardOf(ops, id, 2, at+5)}
	f.mu.Unlock()
	w.advanceTo(at + warnMS)
	w.until(func() bool { return w.e.teams[ops].store.SentOf(id)[0].State == proto.ReceiptDelivered })
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Fatalf("warned of a send whose receipt was in the room: %+v", got)
	}
	if row := w.sentOf(ops, id)[0]; row.WarnedMS != 0 {
		t.Errorf("the row is %+v, want it not warned", row)
	}
	if w.warnArmed() {
		t.Error("the timer is armed with no open row")
	}
}

// A receipt heard before the limit closes the row: no warning, and the timer is disarmed.
func TestWarnNotAfterAReceipt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{heardOf(ops, id, 2, at+5)}))
	if w.warnArmed() {
		t.Fatal("the timer is armed with no open row")
	}
	w.advanceTo(at + 2*warnMS)
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Errorf("warned of a send with a receipt: %+v", got)
	}
}

// The one timer is armed for the oldest open unwarned row: after a send, kept when a newer send
// is added, moved on when the oldest is closed, and disarmed once none is open.
func TestWarnTimerRearms(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	if w.warnArmed() {
		t.Fatal("the timer is armed with no send")
	}
	first := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, first)[0].AtMS
	if !w.warnArmed() || !w.dueAt(at+warnMS) {
		t.Fatal("a send did not arm the timer for its limit")
	}
	w.advanceTo(at + 60_000)
	second := posted(t, w.say(&ops, "again", "repo.3"))
	at2 := w.sentOf(ops, second)[0].AtMS
	if at2 == at || !w.dueAt(at+warnMS) || w.dueAt(at2+warnMS) {
		t.Fatalf("a newer send moved the timer off the oldest open row (sent at %d and %d)", at, at2)
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{heardOf(ops, first, 2, at2+5)}))
	if !w.dueAt(at2+warnMS) || w.dueAt(at+warnMS) {
		t.Fatal("closing the oldest row did not move the timer to the next")
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{heardOf(ops, second, 3, at2+6)}))
	if w.warnArmed() {
		t.Fatal("the timer is armed with every row closed")
	}
}

// One warning per send and addressee: of two addressees, the one that answered is not warned.
func TestWarnPerAddressee(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2", "repo.3"))
	at := w.sentOf(ops, id)[0].AtMS
	f.mu.Lock()
	f.receipts = []state.Heard{heardOf(ops, id, 3, at+5)}
	f.mu.Unlock()
	w.advanceTo(at + warnMS)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	if got := w.noReceipts(ops); got[0].ID != id || got[0].To != "repo.2+site.podman" {
		t.Fatalf("warnings %+v, want the one for repo.2", got)
	}
	for _, r := range w.sentOf(ops, id) {
		if silent := r.To == agent(ops, 2); silent != (r.WarnedMS != 0) {
			t.Errorf("row %+v: want only the silent addressee stamped", r)
		}
	}
}

// The stamp is persisted: after a restart the warned row arms nothing and is not warned again.
func TestWarnNotAgainAfterRestart(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	w.advanceTo(at + warnMS)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	w.restart()
	w.readd(ops)
	if w.warnArmed() {
		t.Fatal("a restart armed the timer for a warned row")
	}
	w.advanceTo(at + 3*warnMS)
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Errorf("warned again after the restart: %+v", got)
	}
	if row := w.sentOf(ops, id)[0]; row.WarnedMS == 0 {
		t.Errorf("the row is %+v, want its stamp kept", row)
	}
}

// A warning is never made unread: a room that cannot be read leaves the row unwarned, logged, and
// is tried again a minute later.
func TestWarnNeedsTheRoom(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	f.mu.Lock()
	f.readErr = errors.New("the homeserver did not answer")
	f.mu.Unlock()
	w.advanceTo(at + warnMS)
	w.until(func() bool { return strings.Contains(w.log.String(), "receipt warning") })
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Fatalf("warned without reading the room: %+v", got)
	}
	retry := at + warnMS + timeoutRetry.Milliseconds()
	if !w.warnArmed() || !w.dueAt(retry) {
		t.Fatal("the timer is not armed for the retry")
	}
	f.mu.Lock()
	f.readErr = nil
	f.mu.Unlock()
	w.advanceTo(retry)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
}

// The limit is the team's receipt_warn_s, from its roster.
func TestWarnLimitIsTheRosters(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.sending(ops)
	w.local(func() {
		r := sendRoster(ops)
		r.Limits.ReceiptWarnS = 120
		w.e.teams[ops].roster = &r
	})
	id := posted(t, w.say(&ops, "hello", "repo.2"))
	at := w.sentOf(ops, id)[0].AtMS
	if !w.dueAt(at + 120_000) {
		t.Fatal("the timer is not armed for the roster's limit")
	}
	w.advanceTo(at + 120_000)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	if got := w.noReceipts(ops); got[0].Minutes != 2 {
		t.Errorf("warnings %+v, want 2 minutes", got)
	}
}

// The held warnings are trailing facts: they make a delivery of their own, are taken with it, and
// only the ones it carried are taken out when it is written.
func TestWarnFactsAreTaken(t *testing.T) {
	var d deliveryState
	if _, has := d.factsAt("", false); has {
		t.Fatal("facts due with none held")
	}
	first := proto.NoReceipt{ID: evID(1), To: "repo.2+site.podman", Minutes: 10}
	second := proto.NoReceipt{ID: evID(2), To: "repo.3+site.podman", Minutes: 11}
	d.noReceipt = []proto.NoReceipt{first}
	if at, has := d.factsAt("", false); !has || at != 0 {
		t.Fatalf("factsAt = %v, %t; want due now", at, has)
	}
	taken := d.take("", namer{}, nil, nil)
	if !slices.Equal(taken.facts.NoReceipt, []proto.NoReceipt{first}) {
		t.Fatalf("take = %+v", taken.facts.NoReceipt)
	}
	d.noReceipt = append(d.noReceipt, second)
	d.sent(taken, true, time.Second)
	if !slices.Equal(d.noReceipt, []proto.NoReceipt{second}) {
		t.Fatalf("after the write the held warnings are %+v, want the one that came meanwhile", d.noReceipt)
	}
	d.drop("")
	if len(d.noReceipt) != 0 {
		t.Errorf("drop left %+v", d.noReceipt)
	}
}

// The warning reaches the coordinator's session: a delivery of the fact alone goes, naming the
// send, its addressee and the minutes.
func TestWarnReachesTheDelivery(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	s := dw.newStore(a)
	s.AddSent(evID(5), []string{agent(a, 2)}, startWall)
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(a))
	dw.facts(false)
	dw.advanceTo(startWall + warnMS)
	ev := dw.next()
	want := "\nno receipt: your send '" + evID(5) + "' to repo.2+site.podman has had no receipt for 10 minutes; read it with teamchat status '" + evID(5) + "'"
	if !strings.Contains(ev.text, want) {
		t.Fatalf("the delivery %q lacks %q", ev.text, want)
	}
}
