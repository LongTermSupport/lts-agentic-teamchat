// Package link is the member's link (Plan 00209 B 2.4.3-2.4.4, 2.10; SPEC-n3 LN1, LN2, LN4,
// LN5, LN7, LN8's link half): the process the keeper starts with the control socket on fd 3.
// It holds link.lock, watches the keeper by a pidfd, takes each seat the keeper hands it to the
// engine (the state goroutine, which makes no network call), serves link.sock, keeps
// session.json, and ends the session's teams when the keeper says end or dies.
//
// An offline member blocks nothing: an add completes once its store is loaded, never waiting on
// the network, and ready goes once launch's seats adds are handled or 10 s have passed; a
// removal answers within the engine's 4 s; the leave and the ends are bounded (30 s, 5 s).
package link

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failpoint"
	runagent "github.com/LongTermSupport/lts-agentic-teamchat/internal/member/agent" // the tests declare agent
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/engine"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/inbox"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/lock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/team"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	// addsWait bounds the wait for launch and its seats adds (n3c-D24): then ready goes with
	// what was added, and a later add is a hot add.
	addsWait = 10 * time.Second
	// endWait bounds the session's end: the ends and presence (T20).
	endWait = 5 * time.Second
	// leaveWait bounds a removal's presence and leave, before left (LN8).
	leaveWait = 30 * time.Second
	// offline is the presence a team is left in.
	offline = "offline"
	// howKeeperDied is the end of a session whose keeper is gone (LN1).
	howKeeperDied = "keeper-died"
)

// Parent is the keeper watched by a pidfd: its pid, and a channel closed when it exits.
type Parent interface {
	PID() int
	Exited() <-chan struct{}
	Close() error
}

// Config is what a link runs over.
type Config struct {
	// StateRoot holds the seats and the conversation record; RunRoot holds the run's directory.
	StateRoot, RunRoot *homefs.Root
	Layout             paths.Layout
	Run                paths.RunID
	Control            *wire.Conn
	Clock              clock.Clock
	Proc               Proc
	// Parent opens the keeper's pidfd and checks the keeper is still the parent.
	Parent func() (Parent, error)
	// UID is the member's uid, the only peer link.sock serves.
	UID int
	// Kit is the link's source digest, which a request's kit must be.
	Kit paths.Digest
	// Inbox is what Claude Code places its inbox socket by (paths.InboxEnvOf the session's
	// environment); Home is ~, for ~/.claude.
	Inbox   paths.InboxEnv
	Home    string
	Log     io.Writer
	Engine  func(engine.Config) (*engine.Engine, error)
	NewTeam func(engine.TeamConfig) (team.Team, error)
	NewEnds func(engine.EndsConfig) team.Ends
	// Forge is the link's one forge checker, shared by its sends and every team (n3d-D20).
	Forge team.Forge

	// started, when set, is told the link once it is ready (tests).
	started func(*link)
}

// received is one control message, its add's descriptor, or the reading's end.
type received struct {
	m   wire.Msg
	fd  *os.File
	err error
}

var errKeeperExited = errors.New("link: the keeper's pidfd fired")

