package engine

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The events of the questions room the verbs' tests fold: questions, human posts, and the
// roots fetched for a retitle.
const (
	qOwnEv = 500 + iota
	qOtherEv
	qHumanTopEv
	qHumanThreadEv
	qLooseEv
	qLooseThreadEv
	qLooseEditEv
	qLooseThreadEditEv
	qHumanTopEditEv
)

// coordinating is team ops held with this member (agent 1) its coordinator and an empty
// questions index; posts are human items of the questions room in its ledger, as delivered.
func (w *world) coordinating(ops paths.TeamID, posts ...int) *fakeTeam {
	w.t.Helper()
	s := w.newStore(ops)
	for _, n := range posts {
		s.Ledger = append(s.Ledger, ledgerItem(evID(n), proto.PurposeQuestions, records.KindHuman, alice(ops), nil))
	}
	return w.coordinatingOver(ops, s)
}

// countQuestion folds a question by sender (agent 1 under coordinatorRoster, agent 3 under
// sendRoster) as the event id, posted at ts; the fake keeps its raw event for a fetch.
func countQuestion(t *testing.T, f *fakeTeam, ops paths.TeamID, id, sender string, ts int64) {
	t.Helper()
	countQuestionText(t, f, ops, id, sender, ts, strings.Replace(askBody, "MIT or CC-BY?", "MIT or CC-BY for "+id+"?", 1))
}

// countQuestionText is countQuestion for a question whose whole text is text.
func countQuestionText(t *testing.T, f *fakeTeam, ops paths.TeamID, id, sender string, ts int64, text string) {
	t.Helper()
	r := coordinatorRoster(ops)
	if sender != agent(ops, 1) {
		r = sendRoster(ops)
	}
	f.q.mu.Lock()
	defer f.q.mu.Unlock()
	out, err := proto.Composer{Server: paths.ServerName(ops), Self: sender, Roster: r, Questions: f.q.idx}.Question(proto.QuestionPost{Text: text})
	check(t, err)
	dc, reason := proto.DecodeContent(out.Content, proto.QuestionKeys)
	if reason != "" {
		t.Fatal(reason)
	}
	ev := proto.Event{ID: id, Type: proto.MessageType, Sender: sender, OriginTs: ts}
	if !f.q.idx.Feed(proto.Verdict{Outcome: proto.Index, Event: ev, Content: dc}) {
		t.Fatal("the question was not counted")
	}
	raw, err := json.Marshal(map[string]any{
		"event_id": id, "sender": sender, "type": proto.MessageType, "origin_server_ts": ts, "room_id": qRoom,
		"content": json.RawMessage(out.Content.Compact()),
	})
	check(t, err)
	f.q.events[id] = raw
}

// humanPost attaches alice's post id (root: its thread, "" for none) and gives the fake's refetch
// its verdict.
func humanPost(t *testing.T, f *fakeTeam, ops paths.TeamID, id, body, root string, ts int64) {
	t.Helper()
	ev := proto.Event{ID: id, Type: proto.MessageType, Sender: alice(ops), OriginTs: ts}
	h := proto.Human{Body: body, ThreadRoot: root}
	f.q.mu.Lock()
	f.q.idx.Attach(ev, h)
	f.q.mu.Unlock()
	f.setVerdict(id, proto.Verdict{Outcome: proto.Deliver, Kind: proto.KindHuman, Class: proto.SenderHuman, Event: ev, Human: h})
}

// sentEv is a sent content as the verbs' tests read it.
type sentEv struct {
	MsgType   string `json:"msgtype"`
	Body      string `json:"body"`
	Formatted string `json:"formatted_body"`
	Mentions  struct {
		UserIDs []string `json:"user_ids"`
	} `json:"m.mentions"`
	Rel struct {
		RelType     string `json:"rel_type"`
		EventID     string `json:"event_id"`
		FallingBack *bool  `json:"is_falling_back"`
		InReplyTo   struct {
			EventID string `json:"event_id"`
		} `json:"m.in_reply_to"`
	} `json:"m.relates_to"`
	Question struct {
		Why     string `json:"why"`
		Handoff string `json:"handoff"`
	} `json:"teamchat.question"`
	Thread struct {
		N    int64  `json:"n"`
		Wait bool   `json:"wait"`
		Link string `json:"link"`
	} `json:"teamchat.thread"`
	NewContent struct {
		Body string `json:"body"`
	} `json:"m.new_content"`
}

func (s sentEv) mentioned() []string {
	if s.Mentions.UserIDs == nil {
		return []string{}
	}
	return s.Mentions.UserIDs
}

// sentContent is the i-th content the team's homeserver was sent.
func sentContent(t *testing.T, f *fakeTeam, i int) sentEv {
	t.Helper()
	f.notices.mu.Lock()
	defer f.notices.mu.Unlock()
	if i >= len(f.notices.contents) {
		t.Fatalf("%d sends, want at least %d", len(f.notices.contents), i+1)
	}
	var s sentEv
	check(t, json.Unmarshal(f.notices.contents[i], &s))
	return s
}

func recordsOf[R records.Record](a answer) []R {
	var out []R
	for _, r := range a.out.recs {
		if x, ok := r.(R); ok {
			out = append(out, x)
		}
	}
	return out
}

func (w *world) q(op string, args any, stdin *string) answer {
	w.t.Helper()
	return w.request(w.t.Context(), op, args, stdin)
}

// ask-human (2.1): posted to questions as m.text mentioning the humans, with why and the --for
// seats; the records are the question's sent, its thread opener's sent, then the question with
// its why, for and waiting time.
func TestAskHumanPostsANotifyingQuestion(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	a := w.q(wire.OpAskHuman, wire.AskArgs{For: []string{"repo.3"}}, new(askBody))
	if a.d.Error != nil || a.out.kinds() != "sent,sent,question" {
		t.Fatalf("ask-human = %+v %v, records %s", a.d, a.d.Error, a.out.kinds())
	}
	c := sentContent(t, f, 0)
	if c.MsgType != proto.MsgText || !slices.Equal(c.mentioned(), []string{alice(ops)}) || c.Question.Why != "decision" {
		t.Errorf("the question = %v", c)
	}
	if !strings.Contains(c.Formatted, `href="https://matrix.to/#/`+alice(ops)+`"`) {
		t.Errorf("the question has no pill for the human: %q", c.Formatted)
	}
	q := recordsOf[records.Question](a)[0]
	if q.N == nil || *q.N != 1 || q.Why == nil || *q.Why != "decision" || !slices.Equal(q.For, []string{"repo.3"}) || q.WaitingSinceMS == nil {
		t.Errorf("the question record = %+v", q)
	}
}

