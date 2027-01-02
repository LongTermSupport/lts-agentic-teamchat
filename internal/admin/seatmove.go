package admin

import (
	"context"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/teamlock"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/state"
)

const (
	flagFrom = "from"
	flagTo   = "to"
	kindLXC  = "lxc"
)

const seatMoveHelp = `usage: teamchat-admin seat move --from T --to U --handle H [--dry-run]
Run by root. Moves the seat from team T to team U: it leaves T, then joins U, and the answer
holds its new credential, which teamchat seat place-issued reads on stdin where the session
runs. A move stopped part way is gone on with by running it again, which finishes it or says why it
cannot. --dry-run lists the steps and changes nothing.
`

// appliedTeam is what a dry run reads of one applied team.
type appliedTeam struct {
	id     paths.TeamID
	decl   declare.Team
	file   proto.Value
	roster apply.RosterFile
}

// readApplied refuses what a member verb refuses before it reads the roster: the team's guard,
// and a team with no declaration or no main room.
func readApplied(sys *System, id paths.TeamID) (appliedTeam, error) {
	if sys.Host.Guard == nil {
		return appliedTeam{}, teamlock.ErrNoGuard
	}
	if err := sys.Host.Guard(id); err != nil {
		return appliedTeam{}, err
	}
	decl, file, err := readTeamFile(sys.Host.Root, id)
	if err != nil {
		return appliedTeam{}, err
	}
	if err := hasMainRoom(sys.Host.Root, id); err != nil {
		return appliedTeam{}, err
	}
	roster, err := readRoster(sys, id)
	return appliedTeam{id: id, decl: decl, file: file, roster: roster}, err
}

// hasMainRoom refuses a team whose rooms file is missing or names no main room.
func hasMainRoom(root string, id paths.TeamID) error {
	raw, found, err := state.ReadFile(root+paths.RoomsFile(id), maxRosterFile)
	if err != nil {
		return err
	}
	if found {
		ids, err := apply.DecodeRooms(raw, id)
		if err != nil || ids.Main != "" {
			return err
		}
	}
	return &refusal{"team " + id.String() + " has no main room: run team apply first"}
}

// previewVerb is `seat add` and `seat remove` with --dry-run: the request read and refused as
// the member verb's, then what it would do, from the applied files alone.
func previewVerb(e Env, op string, args []string) term.ExitCode {
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	id, opArgs, err := memberArgs(op, args)
	if err != nil {
		return failWith(e, err)
	}
	byKey := map[string]proto.Value{}
	for _, m := range opArgs {
		byKey[m.Key] = m.Val
	}
	req, err := memberRequest(op, byKey)
	if err != nil {
		return failWith(e, err)
	}
	team, err := readApplied(sys, id)
	if err != nil {
		return failWith(e, err)
	}
	if p := team.roster.Pending; p != nil {
		return failWith(e, &refusal{id.String() + " has an unfinished " + unfinished(p) + ": no preview until it is finished"})
	}
	handle, err := apply.Preview(team.decl, team.roster, req)
	if err == nil && op != apply.OpMemberAdd {
		err = refuseCoordinator(sys, id, handle)
	}
	if err != nil {
		return failWith(e, &refusal{err.Error()})
	}
	var notes []string
	switch op {
	case apply.OpMemberAdd:
		notes = append(notes, "add "+handle+" to "+id.String()+" and print its credential")
	case apply.OpMemberPark:
		notes = append(notes, parkStep(handle, id))
	case apply.OpMemberRetire:
		notes = append(notes, "retire "+handle+" from "+id.String()+" for ever")
	}
	return answerPreview(e, handle, notes)
}

func parkStep(handle string, team paths.TeamID) string {
	return "park " + handle + " in " + team.String() + ", which revokes its credential there"
}

// answerPreview is a dry run's document: a member verb's with nothing changed.
func answerPreview(e Env, handle string, notes []string) term.ExitCode {
	doc := proto.Obj(
		proto.M("v", proto.Int(wireMajor)), proto.M("changed", lineArray(nil)),
		proto.M(keyHandle, proto.Str(handle)), proto.M("notes", lineArray(notes)),
	)
	return answer(e, string(doc.Compact())+"\n")
}

