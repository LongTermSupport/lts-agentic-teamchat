package teamsync

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"math/big"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/bundle"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	teamroles "github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
	"github.com/LongTermSupport/lts-agentic-teamchat/matrix"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// The backoff of SY8: 1 s doubling to 30 s, a quarter of it at most taken off as jitter, and
// down once a streak of failures is 15 s old.
const (
	firstBackoff = time.Second
	maxBackoff   = 30 * time.Second
	jitterShare  = 4
	downAfter    = 15 * time.Second
	// causeEvery is the least time between two lines that name a down team's cause, so a
	// cause that changes on each 30 s retry does not flood link.log.
	causeEvery = 5 * time.Minute
)

// Config is what a team goroutine is built from.
type Config struct {
	Team paths.TeamID
	Seat paths.Seat
	// Root is the member's state directory, held open, below which the seat's pair is read.
	Root *homefs.Root
	// Run is this link's run: a store whose run is this one gets no Close and no BeginRun.
	Run    paths.RunID
	Engine team.Engine
	Ends   team.Ends
	// Forge checks a delivered ping's reference (SD5, A 9.3); nil drops every referenced ping
	// unresolved, for tests only.
	Forge team.Forge
	Clock clock.Clock
	// Watcher is the seat directory's changes, each a Wake; nil for none.
	Watcher Watcher
	// RemovedUserIDs are the accounts the keeper removed earlier, whose fresh store is a re-add
	// (SY1 (c)).
	RemovedUserIDs []string
	// Plain posts back at once, with no session to wait for.
	Plain bool
	// RoomSeatLocked is whether this seat's launcher locked it, without which mail-in is not read.
	RoomSeatLocked bool
	// FirstSessionStart is closed at the session's first SessionStart, which back waits for.
	FirstSessionStart <-chan struct{}
	// Log is link.log; nil discards.
	Log io.Writer
	// HTTP builds the team's client; nil is matrix.NewMember.
	HTTP func(matrix.Config) (*matrix.Client, error)
	// Jitter is how much of a backoff is taken off; nil is crypto/rand, up to a quarter.
	Jitter func(time.Duration) time.Duration
	// Receipts is the engine's read receipts, which the team sends (B 2.7.5); nil sends none.
	Receipts team.Receipts
	// Builder is QX1's builder of the question index; nil builds none, so a coordinator whose
	// store holds no index at the position never has its questions room at the head.
	Builder IndexBuilder
	// Verdict is the keeper's model verdict for this run, state.ErrNoVerdict for none yet; the link
	// posts it to the meta room (Plan 00003 Task 3.3). A nil Verdict posts none.
	Verdict func() (*state.Verdict, error)
}

// Watcher is a source of seat directory changes.
type Watcher interface{ Changes() <-chan struct{} }

var (
	// errRestart starts the session again at once: the epoch moved, a freeze, a new pair.
	errRestart = errors.New("teamsync: the session starts again")
	// errMailMode ends a session that has found the seat is a mail account (Plan 00024 Task 1.12):
	// Run goes on in mail mode, which syncs nothing.
	errMailMode = errors.New("teamsync: the seat is a mail account")
	// errUntrusted is a main room or roster the server will not give.
	errUntrusted = errors.New("teamsync: the main room or its roster is missing or refused")
)

