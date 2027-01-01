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
	keySeatSeq  = "seat_seq"
	keyClaimMS  = "claim_ms"
)

// seatMoveRun is one move of a seat between two teams of this host.
type seatMoveRun struct {
	sys          *System
	source, dest paths.TeamID
	handle, file string
}

// moveRecord is what a move has done: the destination handle, the step, the source seat's
// credential sequence as the move last saw it, which every issue and revoke moves on, and once
// the move's add has claimed the destination seat, that seat's since_ms: the proof that a seat
// of that handle is the move's.
type moveRecord struct {
	dest, step       string
	seatSeq, claimMS int64
}

// newSeatMove is the move of handle, with its record's file.
func newSeatMove(sys *System, source, dest paths.TeamID, handle string) seatMoveRun {
	return seatMoveRun{sys: sys, source: source, dest: dest, handle: handle, file: sys.Host.Root + paths.SeatMove(source, dest, handle)}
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
		m := newSeatMove(sys, source, dest, handle)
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
	left := seat.State == apply.MemberParked && seat.CredSeq == rec.seatSeq
	// A handle is never used twice, so after a finished move the destination handle is its seat.
	if found && rec.step == moveDone && !left && live(dest, rec.dest) {
		return work{}, &refusal{"the earlier move's seat " + rec.dest + " in " + m.dest.String() + " is still there: seat remove it before moving " + m.handle + " again"}
	}
	if !found || (rec.step == moveDone && !left) {
		if rec, err = m.begin(source, dest); err != nil {
			return work{}, err
		}
	}
	if rec.step == moveDone {
		return m.done(rec, dest)
	}
	if err := m.goOn(rec, source, dest); err != nil {
		return work{}, err
	}
	var changed []string
	if rec.step == moveParking {
		if rec, source, changed, err = m.parked(ctx, rec, source); err != nil {
			return work{}, err
		}
	}
	return m.add(ctx, rec, source.roster.Members[m.handle], dest, changed)
}

// goOn is what stands in the way of going on from the record, before anything changes: a source
// seat that is not as the move left it closes the record, and a move gone on with is held to
// what a new one is.
func (m seatMoveRun) goOn(rec moveRecord, source, dest appliedTeam) error {
	seat := source.roster.Members[m.handle]
	p := source.roster.Pending
	parkPending := p != nil && p.Op == apply.OpMemberPark && p.Handle == m.handle
	if !m.asLeft(rec, seat, parkPending) {
		if err := os.Remove(m.file); err != nil {
			return err
		}
		return &refusal{m.handle + " is " + seat.State + " in " + m.source.String() + ", which is not as the move recorded it, so the move is closed and nothing else changed" + again(seat.State) + "; " + m.whose(rec, seat.State, dest)}
	}
	if err := m.onlyItsOwn(rec, source.roster.Pending, dest.roster.Pending); err != nil {
		return err
	}
	problems, err := m.held(source, dest, rec.dest)
	if err == nil && len(problems) > 0 {
		err = cannotStart(problems)
	}
	return err
}

// returnable is whether member return takes a seat in this state.
func returnable(state string) bool {
	return state == apply.MemberParked || state == apply.MemberLost
}

// again says how to move a seat whose move has been closed, for the state it is in.
func again(state string) string {
	switch {
	case returnable(state):
		return ": to move it after all, member return it, unless another parked it since, and run the move again"
	case state == apply.MemberEnrolled:
		return ": to move it after all, run the move again"
	}
	return ""
}

// parked parks the source seat and records it, with the seat as the park left it.
func (m seatMoveRun) parked(ctx context.Context, rec moveRecord, source appliedTeam) (moveRecord, appliedTeam, []string, error) {
	changed, err := m.park(ctx, source)
	if err != nil {
		return rec, source, nil, fmt.Errorf("the move stopped while parking %s, run it again: %w", m.handle, err)
	}
	if source, err = readApplied(m.sys, m.source); err != nil {
		return rec, source, nil, err
	}
	rec.step, rec.seatSeq = moveParked, source.roster.Members[m.handle].CredSeq
	return rec, source, changed, m.write(rec)
}

