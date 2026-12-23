package teamsync

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00004 Task 3.1: the liaison reads the reports room through history, the facts for a
// progress update. No other seat reads it.

// liaisonInReports is a team whose member under test is the liaison, joined to the reports room.
func (w *world) liaisonInReports() *Team {
	w.t.Helper()
	w.asLiaison()
	if _, err := w.client(me).Join(w.t.Context(), w.ids.Reports); err != nil {
		w.t.Fatalf("the liaison joins the reports room: %v", err)
	}
	return w.newTeam()
}

// reportItems is the items of a liaison's read of the latest reports, its trailing summary left
// out (the summary has its own tests).
func reportItems(t *testing.T, tm *Team, limit int) []records.History {
	t.Helper()
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: limit})
	check(t, err)
	var hs []records.History
	for _, r := range besideSummary(got) {
		h, ok := r.(records.History)
		if !ok {
			t.Fatalf("a %s record in a read of the latest reports", r.Kind())
		}
		hs = append(hs, h)
	}
	return hs
}

func TestTheLiaisonReadsTheReportsRoomAsFacts(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "first headline\nthe body")
	w.clk.StepWall(minuteMS)
	w.reportEvent(peer, "second headline")
	tm := w.liaisonInReports()
	hs := reportItems(t, tm, 10)
	if len(hs) != 2 {
		t.Fatalf("%d items read, want the two reports", len(hs))
	}
	first, ok := hs[0].Item.(records.Peer)
	if !ok || first.Text != "first headline\nthe body" || first.From != peer {
		t.Fatalf("first item %+v (%T), want the first report as peer text from %s", hs[0].Item, hs[0].Item, peer)
	}
	second, ok := hs[1].Item.(records.Peer)
	if !ok || second.Text != "second headline" || second.SentMS <= first.SentMS {
		t.Fatalf("second item %+v: not the later report", hs[1].Item)
	}
}

func TestTheLiaisonReadsTheReportsRoomByWindow(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "old report")
	w.clk.StepWall(minuteMS)
	since := w.clk.WallMS()
	w.reportEvent(peer, "new report")
	tm := w.liaisonInReports()
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: 100, SinceMS: since, UntilMS: w.clk.WallMS()})
	check(t, err)
	if got = besideSummary(got); len(got) != 2 {
		t.Fatalf("%d records, want the new report and the window", len(got))
	}
	h, ok := got[0].(records.History)
	if !ok {
		t.Fatalf("first record %T, want history", got[0])
	}
	if p, ok := h.Item.(records.Peer); !ok || p.Text != "new report" {
		t.Fatalf("first record %+v, want the new report", h.Item)
	}
}

// A liaison that is parked reads nothing of the reports room, by history or by window.
func TestAParkedLiaisonReadsNoReports(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "a report")
	w.asLiaison()
	r := w.readRoster()
	m := r.Members[user(me)]
	m.Parked = true
	r.Members[user(me)] = m
	w.writeRoster(r)
	for _, q := range []team.HistoryQuery{{Room: proto.PurposeReports, Limit: 10}, {Room: proto.PurposeReports, Limit: 10, SinceMS: 1, UntilMS: w.clk.WallMS()}} {
		got, err := w.newTeam().History(t.Context(), q)
		if err == nil || len(got) != 0 {
			t.Errorf("query %+v: %d records and error %v, want a refusal and no record", q, len(got), err)
		}
	}
}

// Known limit, pinned: a report is judged by the roster as it stands, so a report from a seat the
// roster has since dropped is left out of the read, with no line for it.
func TestAReportFromAMemberSinceRemovedIsLeftOut(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "a report of a member now gone")
	w.reportEvent(coord, "a report of the coordinator")
	w.asLiaison()
	r := w.readRoster()
	delete(r.Members, user(peer))
	w.writeRoster(r)
	if _, err := w.client(me).Join(t.Context(), w.ids.Reports); err != nil {
		t.Fatalf("the liaison joins the reports room: %v", err)
	}
	hs := reportItems(t, w.newTeam(), 10)
	if len(hs) != 1 {
		t.Fatalf("%d items read, want only the coordinator's report", len(hs))
	}
	if p, ok := hs[0].Item.(records.Peer); !ok || p.Text != "a report of the coordinator" {
		t.Fatalf("item %+v, want the coordinator's report", hs[0].Item)
	}
}

// Nobody else reads the reports room: not the coordinator, not a worker, whose history stays
// main and questions.
func TestOnlyTheLiaisonReadsTheReportsRoom(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "a report")
	refused := func(name string) {
		t.Helper()
		_, err := w.newTeam().History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: 10})
		if xe, ok := errors.AsType[*exits.Error](err); !ok || xe.Code != exits.CodeUsage {
			t.Errorf("%s: error %v, want a usage refusal", name, err)
		}
	}
	refused("worker")
	w.asCoordinator()
	refused("coordinator")
}