type link struct {
	cfg      Config
	parent   Parent
	launch   wire.Launch
	caps     runagent.Capabilities
	delivery string
	eng      *engine.Engine
	srv      *server
	session  *Session
	msgs     chan received
	// quit ends the reader and the background goroutines; closeQuit closes it, once.
	quit      chan struct{}
	closeQuit func()
	// reader is the control socket's reader, waited for once quit is closed and the socket is.
	reader sync.WaitGroup
	bg     sync.WaitGroup
	sendMu sync.Mutex
	logMu  sync.Mutex

	first     chan struct{}
	firstOnce sync.Once

	// failed is closed by fail, once, with failure the first cause; the run loop ends the link on it.
	failed      chan struct{}
	failOnce    sync.Once
	failureText string

	mu sync.Mutex
	// renderDirty belongs with the render fields below; it sits here to fill the padding after
	// firstOnce and mu.
	renderDirty bool
	token       string

	stateMu   sync.Mutex
	states    map[paths.TeamID]wire.State
	stateWake chan struct{}

	// render is the latest unusable.render count the engine told, not yet written when dirty.
	renderMu   sync.Mutex
	render     int64
	renderWake chan struct{}

	hooks hookMemory
	mem   membership
	// debt is what the link owes the engine (owed.go).
	debt owed
	// holds is what the link cannot do for the seat and shows instead (holds.go).
	holds holds
	// kept is holds.json, what the holds of a signal or notice are kept as across a restart.
	kept keptHolds
	// signals is the operator's signals waiting to be told, in the keeper's order, and
	// draining whether a goroutine is telling them (R87); owedSignal is the latest one the
	// socket did not take, for the next prompt, which a later signal told replaces.
	signalMu   sync.Mutex
	signals    []state.OperatorSignal
	draining   bool
	owedSignal atomic.Pointer[state.OperatorSignal]
	// noticeHook replaces notice where set: the seam a test uses to reach the slot errors that no
	// signal the file's rules accept can make.
	noticeHook func(state.OperatorSignal) (proto.OperatorSignal, bool, error)
}

// Run is the link (LN1): link.lock (78 if another link holds it), the keeper's pidfd, the
// launch and its adds, link.sock and ready, then every keeper message until end or the
// keeper's death, which end the session's teams.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func Run(ctx context.Context, cfg Config) term.ExitCode {
	ll, err := lock.TakeLink(ctx, cfg.Clock, cfg.RunRoot, cfg.Layout.Run(cfg.Run))
	if err != nil {
		return refuse(cfg.Log, "take link.lock", err)
	}
	l := newLink(cfg)
	code := l.run(ctx)
	if err := ll.Release(); err != nil {
		l.logf("link: release link.lock: %v", err)
	}
	return code
}

// newLink is a link for cfg, not yet running.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func newLink(cfg Config) *link {
	quit := make(chan struct{})
	return &link{
		cfg: cfg, msgs: make(chan received), quit: quit, closeQuit: sync.OnceFunc(func() { close(quit) }), first: make(chan struct{}),
		failed: make(chan struct{}),
		states: map[paths.TeamID]wire.State{}, stateWake: make(chan struct{}, 1), renderWake: make(chan struct{}, 1),
		mem: membership{wake: make(chan struct{}, 1)}, debt: owed{wake: make(chan struct{}, 1)},
	}
}

// errLinkFailed is the cause of a link that failed: fail named it, the log says why.
var errLinkFailed = errors.New("link: the link failed")

// fail is a failure nothing can mend, which ends the link: it is logged, the first one is the
// link's cause, and the run loop ends the session's teams and exits non-zero. A seat that cannot
// register, a record that cannot be kept or a message that cannot be told is never left to look
// healthy (issue 112).
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) fail(what string, err error) {
	l.logf("link: %s: %v", what, err)
	l.failOnce.Do(func() {
		l.failureText = what
		close(l.failed)
	})
}

// exitCode is the link's exit: 0 for the end the keeper asked for or died into, the internal failure
// once fail ended it.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) exitCode() term.ExitCode {
	select {
	case <-l.failed:
		return exits.ExitInternal
	default:
		return term.ExitOK
	}
}

// refuse logs why the link cannot run and is 78.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func refuse(log io.Writer, what string, err error) term.ExitCode {
	if _, logErr := fmt.Fprintf(log, "link: %s: %v\n", what, err); logErr != nil {
		return exits.ExitConfig
	}
	return exits.ExitConfig
}