// seatMove is `seat move` (Plan 00040). Its --dry-run takes no lock, as it writes nothing.
func seatMove(ctx context.Context, e Env, args []string) term.ExitCode {
	flags, err := parseFlags(args, []string{flagFrom, flagTo, keyHandle}, flagDryRun)
	if err != nil {
		return failWith(e, err)
	}
	from, err := moveTeam(flags, flagFrom)
	if err != nil {
		return failWith(e, err)
	}
	to, err := moveTeam(flags, flagTo)
	if err != nil {
		return failWith(e, err)
	}
	if from == to {
		return failWith(e, usagef("--%s and --%s are two different teams", flagFrom, flagTo))
	}
	v, given := flags[keyHandle]
	if !given {
		return failWith(e, usagef("--%s is required", keyHandle))
	}
	if _, err := handleArg(v); err != nil {
		return failWith(e, err)
	}
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	if flags[flagDryRun] != flagTrue {
		return moveSeat(ctx, e, sys, from, to, v)
	}
	source, err := readApplied(sys, from)
	if err != nil {
		return failWith(e, err)
	}
	dest, err := readApplied(sys, to)
	if err != nil {
		return failWith(e, err)
	}
	// The record's name holds the handle, which is a member handle only once this parses.
	if h, ok := proto.ParseHandle(v); ok && h.String() == v {
		if err := newSeatMove(sys, from, to, v).underWay(dest); err != nil {
			return failWith(e, err)
		}
	}
	handle, problems, err := checkMove(sys, source, dest, v)
	if err != nil {
		return failWith(e, err)
	}
	if len(problems) > 0 {
		return failWith(e, cannotStart(problems))
	}
	return answerPreview(e, handle, []string{
		parkStep(v, from),
		"add " + handle + " to " + to.String() + addFlags(source.roster.Members[v]) + " and print its credential",
		"then, where the session runs: place that credential",
		"then the session takes the new seat and releases the old",
		"the work ledger stays with " + from.String() + ": close its open rows or hand them on first",
	})
}

func moveTeam(flags map[string]string, name string) (paths.TeamID, error) {
	v, given := flags[name]
	if !given {
		return paths.TeamID{}, usagef("--%s is required", name)
	}
	id, err := paths.ParseTeamID(v)
	if err != nil {
		return paths.TeamID{}, usagef("--%s: %v", name, err)
	}
	return id, nil
}

func cannotStart(problems []string) error {
	return &refusal{"the move cannot start: " + strings.Join(problems, "; ")}
}

// checkMove is every reason the seat cannot move, and with none the handle it takes in dest:
// the next free one of its prefix.
func checkMove(sys *System, source, dest appliedTeam, seat string) (string, []string, error) {
	var problems []string
	for _, t := range []appliedTeam{source, dest} {
		if p := t.roster.Pending; p != nil {
			problems = append(problems, t.id.String()+" has an unfinished "+unfinished(p))
		}
	}
	m, known := source.roster.Members[seat]
	switch {
	case !known:
		return "", append(problems, seat+" is not a member of "+source.id.String()), nil
	case m.State != apply.MemberEnrolled:
		problems = append(problems, seat+" is "+m.State+" in "+source.id.String())
	}
	coordinator, err := isCoordinator(sys, source.id, seat)
	if err != nil {
		return "", nil, err
	}
	if coordinator {
		problems = append(problems, seat+" is the coordinator of "+source.id.String())
	}
	// An LXC seat's entries are in the team's approval, not in the file names reads.
	if m.Kind == kindLXC {
		problems = append(problems, seat+" is an LXC seat: its declaration moves it")
	}
	if names(source.file, seat) {
		problems = append(problems, source.id.String()+"'s declaration names "+seat+": take it out, approve and apply first")
	}
	h, ok := proto.ParseHandle(seat)
	if !ok {
		return "", nil, usagef("%q is not a member handle", seat)
	}
	to, err := apply.Preview(dest.decl, dest.roster, apply.MemberRequest{
		Op: apply.OpMemberAdd, Prefix: h.Prefix().String(), Next: true, Kind: m.Kind, HumanText: m.HumanText, Credential: apply.CredPassword,
	})
	switch {
	case err != nil:
		problems = append(problems, dest.id.String()+": "+err.Error())
	case names(dest.file, to):
		problems = append(problems, dest.id.String()+"'s declaration names "+to)
	}
	return to, problems, nil
}

// addFlags is the add's flags for what the seat has beyond the defaults.
func addFlags(m apply.Member) string {
	var out string
	if !m.HumanText {
		out += " --" + flagHumanText + " false"
	}
	if m.Until != "" {
		out += " --" + keyUntil + " " + m.Until
	}
	if m.Note != "" {
		// Free text is not repeated: the answer is pasted from, and its escapes are not a shell's.
		out += ", its --" + keyNote + " (member list shows it)"
	}
	if out == "" {
		return ""
	}
	return " with" + out
}

// unfinished names a pending operation, with its handle when it has one.
func unfinished(p *apply.Pending) string {
	if p.Handle == "" {
		return p.Op
	}
	return p.Op + " of " + p.Handle
}

// names is whether a declaration holds the handle anywhere: as a value or as a key.
func names(v proto.Value, handle string) bool {
	if v.Kind() == proto.KindString {
		return v.Str() == handle
	}
	return slices.ContainsFunc(v.Items(), func(item proto.Value) bool { return names(item, handle) }) ||
		slices.ContainsFunc(v.Members(), func(m proto.Member) bool { return m.Key == handle || names(m.Val, handle) })
}
