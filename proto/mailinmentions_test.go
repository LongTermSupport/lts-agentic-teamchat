package proto

import "testing"

// An empty `m.mentions` names nobody, and a sender states it so the homeserver's push rules read
// no mention from the text; it is the one key a mail may hold beside msgtype and body.
func TestAMailWithEmptyMentionsIsDelivered(t *testing.T) {
	j, roster := mailSeatJudge(t)
	v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, `{"msgtype":"m.text","body":"hello","m.mentions":{}}`)))
	if v.Outcome != Deliver || v.Kind != KindMail || v.MailBody != "hello" {
		t.Fatalf("%+v, want the mail delivered", v)
	}
}

func TestAMailThatMentionsIsDropped(t *testing.T) {
	j, roster := mailSeatJudge(t)
	for name, mentions := range map[string]string{
		"a user": `{"user_ids":["` + coordID + `"]}`, "the room": `{"room":true}`, "an empty list": `{"user_ids":[]}`,
		"null": `null`, "a list": `[]`, "a string": `""`,
	} {
		v := j.Judge(mustParse(t, mailPost(roster.Comms.Reader, `{"msgtype":"m.text","body":"hello","m.mentions":`+mentions+`}`)))
		if v.Outcome != Drop || v.Reason != ReasonSchema {
			t.Errorf("%s: %+v, want a drop for schema", name, v)
		}
	}
}