// ask-human opens the question's thread (issue #506): on the homeserver, the question, then one
// quiet post in its thread, so the thread exists from the start and the digest can link to a
// post inside it. The records are the question's sent, the opener's sent, then the question.
func TestAskHumanOpensTheQuestionsThread(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := coordinatorRoster(ops)
	h := w.onHSUnder(ops, r)
	r.Rooms = proto.SideRooms{Reports: h.reports, Questions: h.questions}
	f := w.coordinatingUnder(ops, w.newStore(ops), r)
	a := w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))
	if a.d.Error != nil || a.out.kinds() != "sent,sent,question" {
		t.Fatalf("ask-human = %v, records %s", a.d.Error, a.out.kinds())
	}
	got := h.ownIn(t, h.questions, agent(ops, 1))
	if len(got) != 2 {
		t.Fatalf("questions holds %d own events, want the question and its thread's opener", len(got))
	}
	root, opener := eventID(t, got[0]), eventID(t, got[1])
	sent := recordsOf[records.Sent](a)
	if sent[0].ID == nil || *sent[0].ID != root || sent[1].ID == nil || *sent[1].ID != opener {
		t.Errorf("the sent records = %+v, want %s then %s", sent, root, opener)
	}
	content, ok := got[1].Get("content")
	if !ok {
		t.Fatal("the opener has no content")
	}
	var c sentEv
	check(t, json.Unmarshal(content.Compact(), &c))
	if c.Rel.RelType != "m.thread" || c.Rel.EventID != root || c.MsgType != proto.MsgNotice || len(c.mentioned()) != 0 || c.Thread.Wait {
		t.Errorf("the opener = %+v, want a quiet post in %s's thread", c, root)
	}
	if !strings.Contains(c.Body, "Q1") || !strings.Contains(c.Body, "this thread") {
		t.Errorf("the opener's body = %q", c.Body)
	}
	if q := recordsOf[records.Question](a)[0]; q.ID == nil || *q.ID != root || q.WaitingSinceMS == nil {
		t.Errorf("the question record = %+v, want the question's id and waiting", q)
	}
	// The homeserver's echoes, folded in stream order, make the opener the thread's latest, and
	// the digest links into the thread through it.
	for _, ev := range got {
		foldEcho(t, f, ev, agent(ops, 1), w.clk.WallMS())
	}
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil {
		t.Fatalf("--digest = %v", d.d.Error)
	}
	link := "https://matrix.to/#/" + h.questions + "/" + opener + "?via=" + paths.ServerName(ops)
	if reports := h.ownIn(t, h.reports, agent(ops, 1)); len(reports) != 1 || !strings.Contains(string(reports[0].Compact()), link) {
		t.Errorf("the digest does not link into the thread through the opener %s", link)
	}
}

// The opener is a convenience, the question is not: once the question is posted, a refused
// opener leaves ask-human exit 0 with the question's records alone (no second sent), so the
// coordinator never sends the question again and posts in its thread instead.
func TestAskHumanWhoseOpenerIsRefusedStillSucceeds(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	f.notices.mu.Lock()
	f.notices.sendErrs = []error{nil, matrix.StatusError("PUT", "/send", 403, "M_FORBIDDEN")}
	f.notices.mu.Unlock()
	a := w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))
	if a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("ask-human with its opener refused = %v, records %s", a.d.Error, a.out.kinds())
	}
	if q := recordsOf[records.Question](a)[0]; q.N == nil || *q.N != 1 || q.ID == nil {
		t.Errorf("the question record = %+v", q)
	}
}

// A human's answer is never hidden by an agent post that could not have read it (issue #506):
// the opener is queued (its send failed for a moment), the human answers in the thread, and only
// then is the opener posted. Folded in the homeserver's order, the opener lands after the answer,
// and the answer is still unanswered: the opener replies to the question, not to the answer.
func TestALateOpenerLeavesTheHumansAnswerUnanswered(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	r := coordinatorRoster(ops)
	h := w.onHSUnder(ops, r)
	r.Rooms = proto.SideRooms{Reports: h.reports, Questions: h.questions}
	f := w.coordinatingUnder(ops, w.newStore(ops), r)
	f.notices.mu.Lock()
	f.notices.sendErrs = []error{nil, matrix.StatusError("PUT", "/send", 502, "")}
	f.notices.mu.Unlock()
	// The opener's send fails for a moment and is held for a retry; ask-human's caller stops
	// waiting for it, so the opener is queued.
	ctx, cancel := context.WithCancel(t.Context())
	asked := make(chan answer, 1)
	go func() { asked <- w.request(ctx, wire.OpAskHuman, wire.AskArgs{}, new(askBody)) }()
	w.awaitDue(retryHold)
	cancel()
	a := <-asked
	if a.d.Error != nil || a.out.kinds() != "sent,sent,question" {
		t.Fatalf("ask-human = %v, records %s", a.d.Error, a.out.kinds())
	}
	if sent := recordsOf[records.Sent](a); sent[1].ID != nil || !sent[1].Queued {
		t.Fatalf("the opener's sent = %+v, want it queued", sent[1])
	}
	root := *recordsOf[records.Sent](a)[0].ID
	human := humanClient(t, h, alice(ops))
	answer, err := human.Send(t.Context(), h.questions, proto.MessageType, "human-answer-1",
		[]byte(`{"msgtype":"m.text","body":"MIT","m.relates_to":{"rel_type":"m.thread","event_id":"`+root+`","is_falling_back":true,"m.in_reply_to":{"event_id":"`+root+`"}}}`))
	check(t, err)
	w.clk.Advance(retryHold)
	w.until(w.sendsLeft(ops))
	got := h.ownIn(t, h.questions, agent(ops, 1))
	if len(got) != 2 {
		t.Fatalf("questions holds %d own events, want the question and its late opener", len(got))
	}
	foldEcho(t, f, got[0], agent(ops, 1), w.clk.WallMS())
	humanPost(t, f, ops, answer, "MIT", root, w.clk.WallMS())
	foldEcho(t, f, got[1], agent(ops, 1), w.clk.WallMS())
	l := w.q(wire.OpQuestions, wire.QuestionsArgs{}, nil)
	if l.d.Error != nil {
		t.Fatalf("questions = %v", l.d.Error)
	}
	qs := recordsOf[records.Question](l)
	if len(qs) != 1 || !slices.Equal(qs[0].Unanswered, records.List[string]{answer}) {
		t.Errorf("questions = %+v, want Q1 with the human's answer %s unanswered", qs, answer)
	}
}

