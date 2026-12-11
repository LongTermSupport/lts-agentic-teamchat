package proto

import (
	"slices"
	"strings"
	"testing"
)

// noteRaw is a liaison's quiet note in Q1's thread, as the homeserver holds it.
func noteRaw(t *testing.T) string {
	t.Helper()
	out := mustSend(t)(askedByLiaison(t).Thread(ThreadPost{N: 1, Text: "The human is away.", Note: true}))
	return string(out.Content.Compact())
}

// indexedQ is Q<n> as the index keeps it.
func indexedQ(t *testing.T, x *QuestionIndex, n int64) IndexedQuestion {
	t.Helper()
	q, ok := x.Question(n)
	if !ok {
		t.Fatalf("no Q%d", n)
	}
	return q
}

// The note carries its own mark, so no judge needs the roster to know it: a roster that has since
// parked, removed or re-roled the liaison, or a replay under a newer roster, sees the same note.
func TestALiaisonNoteFeedsNoIndexWhateverTheRosterNow(t *testing.T) {
	raw := noteRaw(t)
	if !strings.Contains(raw, `"liaison":true`) {
		t.Fatalf("the note carries no liaison mark: %s", raw)
	}
	rosters := map[string]func(*Roster){
		"parked":       func(r *Roster) { r.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true} },
		"removed":      func(r *Roster) { delete(r.Members, workerID) },
		"now a worker": func(r *Roster) { r.Members[workerID] = RosterMember{Role: RoleWorker, HumanText: true} },
		"still seated": func(r *Roster) { *r = withLiaison(*r) },
	}
	for name, change := range rosters {
		c := askedByLiaison(t)
		before := indexedQ(t, c.Questions, 1)
		j := judge(t, coordID, PurposeQuestions)
		change(&j.Roster)
		v := j.Judge(mustParse(t, event(workerID, 0, raw)))
		if v.Outcome == Index || c.Questions.Feed(v) {
			t.Errorf("%s: the note was folded: %v %q", name, v.Outcome, v.Reason)
		}
		after := indexedQ(t, c.Questions, 1)
		if after.Latest != before.Latest || !slices.Equal(after.Unanswered, before.Unanswered) {
			t.Errorf("%s: the index changed: latest %q, was %q", name, after.Latest, before.Latest)
		}
	}
}

// A mark on anything but a plain note is no note: it does not decode.
func TestTheLiaisonMarkIsForAPlainNoteOnly(t *testing.T) {
	for name, extra := range map[string]string{"wait": `,"wait":true`, "close": `,"close":true`, "reopen": `,"reopen":true`} {
		raw := strings.Replace(noteRaw(t), `"liaison":true`, `"liaison":true`+extra, 1)
		if _, reason := DecodeContent(mustParse(t, raw), QuestionKeys); reason == "" {
			t.Errorf("a marked post that %ss decodes", name)
		}
	}
}

// A human who replies to the liaison's note, which no index holds: in the thread (Element's reply
// in a thread names the question's root) the post attaches to its question and is still waiting to be
// answered; at the top level, replying to the note alone, it is an unattached post the coordinator's
// own reply answers. Neither answers the question, and neither is lost.
func TestAHumanRepliesToALiaisonNote(t *testing.T) {
	c := asked(t)
	note := qid('n')
	inThread := Human{Body: "ok, thanks", ThreadRoot: qid('a'), ReplyTo: note}
	q, attached := c.Questions.Attach(Event{ID: qid('p'), Sender: aliceID, OriginTs: 5000}, inThread)
	if !attached || q.N != 1 || !slices.Contains(q.Unanswered, qid('p')) || q.Closed {
		t.Errorf("a reply in the thread: attached %v to Q%d, unanswered %v, closed %v", attached, q.N, q.Unanswered, q.Closed)
	}
	if n, seen := c.Questions.Attachment(qid('p')); !seen || n != 1 {
		t.Errorf("the thread reply is attached to Q%d (seen %v), want Q1", n, seen)
	}
	topLevel := Human{Body: "ok, thanks", ReplyTo: note}
	if _, attached := c.Questions.Attach(Event{ID: qid('q'), Sender: aliceID, OriginTs: 5100}, topLevel); attached {
		t.Error("a top-level reply to the note attached to a question")
	}
	listed := false
	for _, u := range c.Questions.Unattached() {
		listed = listed || u.ID == qid('q')
	}
	if n, seen := c.Questions.Attachment(qid('q')); !seen || n != 0 || !listed {
		t.Errorf("the top-level reply is lost: attachment %d (seen %v), listed unattached %v", n, seen, listed)
	}
}