//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) run(parentCtx context.Context) term.ExitCode {
	parent, err := l.cfg.Parent()
	if err != nil {
		return refuse(l.cfg.Log, "watch the keeper", err)
	}
	l.parent = parent
	defer func() {
		l.logErr("close the keeper's pidfd", parent.Close())
	}()
	ctx, cancel := context.WithCancel(parentCtx)
	defer cancel()
	l.reader.Go(l.read)
	defer l.stopReading()
	hold, stopHold := l.cfg.Clock.Hold(addsWait)
	defer stopHold()
	launch, code, ok := l.awaitLaunch(hold)
	if !ok {
		return code
	}
	if code := l.build(launch); code != term.ExitOK {
		return code
	}
	engDone := make(chan error, 1)
	go func() { engDone <- l.eng.Run(ctx) }()
	l.bg.Go(l.reportStates)
	l.bg.Go(l.recordRender)
	l.bg.Go(func() { l.applyOwed(ctx) })
	defer l.teardown(ctx, cancel, engDone)
	pending := l.awaitAdds(ctx, hold, launch.Seats)
	stopHold()
	ln, err := listen(l.cfg.RunRoot, l.cfg.Layout.Run(l.cfg.Run))
	if err != nil {
		return refuse(l.cfg.Log, "serve link.sock", err)
	}
	l.srv = newServer(ln, l.eng, l.cfg.Clock, l.cfg.UID, l.cfg.Kit, l.cfg.Log)
	l.srv.hook = l.serveHook
	l.bg.Go(func() { l.srv.run(ctx) })
	l.bg.Go(func() { l.announceTeams(ctx) })
	l.send(wire.Msg{Kind: wire.KindReady, Ready: &wire.Ready{}})
	if l.cfg.started != nil {
		l.cfg.started(l)
	}
	if pending != nil && l.dispatch(ctx, *pending) {
		return l.exitCode()
	}
	for {
		var r received
		select {
		case r = <-l.msgs:
		case <-parent.Exited():
			r = received{err: errKeeperExited}
		case <-l.failed:
			r = received{err: errLinkFailed}
		}
		if l.dispatch(ctx, r) {
			return l.exitCode()
		}
	}
}

// read is the control socket's reader, until its end.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) read() {
	for {
		m, fd, err := l.cfg.Control.Recv()
		select {
		case l.msgs <- received{m: m, fd: fd, err: err}:
		case <-l.quit:
			if fd != nil {
				l.closeFile(fd)
			}
			return
		}
		if err != nil {
			return
		}
	}
}

// awaitLaunch is the keeper's first message, which must be launch within addsWait; a keeper
// gone before it is a link with nothing to end (0).
func (l *link) awaitLaunch(hold <-chan time.Time) (wire.Launch, term.ExitCode, bool) {
	for {
		select {
		case r := <-l.msgs:
			switch {
			case errors.Is(r.err, wire.ErrProtocol):
				return wire.Launch{}, refuse(l.cfg.Log, "start", r.err), false
			case r.err != nil:
				l.logf("link: the keeper went before the launch: %v", r.err)
				return wire.Launch{}, term.ExitOK, false
			case r.m.Kind != wire.KindLaunch:
				l.closeFile(r.fd)
				return wire.Launch{}, refuse(l.cfg.Log, "start", fmt.Errorf("the first message is %s, not launch", r.m.Kind)), false
			}
			return *r.m.Launch, term.ExitOK, true
		case <-hold:
			return wire.Launch{}, refuse(l.cfg.Log, "start", errors.New("no launch in 10 s")), false
		case <-l.failed:
			return wire.Launch{}, l.exitCode(), false
		case <-l.parent.Exited():
			l.logf("link: the keeper went before the launch")
			return wire.Launch{}, term.ExitOK, false
		}
	}
}