// humanClient is a homeserver client of the human user, joined to the questions room.
func humanClient(t *testing.T, h hsTeam, user string) *matrix.Client {
	t.Helper()
	token, err := h.srv.MintToken(user)
	check(t, err)
	c, err := matrix.NewMember(matrix.Config{BaseURL: h.srv.URL(), Token: token, Clock: noSleep{}})
	check(t, err)
	t.Cleanup(c.Close)
	if _, err := c.Join(t.Context(), h.questions); err != nil {
		t.Fatalf("join %s: %v", h.questions, err)
	}
	return c
}

// foldEcho folds the homeserver's event ev, sent by sender at ts, into the fake's index, as the
// team's sync would.
func foldEcho(t *testing.T, f *fakeTeam, ev proto.Value, sender string, ts int64) {
	t.Helper()
	content, ok := ev.Get("content")
	if !ok {
		t.Fatal("an echo with no content")
	}
	dc, reason := proto.DecodeContent(content, proto.QuestionKeys)
	if reason != "" {
		t.Fatal(reason)
	}
	f.q.mu.Lock()
	defer f.q.mu.Unlock()
	e := proto.Event{ID: eventID(t, ev), Type: proto.MessageType, Sender: sender, OriginTs: ts}
	if !f.q.idx.Feed(proto.Verdict{Outcome: proto.Index, Event: e, Content: dc}) {
		t.Fatalf("the echo of %s was not folded", e.ID)
	}
}

// ask-human's refusals: the form (10 body), the why (10 body), a size (10, both sizes), the
// --for seat (unknown-member), a duplicate (15), and a member that does not coordinate (11).
func TestAskHumanRefusals(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	w.coordinating(ops)
	noWhy := strings.Replace(askBody, "\nWhy a human: decision on the licence", "", 1)
	refusedCode(t, "no why", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, &noWhy)), exits.CodeBody)
	badWhy := strings.Replace(askBody, "Why a human: decision", "Why a human: whim", 1)
	refusedCode(t, "a bad why", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, &badWhy)), exits.CodeBody)
	noContext := "Which licence?\nQuestion: MIT?\nWhy a human: decision"
	refusedCode(t, "no context", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, &noContext)), exits.CodeBody)
	big := askBody + "\n" + strings.Repeat("a", 8000)
	d := firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, &big))
	refusedCode(t, "too big", d, exits.CodeBody)
	if !strings.Contains(d.Error.Message, "8000-byte limit") {
		t.Errorf("the size refusal does not name the limit: %q", d.Error.Message)
	}
	refusedCode(t, "unknown seat", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{For: []string{"nobody"}}, new(askBody))), exits.CodeUnknownMember)
	refusedCode(t, "a human seat", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{For: []string{"alice"}}, new(askBody))), exits.CodeUnknownMember)
	refusedCode(t, "remind", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{RemindAfterS: new(int64(5))}, new(askBody))), exits.CodeUsage)
	d = firstOf(w.q(wire.OpAskHuman, wire.AskArgs{Handoff: true}, new(askBody)))
	refusedCode(t, "a hand-off with no liaison", d, exits.CodeTarget)
	if !strings.Contains(d.Error.Message, "no active liaison") {
		t.Errorf("the hand-off refusal does not say why: %q", d.Error.Message)
	}
	refusedCode(t, "opposite routes", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{Handoff: true, Direct: true}, new(askBody))), exits.CodeUsage)
	refusedCode(t, "no stdin", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, nil)), exits.CodeUsage)
	if a := w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody)); a.d.Error != nil {
		t.Fatalf("the first ask = %v", a.d.Error)
	}
	refusedCode(t, "the same question", firstOf(w.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))), exits.CodeDuplicate)

	w2 := buildWorld(t, state.DeliverySocket, func(*Config) {}, func(*Engine) {})
	w2.sendingUnder(ops, w2.newStore(ops), sendRoster(ops))
	refusedCode(t, "a worker", firstOf(w2.q(wire.OpAskHuman, wire.AskArgs{}, new(askBody))), exits.CodeRole)
}

// ask-human --check sends nothing and prints the question record with n null.
func TestAskHumanCheckSendsNothing(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	a := w.q(wire.OpAskHuman, wire.AskArgs{Check: true}, new(askBody))
	if a.d.Error != nil || a.out.kinds() != "question" || len(f.notices.sent()) != 0 {
		t.Fatalf("--check = %v, records %s, sent %v", a.d.Error, a.out.kinds(), f.notices.sent())
	}
	if q := recordsOf[records.Question](a)[0]; q.N != nil || q.Headline != "Which licence for the docs?" {
		t.Errorf("the checked record = %+v", q)
	}
}

// thread (2.2): notify by default (m.text, the humans, wait), quiet with --note; a question not
// kept is 23.
func TestThreadNotifiesByDefaultAndNoteIsQuiet(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	if a := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1"}, new("Any view?")); a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("thread = %v, records %s", a.d.Error, a.out.kinds())
	}
	c := sentContent(t, f, 0)
	if c.MsgType != proto.MsgText || !c.Thread.Wait || !slices.Equal(c.mentioned(), []string{alice(ops)}) || c.Rel.EventID != evID(qOwnEv) {
		t.Errorf("a default thread post = %v", c)
	}
	if !strings.Contains(c.Formatted, `href="https://matrix.to/#/`+alice(ops)+`"`) {
		t.Errorf("a default thread post has no pill for the human: %q", c.Formatted)
	}
	if a := w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1", Note: true}, new("Relayed to repo.3.")); a.d.Error != nil {
		t.Fatalf("thread --note = %v", a.d.Error)
	}
	if c := sentContent(t, f, 1); c.MsgType != proto.MsgNotice || len(c.mentioned()) != 0 {
		t.Errorf("a note = %v", c)
	} else if strings.Contains(c.Formatted, "matrix.to") {
		t.Errorf("a note carries a pill: %q", c.Formatted)
	}
	refusedCode(t, "Q9", firstOf(w.q(wire.OpThread, wire.ThreadArgs{Q: "Q9"}, new("x"))), exits.CodeNotFound)
	refusedCode(t, "blank", firstOf(w.q(wire.OpThread, wire.ThreadArgs{Q: "Q1"}, new("  "))), exits.CodeBody)
}

