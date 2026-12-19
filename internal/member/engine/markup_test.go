package engine

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 63, the agent markup: a send a human reads has its [[Q54]] tokens expanded to the link of
// the newest message of that question's thread, before anything is composed; a token that cannot
// be resolved refuses the whole send, naming it, and nothing is posted.

func TestAReportExpandsAQuestionTokenToItsThreadsNewestPost(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	threadFold(t, f, ops, proto.ThreadPost{N: 1, Text: "Still need this."}, evID(qOwnEv+2), w.clk.WallMS())
	text := "**Two things**\nsee [[Q1]] and [[Q2|the second]]; bare Q1 stays"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	if d.d.Error != nil {
		t.Fatalf("report = %v", d.d.Error)
	}
	got := sentContent(t, f, 0).Body
	for _, want := range []string{
		"[Q1](<" + qLink(ops, qOwnEv+2) + ">)",
		"[the second](<" + qLink(ops, qOwnEv+101) + ">)",
		"bare Q1 stays",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the report body %q lacks %q", got, want)
		}
	}
	if strings.Contains(got, "[[") {
		t.Errorf("a token reached the room unexpanded: %q", got)
	}
}

func TestAReportWithAnUnknownQuestionTokenIsRefusedAndNothingIsPosted(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	text := "**Point**\nsee [[Q1]] and [[Q99]]"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	if d.d.Error == nil || d.d.Error.Code != exits.CodeBody {
		t.Fatalf("report = %v, want a body refusal", d.d.Error)
	}
	if !strings.Contains(d.d.Error.Error(), "[[Q99]]") {
		t.Errorf("the refusal %q does not name the token", d.d.Error)
	}
	if n := len(f.notices.sent()); n != 0 {
		t.Errorf("%d contents were posted by a refused send", n)
	}
}

func TestATokenForAThreadWithNoPostIsRefusedNotLinkedToItsRoot(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), w.clk.WallMS())
	text := "**Point**\nsee [[Q1]]"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	if d.d.Error == nil {
		t.Fatalf("a token for a thread with no post was expanded to %q", sentContent(t, f, 0).Body)
	}
	if n := len(f.notices.sent()); n != 0 {
		t.Errorf("%d contents were posted by a refused send", n)
	}
}

func TestAThreadPostExpandsATokenAndRefusesAnUnknownOne(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	a := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1"}, new("Compare [[Q2|the other one]]."))
	if a.d.Error != nil {
		t.Fatalf("thread = %v", a.d.Error)
	}
	if got, want := sentContent(t, f, 0).Body, "[the other one](<"+qLink(ops, qOwnEv+101)+">)"; !strings.Contains(got, want) {
		t.Errorf("the thread post %q lacks %q", got, want)
	}
	before := len(f.notices.sent())
	bad := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1"}, new("See [[Q77]]."))
	if bad.d.Error == nil || bad.d.Error.Code != exits.CodeBody || !strings.Contains(bad.d.Error.Error(), "[[Q77]]") {
		t.Fatalf("thread with an unknown token = %v, want a body refusal naming it", bad.d.Error)
	}
	if n := len(f.notices.sent()); n != before {
		t.Errorf("a refused thread post sent %d contents", n-before)
	}
}

func TestAskHumanExpandsATokenInTheQuestionAndRefusesAnUnknownOne(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	body := strings.Replace(askBody, "the site goes public.", "see [[Q1]] first.", 1)
	a := w.q(wire.OpAskHuman, wire.AskArgs{}, &body)
	if a.d.Error != nil {
		t.Fatalf("ask-human = %v", a.d.Error)
	}
	if got, want := sentContent(t, f, 0).Body, "[Q1](<"+qLink(ops, qOwnEv+1)+">)"; !strings.Contains(got, want) {
		t.Errorf("the question %q lacks %q", got, want)
	}
	before := len(f.notices.sent())
	bad := strings.Replace(askBody, "the site goes public.", "see [[Q88]].", 1)
	d := w.q(wire.OpAskHuman, wire.AskArgs{}, &bad)
	if d.d.Error == nil || d.d.Error.Code != exits.CodeBody || !strings.Contains(d.d.Error.Error(), "[[Q88]]") {
		t.Fatalf("ask-human with an unknown token = %v, want a body refusal naming it", d.d.Error)
	}
	if n := len(f.notices.sent()); n != before {
		t.Errorf("a refused question sent %d contents", n-before)
	}
}

func TestAnIssueTokenIsRefusedUntilTheForgeLookupExists(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	text := "**Point**\nsee [[owner/repo#12]]"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	if d.d.Error == nil || !strings.Contains(d.d.Error.Error(), "[[owner/repo#12]]") {
		t.Fatalf("report = %v, want a refusal naming the token", d.d.Error)
	}
	if n := len(f.notices.sent()); n != 0 {
		t.Errorf("%d contents were posted by a refused send", n)
	}
}