// build makes the session's facts and the engine for launch.
func (l *link) build(launch wire.Launch) term.ExitCode {
	l.launch = launch
	adapter, err := runagent.For(runagent.Agent(launch.Launch))
	if err != nil {
		return refuse(l.cfg.Log, "start", err)
	}
	l.caps = adapter.Capabilities
	l.delivery = l.caps.Delivery
	if l.delivery == state.DeliverySocket && launch.Inbound == state.InboundRefuse {
		l.delivery = state.DeliveryWait
	}
	if !l.caps.SessionStart {
		l.firstOnce.Do(func() { close(l.first) })
	}
	claudeDir := l.cfg.Home + "/.claude"
	if launch.ClaudeConfigDir != nil {
		claudeDir = *launch.ClaudeConfigDir
	}
	l.session, err = newSession(sessionDeps{
		runRoot: l.cfg.RunRoot, stateRoot: l.cfg.StateRoot, layout: l.cfg.Layout, run: l.cfg.Run,
		proc: l.cfg.Proc, clock: l.cfg.Clock, inbox: l.cfg.Inbox, claudeDir: claudeDir,
		cwd: launch.Cwd, onClaude: l.tellClaude, onStarted: l.tellStarted, log: l.cfg.Log,
	})
	if err != nil {
		return refuse(l.cfg.Log, "read session.json", err)
	}
	var dialer inbox.Dialer
	if l.delivery == state.DeliverySocket {
		dialer = inbox.NewDialer(l.cfg.Clock)
	}
	l.eng, err = l.cfg.Engine(engine.Config{
		Root: l.cfg.StateRoot, RunRoot: l.cfg.RunRoot, Layout: l.cfg.Layout, Run: l.cfg.Run,
		Clock: l.cfg.Clock, Log: l.cfg.Log, NewTeam: l.cfg.NewTeam, NewEnds: l.cfg.NewEnds,
		Delivery: l.delivery, Plain: !l.caps.SessionStart, FirstSessionStart: l.first,
		OnState: l.onState, Runtime: l.runtime, Forge: l.cfg.Forge,
		Inbox: dialer, Unusable: l.session.Unusable(), OnUnusable: l.onUnusable,
		OnTeams: l.onTeams, SeatHolds: l.seatHolds, SessionTaken: l.debt.taken,
	})
	l.setGeneration(launch.Generation)
	if err != nil {
		return refuse(l.cfg.Log, "make the engine", err)
	}
	l.restoreHolds()
	return term.ExitOK
}

// awaitAdds handles launch's seats adds (n3c-D24): a failed add counts, an owed leave (which
// the keeper sends before its adds) is handled in place, and the wait ends at addsWait or at
// another kind of message, which is returned to be handled after ready.
func (l *link) awaitAdds(ctx context.Context, hold <-chan time.Time, seats int) *received {
	for n := 0; n < seats; {
		select {
		case r := <-l.msgs:
			if r.err == nil && r.m.Kind == wire.KindOwed {
				l.owed(ctx, r.m.Owed)
				continue
			}
			if r.err != nil || r.m.Kind != wire.KindAdd {
				l.logf("link: %d of %d adds came before another message; ready without the rest", n, seats)
				return &r
			}
			if err := l.add(ctx, r.m.Add, r.fd); err != nil {
				return &received{err: err}
			}
			n++
		case <-hold:
			l.logf("link: %d of %d adds came in 10 s; ready without the rest", n, seats)
			return nil
		case <-l.parent.Exited():
			return &received{err: errKeeperExited}
		case <-l.failed:
			return &received{err: errLinkFailed}
		}
	}
	return nil
}

