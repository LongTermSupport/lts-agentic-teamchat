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
