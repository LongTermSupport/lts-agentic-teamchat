package proto

import (
	"strings"
	"testing"
)

// receiveAs is receive with the event given its own id, as a second post of the same room has.
func receiveAs(t *testing.T, out Outgoing, sender, receiver, id string) Verdict {
	t.Helper()
	raw := strings.Replace(event(sender, 0, string(out.Content.Compact())), replyEvent, id, 1)
	return judge(t, receiver, out.Purpose).Judge(mustParse(t, raw))
}

func heldQuestion(t *testing.T, x *QuestionIndex, n int64) IndexedQuestion {
	t.Helper()
	q, ok := x.Question(n)
	if !ok {
		t.Fatalf("Q%d is not indexed", n)
	}
	return q
}

// closedQ1 is asked's coordinator with Q1 closed by the coordinator's own post.
func closedQ1(t *testing.T) Composer {
	t.Helper()
	c := asked(t)
	out := mustSend(t)(c.Thread(ThreadPost{N: 1, Answers: qid('h'), Close: true}))
	if v := receive(t, out, coordID, coordID); v.Outcome != Index || !c.Questions.Feed(v) {
		t.Fatalf("the close was not folded: %v %q", v.Outcome, v.Reason)
	}
	if !heldQuestion(t, c.Questions, 1).Closed {
		t.Fatal("Q1 is not closed")
	}
	return c
}

func reopenPost(n int64, root, reply string) string {
	rel := `{"rel_type":"m.thread","event_id":"` + root + `","is_falling_back":false,"m.in_reply_to":{"event_id":"` + reply + `"}}`
	return `{"msgtype":"m.notice","body":"Q1 reopened.","m.relates_to":` + rel + `,"teamchat.thread":{"v":1,"n":1,"reopen":true}}`
}

func TestComposeReopenPostsAQuietNoteAndTheIndexOpensTheQuestion(t *testing.T) {
	c := closedQ1(t)
	out := mustSend(t)(c.Thread(ThreadPost{N: 1, Reopen: true}))
	if at(t, out.Content, "body").Str() != "Q1 reopened." || !at(t, out.Content, KeyThread, "reopen").Bool() {
		t.Errorf("a reopening post = %s", out.Content.Compact())
	}
	if at(t, out.Content, "msgtype").Str() != MsgNotice || len(userIDs(t, out.Content)) != 0 {
		t.Errorf("a reopen is quiet: %s", out.Content.Compact())
	}
	if v := receiveAs(t, out, coordID, coordID, qid('z')); v.Outcome != Index || !c.Questions.Feed(v) {
		t.Fatalf("the index did not take the reopen: %v %q", v.Outcome, v.Reason)
	}
	q := heldQuestion(t, c.Questions, 1)
	if q.Closed || q.State() == QuestionClosed {
		t.Errorf("Q1 after the reopen: %+v", q)
	}
	if got := c.Questions.Open(); got != 1 {
		t.Errorf("Open() = %d, want Q1 back as the one open question", got)
	}
}

// A human's reply into the closed thread stays unanswered across the reopen, which is what
// makes the question show again as waiting on the coordinator.
func TestAReopenKeepsTheHumansUnansweredPost(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(qid('c'), coordID, 8000, threadPost(1, qid('a'), qid('a'), true))
	if n := r.post(qid('p'), aliceID, 7000, humanPost("I think it should stay open", threadRel(qid('a')))); n != 1 {
		t.Fatalf("the human's post attached to Q%d, want Q1", n)
	}
	r.post(qid('r'), coordID, 6000, reopenPost(1, qid('a'), qid('a')))
	q := r.question(1)
	if q.Closed || q.UnansweredCount() != 1 {
		t.Errorf("Q1 after the reopen: closed %v, unanswered %d, want open with the post unanswered", q.Closed, q.UnansweredCount())
	}
}

func TestComposeReopenRefusesWhatIsNotClosed(t *testing.T) {
	c := asked(t)
	_, err := c.Thread(ThreadPost{N: 1, Reopen: true})
	refusedWith(t, "an open question", err, ReasonTarget)
	_, err = c.Thread(ThreadPost{N: 9, Reopen: true})
	refusedWith(t, "an unknown question", err, ReasonTarget)
	_, err = closedQ1(t).Thread(ThreadPost{N: 1, Reopen: true, Close: true})
	refusedWith(t, "reopen and close together", err, ReasonSchema)
	_, err = closedQ1(t).Thread(ThreadPost{Reopen: true})
	refusedWith(t, "reopen with no question", err, ReasonSchema)
}

func TestComposeReopenIsTheCoordinatorsAlone(t *testing.T) {
	c := closedQ1(t)
	c.Self = workerID
	_, err := c.Thread(ThreadPost{N: 1, Reopen: true})
	refusedWith(t, "a worker", err, ReasonRole)
}

func TestAPlacedReopenOpensTheQuestionBeforeItsEcho(t *testing.T) {
	r := newQuestionRoom(t, 0)
	r.post(qid('a'), coordID, 9000, questionPost(1, goodQuestion, ""))
	r.post(qid('c'), coordID, 8000, threadPost(1, qid('a'), qid('a'), true))
	if !r.question(1).Closed {
		t.Fatal("Q1 is not closed")
	}
	if err := r.index.PlaceThread("txn-r", coordID, PlacedThread{N: 1, Reopen: true, ReplyTo: qid('a')}); err != nil {
		t.Fatal(err)
	}
	if q := r.question(1); q.Closed {
		t.Errorf("a placed reopen left Q1 closed: %+v", q)
	}
	if st := r.index.State(); !st.Questions[0].Closed {
		t.Error("a provisional reopen reached the persisted state")
	}
}

func TestADecodedReopenIsAThreadFlagThatExcludesCloseWaitAndLink(t *testing.T) {
	good := reopenPost(1, qid('a'), qid('a'))
	both := `{"msgtype":"m.notice","body":"x","m.relates_to":` + threadRel(qid('a')) +
		`,"teamchat.thread":{"v":1,"n":1,"reopen":true,"wait":true}}`
	if c, reason := DecodeContent(mustParse(t, good), QuestionKeys); reason != "" || !c.Thread.Reopen {
		t.Errorf("a reopen: %q %+v", reason, c.Thread)
	}
	if _, reason := DecodeContent(mustParse(t, both), QuestionKeys); reason == "" {
		t.Error("a reopen that also waits was accepted")
	}
}
