package proto

import (
	"reflect"
	"strings"
	"testing"
)

const summaryNow = int64(10_000_000)

func summaryQuestions() []IndexedQuestion {
	return []IndexedQuestion{
		{N: 3, Headline: "Which licence?", AskedMs: summaryNow - 90_000, WaitingMs: 5},
		{N: 1, Headline: "Old and answered", AskedMs: summaryNow - 900_000, Attached: 2},
		{N: 2, Headline: "Shut", AskedMs: summaryNow - 800_000, Closed: true},
		{N: 4, Headline: "Future ask", AskedMs: summaryNow + 5_000},
	}
}

func TestBuildSummaryListsOpenQuestionsByNumberAndCountsTheRest(t *testing.T) {
	s := BuildSummary(summaryQuestions(), nil, summaryNow)
	want := []SummaryQuestion{
		{N: 3, Headline: "Which licence?", AgeS: 90, Waiting: true},
		{N: 4, Headline: "Future ask", AgeS: 0},
	}
	if !reflect.DeepEqual(s.Open, want) {
		t.Errorf("Open = %+v, want %+v", s.Open, want)
	}
	if s.Answered != 1 || s.Closed != 1 {
		t.Errorf("Answered %d Closed %d, want 1 and 1", s.Answered, s.Closed)
	}
}

func TestBuildSummaryOrdersReportsNewestFirstAndTiesByContent(t *testing.T) {
	in := []ReportFact{
		{Sender: "@b:h", Body: "two", Ms: 20},
		{Sender: "@a:h", Body: "one", Ms: 10},
		{Sender: "@c:h", Body: "three", Ms: 20},
	}
	got := BuildSummary(nil, in, summaryNow).Reports
	want := []ReportFact{in[0], in[2], in[1]}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Reports = %+v, want %+v", got, want)
	}
	if in[0].Sender != "@b:h" || in[1].Sender != "@a:h" {
		t.Errorf("the input was reordered: %+v", in)
	}
}

func TestBuildSummaryOfNothingSaysSoAndNeverGuesses(t *testing.T) {
	text := BuildSummary(nil, nil, summaryNow).Text()
	for _, want := range []string{"no question is open", "no report is known"} {
		if !strings.Contains(text, want) {
			t.Errorf("Text %q lacks %q", text, want)
		}
	}
}

// A summary whose questions were not read says they are not known: it never says none is open and
// gives no count of the answered or closed.
func TestSummaryWithQuestionsNotKnownSaysSoAndGivesNoCount(t *testing.T) {
	s := BuildSummary(nil, []ReportFact{{Sender: "a", Body: "built", Ms: 5}}, summaryNow)
	s.QuestionsUnknown = true
	text := s.Text()
	for _, want := range []string{"open questions are not known", "a: built"} {
		if !strings.Contains(text, want) {
			t.Errorf("Text %q lacks %q", text, want)
		}
	}
	for _, not := range []string{"no question is open", "answered", "closed"} {
		if strings.Contains(text, not) {
			t.Errorf("Text %q holds %q", text, not)
		}
	}
}

func TestSummaryTextNamesWhatItHolds(t *testing.T) {
	reports := []ReportFact{{Sender: "@a:h", Body: "built the thing", Ms: 5}}
	text := BuildSummary(summaryQuestions(), reports, summaryNow).Text()
	for _, want := range []string{"Q3", "Which licence?", "90 s", "waiting on a human", "1 answered", "1 closed", "@a:h", "built the thing"} {
		if !strings.Contains(text, want) {
			t.Errorf("Text %q lacks %q", text, want)
		}
	}
}

func TestIndexQuestionsListsEveryCountedQuestionByNumber(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(qid('b'), coordID, 8000, questionPost(2, goodQuestion, ""))
	got := r.index.Questions()
	if len(got) != 2 || got[0].N != 1 || got[1].N != 2 {
		t.Errorf("Questions = %+v, want Q1 then Q2", got)
	}
}
