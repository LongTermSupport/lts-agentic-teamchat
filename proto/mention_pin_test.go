package proto

import (
	"slices"
	"strings"
	"testing"
)

// mentionOf is what a composed post says about the human: whether the formatted body ends in
// the human's pill and whether m.mentions names the human.
type mentionOf struct{ pill, mentioned bool }

func mentionIn(t *testing.T, content Value) mentionOf {
	t.Helper()
	pill := false
	if body, ok := content.Get(keyFormattedBody); ok {
		pill = strings.HasSuffix(body.Str(), alicePill)
	}
	return mentionOf{pill: pill, mentioned: slices.Contains(userIDs(t, content), aliceID)}
}

// TestMentionsPerVerb freezes which post notifies the human today (Plan 00015 Task 1.1): the
// pill and the human's m.mentions entry always go together, and only the quiet posts lack both.
func TestMentionsPerVerb(t *testing.T) {
	notifies, quiet := mentionOf{true, true}, mentionOf{}
	cases := map[string]struct {
		post func() (Outgoing, error)
		want mentionOf
	}{
		"say to a human": {func() (Outgoing, error) {
			return composer(t, workerID).Text(Text{To: []string{aliceID}, Text: "hello"}, "", "hello")
		}, notifies},
		"reply to a human": {func() (Outgoing, error) {
			return composer(t, workerID).Text(Text{To: []string{aliceID}, Text: "hello"}, qid('h'), "hello")
		}, notifies},
		"say to an agent": {func() (Outgoing, error) {
			return composer(t, workerID).Text(Text{To: []string{coordID}, Text: "hello"}, "", "hello")
		}, quiet},
		"ask-human": {func() (Outgoing, error) {
			return composer(t, coordID).Question(QuestionPost{Text: goodQuestion})
		}, notifies},
		"thread, waiting": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Text: "Relayed."})
		}, notifies},
		"thread --note": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Text: "Relayed.", Note: true})
		}, quiet},
		"thread reply to a human": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Answers: qid('h'), To: aliceID, Text: "Done."})
		}, notifies},
		"thread reply with no human": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Answers: qid('h'), Text: "Done."})
		}, quiet},
		"close": {func() (Outgoing, error) {
			return asked(t).Thread(ThreadPost{N: 1, Close: true})
		}, quiet},
		"link back": {func() (Outgoing, error) {
			return asked(t).LinkBack(LinkPost{N: 1, Post: qid('h'), Link: qid('c'), To: aliceID, Permalink: Permalink(questionsRoom, qid('c'))})
		}, notifies},
	}
	for name, tc := range cases {
		out, err := tc.post()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := mentionIn(t, out.Content); got != tc.want {
			t.Errorf("%s: pill and mention = %+v, want %+v: %s", name, got, tc.want, out.Content.Compact())
		}
	}
}
