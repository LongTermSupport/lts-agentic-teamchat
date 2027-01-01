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
	text := "**Two things**\nsee [[Q1]] and [[Q2|the second]]; code `Q1` stays"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	if d.d.Error != nil {
		t.Fatalf("report = %v", d.d.Error)
	}
	got := sentContent(t, f, 0).Body
	for _, want := range []string{
		"[Q1](<" + qLink(ops, qOwnEv+2) + ">)",
		"[the second](<" + qLink(ops, qOwnEv+101) + ">)",
		"code `Q1` stays",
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

// Text for agents alone is never rewritten, even with a token nothing could resolve; text any
// human reads is expanded, and refused, as the report is.
func TestSayExpandsForAHumanAndLeavesAgentOnlyTextAsWritten(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)

	agentOnly := w.say(&ops, "see [[Q99]] and [[Q1]]", "repo.3")
	if agentOnly.d.Error != nil {
		t.Fatalf("say to an agent = %v", agentOnly.d.Error)
	}
	if got := sentContent(t, f, 0).Body; !strings.Contains(got, "[[Q99]] and [[Q1]]") {
		t.Errorf("text for an agent alone was rewritten: %q", got)
	}

	toHuman := w.say(&ops, "see [[Q1]]", "alice")
	if toHuman.d.Error != nil {
		t.Fatalf("say to a human = %v", toHuman.d.Error)
	}
	if got, want := sentContent(t, f, 1).Body, "[Q1](<"+qLink(ops, qOwnEv+1)+">)"; !strings.Contains(got, want) {
		t.Errorf("text for a human %q lacks %q", got, want)
	}

	mixed := w.say(&ops, "see [[Q1]]", "alice", "repo.3")
	if mixed.d.Error != nil {
		t.Fatalf("say to a human and an agent = %v", mixed.d.Error)
	}
	if got, want := sentContent(t, f, 2).Body, "[Q1](<"+qLink(ops, qOwnEv+1)+">)"; !strings.Contains(got, want) {
		t.Errorf("text for a human and an agent %q lacks %q", got, want)
	}

	before := len(f.notices.sent())
	bad := w.say(&ops, "see [[Q99]]", "alice", "repo.3")
	if bad.d.Error == nil || bad.d.Error.Code != exits.CodeBody || !strings.Contains(bad.d.Error.Error(), "[[Q99]]") {
		t.Fatalf("say to a human with an unknown token = %v, want a body refusal naming it", bad.d.Error)
	}
	if n := len(f.notices.sent()); n != before {
		t.Errorf("a refused say sent %d contents", n-before)
	}
}

// A note on closing, reopening or bumping a question is read by the humans in its thread.
func TestCloseReopenAndBumpNotesExpandATokenAndRefuseAnUnknownOne(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	link := "[Q2](<" + qLink(ops, qOwnEv+101) + ">)"

	closed := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, new("Settled, see [[Q2]]."))
	if closed.d.Error != nil {
		t.Fatalf("close = %v", closed.d.Error)
	}
	if got := sentContent(t, f, 0).Body; !strings.Contains(got, link) {
		t.Errorf("the closing note %q lacks %q", got, link)
	}
	reopened := w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, new("Back on, see [[Q2]]."))
	if reopened.d.Error != nil {
		t.Fatalf("reopen = %v", reopened.d.Error)
	}
	if got := sentContent(t, f, 2).Body; !strings.Contains(got, link) {
		t.Errorf("the reopening note %q lacks %q", got, link)
	}
	before := len(f.notices.sent())
	bad := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q2"}}, new("see [[Q55]]"))
	if bad.d.Error == nil || bad.d.Error.Code != exits.CodeBody || !strings.Contains(bad.d.Error.Error(), "[[Q55]]") {
		t.Fatalf("close with an unknown token = %v, want a body refusal naming it", bad.d.Error)
	}
	if n := len(f.notices.sent()); n != before {
		t.Errorf("a refused close sent %d contents", n-before)
	}
}

