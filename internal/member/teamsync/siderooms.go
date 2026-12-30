package teamsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/toolguard"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// reportsJoinLimit is RP1's deadline for one try of the join.
const reportsJoinLimit = 30 * time.Second

const (
	msgReportsForbidden exits.Template = "the homeserver forbids this member the reports room of team {}; tell a human"
	msgReportsUntrusted exits.Template = "the reports room of team {} fails its {} check; tell a human"
)

// errNoRoster is a side room check made before main was verified: there is no verified roster
// to judge the room against, which is not a verdict on the room.
var errNoRoster = errors.New("teamsync: main has not been verified yet")

// sideRoom is one of the rooms a member joins by its own request through main, by the
// restricted rule (A 4.3, 6.3), and no sync filter names: reports, which takes this member's
// reports for the humans, and meta, the agents' room, which takes its receipts (issue 528).
// found is its state as last found, under the team's mu; kick asks its loop to try the join
// (RP1) and try is held by the try in progress.
type sideRoom struct {
	purpose string
	found   reportsState
	kick    chan struct{}
	try     chan struct{}
}

func newSideRoom(purpose string) *sideRoom {
	return &sideRoom{purpose: purpose, kick: make(chan struct{}, 1), try: make(chan struct{}, 1)}
}

// sideRooms are the team's side rooms, each with a join loop of its own.
func (t *Team) sideRooms() []*sideRoom { return []*sideRoom{t.reports, t.meta, t.mailIn} }

// MailInRoom is the mail-in room's state as last found: joined only once the room seat has joined
// it and its state verified against the roster (team.Team). Any other seat's stays joining, since
// none but the room seat tries the room.
func (t *Team) MailInRoom() team.ReportsRoom { return t.roomFound(t.mailIn) }

// mailRead is whether the sync names mail-in: the room is found joined, which only the room seat's
// verified try says.
func (t *Team) mailRead() bool { return t.MailInRoom().State == team.ReportsJoined }

// triesRoom is whether this member tries to join the side room sr: every member tries reports and
// meta, and only the declared room seat tries mail-in. The caller holds t.mu.
func (t *Team) triesRoom(sr *sideRoom) bool {
	switch sr.purpose {
	case proto.PurposeReports, proto.PurposeMeta:
		return true
	case proto.PurposeMailIn:
		if !t.verified || t.roster.Comms.KindOf(anchorsOf(t.cfg.Team, t.pair).Self) != proto.KindRoomSeat {
			return false
		}
		if !t.cfg.RoomSeatLocked && sr.found.check == "" {
			sr.found.check = unlockedCheck
			t.log.Printf("this seat is the room seat and its launcher did not lock it (%s is unset): mail-in is not read", toolguard.LockEnv)
		}
		return t.cfg.RoomSeatLocked
	default:
		return false
	}
}

// unlockedCheck is why an unlocked room seat's mail-in is never tried.
const unlockedCheck = "seat-lock"

// reportsState is a side room as the team last found it, with the room and the roster revision
// it was found under: a state of another room or revision is not the room's.
type reportsState struct {
	room  string
	rev   int64
	state string
	check string
	// force is a start's kick, which tries a refused join again whatever the revision.
	force bool
}

// refusedJoinError is a join the homeserver refused, which membership read from the joined rooms
// did not make right (RP1).
type refusedJoinError struct {
	cause error
}

func (e *refusedJoinError) Error() string {
	return "teamsync: the join was refused: " + e.cause.Error()
}
func (e *refusedJoinError) Unwrap() error { return e.cause }

// sideSess is what a try at a side room works with: the team's client as the pair reads now,
// its anchors, the verified roster and the room's ID in it.
type sideSess struct {
	c      *matrix.Client
	a      proto.Anchors
	roster proto.Roster
	room   string
}

// ReportsRoom is the reports room's state as last found (team.Team).
func (t *Team) ReportsRoom() team.ReportsRoom { return t.roomFound(t.reports) }

