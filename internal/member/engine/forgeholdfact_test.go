package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const heldRef = "issue:acme/widgets#7"

// heldVerdict is a forge verdict that did not pass: unresolved, for a cause, on heldRef.
func heldVerdict(id paths.TeamID) proto.Verdict {
	v := forgeDrop(id, proto.ReasonUnresolved)
	v.Cause = proto.CauseNotFound
	v.Forge = &proto.ForgeCheck{Ref: proto.Ref{Text: heldRef}}
	return v
}

// heldPending is the ping n 1 held at its first check: its deadline is startWall plus the retry
// limit, its next check the retry interval on.
func heldPending(id paths.TeamID) state.Pending {
	p := haltItem(id, 1, 100).Pending
	p.ForgeUntil, p.NotBefore, p.ForgeCause = startWall+proto.ForgeRetryLimitMs, startWall+proto.ForgeRetryEveryMs, proto.CauseNotFound
	return p
}

// heldUntil is the time a held fetch's line gives for its deadline.
func heldUntil() string {
	return time.UnixMilli(startWall + proto.ForgeRetryLimitMs).UTC().Format(time.RFC3339)
}

// forgeHeldRecords are the forge-held records of out.
func forgeHeldRecords(out *recorder) []records.ForgeHeld {
	var held []records.ForgeHeld
	for _, r := range out.recs {
		if f, ok := r.(records.ForgeHeld); ok {
			held = append(held, f)
		}
	}
	return held
}

// Issue 128, ask 2: the addressee sees a held fetch. A recv that hands something else carries a
// forge-held record for it, once; a recv with nothing else to hand carries none (it would repeat
// on every wait loop), and the next recv does not tell it again.
func TestARecvTellsAHeldFetchOnceBesideAnotherItem(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	p := haltItem(ops, 1, 100).Pending
	p.ForgeUntil = startWall + proto.ForgeRetryLimitMs
	s.Pending = []state.Pending{p}
	f := w.add(ops, encodeStore(t, s))
	f.setVerdict(evID(1), heldVerdict(ops))
	<-f.running
	f.notices.set(roster(ops))

	if d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); d.Ack != "" || len(out.recs) != 0 {
		t.Fatalf("a held fetch alone: recv = %+v %s", d, out.kinds())
	}

	later := peerItem(ops, 3, 300, "hello")
	f.setVerdict(evID(3), later.Verdict)
	w.persist(ops, later)
	d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
	if d.Ack == "" || out.kinds() != "peer,forge-held,more" {
		t.Fatalf("beside another item: recv = %+v %s", d, out.kinds())
	}
	want := records.ForgeHeld{
		Team: ops, ID: evID(1), From: "repo.2", Ref: heldRef,
		Cause: proto.CauseNotFound, CauseText: "not found or no access", UntilMS: startWall + proto.ForgeRetryLimitMs,
	}
	if got := forgeHeldRecords(out); len(got) != 1 || got[0] != want {
		t.Fatalf("forge-held records %+v, want %+v", got, want)
	}
	check(t, w.e.Ack(t.Context(), d.Ack))

	again := peerItem(ops, 4, 400, "again")
	f.setVerdict(evID(4), again.Verdict)
	w.persist(ops, again)
	if d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); d.Ack == "" || out.kinds() != "peer,more" {
		t.Fatalf("the next recv: %+v %s", d, out.kinds())
	}
}

// A held fetch the inbox lists carries its detail, every time: inbox consumes nothing, so it
// repeats what it shows.
func TestInboxListsAHeldFetchWithItsDetail(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Pending = []state.Pending{heldPending(ops)}
	f := w.add(ops, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(ops))
	for range 2 {
		_, out := w.serve(t.Context(), wire.OpInbox, wire.TeamsArgs{})
		if out.kinds() != "pending,forge-held" {
			t.Fatalf("inbox = %s", out.kinds())
		}
		got := forgeHeldRecords(out)
		if len(got) != 1 || got[0].Ref != "-" || got[0].CauseText != "not found or no access" || got[0].UntilMS != startWall+proto.ForgeRetryLimitMs {
			t.Fatalf("forge-held records %+v", got)
		}
	}
}

