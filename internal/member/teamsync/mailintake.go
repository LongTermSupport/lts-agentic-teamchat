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
	case present && up.Timeline.Limited:
		// The answer shows the newest of the room's events and says there are more before them: a
		// gap, and mail in it would be lost if the window were taken. None of the window is taken;
		// the catch-up reads the room forward from its cursor, in order, and takes it.
		n := int64(max(1, len(up.Timeline.Events)))
		s.t.mailPager.arrived += n
		j.batch.MailHeld += n
	case present && len(up.Timeline.Events) > 0 && s.t.mailPager.waiting() > 0:
		// Mail is held or not yet read: a later mail is not taken before it. The catch-up reads
		// mail-in forward from its cursor and takes it in order, these events with the others.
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
// as a count. A redaction in mail-in is nobody's to honour: the room's one reader posts, and nothing
// it redacts changes a mail taken, so the verdict is only counted.
func (s *sess) takeMail(j *judged, jr roomJudged) (held int64) {
	free := state.MaxMailPending - jr.lk.view.MailPending - mailTaken(j.batch)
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
			if s.refusedBefore(v.Event.ID) {
				continue
			}
			j.batch.Counts.Drop(v.Reason)
			j.mailDropped++
		case proto.Ignore:
			if v.Reason != proto.IgnoreSeen {
				j.batch.Counts.Ignored++
			}
		case proto.Redact:
			j.batch.Counts.Redacted++
		case proto.Fault:
			if s.refusedBefore(v.Event.ID) {
				continue
			}
			j.mailFaulted++
		}
	}
	return held
}

// refusedBefore is whether the intake has already met mail event id and refused it, and remembers it
// when it has not; an event with no id is never taken as met.
func (s *sess) refusedBefore(id string) bool {
	if id == "" {
		return false
	}
	if s.t.mailRefused.has(id) {
		return true
	}
	s.t.mailRefused.put(id, struct{}{})
	return false
}

// mailTaken is how many mail items a batch has already taken.
func mailTaken(b team.Batch) int {
	n := 0
	for _, it := range b.Items {
		if it.Pending.Item == records.KindMail {
			n++
		}
	}
	return n
}

// mailRecheck is how long the sync waits while mail is held: the seat drains its pending mail
// without any sync event, so the catch-up looks again at this interval and not at the long-poll's.
const mailRecheck = 5 * time.Second

// pollFor is how long the next sync request waits for an event.
func (s *sess) pollFor() time.Duration {
	if _, ok := s.mailInRoom(); ok && s.t.mailPager.waiting() > 0 {
		return mailRecheck
	}
	return longPoll
}

// mailPager is where the catch-up has got to, in memory only. The catch-up reads mail-in forward, a
// page at a time, from its cursor: the first read starts at the room's beginning and skips what the
// store holds and what is before the floor, so a seat that restarts finds its place again, and no read
// holds more than a page. A page is judged and taken as the cap leaves room, and the cursor moves on.
type mailPager struct {
	// floorMS is the floor of the room seat's mail (mailFloor), found once for the life of the process
	// and known once floorKnown.
	floorMS    int64
	floorKnown bool
	// from is the cursor: the token the next page is read from, "" for the room's beginning.
	from string
	// ready is the page read and not yet taken, oldest first.
	ready []json.RawMessage
	// caught is whether the cursor has reached the end of mail-in's history.
	caught bool
	// arrived is how many events came by sync, untaken, since the cursor last reached the end.
	arrived int64
}

// waiting is how many mail the seat still has to take or find: the page in hand, the events that
// arrived beyond the cursor, and the rest of the history while the cursor is not at its end.
func (p *mailPager) waiting() int64 {
	n := int64(len(p.ready)) + p.arrived
	if !p.caught {
		n++
	}
	return n
}

// mailCatchUpPages is how many pages of mail-in one pass reads at most: a long history is read over
// several passes, the cursor kept between them.
const mailCatchUpPages = 8

// mailCatchUp takes the mail the room seat has not taken, oldest first, while the cap leaves room.
// The sync position is shared with main and may have passed mail the cap held, or mail posted while
// no seat ran, so the history of mail-in is read forward from the cursor, and what it reads is judged
// as the intake judges it; the mail the store already holds is skipped by its id.
func (s *sess) mailCatchUp(ctx context.Context, j *judged, room string) error {
	t := s.t
	if mailTaken(j.batch) > 0 {
		return nil
	}
	if err := s.mailFloorKnown(ctx); err != nil {
		return err
	}
	p := &t.mailPager
	for range t.mailPages {
		view, err := t.cfg.Engine.View(t.cfg.Team, nil, nil, s.roster)
		if err != nil {
			return err
		}
		free := state.MaxMailPending - view.MailPending - mailTaken(j.batch)
		if free <= 0 {
			return nil
		}
		if len(p.ready) == 0 {
			if p.caught {
				p.arrived = 0
				if err := s.mailRead(ctx, room); err != nil {
					return err
				}
				if len(p.ready) == 0 {
					return nil
				}
			} else if err := s.mailRead(ctx, room); err != nil {
				return err
			}
		}
		n := min(len(p.ready), free)
		if n == 0 {
			continue
		}
		taking := p.ready[:n]
		p.ready = p.ready[n:]
		jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: taking, res: t.mres})
		if err != nil {
			return err
		}
		p.arrived += s.takeMail(j, jr)
	}
	return nil
}

// mailFloorKnown finds the floor once for the life of the process. A floor that cannot be found is a
// named health fault, shown by status, and the error that stops the pass; it clears when found.
func (s *sess) mailFloorKnown(ctx context.Context) error {
	p := &s.t.mailPager
	if p.floorKnown {
		return nil
	}
	floor, err := s.mailFloor(ctx)
	if err != nil {
		if errors.Is(err, errMailFloor) {
			s.t.setMailFault(err.Error())
		}
		return err
	}
	p.floorMS, p.floorKnown = floor, true
	s.t.setMailFault("")
	return nil
}