// MetaRoom is the meta room's state as last found (team.Team).
func (t *Team) MetaRoom() team.ReportsRoom { return t.roomFound(t.meta) }

func (t *Team) roomFound(sr *sideRoom) team.ReportsRoom {
	t.mu.Lock()
	defer t.mu.Unlock()
	f := sr.found
	if !t.verified || f.state == "" || f.room != t.roster.Rooms.ID(sr.purpose) {
		return team.ReportsRoom{State: team.ReportsJoining}
	}
	return team.ReportsRoom{State: f.state, Check: f.check}
}

// setFound records the room's state and tells the test seam.
func (t *Team) setFound(sr *sideRoom, s sideSess, state, check string) {
	t.mu.Lock()
	sr.found.room, sr.found.rev, sr.found.state, sr.found.check = s.room, s.roster.Rev, state, check
	if state == team.ReportsJoined && t.joinedWake != nil {
		close(t.joinedWake)
		t.joinedWake = nil
	}
	t.mu.Unlock()
	t.onSideRoom(sr.purpose, team.ReportsRoom{State: state, Check: check})
	if sr.purpose == proto.PurposeMailIn {
		// The filter names mail-in once it is joined and trusted: a long-poll in flight sends it again.
		t.poke()
	}
}

// sideWake is a channel closed the next time a side room is found joined. A loop that posts in
// the meta room takes it before its attempt, so a join that lands during the attempt is not
// missed, and waits on it beside its backoff: the join is the event a post kept for an unjoined
// room waits for, and the backoff is only its fallback (issue 143).
func (t *Team) sideWake() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.joinedWake == nil {
		t.joinedWake = make(chan struct{})
	}
	return t.joinedWake
}

// kickSideRooms asks each side room's loop to look at its room again; force is a start's kick.
func (t *Team) kickSideRooms(force bool) {
	for _, sr := range t.sideRooms() {
		t.mu.Lock()
		sr.found.force = sr.found.force || force
		t.mu.Unlock()
		select {
		case sr.kick <- struct{}{}:
		default:
		}
	}
}

// sideLoop is RP1's eager join, on the team's own goroutine so that it never holds the sync:
// each kick (a start, a roster change) tries the join, a transient failure again on SY8's
// backoff, a refusal not again until the next kick (or a report).
func (t *Team) sideLoop(ctx context.Context, sr *sideRoom) {
	for {
		select {
		case <-sr.kick:
		case <-ctx.Done():
			return
		}
		t.joinEager(ctx, sr)
	}
}

// tryRoom is one try at sr: the join, and for mail-in, which the room seat reads, the judging of
// its state too, so the room is found joined only once it verifies.
func (t *Team) tryRoom(ctx context.Context, sr *sideRoom) error {
	s, err := t.joinSide(ctx, sr)
	if err != nil {
		return err
	}
	switch sr.purpose {
	case proto.PurposeReports, proto.PurposeMeta:
		return nil
	case proto.PurposeMailIn:
		_, err = t.judgeSideState(ctx, sr, s)
		return err
	default:
		return fmt.Errorf("teamsync: %q is not a side room this member joins", sr.purpose)
	}
}

func (t *Team) joinEager(ctx context.Context, sr *sideRoom) {
	delay := firstBackoff
	for ctx.Err() == nil {
		if !t.joinDue(sr) {
			return
		}
		if err := t.tryRoom(ctx, sr); err == nil || !transient(err) {
			return
		}
		d := delay - t.cfg.Jitter(delay)
		delay = min(2*delay, maxBackoff)
		ch, stop := t.cfg.Clock.Hold(d)
		t.onWait(d)
		select {
		case <-ch:
		case <-sr.kick:
		case <-ctx.Done():
		}
		stop()
	}
}

// joinDue is whether the join is to be tried: main is verified and the room is not joined, and
// either it is not refused, or it is refused under another roster revision, or a start forced it.
func (t *Team) joinDue(sr *sideRoom) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	force := sr.found.force
	sr.found.force = false
	r := &sr.found
	room := t.roster.Rooms.ID(sr.purpose)
	switch {
	case !t.verified || room == "" || !t.triesRoom(sr):
		return false
	case r.room != room || r.state == "" || r.state == team.ReportsJoining:
		return true
	case r.state == team.ReportsRefused:
		return force || r.rev != t.roster.Rev
	}
	return false
}

