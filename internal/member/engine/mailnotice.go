package engine

import (
	"context"
	"errors"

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
	if err := e.checkNoticeNotQueued(ctx, st.id, n.Event); err != nil {
		return doneOf(err)
	}
	if err := checkNoticeIsNew(ctx, st, n.Event); err != nil {
		return doneOf(err)
	}
	return e.send(ctx, st, state.SendMailNotice, func(c proto.Composer) (proto.Outgoing, error) {
		return c.MailNotice(n)
	}, out)
}

// checkNoticeNotQueued refuses a notice for a mail whose notice still waits to be posted, which
// main does not show yet.
func (e *Engine) checkNoticeNotQueued(ctx context.Context, id paths.TeamID, event string) error {
	queued := false
	var unread error
	if err := e.do(ctx, func() {
		h, ok := e.teams[id]
		if !ok || h.store == nil {
			return
		}
		for _, s := range h.store.Outbox.Sending {
			if s.Kind != state.SendMailNotice {
				continue
			}
			content, err := proto.Parse(s.Content)
			if err != nil {
				unread = err
				return
			}
			c, reason := proto.DecodeContent(content, proto.MainKeys)
			queued = queued || reason == "" && c.Key == proto.KeyMailNotice && c.MailNotice.Event == event
		}
	}); err != nil {
		return err
	}
	if unread != nil {
		return exits.New(exits.CodeStore, &id, msgNoticeUnread, exits.Words(proto.PurposeMain), exits.Words(unread.Error()))
	}
	if queued {
		return exits.New(exits.CodeDuplicate, &id, msgNoticeRepeat, exits.Name(event))
	}
	return nil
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

// checkNoticeIsNew is the notice's two checks: the event is one the reader account posted in
// mail-in, and no notice of this seat's own in main names it.
func checkNoticeIsNew(ctx context.Context, st sendTeam, event string) error {
	mailMS, err := mailTime(ctx, st, event)
	if err != nil {
		return err
	}
	noticed, err := noticedSince(ctx, st, event, mailMS)
	if err != nil {
		return exits.New(exits.CodeUnreachable, &st.id, msgNoticeUnread, exits.Words(proto.PurposeMain), exits.Words(err.Error()))
	}
	if noticed {
		return exits.New(exits.CodeDuplicate, &st.id, msgNoticeRepeat, exits.Name(event))
	}
	return nil
}

// mailTime is the server's time of the mail: the event, fetched by its id from mail-in, that the
// team's reader account posted as a message.
func mailTime(ctx context.Context, st sendTeam, event string) (int64, error) {
	unread := func(err error) error {
		return exits.New(exits.CodeUnreachable, &st.id, msgNoticeUnread,
			exits.Words(proto.PurposeMailIn), exits.Words(err.Error()))
	}
	notMail := exits.New(exits.CodeNotFound, &st.id, msgNoticeNotMail, exits.Name(event))
	raw, err := st.tm.Notices().GetEvent(ctx, st.roster.Rooms.MailIn, event)
	switch {
	case errors.Is(err, matrix.ErrNotFound):
		return 0, notMail
	case err != nil:
		return 0, unread(err)
	}
	ev, err := proto.Parse(raw)
	if err != nil {
		return 0, unread(err)
	}
	if field(ev, "event_id").Str() != event || field(ev, "sender").Str() != st.roster.Comms.Reader ||
		field(ev, "type").Str() != proto.MessageType {
		return 0, notMail
	}
	return field(ev, "origin_server_ts").Int(), nil
}

// noticedSince is whether a notice of this seat's own in main names the mail. Main is read back to
// the first event older than the mail by more than recoverySkewMS (the server's clock may step
// back), with no page bound: every notice since the mail is read, however many. An event that does
// not parse is no notice. A read that fails is the error: it reached no verdict.
func noticedSince(ctx context.Context, st sendTeam, event string, mailMS int64) (bool, error) {
	noticed := false
	req := matrix.MessagesRequest{
		Dir: matrix.Backward, Limit: recoveryPage,
		Types: []string{proto.MessageType}, Senders: []string{st.self},
	}
	visit := func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			ev, err := proto.Parse(raw)
			if err != nil {
				continue
			}
			if field(ev, "origin_server_ts").Int() < mailMS-recoverySkewMS {
				return true, nil
			}
			if field(ev, "sender").Str() != st.self || field(ev, "type").Str() != proto.MessageType {
				continue
			}
			c, reason := proto.DecodeContent(field(ev, "content"), proto.MainKeys)
			if reason == "" && c.Key == proto.KeyMailNotice && c.MailNotice.Event == event {
				noticed = true
				return true, nil
			}
		}
		return false, nil
	}
	_, err := matrix.ReadPages(ctx, st.tm.Notices(), st.anchors.MainRoom, req, matrix.NoPageCap, visit)
	return noticed, err
}
