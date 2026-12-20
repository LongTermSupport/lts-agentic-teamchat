package proto

import (
	"errors"
	"fmt"
	"slices"
)

// KeyMailNotice is the one typed event the comms room seat posts in main (Plan 00024 Task 1.6): that
// mail waits in mail-in. It carries the id of one mail-in event and a kind from a closed table, and
// nothing else, so the seat that reads attacker-steered text posts no words of its own where the
// coordinator reads. Only the declared room seat's is taken (a verdict's check, like an approval's),
// and one per mail-in event.
const KeyMailNotice = "teamchat.mail_notice"

// The kinds of a mail notice: new mail, mail that needs a human's approval, and mail the seat
// refused.
const (
	MailNew            = "new"
	MailApprovalNeeded = "approval-needed"
	MailRefused        = "refused"
)

// MailNoticeKinds is the closed table of a notice's kinds.
var MailNoticeKinds = []string{MailNew, MailApprovalNeeded, MailRefused}

// MailNotice is `teamchat.mail_notice`: Event is the mail-in event the notice is for.
type MailNotice struct {
	Event string
	Kind  string
}

// MailNoticeLine is the fixed line a notice of kind shows, as the event's body and as a reader
// shows it: built from the kind alone, never from mail.
func MailNoticeLine(kind string) string { return "mail waiting: " + kind }

func decodeMailNoticeObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	n := MailNotice{Event: f.str("event", true, ReasonSchema), Kind: f.str("kind", true, ReasonSchema)}
	if f.rule != "" || !onlyKeys(obj, "v", "event", "kind", "kit") || !ValidEventID(n.Event) || !slices.Contains(MailNoticeKinds, n.Kind) {
		return ReasonSchema
	}
	c.MailNotice = n
	return ""
}

// roomSeatSent is whether sender is the declared room seat of a team that declares the channel.
func (j Judge) roomSeatSent(sender string) bool {
	return j.Roster.Comms.RoomSeat != "" && sender == j.Roster.Comms.RoomSeat
}

// mailNotice is the verdict of main's agent event whose content is a mail notice, or that is the
// room seat's. The seat reads text an outsider steers, so the notice is the one thing taken from it,
// and a notice from any other sender is dropped: a code check against the declared seat, like an
// approval's. The notice is a fact for the acting coordinator, to be shown as its closed line and
// never as text, and nothing for every other member.
func (j Judge) mailNotice(v Verdict, fromSeat bool) Verdict {
	if !fromSeat || v.Content.Key != KeyMailNotice {
		return drop(v, ReasonSender)
	}
	if coord, open := j.Roster.Coordinator(); !open || coord != j.Self {
		return ignore(v, IgnoreNotAddressed)
	}
	v.Outcome = Fact
	return v
}

// MailNoticeContent is a notice's event content: quiet (`m.notice`, no mentions), its body the
// kind's fixed line, the typed object carrying the event id and the kind. It is refused when the
// event is no event id or the kind is not in the table, so no free text rides in it.
func MailNoticeContent(n MailNotice) (Value, error) {
	if !ValidEventID(n.Event) {
		return Value{}, errors.New("a mail notice names a mail-in event by its id")
	}
	if !slices.Contains(MailNoticeKinds, n.Kind) {
		return Value{}, fmt.Errorf("a mail notice's kind is one of %v", MailNoticeKinds)
	}
	obj := []Member{M("v", Int(WireMajor)), M("event", Str(n.Event)), M("kind", Str(n.Kind))}
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str(MailNoticeLine(n.Kind))), M(keyMentions, Obj()), M(KeyMailNotice, kitted(obj)))
	if _, err := decodeSent(content, MainKeys); err != nil {
		return Value{}, err
	}
	return content, nil
}
