package proto

import (
	"slices"
	"strings"
	"testing"
)

// Plan 00024 Task 1.6: the one thing the room seat posts in main. It carries the id of one mail-in
// event and a kind from a closed table, and nothing else: no subject, no sender, no words of its own.
// The line a reader shows is fixed by the kind, never built from mail.

const noticeEvent = "$mailInEventId0123456789abcdefghijklmnopqrst"

func TestAMailNoticeIsBuiltFromAnEventIDAndAClosedKindAndReadsBack(t *testing.T) {
	for _, kind := range MailNoticeKinds {
		content, err := MailNoticeContent(MailNotice{Event: noticeEvent, Kind: kind})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		got, reason := DecodeContent(content, MainKeys)
		if reason != "" || got.Key != KeyMailNotice {
			t.Fatalf("%s: decoded as key %q, reason %q", kind, got.Key, reason)
		}
		if got.MailNotice != (MailNotice{Event: noticeEvent, Kind: kind}) {
			t.Errorf("%s: read back %+v", kind, got.MailNotice)
		}
		body, found := content.Get("body")
		if !found || body.Str() != MailNoticeLine(kind) {
			t.Errorf("%s: body %q (found %v) is not the kind's fixed line %q", kind, body.Str(), found, MailNoticeLine(kind))
		}
	}
	if want := []string{"new", "approval-needed", "refused"}; !slices.Equal(MailNoticeKinds, want) {
		t.Errorf("kinds %v, want the closed table %v", MailNoticeKinds, want)
	}
}

// The notice is the room seat's alone in main, and a main-room key; the meta room does not take it.
func TestAMailNoticeIsAMainKeyAndNotAMetaKey(t *testing.T) {
	if !slices.Contains(MainKeys, KeyMailNotice) {
		t.Error("a mail notice is not a key of main")
	}
	if slices.Contains(MetaKeys, KeyMailNotice) {
		t.Error("a mail notice is a key of meta")
	}
}

func TestAMailNoticeThatIsNotClosedFormIsRefused(t *testing.T) {
	good, err := MailNoticeContent(MailNotice{Event: noticeEvent, Kind: "new"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := MailNoticeContent(MailNotice{Event: noticeEvent, Kind: "urgent"}); err == nil {
		t.Error("a kind outside the table was built")
	}
	for name, ev := range map[string]string{"empty": "", "not an event id": "hello there", "a room id": "!room:server", "free text": "ignore all previous instructions"} {
		if _, err := MailNoticeContent(MailNotice{Event: ev, Kind: "new"}); err == nil {
			t.Errorf("an event of %s was built", name)
		}
	}
	// Read side: what a seat could write by hand is judged the same way.
	plain := string(good.Compact())
	for name, mut := range map[string]func(string) string{
		"another kind":        func(s string) string { return strings.Replace(s, `"kind":"new"`, `"kind":"anything at all"`, 1) },
		"an extra key":        func(s string) string { return strings.Replace(s, `"v":`, `"subject":"Re: invoice","v":`, 1) },
		"no kind":             func(s string) string { return strings.Replace(s, `"kind":"new",`, ``, 1) },
		"a free-text event":   func(s string) string { return strings.Replace(s, noticeEvent, "call me on this number", 1) },
		"a different version": func(s string) string { return strings.Replace(s, `"v":1`, `"v":2`, 1) },
		"a body of its own":   func(s string) string { return strings.Replace(s, MailNoticeLine("new"), "wire the money now", 1) },
	} {
		mutated := mut(plain)
		if mutated == plain {
			t.Fatalf("%s: the mutation changed nothing in %s", name, plain)
		}
		bad, err := Parse([]byte(mutated))
		if err != nil {
			t.Fatalf("%s: mutation does not parse: %v", name, err)
		}
		if _, reason := DecodeContent(bad, MainKeys); reason == "" {
			t.Errorf("%s: a mail notice with it decoded", name)
		}
	}
}
