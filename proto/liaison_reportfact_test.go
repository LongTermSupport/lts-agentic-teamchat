package proto

import "testing"

const reportContent = `{"body":"Merged the parser\nmore","m.mentions":{},"teamchat.report":{"v":1}}`

// Plan 00004 Task 3.1: a report in the reports room is a fact for the liaison alone. Every other
// seat judges it a fault as before; the liaison takes the agent's report with its decoded body.
func TestTheLiaisonTakesAnAgentReportAsAFact(t *testing.T) {
	j := judge(t, workerID, PurposeReports)
	j.Roster = withLiaison(j.Roster)
	v := j.Judge(mustParse(t, event(coordID, 0, reportContent)))
	if v.Outcome != Fact {
		t.Fatalf("verdict %v %q, want a fact for the liaison", v.Outcome, v.Reason)
	}
	got := v.ReportFact()
	want := ReportFact{Sender: coordID, Body: "Merged the parser\nmore", Ms: testNow}
	if got != want {
		t.Fatalf("fact %+v, want %+v", got, want)
	}
}

func TestOnlyTheLiaisonTakesAReportAsAFact(t *testing.T) {
	for name, self := range map[string]string{"coordinator": coordID, "worker": workerID} {
		v := judge(t, self, PurposeReports).Judge(mustParse(t, event(probeID, 0, reportContent)))
		if v.Outcome != Fault {
			t.Errorf("%s: verdict %v %q, want a fault", name, v.Outcome, v.Reason)
		}
	}
}

// A human's post and a report that does not decode are no fact: the first stays a fault, the
// second is dropped with its reason.
func TestTheLiaisonTakesNoFactFromAHumanOrABadReport(t *testing.T) {
	j := judge(t, workerID, PurposeReports)
	j.Roster = withLiaison(j.Roster)
	if v := j.Judge(mustParse(t, event(aliceID, 0, humanContent("")))); v.Outcome != Fault {
		t.Errorf("a human's post: verdict %v %q, want a fault", v.Outcome, v.Reason)
	}
	if v := j.Judge(mustParse(t, event(coordID, 0, `{"body":"x","teamchat.report":{"v":9}}`))); v.Outcome != Drop {
		t.Errorf("a bad report: verdict %v %q, want a drop", v.Outcome, v.Reason)
	}
}