// Issue 159: the only thing under a human's top-level post is a link-only message teamchat writes
// itself from question numbers: the agent names the threads, never writes there.
func TestReplyToATopLevelPostWithQuestionNamesPostsOnlyLinks(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanTopEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanTopEv), "Q1: MIT", "", startWall+1)
	a := w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv)}, new("Q1"))
	if a.d.Error != nil || a.out.kinds() != "sent" {
		t.Fatalf("reply = %v, records %s", a.d.Error, a.out.kinds())
	}
	link := sentContent(t, f, 0)
	if link.Rel.InReplyTo.EventID != evID(qHumanTopEv) || link.Rel.RelType != "" || link.Thread.Link != evID(qOwnEv) ||
		!strings.Contains(link.Body, proto.Permalink(qRoom, evID(qOwnEv))) || !slices.Equal(link.mentioned(), []string{alice(ops)}) {
		t.Errorf("the links = %v", link)
	}
}

// A reply to a post that no question holds is that post's answer (issue 32): `questions` lists
// it before the reply and not after.
func TestReplyTakesTheAnsweredPostOffTheUnattachedList(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanTopEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanTopEv), "cheers", "", startWall+1)
	listed := func() []records.Unattached {
		t.Helper()
		l := w.q(wire.OpQuestions, wire.QuestionsArgs{}, nil)
		if l.d.Error != nil {
			t.Fatalf("questions = %v", l.d.Error)
		}
		return recordsOf[records.Unattached](l)
	}
	if got := listed(); len(got) != 1 || got[0].ID != evID(qHumanTopEv) {
		t.Fatalf("unattached before the reply = %+v", got)
	}
	if a := w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv)}, new("Q1")); a.d.Error != nil {
		t.Fatalf("reply = %v", a.d.Error)
	}
	if got := listed(); len(got) != 0 {
		t.Errorf("unattached after the reply = %+v, want none", got)
	}
}

// Under a human's top-level post nothing else is posted: free text, names with words, a question
// that is not kept and a question twice are each refused before anything is sent, and the
// refusal names the route.
func TestReplyToATopLevelPostWithAnythingElseIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"free text":              "MIT it is.",
		"a name with words":      "Q1 is done",
		"a question not kept":    "Q9",
		"a question named twice": "Q1 Q1",
	} {
		t.Run(name, func(t *testing.T) { refuseTopLevelReply(t, name, text) })
	}
}

// refuseTopLevelReply replies to the human's top-level post with text, and checks the refusal the
// case name calls for and that nothing was sent.
func refuseTopLevelReply(t *testing.T, name, text string) {
	t.Helper()
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanTopEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanTopEv), "Q1: MIT", "", startWall+1)
	d := firstOf(w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv)}, &text))
	if d.Error == nil {
		t.Errorf("%s: the reply was accepted", name)
		return
	}
	switch name {
	case "free text", "a name with words":
		refusedCode(t, name, d, exits.CodeUsage)
		if m := d.Error.Message; !strings.Contains(m, "teamchat ask-human --re "+evID(qHumanTopEv)) || !strings.Contains(m, "teamchat thread") {
			t.Errorf("%s: the refusal = %q, want it to name the route", name, m)
		}
	case "a question not kept":
		if m := d.Error.Message; !strings.Contains(m, "keeps no question Q9") {
			t.Errorf("%s: the refusal = %q, want it to name Q9", name, m)
		}
	case "a question named twice":
		if m := d.Error.Message; !strings.Contains(m, "Q1 is named twice") {
			t.Errorf("%s: the refusal = %q, want it to name Q1", name, m)
		}
	}
	if sent := f.notices.sent(); len(sent) != 0 {
		t.Errorf("%s: a refused reply sent %d posts", name, len(sent))
	}
}

// The same questions in another order are the same answer: the names are read as a sorted set,
// so the links message, and the duplicate key built from its body, do not differ by order.
func TestQuestionNamesAreASortedSet(t *testing.T) {
	for text, want := range map[string][]int64{
		"Q12 Q15":    {12, 15},
		"Q15,Q12":    {12, 15},
		"Q15\nQ12\t": {12, 15},
		"Q3":         {3},
	} {
		got, ok := questionNames(text)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("questionNames(%q) = %v %v, want %v", text, got, ok, want)
		}
	}
	for _, text := range []string{"", "Q12;Q15", "Q12 and Q15", "q12", "Q012", "Q0", "Q+1", "12"} {
		if got, ok := questionNames(text); ok {
			t.Errorf("questionNames(%q) = %v, want a refusal", text, got)
		}
	}
}

// reply to a post in Q<n>'s thread: the answer alone, no link-back.
func TestReplyInTheThreadSendsNoLinkBack(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanThreadEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv), startWall+1)
	if a := w.reply(wire.ReplyArgs{ID: evID(qHumanThreadEv)}, new("Done.")); a.d.Error != nil || a.out.kinds() != "sent" {
		t.Fatalf("reply = %v, records %s", a.d.Error, a.out.kinds())
	}
}

