package engine

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00013 Task 2.3: a restart request is tracked as a row of the sent list for the seat it
// names; the host's receipt closes it only from the sender the team record names for that seat
// (D5); one left unanswered past restart_receipt_s is a no-receipt fact of the next delivery.

func hostSender(tm paths.TeamID) string { return "@desk-receipts:" + paths.ServerName(tm) }

// receiptRoster is restartRoster naming hostSender as the receipt sender of agent 2's host.
func receiptRoster(tm paths.TeamID) proto.Roster {
	r := restartRoster(tm)
	m := r.Members[agent(tm, 2)]
	m.ReceiptSender = hostSender(tm)
	r.Members[agent(tm, 2)] = m
	return r
}

// restartHeard is the host's receipt for request id, from sender, at at.
func restartHeard(id, sender, outcome, reason string, at int64) state.Heard {
	return state.Heard{Restart: true, Of: id, From: sender, State: outcome, Reason: reason, AtMS: at}
}

// restartWorld is a coordinator world that has asked for agent 2 to be restarted: the request's
// id and the time it was sent.
func restartWorld(t *testing.T) (*world, paths.TeamID, *fakeTeam, string, int64) {
	t.Helper()
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sendingUnder(ops, w.newStore(ops), receiptRoster(ops))
	w.local(func() {
		r := receiptRoster(ops)
		w.e.teams[ops].roster = &r
	})
	id := restartPosted(t, w.askRestart(&ops, "repo.2"))
	rows := w.sentOf(ops, id)
	if len(rows) != 1 || !rows[0].Restart || rows[0].To != agent(ops, 2) || !rows[0].Open() {
		t.Fatalf("the sent list after a restart: %+v, want one open restart row for agent 2", rows)
	}
	return w, ops, f, id, rows[0].AtMS
}

func TestARestartReceiptCountsOnlyFromTheNamedSender(t *testing.T) {
	w, ops, _, id, at := restartWorld(t)
	for _, from := range []string{agent(ops, 2), agent(ops, 1), "@other-host:" + paths.ServerName(ops)} {
		check(t, w.e.Heard(t.Context(), ops, []state.Heard{restartHeard(id, from, proto.RestartDone, "", at+5)}))
		if row := w.sentOf(ops, id)[0]; row.State != "" {
			t.Fatalf("a receipt from %s moved the row: %+v", from, row)
		}
	}
	check(t, w.e.Heard(t.Context(), ops, []state.Heard{restartHeard(id, hostSender(ops), proto.RestartRefused, "rate-limited", at+6)}))
	row := w.sentOf(ops, id)[0]
	if row.State != proto.RestartRefused || row.Reason != "rate-limited" || row.StateMS != at+6 || row.Fetched {
		t.Fatalf("the named sender's receipt left the row %+v", row)
	}
	s := w.store(ops)
	if got := s.Unfetched(); len(got) != 1 || got[0].ID != id {
		t.Errorf("the delivery's STATUS section would carry %+v, want the restart's row", got)
	}
}

func TestStatusShowsARestartReceiptAndAnUnansweredOne(t *testing.T) {
	w, ops, f, id, at := restartWorld(t)
	got := receiptsOf(w.sentStatus(wire.SentArgs{ID: &id}))
	if len(got) != 1 || got[0].State != "none" || got[0].To != "repo.2+site.podman" {
		t.Fatalf("status before a receipt: %+v, want one record with none", got)
	}
	f.mu.Lock()
	f.receipts = []state.Heard{restartHeard(id, hostSender(ops), proto.RestartDone, "", at+5)}
	f.mu.Unlock()
	got = receiptsOf(w.sentStatus(wire.SentArgs{ID: &id}))
	if len(got) != 1 || got[0].State != proto.RestartDone || got[0].AtMS == nil || *got[0].AtMS != at+5 || got[0].Reason != nil {
		t.Fatalf("status after the host's receipt: %+v, want done at %d", got, at+5)
	}
}

// Past restart_receipt_s with no receipt from the named sender the coordinator is told once,
// in a fact that says it is a restart; a receipt from anyone else does not silence it.
func TestAnUnansweredRestartIsToldOnce(t *testing.T) {
	w, ops, f, id, at := restartWorld(t)
	limit := proto.DefaultLimits().RestartReceiptS * 1000
	f.mu.Lock()
	f.receipts = []state.Heard{restartHeard(id, agent(ops, 2), proto.RestartDone, "", at+5)}
	f.mu.Unlock()
	w.advanceTo(at + limit - 1)
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Fatalf("told before the limit: %+v", got)
	}
	w.advanceTo(at + limit)
	w.until(func() bool { return len(w.e.teams[ops].delivery.noReceipt) == 1 })
	want := []proto.NoReceipt{{ID: id, To: "repo.2+site.podman", Minutes: 5, Restart: true}}
	if got := w.noReceipts(ops); !slices.Equal(got, want) {
		t.Fatalf("facts %+v, want %+v", got, want)
	}
	w.advanceTo(at + 3*limit)
	if got := w.noReceipts(ops); len(got) != 1 {
		t.Errorf("told again: %+v", got)
	}
}

func TestARestartReceiptInTheRoomSilencesTheNote(t *testing.T) {
	w, ops, f, id, at := restartWorld(t)
	limit := proto.DefaultLimits().RestartReceiptS * 1000
	f.mu.Lock()
	f.receipts = []state.Heard{restartHeard(id, hostSender(ops), proto.RestartAlreadyRunning, "", at+5)}
	f.mu.Unlock()
	w.advanceTo(at + limit)
	w.until(func() bool { return w.e.teams[ops].store.SentOf(id)[0].State == proto.RestartAlreadyRunning })
	if got := w.noReceipts(ops); len(got) != 0 {
		t.Fatalf("told of a request whose receipt was in the room: %+v", got)
	}
}
