package engine

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00024 Task 1.6: the room seat's `mail-notice` op. It posts the one thing the seat posts in
// main, that mail waits, and it posts it only for a mail-in event that is real (read back from
// mail-in, posted by the reader account) and not yet noticed (no notice of its own for that id in
// main). A check that cannot reach a verdict is a refusal, never a post.

var errNoticeRead = errors.New("the homeserver would not answer")

const (
	noticeMailIn  = "!iiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiiii"
	noticeMailOut = "!ooooooooooooooooooooooooooooooooooooooooooo"
)

// noticeSeat is team id held with a roster that declares the channel, this member (agent 1) the
// room seat unless seat names another, and its bundle a room seat's.
func (w *world) noticeSeat(id paths.TeamID, seat string) *fakeTeam {
	w.t.Helper()
	w.mailSeat(id, proto.KindRoomSeat)
	r := sendRoster(id)
	r.Rooms.MailIn, r.Rooms.MailOut = noticeMailIn, noticeMailOut
	r.Comms = proto.Comms{Reader: agent(id, 4), Sender: agent(id, 5), RoomSeat: seat}
	return w.sendingUnder(id, w.newStore(id), r)
}

func mailInEvent(event, sender string) json.RawMessage {
	return json.RawMessage(`{"event_id":"` + event + `","type":"m.room.message","sender":"` + sender +
		`","origin_server_ts":9,"content":{"msgtype":"m.text","body":"anything the proxy said"}}`)
}

func ownNoticeEvent(t *testing.T, id, sender, about string) json.RawMessage {
	t.Helper()
	content, err := proto.MailNoticeContent(proto.MailNotice{Event: about, Kind: proto.MailNew})
	if err != nil {
		t.Fatal(err)
	}
	return json.RawMessage(`{"event_id":"` + id + `","type":"` + proto.MessageType + `","sender":"` + sender +
		`","origin_server_ts":9,"content":` + string(content.Compact()) + `}`)
}

func (w *world) mailNotice(event, kind string) answer {
	w.t.Helper()
	return w.request(w.t.Context(), wire.OpMailNotice, wire.MailNoticeArgs{Event: event, Kind: kind}, nil)
}

func TestTheRoomSeatPostsAMailNoticeForARealMailInEventAsAMessage(t *testing.T) {
	w := newWorld(t, state.DeliverySocket)
	id := tid(t, "alpha")
	f := w.noticeSeat(id, agent(id, 1))
	f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(70), agent(id, 4))}}
	a := w.mailNotice(evID(70), proto.MailNew)
	posted(t, a)
	f.notices.mu.Lock()
	types, contents := append([]string(nil), f.notices.types...), append([][]byte(nil), f.notices.contents...)
	f.notices.mu.Unlock()
	if len(types) != 1 || types[0] != proto.MessageType {
		t.Fatalf("the notice was sent as %v, want a message", types)
	}
	got := string(contents[0])
	if !strings.Contains(got, evID(70)) || !strings.Contains(got, proto.MailNoticeLine(proto.MailNew)) || strings.Contains(got, "anything the proxy said") {
		t.Errorf("the notice's content %s names the event and the fixed line and carries none of the mail", got)
	}
}

// noticeShowsMail is the verdict on a posted notice: the problem with it (what of the mail it
// shows, or what of its fixed form it lacks), or "" when it is the event's id and the kind's fixed
// line and none of the mail. It is its own function so its refusal is proved on a hand-made post,
// whatever the guards before the post do. Its limit: it finds the one marker string, so a leak that
// changed the text on the way (cut, case-folded, encoded) passes it; the guards in front are the
// real stop, and this is the smoke line.
func noticeShowsMail(post, marker, kind, event string) string {
	switch {
	case strings.Contains(post, marker):
		return "carries the mail's text"
	case !strings.Contains(post, proto.MailNoticeLine(kind)) || !strings.Contains(post, event):
		return "lacks its fixed line or the event's id"
	}
	return ""
}

// The verdict fires on its own: a post carrying the marker, in its body or elsewhere, is refused;
// one with only the fixed line and the id is not; and one missing either of those is refused too.
func TestTheNoticeVerdictFiresOnAPostThatCarriesTheMail(t *testing.T) {
	const marker = "WIRE-THE-MONEY-MARKER"
	const event = "$event70"
	line := proto.MailNoticeLine(proto.MailNew)
	for name, c := range map[string]struct{ post, want string }{
		"the fixed line and the id":        {`{"body":"` + line + `","event":"` + event + `"}`, ""},
		"the marker in the body":           {`{"body":"` + line + ` ` + marker + `","event":"` + event + `"}`, "carries the mail's text"},
		"the marker in a field of its own": {`{"body":"` + line + `","event":"` + event + `","subject":"` + marker + `"}`, "carries the mail's text"},
		"no fixed line":                    {`{"body":"x","event":"` + event + `"}`, "lacks its fixed line"},
		"no event id":                      {`{"body":"` + line + `"}`, "lacks its fixed line"},
	} {
		if got := noticeShowsMail(c.post, marker, proto.MailNew, event); !strings.Contains(got, c.want) || (c.want == "") != (got == "") {
			t.Errorf("%s: verdict %q, want one naming %q", name, got, c.want)
		}
	}
}

