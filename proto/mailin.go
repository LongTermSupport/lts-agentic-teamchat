package proto

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// KindMail is the kind of a delivered entry that is a mail the reader account posted in mail-in
// (Plan 00024 Task 1.6): text an outsider steers, so it is data, shown inside the fence and never a
// human's word, an address, a verb or a ping.
const KindMail = "MAIL"

// DecodeMail reads the reader's post in mail-in, and the judge holds it itself rather than trust
// the adapter's check: a plain text, `msgtype` and a string `body` and no other key (so an edit, a
// reply, a typed key and a media message are each refused, and an edit made after delivery is never
// delivered again), a body of 1 to MaxText bytes of valid UTF-8 with no control character (a
// newline included: the adapter posts a short string). The reason is `size` for a body past the cap
// and `schema` for anything else.
func DecodeMail(content Value) (string, string) {
	if content.kind != KindObject {
		return "", ReasonSchema
	}
	for _, m := range content.members {
		if m.Key != "msgtype" && m.Key != "body" {
			return "", ReasonSchema
		}
	}
	if msgtype(content) != MsgText {
		return "", ReasonSchema
	}
	f := readFields(content, ReasonSchema)
	body := f.str("body", true, ReasonSchema)
	switch {
	case f.rule != "":
		return "", ReasonSchema
	case len(body) > MaxText:
		return "", ReasonSize
	case body == "" || !utf8.ValidString(body) || strings.ContainsFunc(body, unicode.IsControl):
		return "", ReasonSchema
	}
	return body, ""
}

// mailIn is the room seat's rule in mail-in: the declared reader's post alone is read, and any other
// sender is dropped for it before a byte of the content is parsed; a body the strict decoder
// refuses is dropped with its reason; the rest is delivered as mail.
func (j Judge) mailIn(v Verdict) Verdict {
	if v.Event.Sender != j.Roster.Comms.Reader {
		return drop(v, ReasonSender)
	}
	body, reason := DecodeMail(v.Event.Content)
	if reason != "" {
		return drop(v, reason)
	}
	v.MailBody = body
	return deliver(v, KindMail)
}