// Team is one team goroutine. Run owns the sync; Notices, Verify, History, Refetch and
// FlushFloor may be called from other goroutines.
type Team struct {
	cfg  Config
	log  *log.Logger
	res  *resolver
	wake chan struct{}

	// heardMu serialises the receipts reads, which keep their place in heardAt between ticks.
	heardMu sync.Mutex
	heardAt heardRead

	mu     sync.Mutex
	pair   bundle.Pair
	client *matrix.Client
	roster proto.Roster
	// kits is each member's highest kit seen since the link started (Plan 00267 C7), under mu.
	kits map[string]int64
	// floor is main's marker, qfloor the questions room's (SY10, per room: QS5).
	floor  floorMarker
	qfloor floorMarker
	// savedRev is the roster rev last given to the engine's roster cache (n3d-D3).
	savedRev int64
	// commsKind is the mail account this seat is, once a bundle has said so; sticky, under mu.
	commsKind string
	// joinedWake is closed, and set nil, when a side room is next found joined; nil when no
	// loop waits for it (sideWake), under mu.
	joinedWake chan struct{}

	// hmu guards health: the team goroutine sets it and noteForge, reached from the engine's
	// worker goroutines (Refetch), sets ForgeLogin. Read it with healthNow, set it with setHealth.
	hmu    sync.Mutex
	health team.Health

	// The team goroutine's own state; its flags are at the end of the struct.
	failStart time.Duration
	delay     time.Duration
	// saidCause is the down cause link.log last named, at saidAt on the boot clock.
	saidCause string
	saidAt    time.Duration
	// markerSaid are the rooms whose undecodable marker was said.
	markerSaid map[string]bool
	// recoveredPair is the pair the sends were last recovered under, nil before the first: a
	// session under another pair recovers them again (n3d-D4).
	recoveredPair *bundle.Pair
	pendingSaid   map[string]bool
	unheard       *bounded[struct{}]
	// faulted are the side rooms' events a fault line was said for (RP2); reports and meta are
	// the side rooms (RP1).
	faulted *bounded[struct{}]
	reports *sideRoom
	meta    *sideRoom
	// mailIn is the room only the room seat tries (Plan 00024).
	mailIn *sideRoom
	flood  proto.Window
	spent  spentChecks
	freeze freezeDetector
	// verdictHeld and verdictHeldSince are the verdict loop's hold on a word that posts only after
	// it has held, and verdictLookAt its last look, all kept here so a session that ends and
	// starts again within the hold does not start it over: a connection that drops every few
	// seconds must not keep a below from ever being posted (carriedHold ends the hold after a
	// longer gap). Only the verdict loop touches them, and a session's stop waits for its loop
	// before the next session starts, so two loops never overlap.
	verdictHeld      string
	verdictHeldSince int64
	verdictLookAt    int64
	// budget is B 2.7.3's delivery budget, per (team, sender); factsNote the colour note said
	// last.
	budget    proto.Window
	factsNote string
	// q is the questions room (QS); qmoved is poked when its readiness may have moved, which
	// ends a long-poll in flight whose filter it changed (QS4).
	q      qroom
	qmoved chan struct{}
	// qres resolves the questions room's relations apart from main's, so a relation there
	// naming a main event marks nothing unknown for main (QS6).
	qres *resolver
	// mres resolves the relations of mail-in's events: a room of its own, so a relation naming
	// another room's event poisons nothing there.
	mres *resolver
	// mail is the counts of mail-in's refused events not yet told in the log.
	mail mailLog
	// mailPager is where the catch-up of the mail the cap held has got to: memory only, so a restart
	// forgets it and the catch-up finds the mail again.
	mailPager mailPager
	// mailPages is how many pages of mail-in's history the catch-up reads in a pass.
	mailPages int
	// mailRefused holds the ids of mail-in events the intake refused or could not judge, so a mail met
	// again (by the sync, then by the catch-up) is counted once; memory only, bounded.
	mailRefused *bounded[struct{}]
	// floorPages is how many pages of main's roster history one read of the room seat's floor goes
	// back through (mailFloorPages by default); atomic because a test lets it go deeper while the team runs.
	floorPages atomic.Int64
	// judging is held while an answer, or a builder's page, is judged, written and committed
	// (judgingHold).
	judging chan struct{}

	// Test seams.
	// onBuildEnd is told each builder job's end, onBuildWait each of its backoff waits.
	onBuildEnd  func()
	onBuildWait func(time.Duration)
	onPoll      func(since string)
	// onFilter is told each request's filter just before the request is made.
	onFilter func(json.RawMessage)
	// onQWait is told each wait of a questions compose (QX3, QX4).
	onQWait func()
	onWait  func(time.Duration)
	// onReceiptWait is told each receipt backoff.
	onReceiptWait func(time.Duration)
	// onSideRoom is told each state a side room is put in (RP1, RP4).
	onSideRoom func(purpose string, r team.ReportsRoom)
	readPair   func(*homefs.Root, paths.Seat) (bundle.Pair, error)
	judge      func(proto.Judge, proto.Value) proto.Verdict
	pages      pageBound
	// windowPages bounds a history window's backward read, in pages of pages.size.
	windowPages int

	// The flags sit together so the struct carries no padding. verified and loginSaid are under
	// mu; loginSaid is forge-login said, until a forge check next answers (n3d-D10).
	verified  bool
	loginSaid bool
	// failing, authRetried, persistSaid and backStarted are the team goroutine's own state.
	failing     bool
	authRetried bool
	persistSaid bool
	backStarted bool
}

// pageBound is a backwards read's page size and page count.
type pageBound struct{ size, max int }

// floorMarker is SY10's state: the floor to put, whether it is owed (dirty) and owed at once
// (urgent, a move down), when a put was last tried, and what the last put that succeeded held.
type floorMarker struct {
	floor     state.Floor
	epoch     int64
	putAt     time.Duration
	sentFloor state.Floor
	sentEpoch int64
	known     bool
	dirty     bool
	urgent    bool
	put       bool
	sent      bool
}