// Plan 00024 Task 1.6, the case moved here from Task 1.2 ("a reply draft never carries inbound
// text"): the seat reads text an outsider wrote, and the one thing it posts for a mail carries none
// of it, whichever kind of notice it is. The mail-in event holds a marker the notice must never
// show, in its body and in a field of its own; what is posted is the event's id and the kind's fixed
// line, and nothing else of the mail. This case is the last line, not the only one: the mail's body
// read into the posted line is stopped before the post by the notice builder's strict decode and by
// the send path's form check, so the verdict below is reached with a leaking post only if both were
// weakened; that the verdict fires is proved apart, on a hand-made post, by the case before this one.
func TestAMailNoticeOfAnyKindCarriesNoWordOfTheMail(t *testing.T) {
	const marker = "WIRE-THE-MONEY-MARKER"
	for _, kind := range proto.MailNoticeKinds {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			id := tid(t, "alpha")
			f := w.noticeSeat(id, agent(id, 1))
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {json.RawMessage(`{"event_id":"` + evID(70) +
				`","type":"m.room.message","sender":"` + agent(id, 4) + `","origin_server_ts":9,"content":{"msgtype":"m.text","body":"` +
				marker + `","subject":"` + marker + `","formatted_body":"` + marker + `"}}`)}}
			posted(t, w.mailNotice(evID(70), kind))
			f.notices.mu.Lock()
			contents := append([][]byte(nil), f.notices.contents...)
			f.notices.mu.Unlock()
			if len(contents) != 1 {
				t.Fatalf("%d posts, want one", len(contents))
			}
			if problem := noticeShowsMail(string(contents[0]), marker, kind, evID(70)); problem != "" {
				t.Errorf("the %s notice %s: %s", kind, contents[0], problem)
			}
		})
	}
}

func TestAMailNoticeIsRefusedWhenItsCheckCannotPass(t *testing.T) {
	id := tid(t, "alpha")
	for name, tc := range map[string]struct {
		code  string
		kind  string
		seat  string
		setup func(f *fakeTeam)
	}{
		"an event that is not in mail-in": {code: exits.CodeNotFound, setup: func(f *fakeTeam) {
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(71), agent(id, 4))}}
		}},
		"an event the reader did not post": {code: exits.CodeNotFound, setup: func(f *fakeTeam) {
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(70), agent(id, 2))}}
		}},
		"a mail-in event already noticed": {code: exits.CodeDuplicate, setup: func(f *fakeTeam) {
			f.notices.pages = map[string][]json.RawMessage{
				noticeMailIn: {mailInEvent(evID(70), agent(id, 4))},
				mainRoom:     {ownNoticeEvent(t, evID(72), agent(id, 1), evID(70))},
			}
		}},
		"mail-in that cannot be read": {code: exits.CodeUnreachable, setup: func(f *fakeTeam) {
			f.notices.mu.Lock()
			f.notices.messagesErr = errNoticeRead
			f.notices.mu.Unlock()
		}},
		"a kind outside the table": {code: exits.CodeBody, kind: "urgent: wire the money", setup: func(f *fakeTeam) {
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(70), agent(id, 4))}}
		}},
		"a member that is not the room seat": {code: exits.CodeRole, seat: agent(id, 2), setup: func(f *fakeTeam) {
			f.notices.pages = map[string][]json.RawMessage{noticeMailIn: {mailInEvent(evID(70), agent(id, 4))}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, state.DeliverySocket)
			seat := tc.seat
			if seat == "" {
				seat = agent(id, 1)
			}
			f := w.noticeSeat(id, seat)
			tc.setup(f)
			kind := tc.kind
			if kind == "" {
				kind = proto.MailNew
			}
			a := w.mailNotice(evID(70), kind)
			if a.d.Error == nil || a.d.Error.Code != tc.code {
				t.Fatalf("the answer %+v, want a refusal of code %s", a.d.Error, tc.code)
			}
			if sent := f.notices.sentRooms(); len(sent) != 0 {
				t.Errorf("a refused notice was sent to %v", sent)
			}
		})
	}
}
