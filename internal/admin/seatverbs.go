package admin

import (
	"context"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	verbSeatAdd    = "seat add"
	verbSeatRemove = "seat remove"
	verbSeatMove   = "seat move"
	flagForEver    = "for-ever"
	flagDryRun     = "dry-run"
)

const seatAddHelp = `usage: teamchat-admin seat add --team T --prefix <repo>+<site>.<type> [--seat N|next] [--human-text true|false] [--avoid PARTS] [--until DAY] [--note TEXT] [--dry-run]
Run by root. Adds the next free seat to the team and prints the issued document, which
` + "`teamchat seat place-issued --checkout DIR`" + ` reads on stdin where the session runs. --until (as 2026-01-31) and --note record a temporary
seat, which member list shows; nothing removes it by itself. --dry-run says what it would do
and changes nothing.
`

const seatRemoveHelp = `usage: teamchat-admin seat remove --team T --handle H [--for-ever] [--dry-run]
Run by root. Takes the seat out of the team and revokes its credential; member return brings it
back. With --for-ever it is retired and can never return. The coordinator is refused. --dry-run
says what it would do and changes nothing.
`

// seatVerbs are the one-command forms of the member verbs (Plan 00040): each reads its own few
// flags and runs the member verb with the rest filled in, so it refuses, records and answers
// exactly as that verb does.
func seatVerbs() map[string]func(context.Context, Env, []string) term.ExitCode {
	return map[string]func(context.Context, Env, []string) term.ExitCode{
		verbSeatAdd:    seatAdd,
		verbSeatRemove: seatRemove,
		verbSeatMove:   seatMove,
	}
}

// seatAdd is `seat add`, its flags read before any seam (HV4).
func seatAdd(ctx context.Context, e Env, args []string) term.ExitCode {
	op, opArgs, dry, err := seatAddArgs(args)
	if err != nil {
		return failWith(e, err)
	}
	if dry {
		return previewVerb(e, op, opArgs)
	}
	return memberVerb(op)(ctx, e, opArgs)
}

// seatRemove is `seat remove`, its flags read before any seam (HV4). It refuses the
// coordinator in either form.
func seatRemove(ctx context.Context, e Env, args []string) term.ExitCode {
	op, opArgs, dry, err := seatRemoveArgs(args)
	if err != nil {
		return failWith(e, err)
	}
	if dry {
		return previewVerb(e, op, opArgs)
	}
	handle := opArgs[len(opArgs)-1]
	return guardedMemberVerb(op, func(sys *System, team paths.TeamID) error {
		return refuseCoordinator(sys, team, handle)
	})(ctx, e, opArgs)
}

// refuseCoordinator refuses a handle that is the team's coordinator.
func refuseCoordinator(sys *System, team paths.TeamID, handle string) error {
	is, err := isCoordinator(sys, team, handle)
	if err == nil && is {
		return &refusal{handle + " is the coordinator: change the declaration and run team apply first"}
	}
	return err
}

// isCoordinator is whether the team declares the handle its coordinator, it is acting as that,
// or a recorded switch is promoting it.
func isCoordinator(sys *System, team paths.TeamID, handle string) (bool, error) {
	decl, _, err := readTeamFile(sys.Host.Root, team)
	if err != nil {
		return false, err
	}
	roster, err := readRoster(sys, team)
	if err != nil {
		return false, err
	}
	promoting := roster.Pending != nil && roster.Pending.Switch != nil && roster.Pending.Switch.Promote == handle
	return handle == decl.Coordinator || handle == roster.Coordinator || promoting, nil
}

// seatAddArgs is `seat add` as `member add`: the next free seat unless --seat names one, the
// kind the prefix's type, a seat that reads human text unless --human-text says not, and the
// pool password, which is the credential `teamchat seat place-issued` places.
func seatAddArgs(args []string) (op string, opArgs []string, dry bool, err error) {
	flags, err := parseFlags(args, []string{flagTeam, keyPrefix, keySeat, flagHumanText, keyAvoid, keyUntil, keyNote}, flagDryRun)
	if err != nil {
		return "", nil, false, err
	}
	if _, err := teamFlag(flags); err != nil {
		return "", nil, false, err
	}
	s, given := flags[keyPrefix]
	if !given {
		return "", nil, false, usagef("--%s is required", keyPrefix)
	}
	p, ok := proto.ParsePrefix(s)
	if !ok {
		return "", nil, false, usagef("--%s %q is not <repo>+<site>.<type>", keyPrefix, s)
	}
	for name, value := range map[string]string{keySeat: seatNext, flagHumanText: flagTrue} {
		if _, given := flags[name]; !given {
			flags[name] = value
		}
	}
	flags[keyKind], flags[keyCredential] = p.Type, apply.CredPassword
	out := flagList(flags, flagTeam, keyPrefix, keySeat, keyKind, flagHumanText, keyCredential, keyAvoid, keyUntil, keyNote)
	return apply.OpMemberAdd, out, flags[flagDryRun] == flagTrue, nil
}

// seatRemoveArgs is `seat remove` as `member park`, which `member return` undoes, or with
// --for-ever as `member retire`, which nothing undoes.
func seatRemoveArgs(args []string) (op string, opArgs []string, dry bool, err error) {
	flags, err := parseFlags(args, []string{flagTeam, keyHandle}, flagForEver, flagDryRun)
	if err != nil {
		return "", nil, false, err
	}
	if _, err := teamFlag(flags); err != nil {
		return "", nil, false, err
	}
	if _, given := flags[keyHandle]; !given {
		return "", nil, false, usagef("--%s is required", keyHandle)
	}
	op = apply.OpMemberPark
	if _, forEver := flags[flagForEver]; forEver {
		op = apply.OpMemberRetire
	}
	return op, flagList(flags, flagTeam, keyHandle), flags[flagDryRun] == flagTrue, nil
}

// flagList is the named flags that are given, as `--name value` arguments in that order.
func flagList(flags map[string]string, names ...string) []string {
	var out []string
	for _, name := range names {
		if v, given := flags[name]; given {
			out = append(out, "--"+name, v)
		}
	}
	return out
}
