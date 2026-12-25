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
	// Here, where the room is first known and before any decision that a pager with nothing waiting
	// leaves the catch-up unasked: a roster that names another reader or room starts it again.
	s.t.mailPager.follow(s.roster.Comms.Reader, room)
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
			// Taken ahead of nothing: the case above keeps a mail from being taken while an older one waits.
			s.t.mailPager.arrived += s.takeMail(j, jr, s.t.mailPager.waiting() == 0)
		}
	}
	var err error
	if s.t.mailPager.waiting() > 0 {
		err = s.mailCatchUp(ctx, j, room)
	}
	s.t.setMailBacklog(s.t.mailPager.backlog())
	return err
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
// it redacts changes a mail taken, so the verdict is only counted. inOrder is whether every older mail
// of the room is taken already: only a mail taken so may raise the store's mail mark.
func (s *sess) takeMail(j *judged, jr roomJudged, inOrder bool) (held int64) {
	free := state.MaxMailPending - jr.lk.view.MailPending - mailTaken(j.batch)
	for _, v := range jr.vs {
		switch v.Outcome {
		case proto.Deliver:
			if mailInBatch(j.batch, v.Event.ID) {
				// Reached twice in one pass (the sync's take and the catch-up's page, or a page read
				// again): what the pass took is in the batch and not yet in the store, so it is
				// the batch that says a mail is taken once.
				continue
			}
			if free <= 0 {
				j.batch.MailHeld++
				held++
				s.t.mailPager.hold(v.Event.ID)
				continue
			}
			free--
			s.t.mailPager.took(v.Event.ID)
			j.batch.Items = append(j.batch.Items, team.Item{
				Pending: state.Pending{
					ID: v.Event.ID, Room: proto.PurposeMailIn, Item: records.KindMail, SentMS: v.Event.OriginTs, From: v.Event.Sender,
				},
				Verdict: v,
				InOrder: inOrder,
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
			s.t.mailPager.took(v.Redacts)
		case proto.Fault, proto.Record, proto.Index, proto.Fact:
			// The outcomes of the other rooms' judgements are named, so a new one is a compile-time
			// question of the exhaustive check, and they are all a fault of this room.
			fallthrough
		default:
			// Mail-in judges to a delivery, a drop, an ignore, a redaction or a fault; an outcome
			// of another room's, or one the judge grows later, is a fault of this room too, counted
			// and never taken for mail.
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

// mailInBatch is whether the batch has already taken the mail event id.
func mailInBatch(b team.Batch, id string) bool {
	return id != "" && slices.ContainsFunc(b.Items, func(it team.Item) bool {
		return it.Pending.Item == records.KindMail && it.Pending.ID == id
	})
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
	p := &s.t.mailPager
	if _, ok := s.mailInRoom(); ok && !p.floorFault && p.waiting() > 0 {
		return mailRecheck
	}
	return longPoll
}

// mailPager is where the catch-up has got to, in memory only. The catch-up reads mail-in forward, a
// page at a time, from its cursor: the first read starts at the room's beginning and skips what the
// store holds and what is before the floor, so a seat that restarts finds its place again, and no read
// holds more than a page. A page is judged and taken as the cap leaves room, and the cursor moves on.
type mailPager struct {
	// floorMS is the floor of the room seat's mail (mailFloor), found for the roster revision floorRev
	// and kept in memory: a new revision finds it again, as a roster that dropped this seat and named it
	// again moves it. floorFault is whether the last attempt could not find it, and lookAgainMS when the
	// next is due.
	floorMS     int64
	floorRev    int64
	floorKnown  bool
	floorFault  bool
	lookAgainMS int64
	// from is the cursor: the token the next page is read from, "" for the room's beginning.
	from string
	// ready is the page read and not yet taken, oldest first.
	ready []json.RawMessage
	// caught is whether the cursor has reached the end of mail-in's history.
	caught bool
	// arrived is how many events came by sync, untaken, since the cursor last reached the end.
	arrived int64
	// held are the event ids of the mail the cap refused and no pass has taken since (see backlog).
	held map[string]struct{}
	// mark is the store's mail mark as this pager started, taken once at its first read: the catch-up
	// takes nothing at or before it, in the room's order. markKnown is whether it was taken, and
	// markPassed whether the read has gone by it. A mark taken later, by this run, is behind the cursor
	// already and is not this one's business.
	mark                  *state.MailMark
	markKnown, markPassed bool
	// reader and room are the reader's account and the mail-in room the cursor above belongs to: it
	// is a place in one reader's posts in one room.
	reader, room string
}

// follow starts the pager again when the reader or the mail-in room is not the one it was reading: what
// the cursor passed says nothing of what another reader's posts, or another room, hold, and the
// events the old reader's filter never fetched would otherwise stay unread for good. The same reader
// and room leave it as it is.
func (p *mailPager) follow(reader, room string) {
	switch {
	case p.reader == reader && p.room == room:
	case p.reader == "" && p.room == "":
		// A pager that has read nothing yet only learns whose posts it is to read: what the sync took
		// before the first catch-up is counted and stays.
		p.reader, p.room = reader, room
	default:
		// The store's mail mark is a place in the old reader's posts or the old room: it is not jumped
		// to again, so the new reader's earlier posts (or the new room's) are read from the room's
		// beginning past the floor. Mail the store holds by id is not taken twice.
		*p = mailPager{reader: reader, room: room, markKnown: true}
	}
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
	if mailTaken(j.batch) > 0 {
		return nil
	}
	if ok, err := s.mailFloorReady(ctx, j.now); err != nil || !ok {
		return err
	}
	for range s.t.mailPages {
		free, err := s.mailFree(j)
		if err != nil || free <= 0 {
			return err
		}
		if more, err := s.mailFill(ctx, room); err != nil || !more {
			return err
		}
		if err := s.mailTakeChunk(ctx, j, room, free); err != nil {
			return err
		}
		// At the end of the history with the page taken there is nothing more to read in this pass: a
		// page with no end token would be read again from the same cursor. It would not be taken twice
		// (takeMail skips what the batch holds), only asked for to no end.
		if p := &s.t.mailPager; p.caught && len(p.ready) == 0 {
			return nil
		}
	}
	return nil
}

// mailFree is how many more mail the cap lets this pass take.
func (s *sess) mailFree(j *judged) (int, error) {
	view, err := s.t.cfg.Engine.View(s.t.cfg.Team, nil, nil, s.roster)
	if err != nil {
		return 0, err
	}
	return state.MaxMailPending - view.MailPending - mailTaken(j.batch), nil
}

// mailFill makes sure a page of mail is in hand, reading the next one when it is not, and says whether
// there is any. Once the cursor is at the end of the history and a read finds nothing, the events that
// arrived beyond it were judged elsewhere, and none is waiting.
func (s *sess) mailFill(ctx context.Context, room string) (bool, error) {
	p := &s.t.mailPager
	if len(p.ready) > 0 {
		return true, nil
	}
	if err := s.mailRead(ctx, room); err != nil {
		return false, err
	}
	if len(p.ready) == 0 && p.caught {
		// The end of the room with nothing in hand: what arrived was judged elsewhere, and every id the
		// cap once refused is taken, or gone from the room (redacted, or never to be read again).
		p.arrived, p.held = 0, nil
	}
	return len(p.ready) > 0, nil
}

// mailTakeChunk judges as many of the mail in hand as the cap leaves room for, and takes them.
func (s *sess) mailTakeChunk(ctx context.Context, j *judged, room string, free int) error {
	p := &s.t.mailPager
	n := min(len(p.ready), free)
	taking := p.ready[:n]
	jr, err := s.judgeRoom(ctx, j, roomJudge{room: room, purpose: proto.PurposeMailIn, events: taking, res: s.t.mres})
	if err != nil {
		// The page stays in hand: the pass is retried, and a mail let go of before the judge answered
		// would be found again only by a restart.
		return err
	}
	p.ready = p.ready[n:]
	// The page is read from the cursor, oldest first, and the cap stops the taking at its first refusal.
	p.arrived += s.takeMail(j, jr, true)
	return nil
}

// mailFloorRetryMS is how long a floor that could not be found waits before it is looked for again.
const mailFloorRetryMS = 60_000

// mailFloorReady says whether the floor of the room seat's mail is known for the roster revision this
// session holds, finding it when it is not. A floor that cannot be found (no declaration in the roster
// history, too far back, a page that did not move) is a named health fault that status shows, and the
// room's mail is not read until it is found; the rest of the pass, main and meta, goes on, and the floor
// is looked for again after mailFloorRetryMS. An error the homeserver gave is the pass's, to be retried.
func (s *sess) mailFloorReady(ctx context.Context, now int64) (bool, error) {
	p := &s.t.mailPager
	if p.floorKnown && p.floorRev == s.roster.Rev {
		return true, nil
	}
	if p.floorFault && now < p.lookAgainMS {
		return false, nil
	}
	floor, err := s.mailFloor(ctx)
	if errors.Is(err, errMailFloor) {
		p.floorFault, p.lookAgainMS = true, now+mailFloorRetryMS
		s.t.setMailFault(err.Error())
		return false, nil
	}
	if err != nil {
		return false, err
	}
	p.floorMS, p.floorRev, p.floorKnown, p.floorFault = floor, s.roster.Rev, true, false
	// The page in hand was kept under an earlier floor: a floor that moved later must take out of it the
	// mail from before the new one, or the seat takes text the floor was to keep out. (What the cap
	// held is only counted by id and is read again, under this floor, by the catch-up.)
	p.ready = slices.DeleteFunc(p.ready, func(raw json.RawMessage) bool { return before(raw, floor) })
	s.t.setMailFault("")
	return true, nil
}

// mailHeldKept bounds the held ids the pager remembers: past it the count stays at the bound, so a
// flood of held mail costs a bounded amount of memory and the line still says there is a lot.
const mailHeldKept = 4096

// backlog is how many mail the seat has not taken, at least: the page in hand (what the cap left no
// room for in the last chunk), or the ones the cap refused when a sync answer carried them, each by its
// event id once however often it is found again, up to mailHeldKept. The two overlap, so the larger is
// the count and not their sum. A seat whose cap is full reads no further, so mail it never read is not
// counted, but the count is never zero while any is known to wait.
func (p *mailPager) backlog() int64 {
	return max(int64(len(p.ready)), int64(len(p.held)), min(1, p.waiting()))
}

// hold notes that the cap refused the mail of event id, and took notes it taken.
func (p *mailPager) hold(id string) {
	if p.held == nil {
		p.held = map[string]struct{}{}
	}
	if len(p.held) < mailHeldKept {
		p.held[id] = struct{}{}
	}
}

func (p *mailPager) took(id string) { delete(p.held, id) }

// setMailBacklog records in the team's health how many mail the room seat knows of and has not taken.
func (t *Team) setMailBacklog(n int64) {
	t.setHealthIf(func(h team.Health) bool { return h.MailBacklog != n },
		func(h *team.Health) { h.MailBacklog = n })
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
	p := &s.t.mailPager
	if err := s.mailJump(ctx, room); err != nil {
		return err
	}
	req := matrix.MessagesRequest{
		From: p.from, Dir: matrix.Forward, Limit: pageSize,
		Types: []string{"m.room.message"}, Senders: []string{s.roster.Comms.Reader},
	}
	next, err := matrix.ReadPages(ctx, s.c, room, req, s.t.mailPages, func(page matrix.MessagesPage) (bool, error) {
		// A page with no end token is the head of the room, whatever it holds; one with an end token,
		// events or none, is read on from it.
		p.caught = page.End == ""
		if err := s.mailKeep(page); err != nil {
			return false, err
		}
		return len(p.ready) > 0 || p.caught, nil
	})
	var capped *matrix.PageCapError
	switch {
	case errors.As(err, &capped):
		// The pages of a pass are read and the history goes on: the cursor carries on from the next.
		next = capped.Next
	case err != nil:
		return err
	}
	if next != "" {
		p.from = next
	}
	return nil
}

// mailJump places a fresh pager's cursor at the store's mail mark, once: it takes the mark and looks the
// mark's event up, and reads on from the place the lookup gives, so a restart in a room with a long history
// costs one lookup and not the history (Plan 00024 Task 1.6). A fresh store has no mark and reads from the
// room's beginning, past the floor. A mark whose event the room does not hold is not found, and the read
// walks the room as before and passes the mark by its time (behindMark); any other failure of the lookup
// is the pass's, and it is made again at the next; an answer with no event or no end token to read on
// from is read as the 404 is, and said once. The mark's own event is behind the mark whenever it is seen
// (behindMark), so a token that includes it does not bring it back.
func (s *sess) mailJump(ctx context.Context, room string) error {
	p := &s.t.mailPager
	if p.markKnown {
		return nil
	}
	view, err := s.t.cfg.Engine.View(s.t.cfg.Team, nil, nil, s.roster)
	if err != nil {
		return err
	}
	if view.MailMark == nil {
		p.markKnown = true
		return nil
	}
	at, err := s.c.Context(ctx, room, view.MailMark.ID)
	switch {
	case errors.Is(err, matrix.ErrNotFound):
		p.mark, p.markKnown = view.MailMark, true
		return nil
	case errors.Is(err, matrix.ErrNoPlace):
		s.t.log.Printf("the homeserver gave no place to read mail-in on from: the seat cannot jump to its mail mark and reads the room from its beginning")
		p.mark, p.markKnown = view.MailMark, true
		return nil
	case err != nil:
		return err
	}
	p.mark, p.markKnown, p.markPassed, p.from = view.MailMark, true, true, at.End
	return nil
}

// mailKeep adds to the mail in hand the events of page that the store does not hold, that are not before
// the floor, and that are not in hand already (a page with no end token is read again from its cursor).
func (s *sess) mailKeep(page matrix.MessagesPage) error {
	if len(page.Chunk) == 0 {
		return nil
	}
	p := &s.t.mailPager
	ids := make([]string, 0, len(page.Chunk))
	for _, raw := range page.Chunk {
		ids = append(ids, eventID(raw))
	}
	view, err := s.t.cfg.Engine.View(s.t.cfg.Team, ids, nil, s.roster)
	if err != nil {
		return err
	}
	if !p.markKnown {
		p.mark, p.markKnown = view.MailMark, true
	}
	for _, raw := range page.Chunk {
		id := eventID(raw)
		if p.behindMark(raw, id) || view.Seen(id) || before(raw, p.floorMS) || slices.ContainsFunc(p.ready, func(r json.RawMessage) bool { return eventID(r) == id }) {
			continue
		}
		p.ready = append(p.ready, raw)
	}
	return nil
}

// A mark whose event is gone is passed by time, so an event of the same millisecond as the gone mark,
// after it in the room, is skipped as behind it: it takes the mark's event redacted and a shared
// millisecond, and the alternative, holding mail back for good, is worse.
//
// behindMark is whether the event is at or before the store's mail mark in the room's order, so taken
// before a restart and not to be taken again. The read skips every event up to the one the mark names. A
// mark whose event is gone (redacted by an admin, or the room rebuilt) is not seen at all: the time says
// where it was, and the first event sent after that time ends the skipping, so mail is never held back
// for good by a mark that points at nothing.
func (p *mailPager) behindMark(raw json.RawMessage, id string) bool {
	if p.mark == nil {
		return false
	}
	if id == p.mark.ID {
		p.markPassed = true
		return true
	}
	if p.markPassed {
		return false
	}
	if ms, ok := mailSentMS(raw); ok && ms > p.mark.MS {
		p.markPassed = true
		return false
	}
	return true
}

// mailSentMS is the time the server gave a raw event, and whether it could be read.
func mailSentMS(raw json.RawMessage) (int64, bool) {
	v, err := proto.Parse(raw)
	if err != nil {
		return 0, false
	}
	return originTs(v), true
}

// mailFloorPages is how many pages of main's history one read of the floor goes back through: 100
// roster events a page, so a hundred thousand roster events, far past what a team publishes.
const mailFloorPages = 1000

// mailFloor is the time the room seat's declaration took effect, the floor of the mail it takes:
// the homeserver's time of the oldest roster event of the unbroken run, back from the newest, that
// names this seat as the room seat. Mail from before it was posted before the seat was declared and
// is never delivered; a roster that stopped naming the seat and then named it again moves the floor
// to the later declaration. It is found once for each roster revision the session holds and never
// stored.
func (s *sess) mailFloor(ctx context.Context) (int64, error) {
	floor := int64(-1)
	pages := int(s.t.floorPages.Load())
	req := matrix.MessagesRequest{Dir: matrix.Backward, Limit: pageSize, Types: []string{proto.RosterType}}
	_, err := matrix.ReadPages(ctx, s.c, s.a.MainRoom, req, pages, func(page matrix.MessagesPage) (bool, error) {
		for _, raw := range page.Chunk {
			ms, kind, readErr := s.rosterFloorEvent(raw)
			switch kind {
			case floorEnded:
				return true, nil
			case floorDeclared:
				floor = ms
			case floorSkipped:
			case floorUnreadable:
				// Neither a naming nor a leaving: ending the run here would move the floor to a later
				// declaration and lose the mail posted between, so the floor is not found.
				return false, fmt.Errorf("%w: a roster event of main's history cannot be read (%w); the admin clears it by writing a roster that does not name this seat and then one that does, which moves the floor past it", errMailFloor, readErr)
			}
		}
		return false, nil
	})
	var capped *matrix.PageCapError
	switch {
	case errors.As(err, &capped):
		return 0, fmt.Errorf("%w: the room seat's declaration is more than %d pages back in main's roster history", errMailFloor, pages)
	case errors.Is(err, matrix.ErrPageStuck):
		return 0, fmt.Errorf("%w: a page of main's roster history did not move: its end is the token it was read from", errMailFloor)
	case err != nil:
		return 0, err
	}
	return floor, s.floorFound(floor)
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
	// floorUnreadable is an admin event that does not parse, has no content or does not decode as a
	// roster: neither a naming of this seat nor a leaving of it, so the run does not end there.
	floorUnreadable
)

// rosterFloorEvent classifies one event of main's roster history, with its homeserver time, and the
// error that made it unreadable when it is.
func (s *sess) rosterFloorEvent(raw json.RawMessage) (int64, rosterFloor, error) {
	v, err := proto.Parse(raw)
	if err != nil {
		return 0, floorUnreadable, err
	}
	if sender := str(v, "sender"); proto.ClassifyUserID(sender, s.a.Server) != proto.IDAdmin {
		return 0, floorSkipped, nil
	}
	content, ok := v.Get("content")
	if !ok {
		return 0, floorUnreadable, errors.New("it has no content")
	}
	r, err := proto.DecodeRoster(content, s.a.Server, s.a.Team, s.a.MainRoom)
	if err != nil {
		return 0, floorUnreadable, err
	}
	if r.Comms.RoomSeat != s.a.Self {
		return 0, floorEnded, nil
	}
	// A roster that names another reader or another mail-in room ends the run too: the store keeps
	// what it delivered for a time only, so mail of a reader or room the seat read before, named
	// again after another, would be read as new. The floor is then the naming that began the run of
	// this reader and room, and a returning one loses its older mail rather than having it twice.
	if r.Comms.Reader != s.roster.Comms.Reader || r.Rooms.MailIn != s.roster.Rooms.MailIn {
		return 0, floorEnded, nil
	}
	return originTs(v), floorDeclared, nil
}

// floorFound is nil when a roster naming this seat was found, an error when none was.
func (s *sess) floorFound(floor int64) error {
	if floor < 0 {
		return fmt.Errorf("%w: no roster event in main's history names this seat as the room seat", errMailFloor)
	}
	return nil
}
