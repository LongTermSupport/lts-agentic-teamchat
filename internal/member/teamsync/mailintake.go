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
	if !s.t.mailPager.started {
		s.t.mailPager.started = true
		s.t.mailPager.arrived++
	}
	up, present := a.resp.Join[room]
	switch {
	case present && up.Timeline.Limited:
		// The answer shows the newest of the room's events and says there are more before them: a
		// gap, and mail in it would be lost if the window were taken. None of the window is taken;
		// the catch-up reads the whole of the room from the history, in order, and takes it.
		n := int64(max(1, len(up.Timeline.Events)))
		s.t.mailPager.arrived += n
		j.batch.MailHeld += n
	case present && len(up.Timeline.Events) > 0 && s.t.mailPager.waiting() > 0:
		// Mail is held: a later mail is not taken before it. The catch-up reads the whole of
		// mail-in from the history and takes it in order, these events with the held ones.
		s.t.mailPager.arrived += int64(len(up.Timeline.Events))
		j.batch.MailHeld += int64(len(up.Timeline.Events))
	case present && len(up.Timeline.Events) > 0:
		jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: up.Timeline.Events, res: s.t.mres})
		if err != nil {
			return err
		}
		if len(jr.evs) > 0 {
			s.t.mailPager.arrived += s.takeMail(j, jr)
		}
	}
	if s.t.mailPager.waiting() > 0 {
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
	if s.t.mailPager.waiting() > 0 {
		return mailRecheck
	}
	if _, ok := s.mailInRoom(); ok && !s.t.mailPager.started {
		// The first pass with mail-in readable reads its history once; the sync may have no event
		// to bring that pass, so it is asked for soon.
		return mailRecheck
	}
	return longPoll
}

// mailBacklogMax is the most events of mail-in's history one backlog read holds in memory; a
// deeper backlog is told in the log, still on the homeserver, and read again from its head when more
// mail arrives.
const mailBacklogMax = 4096

// mailPager is where the catch-up has got to, in memory only: the paging position of a read in
// progress, what it has read so far (newest first), the mail read to the cursor and not yet taken
// (oldest first), and how many events arrived by sync, untaken, since the read began.
type mailPager struct {
	// started is whether this team has begun its first pass: that pass reads mail-in's history
	// once, for the mail a sync position can have passed while no seat was running.
	started bool
	// floorMS is the floor of the read in progress (mailFloor).
	floorMS int64
	reading bool
	// stuck is whether the last read passed what the seat holds (mailBacklogMax): the seat waits
	// for more mail before it reads again, and takes none out of order meanwhile.
	stuck   bool
	from    string
	read    []json.RawMessage
	ready   []json.RawMessage
	arrived int64
}

// waiting is how many mail the seat still has to take or find.
func (p *mailPager) waiting() int64 {
	n := int64(len(p.ready)) + p.arrived
	if p.reading || p.stuck {
		n++
	}
	return n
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
	p := &t.mailPager
	if p.stuck && p.arrived == 0 {
		// The last read passed what the seat holds; it reads again when more mail arrives, and until
		// then a mail that arrives is not taken before the older mail it waits behind.
		return nil
	}
	if len(p.ready) == 0 {
		if err := s.mailRead(ctx, j, room); err != nil {
			return err
		}
	}
	free := state.MaxMailPending - view.MailPending
	if len(p.ready) == 0 || free <= 0 {
		return nil
	}
	n := min(len(p.ready), free)
	taking := p.ready[:n]
	p.ready = p.ready[n:]
	jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: taking, res: t.mres})
	if err != nil {
		return err
	}
	p.arrived += s.takeMail(j, jr)
	return nil
}

// setMailBacklog records in the team's health whether the seat is stuck on a mail backlog deeper than
// it reads, which status shows.
func (t *Team) setMailBacklog(stuck bool) {
	t.setHealthIf(func(h team.Health) bool { return h.MailBacklog != stuck },
		func(h *team.Health) { h.MailBacklog = stuck })
}

// before is whether a raw event was sent before ms.
func before(raw json.RawMessage, ms int64) bool {
	v, err := proto.Parse(raw)
	return err == nil && originTs(v) < ms
}

