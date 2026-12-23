package proto

import (
	"strings"
	"testing"
)

// Plan 00029, reader step (a): the T thread's name, its body form and its content key. A tracker
// is a thread of its own kind; the content key is `teamchat.tracker`, read only where the
// tracker keys are, and nothing in it can say "waiting".

func TestATrackerHasItsOwnName(t *testing.T) {
	if got := TrackerName(3); got != "T3" {
		t.Errorf("TrackerName(3) = %q, want T3", got)
	}
	if QuestionName(3) == TrackerName(3) {
		t.Error("a tracker and a question of the same number share a name")
	}
}

// A T name is no question name: every verb that takes a question (thread, bump, reopen, retitle,
// close, ask-human --re) checks its argument with ValidQuestion, so none of them can name a
// tracker, and a question number can never name one either way (Plan 00029, step e).
func TestNoQuestionVerbArgumentNamesATracker(t *testing.T) {
	for _, name := range []string{"T1", "t1", "T999", TrackerName(7)} {
		if ValidQuestion(name) {
			t.Errorf("%q is accepted as a question name", name)
		}
		if _, ok := ParseQuestion(name); ok {
			t.Errorf("%q parses as a question", name)
		}
	}
	if questionNumber("T3 Watch the release") != 0 {
		t.Error("a T body took a question's number by the prefix rule")
	}
}

func TestATrackerBodyNeedsItsOwnPrefixAndAHeadline(t *testing.T) {
	headline, err := TrackerForm(3, "T3 Watch the release\nMore.")
	if err != nil || headline != "Watch the release" {
		t.Fatalf("TrackerForm = %q, %v; want the first line without the name", headline, err)
	}
	for name, body := range map[string]string{
		"a question prefix":       "Q3 Watch the release",
		"another number":          "T4 Watch the release",
		"no space after the name": "T3Watch the release",
		"a blank headline":        "T3 \nMore.",
		"a headline over bound":   "T3 " + strings.Repeat("x", MaxHeadline+1),
		"a body over the bound":   "T3 Watch\n" + strings.Repeat("x", MaxQuestionBody),
	} {
		if _, err := TrackerForm(3, body); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestTheTrackerContentKeyDecodesStrictly(t *testing.T) {
	c := mustDecode(t, TrackerKeys, `{"body":"T3 Watch the release","teamchat.tracker":{"v":1,"n":3}}`)
	if c.Key != KeyTracker || c.Tracker.N != 3 {
		t.Fatalf("decoded key %q n %d, want %q 3", c.Key, c.Tracker.N, KeyTracker)
	}
	for name, json := range map[string]string{
		"no n":                  `{"body":"T3 Watch","teamchat.tracker":{"v":1}}`,
		"n zero":                `{"body":"T0 Watch","teamchat.tracker":{"v":1,"n":0}}`,
		"n beyond the largest":  `{"body":"T1 Watch","teamchat.tracker":{"v":1,"n":1000000}}`,
		"a question's body":     `{"body":"Q3 Watch","teamchat.tracker":{"v":1,"n":3}}`,
		"another number's body": `{"body":"T4 Watch","teamchat.tracker":{"v":1,"n":3}}`,
		"an unknown field":      `{"body":"T3 Watch","teamchat.tracker":{"v":1,"n":3,"why":"decision"}}`,
		"a waiting field":       `{"body":"T3 Watch","teamchat.tracker":{"v":1,"n":3,"waiting":true}}`,
		"a wrong version":       `{"body":"T3 Watch","teamchat.tracker":{"v":2,"n":3}}`,
		"a body over the bound": `{"body":"T3 ` + strings.Repeat("x", MaxQuestionBody) + `","teamchat.tracker":{"v":1,"n":3}}`,
	} {
		if _, reason := decode(t, TrackerKeys, json); reason == "" {
			t.Errorf("%s decoded", name)
		}
	}
}

// trackerThread is a tracker post in the thread of its opening post, as a question's thread posts
// are, with extra holding what goes inside the object after n.
func trackerThread(extra string) string {
	return `{"body":"an update","m.relates_to":{"rel_type":"m.thread","event_id":"` + pingEvent +
		`","is_falling_back":true,"m.in_reply_to":{"event_id":"` + replyEvent + `"}},"teamchat.tracker":{"v":1,"n":3` + extra + `}}`
}

func TestATrackerThreadPostCarriesItsNumberAndMayCloseOrReopen(t *testing.T) {
	plain := mustDecode(t, TrackerKeys, trackerThread(""))
	if plain.Relation.Kind != RelThread || plain.Tracker.N != 3 || plain.Tracker.Close || plain.Tracker.Reopen {
		t.Fatalf("a plain post decoded as %+v", plain.Tracker)
	}
	if c := mustDecode(t, TrackerKeys, trackerThread(`,"close":true`)); !c.Tracker.Close || c.Tracker.Reopen {
		t.Errorf("a closing post decoded as %+v", c.Tracker)
	}
	if c := mustDecode(t, TrackerKeys, trackerThread(`,"reopen":true`)); !c.Tracker.Reopen || c.Tracker.Close {
		t.Errorf("a reopening post decoded as %+v", c.Tracker)
	}
}

func TestTrackerPostKindsAreRefusedInTheWrongCombination(t *testing.T) {
	for name, json := range map[string]string{
		"close and reopen together": trackerThread(`,"close":true,"reopen":true`),
		"a close that is no bool":   trackerThread(`,"close":"yes"`),
		"a thread post with a wait": trackerThread(`,"wait":true`),
		"a close on an opening":     `{"body":"T3 Watch","teamchat.tracker":{"v":1,"n":3,"close":true}}`,
		"a reopen on an opening":    `{"body":"T3 Watch","teamchat.tracker":{"v":1,"n":3,"reopen":true}}`,
		"an empty thread body":      strings.Replace(trackerThread(""), `"an update"`, `""`, 1),
		"a reply instead of thread": `{"body":"x","m.relates_to":{"m.in_reply_to":{"event_id":"` + replyEvent + `"}},"teamchat.tracker":{"v":1,"n":3}}`,
	} {
		if _, reason := decode(t, TrackerKeys, json); reason == "" {
			t.Errorf("%s decoded", name)
		}
	}
}

func TestTheTrackerKeyIsReadOnlyWhereTheTrackerKeysAre(t *testing.T) {
	const tracker = `{"body":"T3 Watch","teamchat.tracker":{"v":1,"n":3}}`
	for name, keys := range map[string][]string{"question keys": QuestionKeys, "main keys": MainKeys, "report keys": ReportKeys} {
		if _, reason := decode(t, keys, tracker); reason == "" {
			t.Errorf("a tracker post decoded under the %s", name)
		}
	}
	if _, reason := decode(t, TrackerKeys, `{"body":"Q3 Which?","teamchat.question":{"v":1,"n":3}}`); reason == "" {
		t.Error("a question decoded under the tracker keys")
	}
}
