package engine

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 128: a ping held for a transient forge failure owes its sender a held receipt that names
// the cause, and keeps the cause with the item.
func TestAHeldFetchOwesItsSenderTheCause(t *testing.T) {
	for _, cause := range []string{proto.CauseNotFound, proto.CauseForgeDown} {
		t.Run(cause, func(t *testing.T) {
			ops := tid(t, "ops")
			v := forgeDrop(ops, proto.ReasonUnresolved)
			v.Cause = cause
			w, team := unprovenWorld(t, startWall+1000, v)
			w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
			s := w.store(team)
			wantOwed := []state.Owed{{Of: evID(1), To: agent(team, 2), State: proto.ReceiptHeld, Reason: proto.ReasonUnresolved, Cause: cause, AtMS: startWall}}
			if len(s.Pending) != 1 || s.Pending[0].ForgeCause != cause || !slices.Equal(s.Owed, wantOwed) {
				t.Fatalf("pending %+v, owed %+v", s.Pending, s.Owed)
			}
			if !strings.Contains(w.log.String(), ", cause "+cause) || !strings.Contains(w.log.String(), "its forge check gave unresolved; it is checked again until") {
				t.Fatalf("link.log = %q", w.log.String())
			}
		})
	}
}

// A rate limit is its own reason: it owes held(forge-rate) with no cause, and clears a cause the
// item held before.
func TestARateHoldNamesNoCause(t *testing.T) {
	ops := tid(t, "ops")
	w, team := unprovenWorld(t, startWall+1000, forgeDrop(ops, proto.ReasonForgeRate))
	w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
	s := w.store(team)
	if len(s.Owed) != 1 || s.Owed[0].Cause != "" || s.Pending[0].ForgeCause != "" {
		t.Fatalf("pending %+v, owed %+v", s.Pending, s.Owed)
	}
}

// A cause no retry changes is bounced at once with it, before the deadline.
func TestAFinalCauseIsBouncedBeforeItsDeadline(t *testing.T) {
	for _, cause := range []string{proto.CauseNotFound, proto.CauseNoLogin} {
		t.Run(cause, func(t *testing.T) {
			ops := tid(t, "ops")
			v := forgeDrop(ops, proto.ReasonUnresolved)
			v.Cause, v.Final = cause, true
			w, team := unprovenWorld(t, startWall+proto.ForgeRetryLimitMs, v)
			w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{})
			s := w.store(team)
			wantDropped := []state.Dropped{{ID: evID(1), Room: proto.PurposeMain, From: agent(team, 2), SentMS: 100, AtMS: startWall, Reason: proto.ReasonUnresolved, Cause: cause}}
			wantOwed := []state.Owed{{Of: evID(1), To: agent(team, 2), State: proto.ReceiptBounced, Reason: proto.ReasonUnresolved, Cause: cause, AtMS: startWall}}
			if len(s.Pending) != 0 || !slices.Equal(s.Dropped, wantDropped) || !slices.Equal(s.Owed, wantOwed) {
				t.Fatalf("pending %+v, dropped %+v, owed %+v", s.Pending, s.Dropped, s.Owed)
			}
		})
	}
}

// A transient cause is held, and when the forge later proves the reference the item is handed
// once, with no bounce owed.
func TestATransientCauseThatPassesIsDeliveredOnce(t *testing.T) {
	ops := tid(t, "ops")
	v := forgeDrop(ops, proto.ReasonUnresolved)
	v.Cause = proto.CauseForgeDown
	w, team := unprovenWorld(t, startWall+proto.ForgeRetryLimitMs, v)
	if d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); d.Ack != "" || len(out.recs) != 0 {
		t.Fatalf("a held fetch was handed: %+v %s", d, out.kinds())
	}
	w.clk.Advance(proto.ForgeRetryEveryMs * time.Millisecond)
	w.fakes[team].setVerdict(evID(1), haltItem(team, 1, 100).Verdict)
	if d, out := w.serve(t.Context(), wire.OpRecv, wire.TeamsArgs{}); d.Ack == "" || out.kinds() != "ping" {
		t.Fatalf("recv once the forge proves it = %+v %s", d, out.kinds())
	}
	if s := w.store(team); len(s.Dropped) != 0 {
		t.Fatalf("dropped %+v", s.Dropped)
	}
}
