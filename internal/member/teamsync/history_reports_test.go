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

func TestTheLiaisonReadsTheReportsRoomAsFacts(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "first headline\nthe body")
	w.clk.StepWall(minuteMS)
	w.reportEvent(peer, "second headline")
	tm := w.liaisonInReports()
	hs, err := latest(t.Context(), tm, proto.PurposeReports, 10)
	check(t, err)
	if len(hs) != 2 {
		t.Fatalf("%d items read, want the two reports", len(hs))
	}
	first, ok := hs[0].Item.(records.Peer)
	if !ok || first.Text != "first headline\nthe body" || first.From != peer {
		t.Fatalf("first item %+v (%T), want the first report as peer text from %s", hs[0].Item, hs[0].Item, peer)
	}
	if second := hs[1].Item.(records.Peer); second.Text != "second headline" || second.SentMS <= first.SentMS {
		t.Fatalf("second item %+v: not the later report", second)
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
	if len(got) != 2 {
		t.Fatalf("%d records, want the new report and the window", len(got))
	}
	if h, ok := got[0].(records.History); !ok || h.Item.(records.Peer).Text != "new report" {
		t.Fatalf("first record %+v, want the new report", got[0])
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