// mailRead carries the read of mail-in's history on: backwards from its head, for at most
// mailCatchUpPages pages a pass, to the first event the store has. At that event what was read
// becomes the mail to take, oldest first; before it, the position is kept for the next pass.
func (s *sess) mailRead(ctx context.Context, j *judged, room string) error {
	t := s.t
	p := &t.mailPager
	if !p.reading {
		floor, err := s.mailFloor(ctx)
		if err != nil {
			return err
		}
		p.reading, p.stuck, p.from, p.read, p.arrived, p.floorMS = true, false, "", nil, 0, floor
	}
	for range t.mailPages {
		page, err := s.c.Messages(ctx, room, matrix.MessagesRequest{
			From: p.from, Dir: matrix.Backward, Limit: pageSize,
			Types: []string{"m.room.message"}, Senders: []string{s.roster.Comms.Reader},
		})
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(page.Chunk))
		for _, raw := range page.Chunk {
			ids = append(ids, eventID(raw))
		}
		view, err := t.cfg.Engine.View(t.cfg.Team, ids, nil, s.roster)
		if err != nil {
			return err
		}
		reached := page.End == ""
		for _, raw := range page.Chunk {
			if view.Seen(eventID(raw)) || before(raw, p.floorMS) {
				reached = true
				break
			}
			p.read = append(p.read, raw)
		}
		if limit := t.mailBacklogMax.Load(); int64(len(p.read)) > limit {
			j.lines = append(j.lines, fmt.Sprintf("mail-in: more than %d mail wait to be read; they stay on the homeserver and are read again from its head when more arrives", limit))
			t.setMailBacklog(true)
			*p = mailPager{started: true, stuck: true}
			return nil
		}
		if reached {
			t.setMailBacklog(false)
			for i := len(p.read) - 1; i >= 0; i-- {
				p.ready = append(p.ready, p.read[i])
			}
			p.reading, p.read = false, nil
			if len(p.ready) == 0 {
				p.arrived = 0
			}
			return nil
		}
		if page.End == p.from {
			return errors.New("teamsync: a page of mail-in's history did not move: its end is the token it was read from")
		}
		p.from = page.End
	}
	return nil
}

// mailFloorPages is how many pages of main's history one read of the floor goes back through.
const mailFloorPages = 8

// mailFloor is the time the room seat's declaration took effect, the floor of the mail it takes:
// the homeserver's time of the oldest roster event of the unbroken run, back from the newest, that
// names this seat as the room seat. Mail from before it was posted before the seat was declared and
// is never delivered; a roster that stopped naming the seat and then named it again moves the floor
// to the later declaration. It is read at every start of a catch-up and never stored.
func (s *sess) mailFloor(ctx context.Context) (int64, error) {
	floor := int64(-1)
	from := ""
	for range mailFloorPages {
		page, err := s.c.Messages(ctx, s.a.MainRoom, matrix.MessagesRequest{
			From: from, Dir: matrix.Backward, Limit: pageSize, Types: []string{proto.RosterType},
		})
		if err != nil {
			return 0, err
		}
		for _, raw := range page.Chunk {
			v, err := proto.Parse(raw)
			if err != nil {
				return floor, s.floorFound(floor)
			}
			content, ok := v.Get("content")
			if !ok {
				return floor, s.floorFound(floor)
			}
			r, err := proto.DecodeRoster(content, s.a.Server, s.a.Team, s.a.MainRoom)
			if err != nil || r.Comms.RoomSeat != s.a.Self {
				return floor, s.floorFound(floor)
			}
			floor = originTs(v)
		}
		if page.End == "" {
			return floor, s.floorFound(floor)
		}
		if page.End == from {
			return 0, errors.New("teamsync: a page of main's roster history did not move: its end is the token it was read from")
		}
		from = page.End
	}
	return 0, fmt.Errorf("teamsync: the room seat's declaration is more than %d pages back in main's roster history", mailFloorPages)
}

// floorFound is nil when a roster naming this seat was found, an error when none was.
func (s *sess) floorFound(floor int64) error {
	if floor < 0 {
		return errors.New("teamsync: no roster event in main's history names this seat as the room seat")
	}
	return nil
}
