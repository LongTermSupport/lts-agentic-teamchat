package teamsync

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00004 Task 3.1: a liaison's read of the reports room ends with the summary
// proto.BuildSummary builds from the thread index and the reports given, so the liaison has the
// open thread index beside the facts.

// isSummary is whether r is the summary fact.
func isSummary(r records.Record) bool {
	f, ok := r.(records.Fact)
	return ok && f.Fact == records.FactSummary
}

// summaryOf is the summary fact of a reports read.
func summaryOf(t *testing.T, got []records.Record) records.Fact {
	t.Helper()
	for _, r := range got {
		if f, ok := r.(records.Fact); ok && isSummary(f) {
			return f
		}
	}
	t.Fatalf("no %s fact in %d records of the reports read", records.FactSummary, len(got))
	return records.Fact{}
}

// besideSummary is the records of a read other than its summary.
func besideSummary(got []records.Record) []records.Record {
	var out []records.Record
	for _, r := range got {
		if !isSummary(r) {
			out = append(out, r)
		}
	}
	return out
}

// liaisonWithIndex is a liaison whose questions index is built, holding the admin's question 3.
func (w *world) liaisonWithIndex() *Team {
	w.t.Helper()
	w.inQuestions(alice, false)
	w.inQuestions(coord, false)
	w.adminQuestion(3)
	w.clk.StepWall(1000)
	w.asLiaison()
	if _, err := w.client(me).Join(w.t.Context(), w.ids.Reports); err != nil {
		w.t.Fatalf("the liaison joins the reports room: %v", err)
	}
	tm := w.newTeam(withIndexBuilder())
	b := watchBuilds(tm)
	w.startTeam(tm)
	b.ended(w.t)
	waitIndex(w.t, tm, func(idx *proto.QuestionIndex) bool {
		_, asked := idx.Question(3)
		return asked
	})
	return tm
}

func TestTheReportsReadEndsWithTheSummaryOfTheIndexAndTheReports(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "build is green")
	tm := w.liaisonWithIndex()
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: 10})
	check(t, err)
	if !isSummary(got[len(got)-1]) {
		t.Fatalf("last record %T, want the summary fact", got[len(got)-1])
	}
	if rest := besideSummary(got); len(rest) != 1 {
		t.Fatalf("%d records beside the summary, want the one report", len(rest))
	}
	f := summaryOf(t, got)
	if f.Text == nil {
		t.Fatal("the summary fact has no text")
	}
	for _, want := range []string{"Q3 Which port does the deploy use?", "waiting", "0 answered, 0 closed", peer + ": build is green"} {
		if !strings.Contains(*f.Text, want) {
			t.Errorf("summary %q lacks %q", *f.Text, want)
		}
	}
}

func TestTheWindowReadKeepsItsWindowLastAndTheSummaryBeforeIt(t *testing.T) {
	w := newWorld(t)
	since := w.clk.WallMS()
	w.reportEvent(peer, "in the window")
	tm := w.liaisonWithIndex()
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: 10, SinceMS: since, UntilMS: w.clk.WallMS()})
	check(t, err)
	if _, ok := got[len(got)-1].(records.Window); !ok {
		t.Fatalf("last record %T, want the window", got[len(got)-1])
	}
	f := summaryOf(t, got)
	if f.Text == nil || !strings.Contains(*f.Text, peer+": in the window") {
		t.Fatalf("summary %+v lacks the windowed report", f)
	}
	if rest := besideSummary(got); len(rest) != 2 {
		t.Fatalf("%d records beside the summary, want the report and the window", len(rest))
	}
}

// A questions room not read yet is said in the summary, never given as no open question.
func TestTheSummaryNamesAQuestionsRoomNotReadAsUnknown(t *testing.T) {
	w := newWorld(t)
	w.reportEvent(peer, "a report")
	tm := w.liaisonInReports()
	got, err := tm.History(t.Context(), team.HistoryQuery{Room: proto.PurposeReports, Limit: 10})
	check(t, err)
	f := summaryOf(t, got)
	if f.Text == nil || !strings.Contains(*f.Text, "open questions are not known") || strings.Contains(*f.Text, "no question is open") {
		t.Fatalf("summary %+v, want the open questions named unknown and no claim that none is open", f)
	}
	if !strings.Contains(*f.Text, peer+": a report") {
		t.Errorf("summary %+v lacks the report", f)
	}
}

// The main room is read as before: no summary.
func TestOtherRoomsReadWithoutASummary(t *testing.T) {
	w := newWorld(t)
	w.asCoordinator()
	got, err := w.newTeam().History(t.Context(), team.HistoryQuery{Room: proto.PurposeMain, Limit: 10})
	check(t, err)
	for _, r := range got {
		if isSummary(r) {
			t.Errorf("a summary fact in a main read")
		}
	}
}
