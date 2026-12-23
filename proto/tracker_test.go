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