// Issue 118: a reply to a human's post in a closed question's thread is a thread post of that
// question, whether the post came after the close or before it.
func TestReplyInAClosedQuestionsThreadStaysInTheThread(t *testing.T) {
	for _, tc := range []struct {
		name        string
		closeBefore bool
	}{{"post after the close", true}, {"post before the close", false}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			ops := tid(t, "ops")
			f := w.coordinating(ops, qHumanThreadEv)
			countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
			closeIt := func() {
				threadFold(t, f, ops, proto.ThreadPost{N: 1, Close: true, Note: true, Text: "Q1 closed."}, evID(qOwnEv+200), startWall+1)
			}
			if tc.closeBefore {
				closeIt()
			}
			humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv), startWall+2)
			if !tc.closeBefore {
				closeIt()
			}
			if q, ok := f.q.idx.Question(1); !ok || !q.Closed {
				t.Fatalf("Q1 = %+v, %v; want closed", q, ok)
			}
			if a := w.reply(wire.ReplyArgs{ID: evID(qHumanThreadEv)}, new("Done.")); a.d.Error != nil || a.out.kinds() != "sent" {
				t.Fatalf("reply = %v, records %s", a.d.Error, a.out.kinds())
			}
			s := sentContent(t, f, 0)
			if s.Rel.RelType != "m.thread" || s.Rel.EventID != evID(qOwnEv) || s.Thread.N != 1 {
				t.Errorf("the answer = %+v thread %+v, want a thread post of Q1 rooted at the question", s.Rel, s.Thread)
			}
		})
	}
}

// Issue 118: Q1 is closed last, after more closed questions than the index keeps, so the closed
// window drops it at once. A human's post in its thread, rooted at the question, is still answered
// in that thread, or refused by name; it is never posted outside the thread.
func TestReplyInATrimmedClosedQuestionsThreadIsNotPostedOutside(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qHumanThreadEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	for i := 2; i <= proto.MaxClosedQuestions+2; i++ {
		countQuestion(t, f, ops, evID(qOwnEv+1000+i), agent(ops, 1), startWall+int64(i))
		threadFold(t, f, ops, proto.ThreadPost{N: int64(i), Close: true, Note: true, Text: "closed."}, evID(qOwnEv+2000+i), startWall+int64(i))
	}
	threadFold(t, f, ops, proto.ThreadPost{N: 1, Close: true, Note: true, Text: "Q1 closed."}, evID(qOwnEv+200), startWall+500)
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv), startWall+501)
	f.setVerdict(evID(qOwnEv), proto.Verdict{
		Outcome: proto.Index, Event: proto.Event{ID: evID(qOwnEv), Sender: agent(ops, 1)},
		Content: proto.Content{Key: proto.KeyQuestion, Question: proto.Question{N: 1}},
	})
	if a := w.reply(wire.ReplyArgs{ID: evID(qHumanThreadEv)}, new("Done.")); a.d.Error != nil || a.out.kinds() != "sent" {
		t.Fatalf("reply = %v, records %s", a.d.Error, a.out.kinds())
	}
	s := sentContent(t, f, 0)
	if s.Rel.RelType != "m.thread" || s.Rel.EventID != evID(qOwnEv) || s.Thread.N != 1 {
		t.Errorf("the answer = %+v thread %+v, want a thread post of Q1 rooted at the question", s.Rel, s.Thread)
	}
}

// Issue 150: a human's post that is in no question thread is never answered by a direct reply.
// The reply is refused, by name, pointing at ask-human --re with the post's id, and sends
// nothing; a post a human made in a thread of their own, which no question holds, is the same.
func TestReplyToAPostInNoQuestionThreadIsRefusedNamingAskHuman(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qLooseEv, qLooseThreadEv)
	humanPost(t, f, ops, evID(qLooseEv), "about the docs", "", startWall)
	humanPost(t, f, ops, evID(qLooseThreadEv), "the licence part", evID(qLooseEv), startWall+1)
	for _, post := range []int{qLooseEv, qLooseThreadEv} {
		d := firstOf(w.reply(wire.ReplyArgs{ID: evID(post)}, new("Which question?")))
		refusedCode(t, "a reply to a post in no question thread", d, exits.CodeUsage)
		if m := d.Error.Message; !strings.Contains(m, "teamchat ask-human --re "+evID(post)) {
			t.Errorf("the refusal = %q, want it to name ask-human --re %s", m, evID(post))
		}
	}
	if sent := f.notices.sent(); len(sent) != 0 {
		t.Errorf("a refused reply sent %d posts", len(sent))
	}
}

// holdIn puts id in room alone: a re-fetch of it from another room is the homeserver's 404.
func (f *fakeTeam) holdIn(id, room string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.heldIn == nil {
		f.heldIn = map[string]string{}
	}
	f.heldIn[id] = room
}

func (f *fakeTeam) refetchRooms() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.refetchedFrom)
}

// R68 (Plan 00265, QR1): a coordinator's reply to a human post in questions that its store does
// not hold (delivered before a relaunch and gone from the ledger, or listed by `questions`) is
// looked up in main, then in questions, and answered in the post's thread, with one fetch of
// each room; not refused as "no item in main".
func TestR68ACoordinatorsReplyFindsAQuestionsPostItsLedgerLacks(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qHumanTopEv), "Q1: MIT", "", startWall+1)
	f.holdIn(evID(qHumanTopEv), proto.PurposeQuestions)
	a := w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv)}, new("Q1"))
	if a.d.Error != nil || a.out.kinds() != "sent" {
		t.Fatalf("reply = %v, records %s", a.d.Error, a.out.kinds())
	}
	if links := sentContent(t, f, 0); links.Thread.Link != evID(qOwnEv) || links.Rel.InReplyTo.EventID != evID(qHumanTopEv) {
		t.Errorf("the links = %+v, want them under the post, naming Q1", links.Rel)
	}
	if got, want := f.refetchRooms(), []string{proto.PurposeMain, proto.PurposeQuestions}; !slices.Equal(got, want) {
		t.Errorf("fetched from %v, want %v", got, want)
	}
}

// R68: an id in neither room is 23 for the coordinator, naming both rooms it looked in.
func TestR68AnIDInNeitherRoomNamesBoth(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	f.holdIn(evID(qLooseEv), proto.PurposeReports)
	d := firstOf(w.reply(wire.ReplyArgs{ID: evID(qLooseEv)}, new("x")))
	refusedCode(t, "an id in neither room", d, exits.CodeNotFound)
	if m := d.Error.Message; !strings.Contains(m, "in main or questions") {
		t.Errorf("the refusal = %q, want it to name both rooms", m)
	}
	// Main answers 404 and questions does not answer: 20, never a not-found.
	f.holdIn(evID(qLooseThreadEv), proto.PurposeQuestions)
	f.mu.Lock()
	f.refetchErrs = map[string]error{evID(qLooseThreadEv): errors.New("connection refused")}
	f.mu.Unlock()
	refusedCode(t, "questions unreachable", firstOf(w.reply(wire.ReplyArgs{ID: evID(qLooseThreadEv)}, new("x"))), exits.CodeUnreachable)
}