// Issue 128, ask 2: a held fetch is a trailing fact of the addressee's delivery, with its sender,
// reference, cause and deadline; it makes a delivery of its own, is told once, and the item is
// delivered once when the hold passes.
func TestADeliveryTellsAHeldFetchOnceAndTheItemWhenItPasses(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	f := dw.held(a)
	f.notices.set(roster(a))
	it := haltItem(a, 1, 100)
	it.Pending = heldPending(a)
	it.Verdict.Forge = &proto.ForgeCheck{Ref: proto.Ref{Text: heldRef}}
	f.setVerdict(evID(1), heldVerdict(a))
	dw.persist(a, it)
	dw.facts(false)

	ev := dw.next()
	want := "\nforge held: '" + evID(1) + "' from repo.2+site.podman (ref " + heldRef + "): not found or no access; checked again until " +
		heldUntil() + ", then bounced to its sender"
	if !strings.Contains(ev.text, "0 messages on alpha") || !strings.Contains(ev.text, want) {
		t.Fatalf("the delivery: %q\nwant the line %q", ev.text, want)
	}
	if s := dw.store(a); len(s.Awaiting) != 0 || len(s.Pending) != 1 {
		t.Fatalf("a held fetch alone awaits proof or leaves pending: %+v", s)
	}

	// Its next check holds it again: nothing new to tell, so no delivery.
	dw.advance(proto.ForgeRetryEveryMs * time.Millisecond)
	dw.settle()
	if n := dw.dial.dialCount(); n != 1 {
		t.Fatalf("%d deliveries, want the held fetch told once", n)
	}

	// The check passes: the ping is delivered, with no held line.
	f.setVerdict(evID(1), it.Verdict)
	dw.advance(proto.ForgeRetryEveryMs * time.Millisecond)
	ev = dw.next()
	if !strings.Contains(ev.text, "<<teamchat ") || !strings.Contains(ev.text, evID(1)) || strings.Contains(ev.text, "forge held:") {
		t.Fatalf("the delivery once the hold passes: %q", ev.text)
	}
}

// A held fetch restored from the store has lost its reference with the verdict: its line says so.
func TestARestoredHeldFetchIsToldWithNoReference(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	s := dw.newStore(a)
	s.Pending = []state.Pending{heldPending(a)}
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(a))
	f.setVerdict(evID(1), heldVerdict(a))
	dw.facts(false)
	ev := dw.next()
	if want := "\nforge held: '" + evID(1) + "' from repo.2+site.podman (ref -): not found or no access;"; !strings.Contains(ev.text, want) {
		t.Fatalf("the delivery: %q\nwant the line %q", ev.text, want)
	}
}

// heldWorld is a delivery world with team alpha holding each of items, on heldRef, its roster
// verified and the session facts given.
func heldWorld(t *testing.T, dw *dworld, items ...state.Pending) *fakeTeam {
	t.Helper()
	a := tid(t, "alpha")
	s := dw.newStore(a)
	s.Pending = items
	f := dw.add(a, encodeStore(t, s))
	<-f.running
	f.notices.set(roster(a))
	for _, p := range items {
		v := heldVerdict(a)
		v.Event.ID = p.ID
		f.setVerdict(p.ID, v)
	}
	dw.facts(false)
	return f
}

// heldFrom is heldPending as item n from sender.
func heldFrom(id paths.TeamID, n int, sender string) state.Pending {
	p := heldPending(id)
	p.ID, p.From = evID(n), sender
	return p
}

// A sender the roster cannot name must not cost the delivery its other facts: the hold is shown
// with a placeholder sender, beside the hold that names its sender, and both are told.
func TestAHeldFetchFromAnUnnamedSenderDropsNoOtherFact(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	// A reserved localpart passes the store's grammar for a sender but never renders as one.
	heldWorld(t, dw, heldFrom(a, 1, "@conduit:"+paths.ServerName(a)), heldFrom(a, 2, agent(a, 2)))
	ev := dw.next()
	for _, want := range []string{
		"\nforge held: '" + evID(1) + "' from " + unnamedSender + " (ref -)",
		"\nforge held: '" + evID(2) + "' from repo.2+site.podman (ref -)",
	} {
		if !strings.Contains(ev.text, want) {
			t.Fatalf("the delivery: %q\nwant the line %q", ev.text, want)
		}
	}
	dw.advance(proto.ForgeRetryEveryMs * time.Millisecond)
	dw.settle()
	if n := dw.dial.dialCount(); n != 1 {
		t.Fatalf("%d deliveries, want both holds told once", n)
	}
}

// Past the eighth hold, the delivery says "N more; see teamchat inbox": the holds are then told,
// and the inbox, which lists every held fetch, is where the rest is read.
func TestHeldFetchesPastTheEighthAreToldByACountLineAndListedByInbox(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	var items []state.Pending
	for n := 1; n <= proto.MaxTrailingLines+2; n++ {
		items = append(items, heldFrom(a, n, agent(a, 2)))
	}
	heldWorld(t, dw, items...)
	ev := dw.next()
	if got := strings.Count(ev.text, "\nforge held: '"); got != proto.MaxTrailingLines ||
		!strings.Contains(ev.text, "\nforge held: 2 more; see teamchat inbox --team alpha") {
		t.Fatalf("the delivery shows %d hold lines: %q", got, ev.text)
	}
	dw.until(func() bool { return len(dw.e.teams[a].delivery.forgeTold) == len(items) })
	_, out := dw.serve(t.Context(), wire.OpInbox, wire.TeamsArgs{})
	if got := forgeHeldRecords(out); len(got) != len(items) {
		t.Fatalf("inbox lists %d held fetches, want %d", len(got), len(items))
	}
}