// transient is whether err may pass: anything but the homeserver's own refusal.
func transient(err error) bool {
	if errors.As(err, new(*refusedJoinError)) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if me, ok := errors.AsType[*matrix.Error](err); ok {
		return me.Transient()
	}
	return true
}

// sideSession is the client, anchors and verified roster of a try at sr. The client is the
// session's own, as its start read the pair: a second reading here would change the pair the
// session's 401 rule (n3c-D12) compares with.
func (t *Team) sideSession(sr *sideRoom) (sideSess, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	room := t.roster.Rooms.ID(sr.purpose)
	if !t.verified || room == "" || t.client == nil {
		return sideSess{}, errNoRoster
	}
	return sideSess{c: t.client, a: anchorsOf(t.cfg.Team, t.pair), roster: t.roster, room: room}, nil
}

// bounded is ctx ended by the injected clock after d.
func (t *Team) bounded(ctx context.Context, d time.Duration) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := t.cfg.Clock.AfterFunc(d, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// joinSide is one try of RP1's join of sr, one at a time: the session when the member is in
// the room, a *refusedJoinError when the homeserver refuses it and the joined rooms do not hold
// it, any other error for a failure that may pass. The join is the restricted rule's (A 4.3,
// 6.3): a member of main joins by its own request.
func (t *Team) joinSide(ctx context.Context, sr *sideRoom) (sideSess, error) {
	select {
	case sr.try <- struct{}{}:
		defer func() { <-sr.try }()
	case <-ctx.Done():
		return sideSess{}, ctx.Err()
	}
	s, err := t.sideSession(sr)
	if err != nil {
		return sideSess{}, err
	}
	t.mu.Lock()
	r := sr.found
	joined := r.room == s.room && (r.state == team.ReportsJoined || r.state == team.ReportsUntrusted)
	t.mu.Unlock()
	if joined {
		return s, nil
	}
	jctx, done := t.bounded(ctx, reportsJoinLimit)
	defer done()
	_, err = s.c.Join(jctx, s.room)
	if err == nil {
		t.foundJoined(sr, s)
		return s, nil
	}
	if transient(err) {
		return sideSess{}, err
	}
	in, readErr := memberOf(jctx, s.c, s.room)
	switch {
	case readErr != nil:
		return sideSess{}, readErr
	case in:
		t.foundJoined(sr, s)
		return s, nil
	}
	t.setFound(sr, s, team.ReportsRefused, errcodeOf(err))
	return sideSess{}, &refusedJoinError{cause: err}
}

// foundJoined records that the member is in the room. The mail-in room is the one that is read, so
// it is not found joined by the join: only judgeSideState says so, once the room's state verifies,
// and nothing reads it before.
func (t *Team) foundJoined(sr *sideRoom, s sideSess) {
	switch sr.purpose {
	case proto.PurposeMailIn:
		return
	case proto.PurposeReports, proto.PurposeMeta:
		t.setFound(sr, s, team.ReportsJoined, "")
	default:
		t.setFound(sr, s, team.ReportsRefused, fmt.Sprintf("%q is not a side room this member joins", sr.purpose))
	}
}

// memberOf is whether the member is in room, read from the joined rooms, never from an error's
// text.
func memberOf(ctx context.Context, c *matrix.Client, room string) (bool, error) {
	rooms, err := c.JoinedRooms(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(rooms, room), nil
}

func errcodeOf(err error) string {
	if me, ok := errors.AsType[*matrix.Error](err); ok {
		return me.Errcode
	}
	return ""
}

// VerifyReports is RP4 (team.Team): the join first, then the room's state judged against main's
// verified roster. A refusal is an *exits.Error and leaves main as it was.
func (t *Team) VerifyReports(ctx context.Context) error {
	sr := t.reports
	forbidden := exits.New(exits.CodeForbidden, &t.cfg.Team, msgReportsForbidden, exits.Team(t.cfg.Team))
	s, err := t.joinSide(ctx, sr)
	if errors.As(err, new(*refusedJoinError)) {
		return forbidden
	}
	if err != nil {
		return err
	}
	check, err := t.judgeSideState(ctx, sr, s)
	switch {
	case errors.Is(err, matrix.ErrForbidden):
		return forbidden
	case err != nil:
		return err
	case check != "":
		return exits.New(exits.CodeUntrusted, &t.cfg.Team, msgReportsUntrusted, exits.Team(t.cfg.Team), exits.Words(check))
	}
	return nil
}

// judgeSideState reads the joined room's state and judges it against main's verified roster,
// and records what it found: joined when it verifies, untrusted with the check that failed (the
// check's name is the first result), refused when the homeserver forbids the read (that error is
// the second result, as is any other failure of the read, which records nothing).
func (t *Team) judgeSideState(ctx context.Context, sr *sideRoom, s sideSess) (string, error) {
	raw, err := s.c.RoomState(ctx, s.room)
	switch {
	case errors.Is(err, matrix.ErrForbidden):
		t.setFound(sr, s, team.ReportsRefused, errcodeOf(err))
		return "", err
	case errors.Is(err, matrix.ErrNotFound):
		raw = nil
	case err != nil:
		return "", err
	}
	if verr := proto.VerifySide(sr.purpose, s.room, proto.StateEvents(raw), s.roster, s.a); verr != nil {
		check := "state"
		if trust, ok := errors.AsType[*proto.TrustError](verr); ok {
			check = trust.Check
		}
		t.setFound(sr, s, team.ReportsUntrusted, check)
		if sr.purpose == proto.PurposeMailIn {
			// Whichever path judged it, the room seat's mail room that fails a check is told, by name.
			t.log.Printf("the mail-in room fails its %s check; it is not read", check)
		}
		return check, nil
	}
	t.setFound(sr, s, team.ReportsJoined, "")
	return "", nil
}

// faults is RP2: an event of a side room in an answer, which no filter names, is judged as A 7.6
// does there. A roster agent's (or a human's) is a fault, a stranger's is dropped `sender` first;
// each is one line with its id, once, and never an item.
func (s *sess) faults(join map[string]matrix.RoomUpdate) {
	for _, sr := range s.t.sideRooms() {
		switch sr.purpose {
		case proto.PurposeMailIn:
			// The room seat reads mail-in, its events are judged and delivered as mail; no other
			// seat's filter names it.
		case proto.PurposeReports, proto.PurposeMeta:
			s.faultsIn(join, sr.purpose)
		default:
			s.t.log.Printf("the side room %q is of no known purpose and is not read for faults", sr.purpose)
		}
	}
}

func (s *sess) faultsIn(join map[string]matrix.RoomUpdate, purpose string) {
	t := s.t
	room := s.roster.Rooms.ID(purpose)
	up, ok := join[room]
	if !ok || room == "" {
		return
	}
	judge := proto.Judge{
		Server: s.a.Server, Self: s.a.Self, RoomID: room, Purpose: purpose,
		Roster: s.roster, NowMs: t.cfg.Clock.WallMS(), Lookup: &memLookup{judged: map[string]bool{}}, Flood: &proto.Window{},
	}
	for _, raw := range up.Timeline.Events {
		v, err := proto.Parse(raw)
		if err != nil {
			continue
		}
		id := str(v, "event_id")
		verdict := t.judge(judge, v)
		if verdict.Outcome != proto.Fault && verdict.Outcome != proto.Drop || id == "" || t.faulted.has(id) {
			continue
		}
		t.faulted.put(id, struct{}{})
		if verdict.Outcome == proto.Fault {
			t.log.Printf("fault %s: an event in the %s room, which no filter names", id, purpose)
			continue
		}
		t.log.Printf("dropped %s: %s", id, verdict.Reason)
	}
}