// R68 (QR1): a worker never asks questions: an id main does not have is 23, with no request to
// questions.
func TestR68AWorkersReplyNeverAsksQuestions(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.sending(ops)
	f.holdIn(evID(qHumanTopEv), proto.PurposeQuestions)
	refusedCode(t, "a worker's reply to a questions id", firstOf(w.reply(wire.ReplyArgs{ID: evID(qHumanTopEv)}, new("x"))), exits.CodeNotFound)
	if got := f.refetchRooms(); !slices.Equal(got, []string{proto.PurposeMain}) {
		t.Errorf("a worker fetched from %v, want main alone", got)
	}
}

// humanEdit attaches alice's edit id of her post original (A 7.5: no thread root of its own,
// `revises` the original) and gives the fake's refetch its verdict.
func humanEdit(t *testing.T, f *fakeTeam, ops paths.TeamID, id, original, body string, ts int64) {
	t.Helper()
	ev := proto.Event{ID: id, Type: proto.MessageType, Sender: alice(ops), OriginTs: ts}
	h := proto.Human{Body: body, Revises: original}
	f.q.mu.Lock()
	f.q.idx.Attach(ev, h)
	f.q.mu.Unlock()
	f.setVerdict(id, proto.Verdict{Outcome: proto.Deliver, Kind: proto.KindHuman, Class: proto.SenderHuman, Event: ev, Human: h})
}

// R10 (Plan 00265): a human's edit is delivered under its own id, and a reply to that id answers
// the post it revises. The homeserver refuses a thread rooted at an edit (MSC3440, Tuwunel's
// check_nested_thread), so the reply's thread and in-reply-to are the original's, exactly as a
// reply to the original's id is: top level, in a human's thread, and attached to a question.
func TestReplyToAnEditAnswersTheOriginal(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops, qLooseEv, qLooseThreadEv, qLooseEditEv, qLooseThreadEditEv, qHumanTopEv, qHumanTopEditEv)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall)
	humanPost(t, f, ops, evID(qLooseEv), "about the docs", "", startWall)
	humanPost(t, f, ops, evID(qLooseThreadEv), "the licence part", evID(qLooseEv), startWall+1)
	humanEdit(t, f, ops, evID(qLooseEditEv), evID(qLooseEv), "about the docs site", startWall+2)
	humanEdit(t, f, ops, evID(qLooseThreadEditEv), evID(qLooseThreadEv), "the licence part, again", startWall+3)
	humanPost(t, f, ops, evID(qHumanTopEv), "Q1: MIT", "", startWall+4)
	humanEdit(t, f, ops, evID(qHumanTopEditEv), evID(qHumanTopEv), "Q1: MIT, please", startWall+5)

	// A post in no question thread is refused (issue 150), and the refusal names the original's id,
	// which is the post a question is opened for.
	for edit, original := range map[int]int{qLooseEditEv: qLooseEv, qLooseThreadEditEv: qLooseThreadEv} {
		d := firstOf(w.reply(wire.ReplyArgs{ID: evID(edit)}, new("Which question?")))
		refusedCode(t, "a reply to the edit of a post in no question thread", d, exits.CodeUsage)
		if m := d.Error.Message; !strings.Contains(m, "teamchat ask-human --re "+evID(original)) {
			t.Errorf("the refusal = %q, want it to name the original %s", m, evID(original))
		}
	}
	a := w.reply(wire.ReplyArgs{ID: evID(qHumanTopEditEv)}, new("Q1"))
	if a.d.Error != nil || a.out.kinds() != "sent" {
		t.Fatalf("reply to an attached post's edit = %v, records %s", a.d.Error, a.out.kinds())
	}
	if links := sentContent(t, f, 0); links.Rel.InReplyTo.EventID != evID(qHumanTopEv) {
		t.Errorf("the links %+v, want them under the original", links.Rel)
	}
}

// close (2.4): a quiet closing post, then the retitle of an own root; another seat's root is
// not edited and the record says retitled false. A closed question is 10 target.
func TestCloseRetitlesOnlyItsOwnRoot(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), startWall)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall+1)
	a := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1", "Q2"}}, nil)
	if a.d.Error != nil || a.out.kinds() != "sent,question,sent,sent,question" {
		t.Fatalf("close = %v, records %s", a.d.Error, a.out.kinds())
	}
	closing := sentContent(t, f, 0)
	if closing.MsgType != proto.MsgNotice || closing.Body != "Q1 closed." {
		t.Errorf("the closing post = %v", closing)
	}
	edit := sentContent(t, f, 2)
	if edit.Rel.RelType != "m.replace" || edit.Rel.EventID != evID(qOwnEv) || !strings.HasPrefix(edit.NewContent.Body, "Q2 "+proto.ClosedTitle) {
		t.Errorf("the retitle = %v", edit)
	}
	qs := recordsOf[records.Question](a)
	if qs[0].Retitled == nil || *qs[0].Retitled || qs[1].Retitled == nil || !*qs[1].Retitled || qs[0].State != proto.QuestionClosed {
		t.Errorf("the records = %+v", qs)
	}
	refusedCode(t, "closed", firstOf(w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil)), exits.CodeTarget)
	sends := len(f.notices.sent())
	refusedCode(t, "one unknown", firstOf(w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q3", "Q9"}}, nil)), exits.CodeNotFound)
	if len(f.notices.sent()) != sends {
		t.Error("close sent before every name was judged")
	}
}

// Issue 162: a close that cannot complete leaves the state as it was. The closed marker is
// prefixed to the headline, which the form caps at proto.MaxHeadline code points, so a headline
// the marker does not fit after is refused before the closing post, naming how to shorten it; one
// that fits still closes, at the limit.
func TestCloseRefusesAHeadlineTheClosedMarkerDoesNotFitBeforeAnythingIsSent(t *testing.T) {
	fits := proto.MaxHeadline - utf8.RuneCountInString(proto.ClosedTitle)
	body := func(headline string) string {
		return headline + "\nContext: the site goes public.\nQuestion: MIT or CC-BY?\nWhy a human: decision on the licence"
	}
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestionText(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall, body(strings.Repeat("x", fits+1)))
	d := firstOf(w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil))
	if d.Error == nil {
		t.Fatal("a close whose marked headline passes the limit was accepted")
	}
	if m := d.Error.Message; !strings.Contains(m, "Q1") || !strings.Contains(m, "teamchat retitle") {
		t.Errorf("the refusal = %q, want it to name Q1 and teamchat retitle", m)
	}
	if sent := f.notices.sent(); len(sent) != 0 {
		t.Errorf("a refused close sent %d posts: the state was changed", len(sent))
	}
	w2 := buildWorld(t, state.DeliverySocket, func(*Config) {}, func(*Engine) {})
	f2 := w2.coordinating(ops)
	countQuestionText(t, f2, ops, evID(qOwnEv), agent(ops, 1), startWall, body(strings.Repeat("x", fits)))
	if a := w2.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil); a.d.Error != nil {
		t.Errorf("a headline that fits with the marker was refused: %v", a.d.Error)
	}
}

