package admin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/state"
)

// The steps a move's record names: what is about to be done, or done.
const (
	moveParking = "parking"
	moveParked  = "parked"
	moveAdding  = "adding"
	moveDone    = "done"

	// lockSeatMove is the move as a team lock records its holder.
	lockSeatMove = "seat.move"

	maxMoveFile = 4 << 10
	moveDirMode = 0o700
	moveMode    = 0o600
	keyDest     = "dest"
	keyStep     = "step"
	keyAskedMS  = "asked_ms"
)

// seatMoveRun is one move of a seat between two teams of this host.
type seatMoveRun struct {
	sys          *System
	source, dest paths.TeamID
	handle, file string
}

// moveRecord is what a move has done: the destination handle and the step, and once the add has
// been asked for, when.
type moveRecord struct {
	dest, step string
	askedMS    int64
}

// moveSeat runs the move under both teams' locks, taken in the order of their names.
func moveSeat(ctx context.Context, e Env, sys *System, source, dest paths.TeamID, handle string) term.ExitCode {
	if h, ok := proto.ParseHandle(handle); !ok || h.String() != handle {
		return failWith(e, &refusal{"--" + keyHandle + " is not a member handle"})
	}
	first, second := source, dest
	if second.String() < first.String() {
		first, second = second, first
	}
	outer, err := teamlock.Take(ctx, sys.Host.LockDir, first, lockSeatMove, SeatWait, sys.Host.Clock, sys.Host.Guard)
	if err != nil {
		return failWith(e, err)
	}
	var w work
	inner, err := teamlock.Take(ctx, sys.Host.LockDir, second, lockSeatMove, SeatWait, sys.Host.Clock, sys.Host.Guard)
	if err == nil {
		m := seatMoveRun{sys: sys, source: source, dest: dest, handle: handle, file: sys.Host.Root + paths.SeatMove(source, dest, handle)}
		w, err = m.run(ctx)
		err = errors.Join(err, inner.Release())
	}
	err = errors.Join(err, outer.Release())
	if w.doc != nil {
		if code := answerIssued(ctx, e, w); code != term.ExitOK {
			return code
		}
	}
	if err != nil {
		return failWith(e, err)
	}
	return term.ExitOK
}

// run starts the move, or goes on from the record of one started before. It checks the record
// against both teams, never the record alone.
func (m seatMoveRun) run(ctx context.Context) (work, error) {
	rec, found, err := m.read()
	if err != nil {
		return work{}, err
	}
	source, err := readApplied(m.sys, m.source)
	if err != nil {
		return work{}, err
	}
	dest, err := readApplied(m.sys, m.dest)
	if err != nil {
		return work{}, err
	}
	seat := source.roster.Members[m.handle]
	if !found || (rec.step == moveDone && seat.State != apply.MemberParked) {
		if rec, err = m.begin(source, dest); err != nil {
			return work{}, err
		}
	}
	if rec.step == moveDone {
		return answerMove(rec.dest, nil, []string{"the move is done already: nothing changed; member reissue gives " + rec.dest + " a new credential if the first was lost"}, proto.Value{}), nil
	}
	if (rec.step == moveParked || rec.step == moveAdding) && seat.State != apply.MemberParked {
		if err := os.Remove(m.file); err != nil {
			return work{}, err
		}
		return work{}, &refusal{m.handle + " is " + seat.State + " in " + m.source.String() + " again: someone has gone back, so the move is closed and nothing else changed; look with --" + flagDryRun + " before moving again"}
	}
	if err := m.onlyItsOwn(rec, source.roster.Pending, dest.roster.Pending); err != nil {
		return work{}, err
	}
	var changed []string
	if rec.step == moveParking {
		if changed, err = m.park(ctx, source); err != nil {
			return work{}, fmt.Errorf("the move stopped while parking %s, run it again: %w", m.handle, err)
		}
		rec.step = moveParked
		if err := m.write(rec); err != nil {
			return work{}, err
		}
	}
	return m.add(ctx, rec, seat, dest, changed)
}

// begin checks a new move and writes its record, before anything changes.
func (m seatMoveRun) begin(source, dest appliedTeam) (moveRecord, error) {
	seat, problems, err := checkMove(m.sys, source, dest, m.handle)
	if err != nil {
		return moveRecord{}, err
	}
	if len(problems) > 0 {
		return moveRecord{}, cannotStart(problems)
	}
	rec := moveRecord{dest: seat, step: moveParking}
	return rec, m.write(rec)
}

// onlyItsOwn refuses an unfinished operation that is not the one this move stopped in: the
// member verbs would finish it on their way.
func (m seatMoveRun) onlyItsOwn(rec moveRecord, source, dest *apply.Pending) error {
	if source != nil && (rec.step != moveParking || source.Op != apply.OpMemberPark || source.Handle != m.handle) {
		return &refusal{m.source.String() + " has an unfinished " + unfinished(source) + " that is not this move's: finish it first"}
	}
	if dest != nil && (rec.step != moveAdding || dest.Op != apply.OpMemberAdd || dest.Handle != rec.dest) {
		return &refusal{m.dest.String() + " has an unfinished " + unfinished(dest) + " that is not this move's: finish it first"}
	}
	return nil
}

