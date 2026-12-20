package engine

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	msgNoticeBad      exits.Template = "a mail notice names a mail-in event and a kind from its table: {}"
	msgNoticeNotSeat  exits.Template = "this member is not team {}'s room seat, so it posts no mail notice"
	msgNoticeNoRoster exits.Template = "team {}'s roster is not verified yet, so the room seat does not know its mail-in room; run status, and ask again once the team shows trusted"
	msgNoticeNoMailIn exits.Template = "team {}'s roster names no mail-in room, so there is no mail to give notice of"
	msgNoticeNotMail  exits.Template = "event {} is not a mail-in event posted by the team's reader account, so no notice is posted for it"
	msgNoticeRepeat   exits.Template = "a notice for mail-in event {} is already posted in main, and one notice is posted for each event"
	msgNoticeUnread   exits.Template = "the {} room could not be read to check the notice, so none is posted: {}"
)

// noticeCheckPages bounds each read a notice's checks make: a read that reaches it is no verdict,
// and a notice is not posted without one.
const noticeCheckPages = 5

// mailNotice is `mail-notice` (Plan 00024 Task 1.6): the room seat's one post in main, that mail
// waits in mail-in. It is the seat's alone, its arguments are an event id and a kind from a closed
// table (checked first, before anything is read), the event must be one the team's reader account
// posted in mail-in, and no notice of this seat's own in main may already name it: one notice per
// mail-in event, so mail the proxy steers cannot flood main. A check that cannot reach a verdict is
// a refusal, never a post.
func (e *Engine) mailNotice(ctx context.Context, a wire.MailNoticeArgs, out RecordWriter) wire.Done {
	n := proto.MailNotice{Event: a.Event, Kind: a.Kind}
	if _, err := proto.MailNoticeContent(n); err != nil {
		return doneOf(exits.New(exits.CodeBody, a.Team, msgNoticeBad, exits.Words(err.Error())))
	}
	st, err := e.noticeTeam(ctx, a.Team)
	if err != nil {
		return doneOf(err)
	}
	if err := checkNoticeIsNew(ctx, st, n.Event); err != nil {
		return doneOf(err)
	}
	return e.send(ctx, st, state.SendMailNotice, func(c proto.Composer) (proto.Outgoing, error) {
		return c.MailNotice(n)
	}, out)
}

// noticeTeam is the team a notice goes to: the flag's, else the only team held, and the room seat's
// of it, its roster verified this run (a cached roster is not known to be current) and naming a
// mail-in room.
func (e *Engine) noticeTeam(ctx context.Context, flag *paths.TeamID) (sendTeam, error) {
	cands, err := e.candidates(ctx, flag)
	if err != nil {
		return sendTeam{}, err
	}
	if len(cands) > 1 {
		active := make([]cli.ActiveTeam, 0, len(cands))
		for _, c := range cands {
			active = append(active, cli.ActiveTeam{ID: c.id})
		}
		_, err := cli.ResolveTeam(nil, nil, active)
		return sendTeam{}, err
	}
	c := cands[0]
	r, have, verified := c.roster()
	switch {
	case !have || !verified:
		return sendTeam{}, exits.New(exits.CodeNotReady, &c.id, msgNoticeNoRoster, exits.Team(c.id))
	case r.Comms.RoomSeat == "" || r.Comms.RoomSeat != c.self:
		return sendTeam{}, exits.New(exits.CodeRole, &c.id, msgNoticeNotSeat, exits.Team(c.id))
	case r.Rooms.MailIn == "":
		return sendTeam{}, exits.New(exits.CodeNotReady, &c.id, msgNoticeNoMailIn, exits.Team(c.id))
	}
	return sendTeam{id: c.id, tm: c.tm, roster: r, self: c.self, anchors: c.anchors}, nil
}

// checkNoticeIsNew is the notice's two reads: the event is one the reader account posted in
// mail-in, and no notice of this seat's own in main names it.
func checkNoticeIsNew(ctx context.Context, st sendTeam, event string) error {
	notices := st.tm.Notices()
	isMail, err := readFinds(ctx, notices, st.roster.Rooms.MailIn, matrix.MessagesRequest{
		Dir: matrix.Backward, Limit: recoveryPage, Types: []string{proto.MessageType}, Senders: []string{st.roster.Comms.Reader},
	}, func(ev proto.Value) bool {
		// A server that ignores the filter gives other accounts' events too, so the event is checked
		// to be the reader's own message and not taken for being in the answer.
		return field(ev, "event_id").Str() == event && field(ev, "sender").Str() == st.roster.Comms.Reader &&
			field(ev, "type").Str() == proto.MessageType
	})
	if err != nil {
		return exits.New(exits.CodeUnreachable, &st.id, msgNoticeUnread, exits.Words(proto.PurposeMailIn), exits.Words(err.Error()))
	}
	if !isMail {
		return exits.New(exits.CodeNotFound, &st.id, msgNoticeNotMail, exits.Name(event))
	}
	noticed, err := readFinds(ctx, notices, st.anchors.MainRoom, matrix.MessagesRequest{
		Dir: matrix.Backward, Limit: recoveryPage, Types: []string{proto.MailNoticeType}, Senders: []string{st.self},
	}, func(ev proto.Value) bool {
		if field(ev, "sender").Str() != st.self || field(ev, "type").Str() != proto.MailNoticeType {
			return false
		}
		c, reason := proto.DecodeContent(field(ev, "content"), proto.MainKeys)
		return reason == "" && c.Key == proto.KeyMailNotice && c.MailNotice.Event == event
	})
	if err != nil {
		return exits.New(exits.CodeUnreachable, &st.id, msgNoticeUnread, exits.Words(proto.PurposeMain), exits.Words(err.Error()))
	}
	if noticed {
		return exits.New(exits.CodeDuplicate, &st.id, msgNoticeRepeat, exits.Name(event))
	}
	return nil
}

// readFinds is whether an event of room that match accepts is within noticeCheckPages pages of req.
// An event that does not parse is none that match would accept. A read that reaches the page cap or
// fails is the error: it reached no verdict.
func readFinds(ctx context.Context, n matrix.Pager, room string, req matrix.MessagesRequest, match func(proto.Value) bool) (bool, error) {
	found := false
	_, err := matrix.ReadPages(ctx, n, room, req, noticeCheckPages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			if ev, err := proto.Parse(raw); err == nil && match(ev) {
				found = true
				return true, nil
			}
		}
		return false, nil
	})
	return found, err
}