// reopen: a quiet reopening post, then the retitle back of an own root (the closed prefix gone);
// another seat's root is not edited and the record says retitled false. An open question is
// 10 target and an unknown one 12 not found.
func TestReopenRetitlesOnlyItsOwnRoot(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), startWall)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall+1)
	refusedCode(t, "open", firstOf(w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q2"}, nil)), exits.CodeTarget)
	if a := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1", "Q2"}}, nil); a.d.Error != nil {
		t.Fatalf("close = %v", a.d.Error)
	}
	sent := len(f.notices.sent())
	a := w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q2"}, nil)
	if a.d.Error != nil || a.out.kinds() != "sent,sent,question" {
		t.Fatalf("reopen = %v, records %s", a.d.Error, a.out.kinds())
	}
	reopening := sentContent(t, f, sent)
	if reopening.MsgType != proto.MsgNotice || reopening.Body != "Q2 reopened." {
		t.Errorf("the reopening post = %v", reopening)
	}
	edit := sentContent(t, f, sent+1)
	if edit.Rel.RelType != "m.replace" || edit.Rel.EventID != evID(qOwnEv) || strings.Contains(edit.NewContent.Body, proto.ClosedTitle) {
		t.Errorf("the retitle back = %v", edit)
	}
	qs := recordsOf[records.Question](a)
	if len(qs) != 1 || qs[0].Retitled == nil || !*qs[0].Retitled || qs[0].State == proto.QuestionClosed {
		t.Errorf("the record = %+v", qs)
	}
	other := w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, nil)
	if qs := recordsOf[records.Question](other); other.d.Error != nil || len(qs) != 1 || qs[0].Retitled == nil || *qs[0].Retitled {
		t.Errorf("another seat's root: %v %+v", other.d.Error, qs)
	}
	refusedCode(t, "reopened already", firstOf(w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q2"}, nil)), exits.CodeTarget)
	refusedCode(t, "unknown", firstOf(w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q9"}, nil)), exits.CodeNotFound)
}

// retitle (2.5): the new headline on an own root; another seat's root is 10 target.
func TestRetitle(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), startWall)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), startWall+1)
	refusedCode(t, "another seat's", firstOf(w.q(wire.OpRetitle, wire.RetitleArgs{Q: "Q1"}, new("New"))), exits.CodeTarget)
	a := w.q(wire.OpRetitle, wire.RetitleArgs{Q: "Q2"}, new("Docs licence, decided by Friday"))
	if a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("retitle = %v, records %s", a.d.Error, a.out.kinds())
	}
	edit := sentContent(t, f, 0)
	if edit.MsgType != proto.MsgNotice || !strings.HasPrefix(edit.NewContent.Body, "Q2 Docs licence, decided by Friday\n") {
		t.Errorf("the edit = %v", edit)
	}
	refusedCode(t, "Q9", firstOf(w.q(wire.OpRetitle, wire.RetitleArgs{Q: "Q9"}, new("x"))), exits.CodeNotFound)
}

// bump (2.7): a waiting question older than --min-age is bumped with a notifying post; an
// answered one and a young one are skipped with their reason.
func TestBumpSkipsAnsweredAndYoung(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	now := w.clk.WallMS()
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), now-7_200_000)
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), now-60_000)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), now-7_200_000)
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv+100), now-1000)
	a := w.q(wire.OpBump, wire.BumpArgs{Qs: []string{"Q1", "Q2", "Q3"}, MinAgeS: 3600}, nil)
	if a.d.Error != nil || a.out.kinds() != "sent,bump,bump,bump" {
		t.Fatalf("bump = %v, records %s", a.d.Error, a.out.kinds())
	}
	bs := recordsOf[records.Bump](a)
	if !bs[0].Bumped || bs[1].Why == nil || *bs[1].Why != records.BumpYoung || bs[2].Why == nil || *bs[2].Why != records.BumpAnswered {
		t.Errorf("the bump records = %+v", bs)
	}
	c := sentContent(t, f, 0)
	if c.MsgType != proto.MsgText || !strings.HasPrefix(c.Body, "Q1 still waiting: ") || c.Rel.EventID != evID(qOtherEv) {
		t.Errorf("the bump = %v", c)
	}
	w.clk.Advance(proto.DuplicateWindowMs * time.Millisecond)
	if a := w.q(wire.OpBump, wire.BumpArgs{Waiting: true, MinAgeS: 3600}, nil); a.out.kinds() != "sent,bump,bump" {
		t.Errorf("bump --waiting = %v, records %s", a.d.Error, a.out.kinds())
	}
}

