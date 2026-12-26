package proto

import (
	"strings"
	"testing"
)

// Plan 00003 Task 3.3 unit 3a: a seat's link posts the keeper's model verdict to the meta room as an
// event of its own, so the kit announce, which carries the standby facts, stays as it is. The event
// is a quiet typed object carrying the version, the kit level and one bounded word.
func TestModelVerdictRoundTrips(t *testing.T) {
	content, err := ModelVerdictContent("below")
	if err != nil {
		t.Fatalf("ModelVerdictContent: %v", err)
	}
	c := mustDecode(t, MetaKeys, string(content.Compact()))
	if c.Key != KeyModelVerdict || c.Kit != KitLevel || c.ModelVerdict.State != "below" {
		t.Fatalf("decodes as %+v", c)
	}
	if len(at(t, content, keyMentions).Members()) != 0 || at(t, content, "msgtype").Str() != MsgNotice {
		t.Fatalf("the verdict event is not quiet: %s", content.Compact())
	}
}

// A word the decoder does not know is a valid event that decides nothing, so a defect in a verdict
// can never refuse a seat's other events; a word that is not a bounded lower-case word is refused.
func TestModelVerdictAWordNotKnownStaysValid(t *testing.T) {
	for _, word := range []string{"ok", "unverified", "below", "a-word-not-known"} {
		content, err := ModelVerdictContent(word)
		if err != nil {
			t.Fatalf("%q: %v", word, err)
		}
		if c := mustDecode(t, MetaKeys, string(content.Compact())); c.ModelVerdict.State != word {
			t.Errorf("%q decodes as %+v", word, c.ModelVerdict)
		}
	}
	for name, word := range map[string]string{
		"empty":     "",
		"upper":     "Below",
		"space":     "be low",
		"digit":     "1below",
		"too long":  strings.Repeat("a", MaxModelVerdictWord+1),
		"quote":     `be"low`,
		"backslash": `be\low`,
	} {
		if _, err := ModelVerdictContent(word); err == nil {
			t.Errorf("%s: the content was built", name)
		}
	}
}

func TestModelVerdictRefusesABadObject(t *testing.T) {
	for name, obj := range map[string]string{
		"no version":    `{"kit":2,"state":"ok"}`,
		"no kit":        `{"v":1,"state":"ok"}`,
		"kit zero":      `{"v":1,"kit":0,"state":"ok"}`,
		"no state":      `{"v":1,"kit":2}`,
		"unknown field": `{"v":1,"kit":2,"state":"ok","at":1}`,
		"state number":  `{"v":1,"kit":2,"state":1}`,
		"state null":    `{"v":1,"kit":2,"state":null}`,
		"state upper":   `{"v":1,"kit":2,"state":"OK"}`,
	} {
		content := `{"msgtype":"m.notice","body":"model verdict","m.mentions":{},"teamchat.model_verdict":` + obj + `}`
		if _, reason := decode(t, MetaKeys, content); reason != ReasonSchema {
			t.Errorf("%s: reason %q", name, reason)
		}
	}
}

// The meta room's judge takes a verdict from a coordinator or a worker and no one else, as it takes
// an announce, and decodes it onto its fault for the host's reader; a verdict outside the meta room
// is refused.
func TestVerdictMetaModelVerdict(t *testing.T) {
	content, err := ModelVerdictContent("below")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content.Compact())
	checkVerdicts(t, map[string]verdictCase{
		"by coordinator": {workerID, PurposeMeta, event(coordID, 0, text), Fault, "", ""},
		"by worker":      {coordID, PurposeMeta, event(workerID, 0, text), Fault, "", ""},
		"by human":       {workerID, PurposeMeta, event(aliceID, 0, text), Drop, ReasonRole, ""},
		"by admin":       {workerID, PurposeMeta, event(adminID, 0, text), Drop, ReasonRole, ""},
		"by probe":       {workerID, PurposeMeta, event(probeID, 0, text), Drop, ReasonRole, ""},
		"by parked":      {workerID, PurposeMeta, event(parkedID, 0, text), Drop, ReasonSender, ""},
		"in main":        {workerID, PurposeMain, event(coordID, 0, text), Drop, ReasonSchema, ""},
	})
	v := judge(t, coordID, PurposeMeta).Judge(mustParse(t, event(workerID, 0, text)))
	if v.Content.Key != KeyModelVerdict || v.Content.ModelVerdict.State != "below" {
		t.Errorf("the verdict on the fault = %+v", v.Content)
	}
}

// The meta room's keys are the five a member's link may post or read, in this order.
func TestMetaKeysCarryTheModelVerdict(t *testing.T) {
	if got := MetaKeys[len(MetaKeys)-1]; got != KeyModelVerdict {
		t.Fatalf("the last meta key is %q", got)
	}
}