// A hold past its own deadline is not a held fetch: the line would say it is checked again
// until a time already gone.
func TestAHeldFetchPastItsDeadlineIsNotHeld(t *testing.T) {
	a := tid(t, "alpha")
	h := &held{}
	p := heldPending(a)
	if _, ok := h.heldFetch(p, startWall); !ok {
		t.Fatal("a hold before its deadline is not held")
	}
	p.NotBefore = p.ForgeUntil + 1
	if _, ok := h.heldFetch(p, p.ForgeUntil); ok {
		t.Fatal("a hold at its deadline is told as checked again")
	}
	if _, ok := h.heldFetch(p, p.ForgeUntil+2); ok {
		t.Fatal("a hold past its deadline is told as checked again")
	}
}

// The told-once state is memory: a restart tells a held fetch again, and its reference is lost.
func TestARestartTellsAHeldFetchAgainWithNoReference(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	f := dw.held(a)
	f.notices.set(roster(a))
	it := haltItem(a, 1, 100)
	it.Pending = heldPending(a)
	it.Verdict.Forge = &proto.ForgeCheck{Ref: proto.Ref{Text: heldRef}}
	f.setVerdict(evID(1), heldVerdict(a))
	dw.persist(a, it)
	dw.facts(false)
	if ev := dw.next(); !strings.Contains(ev.text, "(ref "+heldRef+")") {
		t.Fatalf("the first delivery: %q", ev.text)
	}

	again := dw.another(state.DeliverySocket)
	f2 := again.add(a, encodeStore(t, dw.store(a)))
	<-f2.running
	f2.notices.set(roster(a))
	f2.setVerdict(evID(1), heldVerdict(a))
	again.facts(false)
	if ev := again.next(); !strings.Contains(ev.text, "\nforge held: '"+evID(1)+"' from repo.2+site.podman (ref -)") {
		t.Fatalf("the delivery after a restart: %q", ev.text)
	}
}

// A hold told once stays told when its cause changes at a re-check: the key is the item.
func TestAChangedCauseIsNotToldAgain(t *testing.T) {
	dw := newDeliveryWorld(t, state.DeliverySocket)
	a := tid(t, "alpha")
	f := heldWorld(t, dw, heldPending(a))
	dw.next()
	v := heldVerdict(a)
	v.Cause = proto.CauseForgeDown
	f.setVerdict(evID(1), v)
	dw.advance(proto.ForgeRetryEveryMs * time.Millisecond)
	dw.settle()
	if got := dw.store(a).Pending[0].ForgeCause; got != proto.CauseForgeDown {
		t.Fatalf("the re-check did not change the cause: %q", got)
	}
	if n := dw.dial.dialCount(); n != 1 {
		t.Fatalf("%d deliveries, want the hold told once", n)
	}
}

// A recv whose records did not arrive (returned, not acked) has not told the hold: the next
// recv that hands something carries it again.
func TestAReturnedRecvDoesNotMarkAHeldFetchTold(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	s := w.newStore(ops)
	s.Pending = []state.Pending{heldPending(ops)}
	f := w.add(ops, encodeStore(t, s))
	f.setVerdict(evID(1), heldVerdict(ops))
	<-f.running
	f.notices.set(roster(ops))
	for n := 3; n <= 4; n++ {
		it := peerItem(ops, n, int64(n)*100, "hello")
		f.setVerdict(evID(n), it.Verdict)
		w.persist(ops, it)
		d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
		if got := forgeHeldRecords(out); len(got) != 1 {
			t.Fatalf("recv %d: forge-held records %+v, want one (kinds %s)", n, got, out.kinds())
		}
		check(t, w.e.Return(t.Context(), d.Ack))
	}
}

// What the store no longer holds as a held item leaves the told and reference memory, whether
// the item went or merely passed its hold.
func TestForgeHoldsForgetsWhatLeftTheStore(t *testing.T) {
	a := tid(t, "alpha")
	h := &held{store: &state.Store{}}
	h.store.Pending = []state.Pending{heldPending(a), haltItem(a, 2, 200).Pending}
	h.delivery.forgeRefs = map[string]string{evID(1): heldRef, evID(2): heldRef, evID(9): heldRef}
	h.delivery.forgeTold = map[string]bool{evID(1): true, evID(2): true, evID(9): true}
	if got := h.forgeHolds(startWall, false); len(got) != 1 || got[0].Ref != heldRef {
		t.Fatalf("holds %+v, want the one held fetch", got)
	}
	if len(h.delivery.forgeRefs) != 1 || len(h.delivery.forgeTold) != 1 || !h.delivery.forgeTold[evID(1)] {
		t.Fatalf("memory kept %v %v, want only item 1", h.delivery.forgeRefs, h.delivery.forgeTold)
	}
	if got := h.forgeHolds(startWall, true); len(got) != 0 {
		t.Fatalf("a told hold is untold: %+v", got)
	}
}