// questions --waiting lists the waiting questions oldest first; --for the seat's; --digest
// posts one report to the reports room.
func TestQuestionsWaitingForAndDigest(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	now := w.clk.WallMS()
	countQuestion(t, f, ops, evID(qOwnEv), agent(ops, 1), now-60_000)
	countQuestion(t, f, ops, evID(qOwnEv+100), agent(ops, 1), now-7_200_000)
	countQuestion(t, f, ops, evID(qOwnEv+200), agent(ops, 1), now-1000)
	humanPost(t, f, ops, evID(qHumanThreadEv), "MIT", evID(qOwnEv+200), now-500)
	a := w.q(wire.OpQuestions, wire.QuestionsArgs{Waiting: true}, nil)
	qs := recordsOf[records.Question](a)
	if a.d.Error != nil || len(qs) != 2 || *qs[0].N != 2 || *qs[1].N != 1 {
		t.Fatalf("--waiting = %v, records %+v", a.d.Error, qs)
	}
	all := recordsOf[records.Question](w.q(wire.OpQuestions, wire.QuestionsArgs{}, nil))
	if len(all) != 3 {
		t.Errorf("questions = %+v", all)
	}
	if got := recordsOf[records.Question](w.q(wire.OpQuestions, wire.QuestionsArgs{For: new("repo.3")}, nil)); len(got) != 0 {
		t.Errorf("--for a seat no question names = %+v", got)
	}
	// The two waiting questions' threads are empty, so the digest opens each first (issue #506).
	d := w.q(wire.OpQuestions, wire.QuestionsArgs{Digest: true}, nil)
	if d.d.Error != nil || d.out.kinds() != "sent,sent,sent" {
		t.Fatalf("--digest = %v, records %s", d.d.Error, d.out.kinds())
	}
	body := sentContent(t, f, 2).Body
	if !strings.HasPrefix(body, "**Waiting on you: 2 questions**\n") || !strings.Contains(body, "Q2 (2h") || f.notices.sentRooms()[2] == qRoom {
		t.Errorf("the digest = %q to %v", body, f.notices.sentRooms())
	}
}

// A close whose caller stops waiting leaves its closing post in the outbox (issue #98): the
// question reads closed on the index at once, so the post must be held for the sender to retry,
// never dropped with the caller, and must reach the homeserver when the retry comes.
func TestACancelledCloseLeavesItsPostInTheOutbox(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), startWall)
	f.notices.mu.Lock()
	f.notices.sendErrs = []error{matrix.StatusError("PUT", "/send", 502, "")}
	f.notices.mu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	closed := make(chan answer, 1)
	go func() { closed <- w.request(ctx, wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil) }()
	w.awaitDue(retryHold)
	cancel()
	a := <-closed
	if a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("close = %v, records %s", a.d.Error, a.out.kinds())
	}
	if sent := recordsOf[records.Sent](a); sent[0].ID != nil || !sent[0].Queued {
		t.Fatalf("the closing post's sent = %+v, want it queued", sent[0])
	}
	if held := len(w.store(ops).Outbox.Sending); held != 1 {
		t.Fatalf("the outbox holds %d sends after the cancelled close, want the closing post", held)
	}
	// The index reads Q1 closed from the placement of the post still queued: a retry is not told
	// the close is settled (it is not), and posts nothing a second time (issue #98, Plan 00022).
	again := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil)
	if again.d.Error != nil || again.out.kinds() != "sent,question" {
		t.Fatalf("the retry of a queued close = %v, records %s, want it answered as queued", again.d.Error, again.out.kinds())
	}
	if sent := recordsOf[records.Sent](again); sent[0].ID != nil || !sent[0].Queued {
		t.Fatalf("the retry's sent = %+v, want it queued", sent[0])
	}
	if held := len(w.store(ops).Outbox.Sending); held != 1 {
		t.Fatalf("the outbox holds %d sends after the retry, want the one closing post and no second", held)
	}
	w.clk.Advance(retryHold)
	w.until(w.sendsLeft(ops))
	if body := sentContent(t, f, 0).Body; body != "Q1 closed." {
		t.Errorf("the post that reached the homeserver = %q, want the closing post", body)
	}
	if n := distinctTxns(f.notices.sent()); n != 1 {
		t.Errorf("%d distinct posts were sent, want the closing post once (its failed try and its retry share a txn)", n)
	}
	refusedCode(t, "closed once sent", firstOf(w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil)), exits.CodeTarget)
}

// distinctTxns is how many different posts the sends in txns made: a post tried again is sent
// again under its own txn, which the homeserver reads as one event.
func distinctTxns(txns []string) int {
	seen := map[string]bool{}
	for _, x := range txns {
		seen[x] = true
	}
	return len(seen)
}

// A reopen whose caller stops waiting leaves its post queued and the index reading the question
// open; a retry is not told the question is not closed (it is, to the homeserver), posts nothing a
// second time, and once the post is sent a further reopen is refused as before (issue #98).
func TestARetryOfAQueuedReopenAnswersQueued(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	ops := tid(t, "ops")
	f := w.coordinating(ops)
	countQuestion(t, f, ops, evID(qOtherEv), agent(ops, 3), startWall)
	if a := w.q(wire.OpClose, wire.CloseArgs{Qs: []string{"Q1"}}, nil); a.d.Error != nil {
		t.Fatalf("close = %v", a.d.Error)
	}
	f.notices.mu.Lock()
	f.notices.sendErrs = []error{matrix.StatusError("PUT", "/send", 502, "")}
	f.notices.mu.Unlock()
	ctx, cancel := context.WithCancel(t.Context())
	reopened := make(chan answer, 1)
	go func() { reopened <- w.request(ctx, wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, nil) }()
	w.awaitDue(retryHold)
	cancel()
	if a := <-reopened; a.d.Error != nil || a.out.kinds() != "sent,question" {
		t.Fatalf("reopen = %v, records %s", a.d.Error, a.out.kinds())
	}
	if held := len(w.store(ops).Outbox.Sending); held != 1 {
		t.Fatalf("the outbox holds %d sends after the cancelled reopen, want the reopening post", held)
	}
	again := w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, nil)
	if again.d.Error != nil || again.out.kinds() != "sent,question" {
		t.Fatalf("the retry of a queued reopen = %v, records %s, want it answered as queued", again.d.Error, again.out.kinds())
	}
	if sent := recordsOf[records.Sent](again); sent[0].ID != nil || !sent[0].Queued {
		t.Fatalf("the retry's sent = %+v, want it queued", sent[0])
	}
	if held := len(w.store(ops).Outbox.Sending); held != 1 {
		t.Fatalf("the outbox holds %d sends after the retry, want the one reopening post and no second", held)
	}
	w.clk.Advance(retryHold)
	w.until(w.sendsLeft(ops))
	if n := distinctTxns(f.notices.sent()); n != 2 {
		t.Errorf("%d distinct posts were sent, want the close and the reopening once each", n)
	}
	refusedCode(t, "open once sent", firstOf(w.q(wire.OpReopen, wire.ReopenArgs{Q: "Q1"}, nil)), exits.CodeTarget)
}
