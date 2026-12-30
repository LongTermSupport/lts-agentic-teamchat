package proto

import "testing"

// Plan 00002 Task 1.6a: a link announces its kit level once at start, in the meta room, so the host
// can tell a standby that stands in from one on an older kit. The announce is a quiet typed object
// carrying nothing but the kit level every typed object carries.
func TestKitAnnounceRoundTrips(t *testing.T) {
	content, err := KitAnnounceContent()
	if err != nil {
		t.Fatalf("KitAnnounceContent: %v", err)
	}
	c := mustDecode(t, MetaKeys, string(content.Compact()))
	if c.Key != KeyKitAnnounce || c.Kit != KitLevel {
		t.Fatalf("decodes as %+v", c)
	}
	if len(at(t, content, keyMentions).Members()) != 0 || at(t, content, "msgtype").Str() != MsgNotice {
		t.Fatalf("the announce is not quiet: %s", content.Compact())
	}
}

// The meta room's judge takes an announce from a coordinator or a worker and no one else, and
// decodes it onto its fault for the host's reader; it is no message to anyone.
func TestVerdictMetaKitAnnounce(t *testing.T) {
	content, err := KitAnnounceContent()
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
		"in main":        {workerID, PurposeMain, event(coordID, 0, text), Drop, ReasonSchema, ""},
	})
	v := judge(t, workerID, PurposeMeta).Judge(mustParse(t, event(coordID, 0, text)))
	if v.Content.Key != KeyKitAnnounce || v.Content.Kit != KitLevel {
		t.Errorf("the announce on the fault = %+v", v.Content)
	}
}

func TestKitAnnounceRefusesABadObject(t *testing.T) {
	for name, obj := range map[string]string{
		"no version":    `{"kit":2}`,
		"no kit":        `{"v":1}`,
		"kit zero":      `{"v":1,"kit":0}`,
		"unknown field": `{"v":1,"kit":2,"at":1}`,
		"kit text":      `{"v":1,"kit":"2"}`,
	} {
		content := `{"msgtype":"m.notice","body":"kit","m.mentions":{},"teamchat.kit_announce":` + obj + `}`
		if _, reason := decode(t, MetaKeys, content); reason != ReasonSchema {
			t.Errorf("%s: reason %q", name, reason)
		}
	}
}
