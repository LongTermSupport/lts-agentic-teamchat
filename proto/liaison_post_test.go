package proto

import "testing"

// askedByLiaison is the liaison's composer over the index asked builds: Q1 with its thread.
func askedByLiaison(t *testing.T) Composer {
	t.Helper()
	c := asked(t)
	c.Roster = withLiaison(c.Roster)
	c.Self = workerID
	return c
}

// Plan 00004 Task 1.5: the liaison's one post in the questions room is a quiet note in a question's
// thread: a notice that mentions nobody, in Q<n>'s thread, in the form the coordinator's own note takes.
func TestALiaisonPostsAQuietNoteInAQuestionsThread(t *testing.T) {
	c := askedByLiaison(t)
	out := mustSend(t)(c.Thread(ThreadPost{N: 1, Text: "The human is away until Monday.", Note: true}))
	if out.Purpose != PurposeQuestions {
		t.Fatalf("purpose = %q, want the questions room", out.Purpose)
	}
	if at(t, out.Content, "msgtype").Str() != MsgNotice || len(userIDs(t, out.Content)) != 0 {
		t.Errorf("a liaison's note is quiet: %s", out.Content.Compact())
	}
	if !at(t, out.Content, keyRelatesTo).Equal(InThread(qid('a'), qid('h'), true).Encode()) {
		t.Errorf("the note is not in Q1's thread: %s", at(t, out.Content, keyRelatesTo).Compact())
	}
	thread, ok := out.Content.Get(KeyThread)
	if !ok {
		t.Fatalf("the note lacks the thread object: %s", out.Content.Compact())
	}
	if _, waits := thread.Get("wait"); waits {
		t.Errorf("a liaison's note waits on the humans: %s", out.Content.Compact())
	}
}

// Everything but that note is refused to the liaison, naming the role: a post that waits, notifies,
// answers, closes or reopens would carry an authority the liaison has none of.
func TestALiaisonsThreadPostIsAQuietNoteOnly(t *testing.T) {
	cases := map[string]ThreadPost{
		"waits":       {N: 1, Text: "Anything?"},
		"no question": {Text: "hello", Note: true},
		"notify":      {N: 1, Text: "Wake them", Note: true, Notify: true},
		"close":       {N: 1, Text: "done", Note: true, Close: true},
		"reopen":      {N: 1, Note: true, Reopen: true},
		"answers":     {N: 1, Text: "yes", Note: true, Answers: qid('h')},
		"answers one": {Text: "yes", Answers: qid('u')},
		"replies to":  {N: 1, Text: "yes", Note: true, To: aliceID},
		"root":        {N: 1, Text: "yes", Note: true, Root: qid('a')},
	}
	for name, post := range cases {
		_, err := askedByLiaison(t).Thread(post)
		refusedWith(t, name, err, ReasonRole)
	}
}

// The liaison's other questions-room verbs stay refused to it: it asks, retitles and links back
// nothing, and a parked liaison posts nothing.
func TestALiaisonPostsNothingElseInQuestions(t *testing.T) {
	c := askedByLiaison(t)
	_, err := c.Question(QuestionPost{Text: goodQuestion})
	refusedWith(t, "a question", err, ReasonSender)
	_, err = c.LinkBack(LinkPost{N: 1, Post: qid('h'), Link: qid('c'), To: aliceID, Permalink: "p"})
	refusedWith(t, "a link-back", err, ReasonSender)
	_, err = c.Retitle(RetitlePost{N: 1, Headline: "x", Original: Event{ID: qid('a'), Sender: coordID}})
	refusedWith(t, "a retitle", err, ReasonSender)
	c.Roster.Members[workerID] = RosterMember{Role: RoleLiaison, HumanText: true, Parked: true}
	_, err = c.Thread(ThreadPost{N: 1, Text: "x", Note: true})
	refusedWith(t, "a parked liaison", err, ReasonSender)
}

// A liaison's note is no human word: the coordinator drops it, and the liaison itself folds it as
// nothing, so the post changes neither side's index.
func TestALiaisonsNoteIsDroppedByTheCoordinatorAndIgnoredByTheLiaison(t *testing.T) {
	c := askedByLiaison(t)
	out := mustSend(t)(c.Thread(ThreadPost{N: 1, Text: "The human is away.", Note: true}))
	raw := string(out.Content.Compact())

	coordinator := judge(t, coordID, PurposeQuestions)
	coordinator.Roster = withLiaison(coordinator.Roster)
	if v := coordinator.Judge(mustParse(t, event(workerID, 0, raw))); v.Outcome != Drop || v.Reason != ReasonSender {
		t.Errorf("the coordinator on a liaison's note: %v %q, want a drop for sender", v.Outcome, v.Reason)
	}
	liaison := judge(t, workerID, PurposeQuestions)
	liaison.Roster = withLiaison(liaison.Roster)
	if v := liaison.Judge(mustParse(t, event(workerID, 0, raw))); v.Outcome != Ignore {
		t.Errorf("the liaison on its own note: %v %q, want it ignored", v.Outcome, v.Reason)
	}
}

// No index folds what a liaison posts: a note replying to a human post would otherwise mark that
// post answered, and a liaison's question would take a number.
func TestNoIndexFoldsALiaisonsPost(t *testing.T) {
	c := askedByLiaison(t)
	note := mustSend(t)(c.Thread(ThreadPost{N: 1, Text: "The human is away.", Note: true}))
	question := questionPost(2, goodQuestion, "")
	for name, raw := range map[string]string{"note": string(note.Content.Compact()), "question": question} {
		j := judge(t, coordID, PurposeQuestions)
		j.Roster = withLiaison(j.Roster)
		v := j.Judge(mustParse(t, event(workerID, 0, raw)))
		if v.Outcome == Index || c.Questions.Feed(v) {
			t.Errorf("a liaison's %s was folded: %v %q", name, v.Outcome, v.Reason)
		}
	}
	q, ok := c.Questions.Question(1)
	if !ok || len(q.Unanswered) != 1 || c.Questions.Next() != 2 {
		t.Errorf("the index changed: Q1 unanswered %v, next %d", q.Unanswered, c.Questions.Next())
	}
}
