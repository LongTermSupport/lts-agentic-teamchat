package proto

import (
	"strings"
	"testing"
)

// TestQuietPostsNameNoHuman is Plan 00015 Task 1.2: a Quiet post carries no pill and no human in
// m.mentions, and a control row shows the same post without it notifies; a quiet post is still
// a post the receiver delivers.
func TestQuietPostsNameNoHuman(t *testing.T) {
	notifies, quiet := mentionOf{true, true}, mentionOf{}
	cases := map[string]struct {
		post func(quiet bool) (Outgoing, error)
	}{
		"say": {func(q bool) (Outgoing, error) {
			return composer(t, workerID).Text(Text{To: []string{aliceID}, Text: "hello", Quiet: q}, "", "hello")
		}},
		"reply": {func(q bool) (Outgoing, error) {
			return composer(t, workerID).Text(Text{To: []string{aliceID}, Text: "hello", Quiet: q}, qid('h'), "hello")
		}},
		"thread reply to a human": {func(q bool) (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Answers: qid('h'), To: aliceID, Text: "Done.", Quiet: q})
		}},
		"link back": {func(q bool) (Outgoing, error) {
			return asked(t).LinkBack(LinkPost{N: 1, Post: qid('h'), Link: qid('c'), To: aliceID, Permalink: Permalink(questionsRoom, qid('c')), Quiet: q})
		}},
	}
	for name, tc := range cases {
		control, err := tc.post(false)
		if err != nil {
			t.Fatalf("%s control: %v", name, err)
		}
		if got := mentionIn(t, control.Content); got != notifies {
			t.Errorf("%s control: %+v, want %+v", name, got, notifies)
		}
		out, err := tc.post(true)
		if err != nil {
			t.Errorf("%s quiet: %v", name, err)
			continue
		}
		if got := mentionIn(t, out.Content); got != quiet {
			t.Errorf("%s quiet: %+v, want %+v: %s", name, got, quiet, out.Content.Compact())
		}
		if out.Purpose != control.Purpose {
			t.Errorf("%s quiet: purpose %q, want %q", name, out.Purpose, control.Purpose)
		}
	}
}

// A quiet say keeps the agent addressees' mentions, and is delivered.
func TestQuietTextKeepsTheAgentsMentioned(t *testing.T) {
	out := mustSend(t)(composer(t, workerID).Text(Text{To: []string{aliceID, coordID}, Text: "hi", Quiet: true}, "", "hi"))
	if got := userIDs(t, out.Content); len(got) != 1 || got[0] != coordID {
		t.Errorf("mentions = %v, want the coordinator alone", got)
	}
	if v := receive(t, out, workerID, coordID); v.Reason != "" {
		t.Errorf("a quiet post is dropped %q", v.Reason)
	}
}

// A note notifies only by choice (Notify): the pill and every human's mention.
func TestNotifyNote(t *testing.T) {
	out := mustSend(t)(asked(t).Thread(ThreadPost{N: 1, Text: "Relayed.", Note: true, Notify: true}))
	if got := mentionIn(t, out.Content); got != (mentionOf{true, true}) {
		t.Errorf("a notifying note = %+v: %s", got, out.Content.Compact())
	}
	if at(t, out.Content, "msgtype").Str() != MsgText {
		t.Errorf("a notifying note is m.text: %s", out.Content.Compact())
	}
	if _, ok := at(t, out.Content, KeyThread).Get("wait"); ok {
		t.Errorf("a note never waits: %s", out.Content.Compact())
	}
}

// Where a post awaits a human, or the flags contradict, the refusal names it.
func TestQuietRefusals(t *testing.T) {
	cases := map[string]struct {
		post func() (Outgoing, error)
		want string
	}{
		"ask-human": {func() (Outgoing, error) {
			return composer(t, coordID).Question(QuestionPost{Text: goodQuestion, Quiet: true})
		}, "--quiet"},
		"thread that waits": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Text: "Relayed.", Quiet: true})
		}, "--quiet"},
		"quiet and notify": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Text: "Relayed.", Note: true, Notify: true, Quiet: true})
		}, "--notify"},
		"notify without a note": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Text: "Relayed.", Notify: true})
		}, "--notify"},
		"notify on a close": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Close: true, Notify: true})
		}, "--notify"},
	}
	for name, tc := range cases {
		_, err := tc.post()
		if r := refusalOf(err); r != ReasonSchema {
			t.Errorf("%s: refused %q (%v), want %q", name, r, err, ReasonSchema)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %q does not name %s", name, err, tc.want)
		}
	}
}