// setMailFault records in the team's health why the room seat cannot read its mail, "" for none.
func (t *Team) setMailFault(cause string) {
	t.setHealthIf(func(h team.Health) bool { return h.MailFault != cause },
		func(h *team.Health) { h.MailFault = cause })
}

// before is whether a raw event was sent before ms.
func before(raw json.RawMessage, ms int64) bool {
	v, err := proto.Parse(raw)
	return err == nil && originTs(v) < ms
}

// mailRead reads one page of mail-in forward from the cursor, the reader's messages only: what the
// store holds, or is before the floor, is skipped, and the rest is the page in hand, oldest first. The
// cursor moves past the page; a page that holds no event is the end of the history.
func (s *sess) mailRead(ctx context.Context, room string) error {
	t := s.t
	p := &t.mailPager
	page, err := s.c.Messages(ctx, room, matrix.MessagesRequest{
		From: p.from, Dir: matrix.Forward, Limit: pageSize,
		Types: []string{"m.room.message"}, Senders: []string{s.roster.Comms.Reader},
	})
	if err != nil {
		return err
	}
	if len(page.Chunk) == 0 {
		p.caught = true
		return nil
	}
	p.caught = page.End == ""
	if page.End != "" && page.End == p.from {
		return errors.New("teamsync: a page of mail-in's history did not move: its end is the token it was read from")
	}
	ids := make([]string, 0, len(page.Chunk))
	for _, raw := range page.Chunk {
		ids = append(ids, eventID(raw))
	}
	view, err := t.cfg.Engine.View(t.cfg.Team, ids, nil, s.roster)
	if err != nil {
		return err
	}
	for _, raw := range page.Chunk {
		id := eventID(raw)
		// A page with no end token is read again from the same cursor: what is in hand is not added twice.
		if view.Seen(id) || before(raw, p.floorMS) || slices.ContainsFunc(p.ready, func(r json.RawMessage) bool { return eventID(r) == id }) {
			continue
		}
		p.ready = append(p.ready, raw)
	}
	if page.End != "" {
		p.from = page.End
	}
	return nil
}

// mailFloorPages is how many pages of main's history one read of the floor goes back through: 100
// roster events a page, so a hundred thousand roster events, far past what a team publishes.
const mailFloorPages = 1000

// mailFloor is the time the room seat's declaration took effect, the floor of the mail it takes:
// the homeserver's time of the oldest roster event of the unbroken run, back from the newest, that
// names this seat as the room seat. Mail from before it was posted before the seat was declared and
// is never delivered; a roster that stopped naming the seat and then named it again moves the floor
// to the later declaration. It is found once for the life of the process and never stored.
func (s *sess) mailFloor(ctx context.Context) (int64, error) {
	floor := int64(-1)
	from := ""
	pages := s.t.floorPages.Load()
	for range pages {
		page, err := s.c.Messages(ctx, s.a.MainRoom, matrix.MessagesRequest{
			From: from, Dir: matrix.Backward, Limit: pageSize, Types: []string{proto.RosterType},
		})
		if err != nil {
			return 0, err
		}
		for _, raw := range page.Chunk {
			ms, kind := s.rosterFloorEvent(raw)
			switch kind {
			case floorEnded:
				return floor, s.floorFound(floor)
			case floorDeclared:
				floor = ms
			case floorSkipped:
			}
		}
		if page.End == "" {
			return floor, s.floorFound(floor)
		}
		if page.End == from {
			return 0, fmt.Errorf("%w: a page of main's roster history did not move: its end is the token it was read from", errMailFloor)
		}
		from = page.End
	}
	return 0, fmt.Errorf("%w: the room seat's declaration is more than %d pages back in main's roster history", errMailFloor, pages)
}

// errMailFloor marks an error that says the floor cannot be found, as against one the homeserver gave
// that a retry may clear: only the first is a named health fault.
var errMailFloor = errors.New("teamsync: the room seat's floor cannot be found")

// rosterFloor is what one roster-typed event of main's history means to the floor read.
type rosterFloor int

const (
	// floorEnded is an event that does not name this seat (or does not read): the unbroken run of
	// declarations ends before it.
	floorEnded rosterFloor = iota
	// floorDeclared is the admin's roster naming this seat as the room seat.
	floorDeclared
	// floorSkipped is an event another sender posted: no declaration, and no end of the run. The
	// homeserver refuses a member's roster event, so this holds the line should it ever hold one.
	floorSkipped
)

// rosterFloorEvent classifies one event of main's roster history, with its homeserver time.
func (s *sess) rosterFloorEvent(raw json.RawMessage) (int64, rosterFloor) {
	v, err := proto.Parse(raw)
	if err != nil {
		return 0, floorEnded
	}
	if sender := str(v, "sender"); proto.ClassifyUserID(sender, s.a.Server) != proto.IDAdmin {
		return 0, floorSkipped
	}
	content, ok := v.Get("content")
	if !ok {
		return 0, floorEnded
	}
	r, err := proto.DecodeRoster(content, s.a.Server, s.a.Team, s.a.MainRoom)
	if err != nil || r.Comms.RoomSeat != s.a.Self {
		return 0, floorEnded
	}
	return originTs(v), floorDeclared
}

// floorFound is nil when a roster naming this seat was found, an error when none was.
func (s *sess) floorFound(floor int64) error {
	if floor < 0 {
		return fmt.Errorf("%w: no roster event in main's history names this seat as the room seat", errMailFloor)
	}
	return nil
}