// dispatch handles one keeper message; true when the link is to exit.
func (l *link) dispatch(ctx context.Context, r received) bool {
	switch {
	case errors.Is(r.err, errLinkFailed):
		l.finish(ctx, howKeeperDied)
		return true
	case errors.Is(r.err, wire.ErrProtocol):
		l.fail("the keeper sent a message the protocol refuses", r.err)
		l.finish(ctx, howKeeperDied)
		return true
	case r.err != nil:
		l.logf("link: the keeper is gone (%v); the session ends", r.err)
		l.finish(ctx, howKeeperDied)
		return true
	}
	m := r.m
	switch m.Kind {
	case wire.KindAdd:
		if err := l.add(ctx, m.Add, r.fd); err != nil {
			l.logf("link: the engine is not taking adds, the session ends: %v", err)
			l.finish(ctx, howKeeperDied)
			return true
		}
	case wire.KindRemove:
		l.remove(ctx, m.Remove)
	case wire.KindOwed:
		l.owed(ctx, m.Owed)
	case wire.KindPID:
		l.session.SetSessionPID(*m.PID)
	case wire.KindClaude:
		l.session.SetClaude(*m.Claude)
	case wire.KindToken:
		l.mu.Lock()
		l.token = m.Token.Token
		l.mu.Unlock()
		// The socket and transcript come from session.json, so a restarted link delivers
		// again before any hook.
		f := l.session.Inbox()
		f.Token = m.Token.Token
		l.oweSession(f)
	case wire.KindDesired:
		l.setGeneration(m.Desired.Generation)
		if err := l.eng.SetDesired(ctx, *m.Desired); err != nil {
			l.logf("link: set the desired membership: %v; the session ends", err)
			l.finish(ctx, howKeeperDied)
			return true
		}
	case wire.KindSignal:
		l.queueSignal(ctx, *m.Signal)
	case wire.KindRefused:
		if err := l.eng.Refuse(ctx, m.Refused.Team, m.Refused.HolderRun); err != nil {
			l.logf("link: show a refused add: %v; the session ends", err)
			l.finish(ctx, howKeeperDied)
			return true
		}
	case wire.KindEnd:
		l.finish(ctx, m.End.How)
		return true
	default:
		l.logf("link: a %s message is not the keeper's to send", m.Kind)
	}
	return false
}

// add takes a seat's descriptor as its lock and gives the engine the team. A failure is the
// team's, never the link's: it is logged and shown in status as a team that is down, so a seat
// that never got its team does not look healthy (issue 112). The error is the engine's refusal to
// show it, which means the link is ending.
func (l *link) add(ctx context.Context, a *wire.Add, fd *os.File) error {
	sl, err := lock.AdoptSeat(l.cfg.StateRoot, fd, l.cfg.Layout.Seat(a.Team))
	if err != nil {
		l.logf("link: add %s: adopt the seat: %v", a.Team, err)
		return l.eng.AddFailed(ctx, a.Team, err)
	}
	if err := l.eng.Add(ctx, a.Team, sl, a.RemovedUserIDs, a.Duty); err != nil {
		l.logf("link: add %s: %v", a.Team, err)
		return l.eng.AddFailed(ctx, a.Team, err)
	}
	return nil
}

// remove is LN8's link half: the engine's removal, removed to the keeper, then from memory
// within leaveWait presence offline, the leave when the farewell is released, and left. Every
// remove is answered: one the engine could not make goes with no user id and posts nothing.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) remove(ctx context.Context, rm *wire.Remove) {
	l.noteFarewell(rm.Team, rm.Farewell)
	removed, err := l.eng.Remove(ctx, rm.Team)
	if err != nil {
		l.logf("link: remove %s: %v", rm.Team, err)
	}
	if removed.UserID == "" {
		l.logf("link: remove %s: no user id; the keeper deletes the store", rm.Team)
	}
	l.send(wire.Msg{Kind: wire.KindRemoved, Removed: &wire.Removed{Team: rm.Team, UserID: removed.UserID}})
	failpoint.Hit(failpoint.LinkAfterRemoveAnswered)
	post := rm.Farewell != nil && *rm.Farewell == state.FarewellReleased
	l.bg.Go(func() { l.leave(ctx, rm.Team, removed.Notices, post, rm.Txn) })
}