func TestABumpNoteExpandsATokenAndRefusesAnUnknownOneBeforeAnyPost(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	good := w.q(wire.OpBump, wire.BumpArgs{Qs: []string{"Q1"}, Note: new("compare [[Q2]]")}, nil)
	if good.d.Error != nil {
		t.Fatalf("bump = %v", good.d.Error)
	}
	if got, want := sentContent(t, f, 0).Body, "[Q2](<"+qLink(ops, qOwnEv+101)+">)"; !strings.Contains(got, want) {
		t.Errorf("the bump %q lacks %q", got, want)
	}
	before := len(f.notices.sent())
	bad := w.q(wire.OpBump, wire.BumpArgs{Qs: []string{"Q1", "Q2"}, Note: new("see [[Q66]]")}, nil)
	if bad.d.Error == nil || bad.d.Error.Code != exits.CodeBody || !strings.Contains(bad.d.Error.Error(), "[[Q66]]") {
		t.Fatalf("bump with an unknown token = %v, want a body refusal naming it", bad.d.Error)
	}
	if n := len(f.notices.sent()); n != before {
		t.Errorf("a refused bump sent %d contents", n-before)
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

// Issue 215: a plain number of a question that can be linked is refused, so every mention a
// person reads is a link.
func TestAPlainQuestionNumberIsRefusedWhereItsTokenWouldResolve(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 1)
	text := "**Point**\nsee Q1"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	refusedCode(t, "a plain Q1", d.d, exits.CodeBody)
	if !strings.Contains(d.d.Error.Message, "[[Q1]]") || len(f.notices.sent()) != 0 {
		t.Errorf("%q, %d sends", d.d.Error.Message, len(f.notices.sent()))
	}
	other := "**Point**\nthe plan for Q3 is unchanged"
	if d = w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &other); d.d.Error != nil {
		t.Errorf("a number that names no question: %v", d.d.Error)
	}
}

// A seat that holds no question index cannot tell whether a plain number names a question, so a
// text a person reads carries none: backticks say it is something else.
func TestAWorkersPlainQuestionNumberIsRefusedAndBackticksPassIt(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	text := "**Point**\nQ3 is done"
	d := w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &text)
	refusedCode(t, "a worker's plain Q3", d.d, exits.CodeBody)
	toHuman := w.say(&ops, "Q3 is done", "alice")
	refusedCode(t, "a worker's plain Q3 said to a human", toHuman.d, exits.CodeBody)
	if !strings.Contains(d.d.Error.Message, "`Q3`") || len(f.notices.sent()) != 0 {
		t.Errorf("%q, %d sends", d.d.Error.Message, len(f.notices.sent()))
	}
	quoted := "**Point**\n`Q3` is done"
	if d = w.q(wire.OpReport, wire.ReportArgs{Team: &ops}, &quoted); d.d.Error != nil {
		t.Errorf("in backticks: %v", d.d.Error)
	}
	if agentOnly := w.say(&ops, "Q3 is done", "repo.3"); agentOnly.d.Error != nil {
		t.Errorf("for an agent alone: %v", agentOnly.d.Error)
	}
}

// A team with no questions room has no question threads, so a plain number names none.
func TestAPlainNumberIsSentWhereTheTeamHasNoQuestionsRoom(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := sendRoster(ops)
	r.Rooms.Questions = ""
	w.sendingUnder(ops, w.newStore(ops), r)
	if d := w.say(&ops, "Q3 is done", "alice"); d.d.Error != nil {
		t.Errorf("say to a human = %v", d.d.Error)
	}
}

// A new headline given on retitle names no question: it has no room for a link, so a plain
// number of one and a token are both refused, and the refusal says what passes.
func TestARetitleIsHeldToTheSameRuleAsOtherText(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	waitingQuestions(t, w, f, ops, 2)
	for _, headline := range []string{"Follows Q2", "Follows [[Q2]]"} {
		d := w.q(wire.OpRetitle, wire.RetitleArgs{Q: "Q1"}, new(headline))
		refusedCode(t, headline, d.d, exits.CodeBody)
		if !strings.Contains(d.d.Error.Message, "backticks") || len(f.notices.sent()) != 0 {
			t.Errorf("%s: %q, %d sends", headline, d.d.Error.Message, len(f.notices.sent()))
		}
	}
	if d := w.q(wire.OpRetitle, wire.RetitleArgs{Q: "Q1"}, new("The Q9 plan, after `Q2`")); d.d.Error != nil {
		t.Errorf("a number of no question, and one in backticks: %v", d.d.Error)
	}
}
