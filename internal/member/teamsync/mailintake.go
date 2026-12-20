package teamsync

import (
	"context"
	"fmt"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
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
	if !present || len(up.Timeline.Events) == 0 {
		return nil
	}
	jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: up.Timeline.Events, res: s.t.mres})
	if err != nil || len(jr.evs) == 0 {
		return err
	}
	s.takeMail(j, jr)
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
func (s *sess) takeMail(j *judged, jr roomJudged) {
	free := state.MaxMailPending - jr.lk.view.MailPending
	for _, v := range jr.vs {
		switch v.Outcome {
		case proto.Deliver:
			if free <= 0 {
				j.batch.MailHeld++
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
}
