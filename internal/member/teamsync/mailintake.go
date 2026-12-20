package teamsync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// mailInRoom is the mail-in room when this member reads it: the declared room seat, with the room
// found joined and trusted.
func (s *sess) mailInRoom() (string, bool) {
	room := s.roster.Rooms.MailIn
	return room, room != "" && s.roster.Comms.KindOf(s.a.Self) == proto.KindRoomSeat && s.t.mailRead()
}

// mailJudge is the room seat's intake of an answer's mail-in events (Plan 00024 Task 1.6): each is
// judged as the judge's mail rule has it, in the room's own order, and the reader's mail is taken as
// a pending item of kind mail. It takes no more than the seat's cap leaves (state.MaxMailPending, less
// the rows already pending): the mail past it is not taken, only counted in the batch, and the
// events stay on the homeserver for the catch-up. No bounce is owed for mail, so none is built.
func (s *sess) mailJudge(ctx context.Context, j *judged, a answer) error {
	room, ok := s.mailInRoom()
	if !ok {
		return nil
	}
	up, present := a.resp.Join[room]
	switch {
	case present && len(up.Timeline.Events) > 0 && s.t.mailWaiting > 0:
		// Mail is held: a later mail is not taken before it. The catch-up reads the whole of
		// mail-in from the history and takes it in order, these events with the held ones.
		s.t.mailWaiting += int64(len(up.Timeline.Events))
		j.batch.MailHeld += int64(len(up.Timeline.Events))
	case present && len(up.Timeline.Events) > 0:
		jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: up.Timeline.Events, res: s.t.mres})
		if err != nil {
			return err
		}
		if len(jr.evs) > 0 {
			s.t.mailWaiting += s.takeMail(j, jr)
		}
	}
	if s.t.mailWaiting > 0 {
		return s.mailCatchUp(ctx, j, room)
	}
	return nil
}

// mailLogEveryMS is the least time between two log lines about the mail the room seat could not take:
// what an outsider steers the reader into posting is counted, and the count is told at most once in
// this time, so a flood fills no log however it is spread over passes.
const mailLogEveryMS = 60_000

// mailLog is the counts of refused and faulted mail not yet told, and when the next line is due.
type mailLog struct {
	dropped, faulted, dueMS int64
}

// note adds one pass's counts and answers the line due at now, "" when there is none yet.
func (m *mailLog) note(dropped, faulted, now int64) string {
	m.dropped, m.faulted = m.dropped+dropped, m.faulted+faulted
	if m.dropped+m.faulted == 0 || now < m.dueMS {
		return ""
	}
	line := fmt.Sprintf("mail-in: %d dropped, %d faulted since the last line", m.dropped, m.faulted)
	m.dropped, m.faulted, m.dueMS = 0, 0, now+mailLogEveryMS
	return line
}

// takeMail takes the verdicts of mail-in in order: a delivery while the cap leaves room, the rest of
// the deliveries as held (counted, in order, never skipped past), a drop as a counted drop, a fault
// as a count, a redaction as an admin's.
func (s *sess) takeMail(j *judged, jr roomJudged) (held int64) {
	free := state.MaxMailPending - jr.lk.view.MailPending
	for _, v := range jr.vs {
		switch v.Outcome {
		case proto.Deliver:
			if free <= 0 {
				j.batch.MailHeld++
				held++
				continue
			}
			free--
			j.batch.Items = append(j.batch.Items, team.Item{
				Pending: state.Pending{
					ID: v.Event.ID, Room: proto.PurposeMailIn, Item: records.KindMail, SentMS: v.Event.OriginTs, From: v.Event.Sender,
				},
				Verdict: v,
			})
		case proto.Drop:
			j.batch.Counts.Drop(v.Reason)
			j.mailDropped++
		case proto.Ignore:
			if v.Reason != proto.IgnoreSeen {
				j.batch.Counts.Ignored++
			}
		case proto.Redact:
			j.batch.Redacts = append(j.batch.Redacts, v.Redacts)
			j.batch.Counts.Redacted++
		case proto.Fault:
			j.mailFaulted++
		}
	}
	return held
}

// mailRecheck is how long the sync waits while mail is held: the seat drains its pending mail
// without any sync event, so the catch-up looks again at this interval and not at the long-poll's.
const mailRecheck = 5 * time.Second

// pollFor is how long the next sync request waits for an event.
func (s *sess) pollFor() time.Duration {
	if s.t.mailWaiting > 0 {
		return mailRecheck
	}
	return longPoll
}

// mailCatchUpPages is how many pages of mail-in one pass reads backwards to find the mail the cap
// held: a backlog longer than this many pages is told in the log and not read, never half taken.
const mailCatchUpPages = 8

// mailCatchUp takes the mail the cap held, oldest first, once the seat is under the cap again. The
// sync position is shared with main and has moved past that mail, so it is read from mail-in's
// history: backwards from its head to the first event the store already holds, which is the newest
// mail taken, so no cursor is stored. A pass that stops short of that event takes nothing.
func (s *sess) mailCatchUp(ctx context.Context, j *judged, room string) error {
	t := s.t
	if slices.ContainsFunc(j.batch.Items, func(it team.Item) bool { return it.Pending.Item == records.KindMail }) {
		return nil
	}
	view, err := t.cfg.Engine.View(t.cfg.Team, nil, nil, s.roster)
	if err != nil {
		return err
	}
	if view.MailPending >= state.MaxMailPending {
		return nil
	}
	newest, reached, err := s.mailBackward(ctx, room)
	if err != nil {
		return err
	}
	if !reached {
		j.lines = append(j.lines, fmt.Sprintf("mail-in: more than %d pages of mail wait; none taken this pass", mailCatchUpPages))
		return nil
	}
	oldestFirst := make([]json.RawMessage, 0, len(newest))
	for i := len(newest) - 1; i >= 0; i-- {
		oldestFirst = append(oldestFirst, newest[i])
	}
	if len(oldestFirst) == 0 {
		t.mailWaiting = 0
		return nil
	}
	jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: oldestFirst, res: t.mres})
	if err != nil {
		return err
	}
	t.mailWaiting = s.takeMail(j, jr)
	return nil
}

// mailBackward reads mail-in's reader mail from its head backwards, newest first, until a page holds
// an event the store has; it answers what it read before that event and whether it got there.
func (s *sess) mailBackward(ctx context.Context, room string) ([]json.RawMessage, bool, error) {
	t := s.t
	var all []json.RawMessage
	from := ""
	for range mailCatchUpPages {
		page, err := s.c.Messages(ctx, room, matrix.MessagesRequest{
			From: from, Dir: matrix.Backward, Limit: pageSize,
			Types: []string{"m.room.message"}, Senders: []string{s.roster.Comms.Reader},
		})
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, 0, len(page.Chunk))
		for _, raw := range page.Chunk {
			ids = append(ids, eventID(raw))
		}
		view, err := t.cfg.Engine.View(t.cfg.Team, ids, nil, s.roster)
		if err != nil {
			return nil, false, err
		}
		for _, raw := range page.Chunk {
			if view.Seen(eventID(raw)) {
				return all, true, nil
			}
			all = append(all, raw)
		}
		if page.End == "" {
			return all, true, nil
		}
		if page.End == from {
			return nil, false, errors.New("teamsync: a page of mail-in's history did not move: its end is the token it was read from")
		}
		from = page.End
	}
	return all, false, nil
}