// New is the team goroutine for cfg; it makes no request until Run or a notice.
func New(cfg Config) (*Team, error) {
	if cfg.Team.String() == "" || cfg.Seat.Dir() == "" || cfg.Root == nil || cfg.Engine == nil || cfg.Ends == nil || cfg.Clock == nil {
		return nil, errors.New("teamsync: the team, seat, root, engine, ends and clock are all needed")
	}
	if cfg.HTTP == nil {
		cfg.HTTP = matrix.NewMember
	}
	if cfg.Jitter == nil {
		cfg.Jitter = cryptoJitter
	}
	l := newLogger(cfg.Log, cfg.Team)
	t := &Team{
		cfg: cfg, log: l, res: newResolver(l), wake: make(chan struct{}, 1), qmoved: make(chan struct{}, 1), qres: newResolver(l), mres: newResolver(l), mailPages: mailCatchUpPages,
		pendingSaid: map[string]bool{}, markerSaid: map[string]bool{}, unheard: newBounded[struct{}](memorySize), faulted: newBounded[struct{}](memorySize),
		reports: newSideRoom(proto.PurposeReports), meta: newSideRoom(proto.PurposeMeta), mailIn: newSideRoom(proto.PurposeMailIn),
		flood: proto.Window{Times: map[string][]int64{}}, freeze: freezeDetector{clk: cfg.Clock},
		onPoll: func(string) {}, onFilter: func(json.RawMessage) {}, onWait: func(time.Duration) {}, onReceiptWait: func(time.Duration) {},
		onSideRoom: func(string, team.ReportsRoom) {}, readPair: bundle.ReadPair,
		judging: make(chan struct{}, 1), onBuildEnd: func() {}, onBuildWait: func(time.Duration) {},
		judge: func(j proto.Judge, v proto.Value) proto.Verdict { return j.Judge(v) },
		pages: pageBound{size: pageSize, max: maxPages}, windowPages: maxWindowPages,
	}
	// A seat whose bundle says it is a mail account is known as one from the start. A pair that
	// cannot be read yet is not a verdict: Run reads it again at once and stops with its cause, and
	// every read of a pair after this one (current) notes the kind again.
	if p, err := t.readPair(cfg.Root, cfg.Seat); err == nil {
		t.noteComms(p)
	}
	t.floorPages.Store(mailFloorPages)
	t.mailRefused = newBounded[struct{}](memorySize)
	return t, nil
}

// noteComms remembers the kind of mail account p's bundle names. It only ever sets: a mail account
// whose bundle later goes missing, or is replaced by an ordinary one, stays a mail account for the
// life of the team, so the engine never serves it the ordinary verbs on the strength of a gap.
func (t *Team) noteComms(p bundle.Pair) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.noteCommsLocked(p)
}

func (t *Team) noteCommsLocked(p bundle.Pair) {
	if k := p.Bundle.Bundle.CommsKind; k != "" {
		t.commsKind = k
	}
}

// CommsKind is the kind of mail account this seat is, "" for an ordinary seat; from memory.
func (t *Team) CommsKind() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.commsKind
}

func cryptoJitter(d time.Duration) time.Duration {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(d/jitterShare)+1))
	if err != nil {
		return 0
	}
	return time.Duration(n.Int64())
}

