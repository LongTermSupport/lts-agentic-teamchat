package proto

import (
	"strings"
	"testing"
)

// mailPost is a post in mail-in with the given raw content.
func mailPost(sender, content string) string { return event(sender, 0, content) }

func mailSeatJudge(t *testing.T) (Judge, Roster) {
	t.Helper()
	roster := withComms(testRoster(t))
	j := judge(t, roster.Comms.RoomSeat, PurposeMailIn)
	j.Roster = roster
	return j, roster
}

// The reader's text in mail-in reaches the room seat as mail: the body as data, a kind of its own,
// never a human's word and never an address.
func TestTheReadersTextInMailInIsDeliveredToTheRoomSeatAsMail(t *testing.T) {
	j, roster := mailSeatJudge(t)
	v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, `{"msgtype":"m.text","body":"lunch at noon"}`)))
	if v.Outcome != Deliver || v.Kind != KindMail || v.MailBody != "lunch at noon" {
		t.Fatalf("the reader's text: %+v, want a delivery of kind %s with the body", v, KindMail)
	}
}

// Only the declared reader posts mail: anyone else's event is dropped for its sender before any of
// its content is read, so a wrongly invited account cannot reach the parser.
func TestAnythingButTheReadersPostInMailInIsDroppedForItsSender(t *testing.T) {
	j, roster := mailSeatJudge(t)
	for name, sender := range map[string]string{
		"the coordinator": coordID, "a human": aliceID, "the sender account": roster.Comms.Sender, "the admin": adminID,
	} {
		v := j.Judge(mustParse(t, mailPost(sender, `{"msgtype":"m.text","body":"hello"}`)))
		if v.Outcome != Drop || v.Reason != ReasonSender {
			t.Errorf("%s: %+v, want a drop for the sender", name, v)
		}
	}
}

// The judge holds the body itself and never trusts the adapter's check: a body the adapter would
// have refused is refused here, and so is anything beside a plain text (an edit, a typed key, a
// media type), since an edit after delivery must never be delivered again.
func TestTheJudgeRefusesWhatTheAdapterWouldHaveRefused(t *testing.T) {
	j, roster := mailSeatJudge(t)
	for name, tc := range map[string]struct{ content, reason string }{
		"a control character":      {`{"msgtype":"m.text","body":"a\u0001b"}`, ReasonSchema},
		"a newline":                {`{"msgtype":"m.text","body":"a\nb"}`, ReasonSchema},
		"an escape":                {`{"msgtype":"m.text","body":"a\u001b[2Jb"}`, ReasonSchema},
		"an empty body":            {`{"msgtype":"m.text","body":""}`, ReasonSchema},
		"a body too long":          {`{"msgtype":"m.text","body":"` + strings.Repeat("a", MaxText+1) + `"}`, ReasonSize},
		"a body that is no string": {`{"msgtype":"m.text","body":5}`, ReasonSchema},
		"a media type":             {`{"msgtype":"m.image","body":"x.png"}`, ReasonSchema},
		"a typed key":              {`{"msgtype":"m.text","body":"hi","teamchat.text":{"text":"hi","to":[]}}`, ReasonSchema},
		"an edit":                  {`{"msgtype":"m.text","body":"* hi","m.new_content":{"msgtype":"m.text","body":"hi"},"m.relates_to":{"rel_type":"m.replace","event_id":"$` + strings.Repeat("o", 43) + `"}}`, ReasonSchema},
		"a reply":                  {`{"msgtype":"m.text","body":"hi","m.relates_to":{"m.in_reply_to":{"event_id":"$` + strings.Repeat("o", 43) + `"}}}`, ReasonSchema},
	} {
		v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, tc.content)))
		if v.Outcome == Deliver || v.Outcome == Fact {
			t.Errorf("%s: delivered: %+v", name, v)
			continue
		}
		if v.Outcome != Drop || v.Reason != tc.reason {
			t.Errorf("%s: %+v, want a drop for %s", name, v, tc.reason)
		}
	}
}

// A body at the cap is delivered whole; a redaction is no message at all and is never a delivery.
func TestABodyAtTheCapIsDeliveredAndARedactionIsNothing(t *testing.T) {
	j, roster := mailSeatJudge(t)
	whole := strings.Repeat("a", MaxText)
	v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, `{"msgtype":"m.text","body":"`+whole+`"}`)))
	if v.Outcome != Deliver || v.MailBody != whole {
		t.Errorf("a body at the cap: %+v", v)
	}
	redaction := `{"type":"m.room.redaction","event_id":"$` + strings.Repeat("r", 43) + `","sender":"` + roster.Comms.Reader + `","origin_server_ts":1800000000000,"redacts":"$` + strings.Repeat("o", 43) + `","content":{}}`
	if v := j.Judge(mustParse(t, redaction)); v.Outcome == Deliver || v.Outcome == Fact {
		t.Errorf("a redaction: %+v, want nothing delivered", v)
	}
}

// Only the room seat is delivered mail: the reader account, which posts it, has no delivery of it,
// and a seat that does not read mail-in has none either (the read set).
func TestMailIsDeliveredToTheRoomSeatAlone(t *testing.T) {
	roster := withComms(testRoster(t))
	for name, self := range map[string]string{"the reader account": roster.Comms.Reader, "the coordinator": coordID} {
		j := judge(t, self, PurposeMailIn)
		j.Roster = roster
		v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, `{"msgtype":"m.text","body":"hello"}`)))
		if v.Outcome == Deliver || v.Outcome == Fact {
			t.Errorf("%s: %+v, want nothing delivered", name, v)
		}
	}
}