// park takes the seat out of the source team, unless it is out already.
func (m seatMoveRun) park(ctx context.Context, source appliedTeam) ([]string, error) {
	if source.roster.Pending == nil && source.roster.Members[m.handle].State == apply.MemberParked {
		return nil, nil
	}
	if err := refuseCoordinator(m.sys, m.source, m.handle); err != nil {
		return nil, err
	}
	w, err := m.member(ctx, apply.OpMemberPark, m.source, "--"+keyHandle, m.handle)
	if err != nil {
		return nil, err
	}
	return w.answer.Changed, nil
}

// add makes the destination seat, or finishes the add this move asked for, and answers with
// its credential. A destination seat that is there with no add unfinished is left alone: the
// record cannot prove whose it is.
func (m seatMoveRun) add(ctx context.Context, rec moveRecord, seat apply.Member, dest appliedTeam, changed []string) (work, error) {
	if have, known := dest.roster.Members[rec.dest]; known {
		pending := dest.roster.Pending != nil
		switch {
		case rec.step != moveAdding || (pending && have.SinceMS < rec.askedMS):
			return work{}, &refusal{rec.dest + " is taken in " + m.dest.String() + " by another add: go back, then move again"}
		case !pending:
			return work{}, &refusal{rec.dest + " is " + have.State + " in " + m.dest.String() + ": if member list shows it is this move's, member reissue gives its credential; if not, go back"}
		}
	}
	h, ok := proto.ParseHandle(rec.dest)
	if !ok {
		return work{}, fmt.Errorf("%s names no member handle", m.file)
	}
	number, numbered := h.SeatNumber()
	if !numbered {
		return work{}, fmt.Errorf("%s names a handle with no seat number", m.file)
	}
	if rec.step != moveAdding {
		rec.step, rec.askedMS = moveAdding, m.sys.Host.Clock.Now().UnixMilli()
		if err := m.write(rec); err != nil {
			return work{}, err
		}
	}
	args := []string{
		"--" + keyPrefix, h.Prefix().String(), "--" + keySeat, fmt.Sprint(number), "--" + keyKind, seat.Kind,
		"--" + flagHumanText, fmt.Sprint(seat.HumanText), "--" + keyCredential, apply.CredPassword,
	}
	if seat.Until != "" {
		args = append(args, "--"+keyUntil, seat.Until)
	}
	if seat.Note != "" {
		args = append(args, "--"+keyNote, seat.Note)
	}
	w, err := m.member(ctx, apply.OpMemberAdd, m.dest, args...)
	if w.bundle.Kind() != proto.KindObject {
		if err == nil {
			err = errors.New("no credential was issued")
		}
		return work{}, fmt.Errorf("the move stopped while adding %s, run it again or go back: %w", rec.dest, err)
	}
	rec.step = moveDone
	err = errors.Join(err, m.write(rec))
	notes := slices.Concat(w.answer.Notes, []string{
		"then, where the session runs: place that credential",
		"then the session takes the new seat and releases the old",
		"the work ledger stays with " + m.source.String() + ": close its open rows or hand them on first",
	})
	return answerMove(rec.dest, append(changed, w.answer.Changed...), notes, w.bundle), err
}

// member runs one member verb on team, as the command does, under the lock already held.
func (m seatMoveRun) member(ctx context.Context, op string, team paths.TeamID, args ...string) (work, error) {
	_, opArgs, err := memberArgs(op, append([]string{"--" + flagTeam, team.String()}, args...))
	if err != nil {
		return work{}, err
	}
	w, err := memberWork(ctx, m.sys, op, team, opArgs, ReachURL)
	if err == nil && (w.answer == nil || !w.answer.OK) {
		err = errors.New(op + " did not succeed")
	}
	return w, err
}

// answerMove is a move's document, shaped as a member verb's.
func answerMove(handle string, changed, notes []string, bundle proto.Value) work {
	members := []proto.Member{
		proto.M("v", proto.Int(wireMajor)), proto.M("changed", lineArray(changed)),
		proto.M(keyHandle, proto.Str(handle)), proto.M("notes", lineArray(notes)),
	}
	if bundle.Kind() == proto.KindObject {
		members = append(members, proto.M("bundle", bundle))
	}
	return work{doc: proto.Obj(members...).Compact(), bundle: bundle}
}

// read is the move's record, and whether there is one.
func (m seatMoveRun) read() (moveRecord, bool, error) {
	raw, found, err := state.ReadFile(m.file, maxMoveFile)
	if err != nil || !found {
		return moveRecord{}, false, err
	}
	obj, err := strictObject(raw, "v", keyDest, keyStep, keyAskedMS)
	if err != nil {
		return moveRecord{}, false, fmt.Errorf("%s: %w", m.file, err)
	}
	rec := moveRecord{dest: obj[keyDest].Str(), step: obj[keyStep].Str(), askedMS: obj[keyAskedMS].Int()}
	switch rec.step {
	case moveParking, moveParked, moveAdding, moveDone:
		return rec, true, nil
	}
	return moveRecord{}, false, fmt.Errorf("%s names no step of a move", m.file)
}

func (m seatMoveRun) write(rec moveRecord) error {
	if err := os.MkdirAll(filepath.Dir(m.file), moveDirMode); err != nil {
		return err
	}
	doc := proto.Obj(
		proto.M("v", proto.Int(wireMajor)), proto.M(keyDest, proto.Str(rec.dest)),
		proto.M(keyStep, proto.Str(rec.step)), proto.M(keyAskedMS, proto.Int(rec.askedMS)),
	)
	return state.WriteFile(m.file, append(doc.Compact(), '\n'), moveMode, -1)
}