// Wake retries a stopped team, or one waiting for its pair.
func (t *Team) Wake() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// Run syncs the team until ctx ends or the engine removes it; a stop waits here for a Wake.
func (t *Team) Run(ctx context.Context) error {
	// A mail account (Plan 00024 Task 1.12) does not sync: it reads no main and no roster. The kind
	// is the one New or an earlier read of the pair noted, so an ordinary seat pays no extra read.
	if proto.IsMailKind(t.CommsKind()) {
		return t.runMail(ctx)
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel()
	defer t.stopBuilder()
	if t.cfg.Watcher != nil {
		wg.Go(func() { t.forward(ctx) })
	}
	for _, sr := range t.sideRooms() {
		wg.Go(func() { t.sideLoop(ctx, sr) })
	}
	for {
		err := t.session(ctx, &wg)
		t.noteSessionEnd(ctx, err)
		switch code, stop := stopCode(err); {
		case ctx.Err() != nil || errors.Is(err, team.ErrRemoved):
			return nil
		case errors.Is(err, errMailMode):
			// The pair that could not be read at New has been read, and it is a mail account's.
			return t.runMail(ctx)
		case errors.Is(err, errRestart):
		case errors.Is(err, bundle.ErrTorn) || errors.Is(err, fs.ErrNotExist):
			if !t.await(ctx) {
				return nil
			}
		case errors.Is(err, matrix.ErrAuthRefused) && t.retryAuth():
		case stop:
			t.stop(code, err)
			if !t.await(ctx) {
				return nil
			}
			t.authRetried = false
			t.setHealth(func(h *team.Health) { h.Stopped = "" })
		default:
			if !t.backoff(ctx, err) {
				return nil
			}
		}
	}
}

func (t *Team) forward(ctx context.Context) {
	for {
		select {
		case <-t.cfg.Watcher.Changes():
			t.Wake()
		case <-ctx.Done():
			return
		}
	}
}

func (t *Team) await(ctx context.Context) bool {
	select {
	case <-t.wake:
		return true
	case <-ctx.Done():
		return false
	}
}

// stopCode is the exits code that stops the team for err, if it is a permanent failure (SY8).
func stopCode(err error) (string, bool) {
	if e, ok := errors.AsType[*exits.Error](err); ok {
		return e.Code, true
	}
	switch {
	case errors.Is(err, matrix.ErrAuthRefused):
		return exits.CodeToken, true
	case errors.Is(err, matrix.ErrForbidden):
		return exits.CodeForbidden, true
	case errors.Is(err, errUntrusted) || isTrustError(err):
		return exits.CodeUntrusted, true
	}
	return "", false
}

func isTrustError(err error) bool {
	var trust *proto.TrustError
	var roster *proto.RosterError
	return errors.As(err, &trust) || errors.As(err, &roster)
}

// retryAuth is n3c-D12: the first 401 re-reads the pair, and a pair that changed (the token
// placed before its seat.json) is tried at once; an unchanged pair, or a second 401, stops.
func (t *Team) retryAuth() bool {
	if t.authRetried {
		return false
	}
	t.authRetried = true
	p, err := t.readPair(t.cfg.Root, t.cfg.Seat)
	if err != nil {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return !reflect.DeepEqual(p, t.pair)
}

func (t *Team) stop(code string, err error) {
	t.log.Printf("stopped (%s): %s", code, matrix.Cause(err))
	t.setHealth(func(h *team.Health) { h.Stopped, h.Verified = code, false })
}

// noteSessionEnd keeps in the health the error that ended a session and its time (Plan 00035
// Task 2.2), so the first failure of a streak, which is neither down nor logged, can be read. A
// session that ends because the run was cancelled or the team removed, or on a restart that was
// asked for, ended with no error to say.
func (t *Team) noteSessionEnd(ctx context.Context, err error) {
	if err == nil || ctx.Err() != nil || errors.Is(err, team.ErrRemoved) || errors.Is(err, errRestart) {
		return
	}
	cause, at := matrix.Cause(err), t.cfg.Clock.WallMS()
	t.setHealth(func(h *team.Health) { h.SessionErr, h.SessionErrAtMS = cause, at })
}

// backoff is SY8's transient path: a wait of the streak's delay, which a Wake ends early, and
// down once the streak is downAfter old.
func (t *Team) backoff(ctx context.Context, err error) bool {
	now := t.cfg.Clock.Boot()
	if !t.failing {
		t.failing, t.failStart, t.delay = true, now, firstBackoff
	}
	switch cause := matrix.Cause(err); {
	case !t.healthNow().Down && now-t.failStart >= downAfter:
		t.log.Printf("down: %s", cause)
		t.saidCause, t.saidAt = cause, now
		t.setHealth(func(h *team.Health) { h.Down, h.DownCause = true, cause })
	case t.healthNow().Down && cause != t.saidCause && now-t.saidAt >= causeEvery:
		t.log.Printf("still down, the cause now: %s", cause)
		t.saidCause, t.saidAt = cause, now
		t.setHealth(func(h *team.Health) { h.DownCause = cause })
	}
	t.fenceIfDue(now)
	d := t.delay - t.cfg.Jitter(t.delay)
	t.delay = min(2*t.delay, maxBackoff)
	ch, stop := t.cfg.Clock.Hold(d)
	defer stop()
	t.onWait(d)
	select {
	case <-ch:
	case <-t.wake:
	case <-ctx.Done():
		return false
	}
	return true
}

// fenceIfDue raises the fence once a failure streak that began at failStart is proto.FenceAfter
// old, for a seat that leads while the roster declares a standby: its session is then told to
// treat itself as not the coordinator (Plan 00002 Task 1.8c). The roles and facts it judges are
// the last verified ones, which a failing sync leaves as they were.
func (t *Team) fenceIfDue(now time.Duration) {
	h := t.healthNow()
	if h.Fenced || now-t.failStart < proto.FenceAfter || !h.Verified || !h.StandbyDeclared || !teamroles.IsCoordinator(h.Role) {
		return
	}
	t.log.Printf("fenced: the sync has failed for %s while a standby is declared", proto.FenceAfter)
	t.setHealth(func(h *team.Health) { h.Fenced = true })
}

// recovered ends a failure streak once an answer is handled.
func (t *Team) recovered() {
	t.authRetried = false
	if !t.failing {
		return
	}
	t.failing = false
	if t.healthNow().Fenced {
		t.log.Printf("fence ended: a sync answer is handled")
		t.setHealth(func(h *team.Health) { h.Fenced = false })
	}
	if t.healthNow().Down {
		t.log.Printf("back up")
		t.setHealth(func(h *team.Health) { h.Down, h.DownCause = false, "" })
	}
}

// setHealth changes the health and gives it to the engine, in one step under hmu so the engine
// sees the changes in the order they were made.
func (t *Team) setHealth(change func(*team.Health)) {
	t.setHealthIf(func(team.Health) bool { return true }, change)
}

// setHealthIf is setHealth when want, judged on the health as it stands under hmu, says so.
func (t *Team) setHealthIf(want func(team.Health) bool, change func(*team.Health)) {
	t.hmu.Lock()
	defer t.hmu.Unlock()
	if !want(t.health) {
		return
	}
	change(&t.health)
	t.cfg.Engine.SetHealth(t.cfg.Team, t.health)
}

// healthNow is a copy of the health as last set.
func (t *Team) healthNow() team.Health {
	t.hmu.Lock()
	defer t.hmu.Unlock()
	return t.health
}

// current is the client of the pair as it reads now (MS3: read on each use): the one in use
// while the pair is unchanged, else a new one, the old one closed.
func (t *Team) current() (*matrix.Client, bundle.Pair, error) {
	p, err := t.readPair(t.cfg.Root, t.cfg.Seat)
	if err != nil {
		return nil, bundle.Pair{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.noteCommsLocked(p)
	if t.client != nil && reflect.DeepEqual(p, t.pair) {
		return t.client, p, nil
	}
	b := p.Bundle.Bundle
	mc := b.MemberConfig(p.Token.Reveal())
	mc.Clock, mc.Timers = t.cfg.Clock, t.cfg.Clock
	c, err := t.cfg.HTTP(mc)
	if err != nil {
		return nil, bundle.Pair{}, err
	}
	if t.client != nil {
		t.client.Close()
	}
	t.client, t.pair = c, p
	return c, p, nil
}

func anchorsOf(tm paths.TeamID, p bundle.Pair) proto.Anchors {
	b := p.Bundle.Bundle
	return proto.Anchors{Server: b.ServerName, Team: tm.String(), MainRoom: b.MainRoom, Self: b.UserID}
}

// setRoster keeps r as the roster verified; Health takes its role with main's facts, in
// setFacts.
func (t *Team) setRoster(r proto.Roster) {
	t.mu.Lock()
	t.roster, t.verified = r, true
	t.mu.Unlock()
}

// freezeDetector is SY12: a growth of boot minus mono past maxSkewGrowth since the last reading,
// or a request answered more than maxOverdue past its deadline, is a freeze or a suspend.
type freezeDetector struct {
	clk  clock.Clock
	skew time.Duration
	read bool
}

const (
	maxSkewGrowth   = 2 * time.Second
	maxOverdue      = 10 * time.Second
	requestDeadline = 45 * time.Second
)

func (f *freezeDetector) reset() { f.read = false }

func (f *freezeDetector) grew() time.Duration {
	skew := f.clk.Boot() - f.clk.Mono()
	var g time.Duration
	if f.read {
		g = skew - f.skew
	}
	f.skew, f.read = skew, true
	return g
}

// atStart reads the clocks at a request's start.
func (f *freezeDetector) atStart() (time.Duration, bool) {
	g := f.grew()
	return g, g > maxSkewGrowth
}

// atAnswer reads them at its answer, for a request started at boot time started.
func (f *freezeDetector) atAnswer(started time.Duration) (time.Duration, bool) {
	if g := f.grew(); g > maxSkewGrowth {
		return g, true
	}
	if over := f.clk.Boot() - (started + requestDeadline); over > maxOverdue {
		return over, true
	}
	return 0, false
}