// asLeft is whether the source seat is as the move could have left it: while parking, in the
// move's unfinished park or untouched; after that, as the move parked it. A park that finished
// with no record of it cannot be told from another's, so it closes the move.
func (m seatMoveRun) asLeft(rec moveRecord, seat apply.Member, parkPending bool) bool {
	if rec.step == moveParking {
		return parkPending || (seat.CredSeq == rec.seatSeq && seat.State == apply.MemberEnrolled)
	}
	return seat.State == apply.MemberParked && seat.CredSeq == rec.seatSeq
}

// held is every reason of the declarations that keeps the seat from moving.
func (m seatMoveRun) held(source, dest appliedTeam, to string) ([]string, error) {
	var problems []string
	coordinator, err := isCoordinator(m.sys, m.source, m.handle)
	if err != nil {
		return nil, err
	}
	if coordinator {
		problems = append(problems, m.handle+" is the coordinator of "+m.source.String())
	}
	if names(source.file, m.handle) {
		problems = append(problems, m.source.String()+"'s declaration names "+m.handle+": take it out, approve and apply first")
	}
	if names(dest.file, to) {
		problems = append(problems, m.dest.String()+"'s declaration names "+to)
	}
	return problems, nil
}

// done answers a move already finished, if the new seat is still there.
func (m seatMoveRun) done(rec moveRecord, dest appliedTeam) (work, error) {
	have, known := dest.roster.Members[rec.dest]
	if !known || have.State != apply.MemberEnrolled {
		state := "no member"
		if known {
			state = have.State
		}
		return work{}, &refusal{"the move was made, but " + rec.dest + " is " + state + " in " + m.dest.String() + " now and " + m.handle + " is parked in " + m.source.String() + ": member return brings one of them back"}
	}
	return answerMove(rec.dest, nil, []string{"the move is done already: nothing changed; member reissue gives " + rec.dest + " a new credential if the first was lost"}, proto.Value{}), nil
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
	rec := moveRecord{dest: seat, step: moveParking, seatSeq: source.roster.Members[m.handle].CredSeq}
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
		pending := dest.roster.Pending
		if rec.step == moveAdding && pending == nil && have.State == apply.MemberEnrolled && made(rec, dest) {
			rec.step = moveDone
			if err := m.write(rec); err != nil {
				return work{}, err
			}
			return m.done(rec, dest)
		}
		if err := m.taken(rec, have, dest); err != nil {
			return work{}, err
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
		rec.step = moveAdding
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
		where, cerr := m.claimed(rec)
		return work{}, fmt.Errorf("the move stopped while adding %s, run it again to finish it; %s: %w", rec.dest, where, errors.Join(err, cerr))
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

// taken refuses to add over a destination seat that is there already, unless it is the move's
// own unfinished add.
func (m seatMoveRun) taken(rec moveRecord, have apply.Member, dest appliedTeam) error {
	pending, in := dest.roster.Pending, m.dest.String()
	switch {
	case rec.step != moveAdding:
		return &refusal{rec.dest + " is taken in " + in + " by another add: leave it, bring " + m.handle + " back with member return, then run the move again to close it"}
	case pending == nil:
		says := rec.dest + " is " + have.State + " in " + in + ", so the move adds nothing: " + m.whose(rec, apply.MemberParked, dest)
		if have.State == apply.MemberEnrolled {
			says += "; if it is the move's, member reissue gives it its credential"
		}
		return &refusal{says}
	case !made(rec, dest):
		return &refusal{"an add of " + rec.dest + " is unfinished in " + in + ": " + m.whose(rec, apply.MemberParked, dest)}
	}
	return nil
}

// claimed records, after the move's add failed and under the locks it ran under, whether it
// claimed the destination seat, and says what that means for going back.
func (m seatMoveRun) claimed(rec moveRecord) (string, error) {
	dest, err := readApplied(m.sys, m.dest)
	if err != nil {
		return "", err
	}
	if have, known := dest.roster.Members[rec.dest]; known {
		rec.claimMS = have.SinceMS
	} else {
		rec.step, rec.claimMS = moveParked, 0
	}
	return m.whose(rec, apply.MemberParked, dest), m.write(rec)
}

// live is whether the team holds the handle as a seat that can still act.
func live(team appliedTeam, handle string) bool {
	have, known := team.roster.Members[handle]
	return known && have.State != apply.MemberParked && have.State != apply.MemberRetired
}

// made is whether the destination seat the record names is there and is the one the move
// claimed.
func made(rec moveRecord, dest appliedTeam) bool {
	have, known := dest.roster.Members[rec.dest]
	return known && rec.claimMS != 0 && have.SinceMS == rec.claimMS
}

// whose says what the move made in the destination, and so what going back removes.
func (m seatMoveRun) whose(rec moveRecord, source string, dest appliedTeam) string {
	to := m.dest.String()
	back := "leave " + m.handle + " in " + m.source.String() + " as it is"
	if returnable(source) {
		back = "member return " + m.handle + " in " + m.source.String()
	}
	have, known := dest.roster.Members[rec.dest]
	switch {
	case known && (have.State == apply.MemberRetired || (made(rec, dest) && have.State == apply.MemberParked)):
		return rec.dest + " is " + have.State + " in " + to + ", so there is nothing to remove there: to go back, " + back
	case made(rec, dest):
		return "the move made " + rec.dest + " in " + to + ": to go back, seat remove it there, then " + back
	case known && rec.step == moveAdding:
		return "the move cannot tell whether " + rec.dest + " in " + to + " is its own: to go back, " + back + " and leave that seat unless you know it is"
	case known:
		return "the move made nothing in " + to + ": to go back, " + back + " only, and leave " + rec.dest + ", which is not the move's"
	}
	return "the move made nothing in " + to + ": to go back, " + back
}

// underWay refuses a preview of a move that has started and is not finished, saying where it
// stands.
func (m seatMoveRun) underWay(source, dest appliedTeam) error {
	rec, found, err := m.read()
	if err != nil || !found || rec.step == moveDone {
		return err
	}
	return &refusal{"a move is under way: run it without --" + flagDryRun + " to go on with it; " + m.whose(rec, source.roster.Members[m.handle].State, dest)}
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
	rec, err := m.decode(raw)
	if err != nil {
		return moveRecord{}, false, fmt.Errorf("%s is not a record of this move: %w", m.file, err)
	}
	return rec, true, nil
}

// decode reads a record strictly: its destination is a numbered handle of the seat's prefix.
func (m seatMoveRun) decode(raw []byte) (moveRecord, error) {
	obj, err := strictObject(raw, "v", keyDest, keyStep, keySeatSeq, keyClaimMS)
	if err != nil {
		return moveRecord{}, err
	}
	for _, key := range []string{"v", keySeatSeq, keyClaimMS} {
		if obj[key].Kind() != proto.KindInt {
			return moveRecord{}, fmt.Errorf("%s is not a number", key)
		}
	}
	if obj["v"].Int() != wireMajor || obj[keyDest].Kind() != proto.KindString || obj[keyStep].Kind() != proto.KindString {
		return moveRecord{}, errors.New("its version or its words are wrong")
	}
	rec := moveRecord{dest: obj[keyDest].Str(), step: obj[keyStep].Str(), seatSeq: obj[keySeatSeq].Int(), claimMS: obj[keyClaimMS].Int()}
	seat, ok := proto.ParseHandle(m.handle)
	to, isHandle := proto.ParseHandle(rec.dest)
	if !ok || !isHandle || to.String() != rec.dest || to.Prefix() != seat.Prefix() {
		return moveRecord{}, errors.New("its destination is no seat of this one's prefix")
	}
	if !slices.Contains([]string{moveParking, moveParked, moveAdding, moveDone}, rec.step) {
		return moveRecord{}, errors.New("it names no step of a move")
	}
	return rec, nil
}

func (m seatMoveRun) write(rec moveRecord) error {
	if err := os.MkdirAll(filepath.Dir(m.file), moveDirMode); err != nil {
		return err
	}
	doc := proto.Obj(
		proto.M("v", proto.Int(wireMajor)), proto.M(keyDest, proto.Str(rec.dest)),
		proto.M(keyStep, proto.Str(rec.step)), proto.M(keySeatSeq, proto.Int(rec.seatSeq)), proto.M(keyClaimMS, proto.Int(rec.claimMS)),
	)
	return state.WriteFile(m.file, append(doc.Compact(), '\n'), moveMode, -1)
}
