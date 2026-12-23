package proto

import (
	"encoding/json"
	"testing"
)

// Plan 00029, reviewer F3: the tracker key's four forms and its refused combinations are frozen
// as bytes in testdata/tracker, so the format cannot drift silently. `go test -update` rewrites
// them from these cases.

func trackerCorpusCase(t *testing.T, content string) json.RawMessage {
	t.Helper()
	if !json.Valid([]byte(content)) {
		t.Fatalf("not JSON: %s", content)
	}
	return json.RawMessage(content)
}

func TestTheTrackerFormsAreFrozenAsBytes(t *testing.T) {
	root := qid('a')
	for name, content := range map[string]string{
		"opening.json": trackerOpen(1, "Watch the release"),
		"post.json":    trackerThreadPost(1, root, ""),
		"close.json":   trackerThreadPost(1, root, `,"close":true`),
		"reopen.json":  trackerThreadPost(1, root, `,"reopen":true`),
	} {
		pinCorpus(t, "tracker/"+name, indented(t, trackerCorpusCase(t, content)))
		v, err := Parse([]byte(content))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if c, reason := DecodeContent(v, TrackerKeys); reason != "" || c.Key != KeyTracker {
			t.Errorf("%s: decoded as %q, refused %q", name, c.Key, reason)
		}
	}
}

func TestTheRefusedTrackerCombinationsAreFrozenAsBytes(t *testing.T) {
	root := qid('a')
	for name, content := range map[string]string{
		"close-and-reopen.json":     trackerThreadPost(1, root, `,"close":true,"reopen":true`),
		"close-on-opening.json":     trackerOpen(1, "Watch")[:len(trackerOpen(1, "Watch"))-2] + `,"close":true}}`,
		"wait.json":                 trackerThreadPost(1, root, `,"wait":true`),
		"why.json":                  trackerThreadPost(1, root, `,"why":"preference"`),
		"opening-wrong-prefix.json": `{"msgtype":"m.text","body":"Q1 Watch","teamchat.tracker":{"v":1,"n":1}}`,
	} {
		pinCorpus(t, "tracker/refused-"+name, indented(t, trackerCorpusCase(t, content)))
		v, err := Parse([]byte(content))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, reason := DecodeContent(v, TrackerKeys); reason == "" {
			t.Errorf("%s was accepted", name)
		}
	}
}