// owed posts a leave still owed, by the keeper's txn, on a team made but never run.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) owed(ctx context.Context, o *wire.Owed) {
	l.bg.Go(func() {
		t, err := l.cfg.NewTeam(engine.TeamConfig{
			Team: o.Team, Seat: l.cfg.Layout.Seat(o.Team), Run: l.cfg.Run, Engine: l.eng, Ends: l.eng.Ends(),
			Root: l.cfg.StateRoot, Plain: !l.caps.SessionStart,
			FirstSessionStart: l.first, Clock: l.cfg.Clock, Log: l.cfg.Log,
		})
		var n team.Notices
		if err != nil {
			l.logf("link: owed %s: %v", o.Team, err)
		} else {
			n = t.Notices()
		}
		l.leave(ctx, o.Team, n, true, o.Txn)
	})
}

// leave is presence offline and, when post, the leave notice, within leaveWait; then left.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) leave(ctx context.Context, t paths.TeamID, n team.Notices, post bool, txn string) {
	bound, cancel := context.WithCancel(ctx)
	stop := l.cfg.Clock.AfterFunc(leaveWait, cancel)
	defer stop()
	defer cancel()
	if n != nil {
		l.logErr("set "+t.String()+" offline", n.SetPresence(bound, n.Anchors().Self, offline))
		if post {
			l.logErr("post "+t.String()+"'s leave", l.eng.Ends().Leave(bound, t, n, txn))
		}
	}
	l.send(wire.Msg{Kind: wire.KindLeft, Left: &wire.Left{Team: t}})
}

// finish ends the session's teams (EN1) and sets them offline, within endWait.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) finish(ctx context.Context, how string) {
	bound, cancel := context.WithCancel(ctx)
	stop := l.cfg.Clock.AfterFunc(endWait, cancel)
	defer stop()
	defer cancel()
	teams, err := l.eng.EndTeams(bound)
	l.logErr("list the teams to end", err)
	end := team.End{How: how, Kind: l.launch.Kind, SessionEndReason: l.session.EndReason()}
	for _, err := range l.eng.Ends().End(bound, end, teams) {
		l.logErr("end the session", err)
	}
	var wg sync.WaitGroup
	for _, t := range teams {
		wg.Go(func() {
			l.logErr("set "+t.Team.String()+" offline", t.Notices.SetPresence(bound, t.Notices.Anchors().Self, offline))
		})
	}
	wg.Wait()
}

// teardown stops serving, shuts the engine and its teams, and waits for the link's goroutines.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) teardown(ctx context.Context, cancel context.CancelFunc, engDone <-chan error) {
	if l.srv != nil {
		l.logErr("close link.sock", l.srv.close())
	}
	l.logErr("shut the engine", l.eng.Shutdown(ctx))
	cancel()
	l.logErr("the state goroutine", <-engDone)
	l.closeQuit()
	l.bg.Wait()
}

// stopReading ends the reader on every path out of run: quit, then the control socket, whose
// close ends a Recv, and the wait for it.
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) stopReading() {
	l.closeQuit()
	if err := l.cfg.Control.Close(); err != nil {
		l.logf("link: close the control socket: %v", err)
	}
	l.reader.Wait()
}

//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) closeFile(f *os.File) {
	if f != nil {
		l.logErr("close a descriptor", f.Close())
	}
}

// send is one message to the keeper; a failure is logged (the keeper's end shows as EOF).
//
//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) send(m wire.Msg) {
	l.sendMu.Lock()
	defer l.sendMu.Unlock()
	if err := l.cfg.Control.Send(m, nil); err != nil {
		l.logf("link: send %s: %v", m.Kind, err)
	}
}

//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) tellClaude(p state.Process) {
	l.send(wire.Msg{Kind: wire.KindClaude, Claude: &p})
}

//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) tellStarted() {
	l.firstOnce.Do(func() { close(l.first) })
	l.send(wire.Msg{Kind: wire.KindStarted, Started: &wire.Started{}})
}

// heldToken is the inbox socket token the keeper gave, in memory only.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) heldToken() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.token
}

// onState is the engine's report of a team, on its state goroutine: kept, the latest per team,
// for reportStates, so the goroutine never waits on the socket.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) onState(s wire.State) {
	l.stateMu.Lock()
	l.states[s.Team] = s
	l.stateMu.Unlock()
	select {
	case l.stateWake <- struct{}{}:
	default:
	}
}

// reportStates sends the keeper each team's latest state, until the link ends.
func (l *link) reportStates() {
	for {
		select {
		case <-l.quit:
			return
		case <-l.stateWake:
		}
		l.stateMu.Lock()
		states := l.states
		l.states = map[paths.TeamID]wire.State{}
		l.stateMu.Unlock()
		teams := make([]paths.TeamID, 0, len(states))
		for t := range states {
			teams = append(teams, t)
		}
		slices.SortFunc(teams, func(a, b paths.TeamID) int { return strings.Compare(a.String(), b.String()) })
		for _, t := range teams {
			s := states[t]
			l.send(wire.Msg{Kind: wire.KindState, State: &s})
		}
	}
}

// onUnusable is the engine's counts, on its state goroutine: the render count kept for
// recordRender, so the goroutine never waits on a file.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) onUnusable(u state.Unusable) {
	l.renderMu.Lock()
	l.render, l.renderDirty = u.Render, true
	l.renderMu.Unlock()
	select {
	case l.renderWake <- struct{}{}:
	default:
	}
}

// recordRender writes each render count told into session.json, and the last one at the end.
func (l *link) recordRender() {
	for {
		select {
		case <-l.quit:
			l.writeRender()
			return
		case <-l.renderWake:
			l.writeRender()
		}
	}
}

func (l *link) writeRender() {
	l.renderMu.Lock()
	n, dirty := l.render, l.renderDirty
	l.renderDirty = false
	l.renderMu.Unlock()
	if !dirty {
		return
	}
	if err := l.session.RecordRender(n); err != nil {
		l.renderMu.Lock()
		l.renderDirty = true
		l.renderMu.Unlock()
		l.hold(holdRender, "the render count cannot be recorded in session.json", err, fixRecord)
		return
	}
	l.release(holdRender)
}

// runtime is the keeper's and the link's resident cost, for status (B40).
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func (l *link) runtime() (records.Runtime, error) {
	self, err := l.cfg.Proc.Cost(os.Getpid())
	keeper, keeperErr := l.cfg.Proc.Cost(l.parent.PID())
	if err = errors.Join(err, keeperErr); err != nil {
		return records.Runtime{}, err
	}
	up := func(start int64) int64 { return max(int64(l.cfg.Clock.Boot()/time.Second)-start/ticksPerSecond, 0) }
	var conns int64
	if l.srv != nil {
		conns = l.srv.connections()
	}
	return records.Runtime{
		Keeper: records.KeeperCost{RSSKiB: keeper.RSSKiB, CPUMS: keeper.CPUMS, Wakeups: keeper.Wakeups, FDs: keeper.FDs, UptimeS: up(keeper.StartTicks)},
		Link: records.LinkCost{
			RSSKiB: self.RSSKiB, CPUMS: self.CPUMS, Wakeups: self.Wakeups, FDs: self.FDs,
			Conns: conns, UptimeS: up(self.StartTicks),
		},
	}, nil
}

// wrapErr is err naming what failed, nil for no error.
//
//startpath:out no error to log, or the keeper's reader, whose error is the message dispatch handles
func wrapErr(what string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", what, err)
}

//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) logErr(what string, err error) {
	if err != nil {
		l.logf("link: %s: %v", what, err)
	}
}

//startpath:out the link's end, or a function whose failure has nowhere further to reach (its end, its own log, an exit code)
func (l *link) logf(format string, args ...any) {
	l.logMu.Lock()
	defer l.logMu.Unlock()
	// link.log is the log; a line it cannot take has nowhere else to go.
	if _, err := fmt.Fprintf(l.cfg.Log, format+"\n", args...); err != nil {
		return
	}
}
