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
	flagForEver    = "for-ever"
)

const seatAddHelp = `usage: teamchat-admin seat add --team T --prefix <repo>+<site>.<type> [--seat N|next] [--human-text true|false] [--avoid PARTS] [--until DAY] [--note TEXT]
Run by root. Adds the next free seat to the team and prints the issued document, which
` + "`teamchat seat place-issued --checkout DIR`" + ` reads on stdin where the session runs. --until (as 2026-01-31) and --note record a temporary
seat, which member list shows; nothing removes it by itself.
`

const seatRemoveHelp = `usage: teamchat-admin seat remove --team T --handle H [--for-ever]
Run by root. Takes the seat out of the team and revokes its credential; member return brings it
back. With --for-ever it is retired and can never return. The coordinator is refused.
`

// seatVerbs are the one-command forms of the member verbs (Plan 00040): each reads its own few
// flags and runs the member verb with the rest filled in, so it refuses, records and answers
// exactly as that verb does.
func seatVerbs() map[string]func(context.Context, Env, []string) term.ExitCode {
	return map[string]func(context.Context, Env, []string) term.ExitCode{
		verbSeatAdd:    seatAdd,
		verbSeatRemove: seatRemove,
	}
}

// seatAdd is `seat add`, its flags read before any seam (HV4).
func seatAdd(ctx context.Context, e Env, args []string) term.ExitCode {
	op, opArgs, err := seatAddArgs(args)
	if err != nil {
		return failWith(e, err)
	}
	return memberVerb(op)(ctx, e, opArgs)
}

// seatRemove is `seat remove`, its flags read before any seam (HV4). It refuses the
// coordinator in either form.
func seatRemove(ctx context.Context, e Env, args []string) term.ExitCode {
	op, opArgs, err := seatRemoveArgs(args)
	if err != nil {
		return failWith(e, err)
	}
	handle := opArgs[len(opArgs)-1]
	return guardedMemberVerb(op, func(sys *System, team paths.TeamID) error {
		return refuseCoordinator(sys, team, handle)
	})(ctx, e, opArgs)
}

// refuseCoordinator refuses a handle that the team declares its coordinator, that is acting as
// it, or that a recorded switch is promoting.
func refuseCoordinator(sys *System, team paths.TeamID, handle string) error {
	decl, _, err := readTeamFile(sys.Host.Root, team)
	if err != nil {
		return err
	}
	roster, err := readRoster(sys, team)
	if err != nil {
		return err
	}
	promoting := roster.Pending != nil && roster.Pending.Switch != nil && roster.Pending.Switch.Promote == handle
	if handle == decl.Coordinator || handle == roster.Coordinator || promoting {
		return &refusal{handle + " is the coordinator: change the declaration and run team apply first"}
	}
	return nil
}

// seatAddArgs is `seat add` as `member add`: the next free seat unless --seat names one, the
// kind the prefix's type, a seat that reads human text unless --human-text says not, and the
// pool password, which is the credential `teamchat seat place-issued` places.
func seatAddArgs(args []string) (string, []string, error) {
	flags, err := parseFlags(args, []string{flagTeam, keyPrefix, keySeat, flagHumanText, keyAvoid, keyUntil, keyNote})
	if err != nil {
		return "", nil, err
	}
	if _, err := teamFlag(flags); err != nil {
		return "", nil, err
	}
	s, given := flags[keyPrefix]
	if !given {
		return "", nil, usagef("--%s is required", keyPrefix)
	}
	p, ok := proto.ParsePrefix(s)
	if !ok {
		return "", nil, usagef("--%s %q is not <repo>+<site>.<type>", keyPrefix, s)
	}
	for name, value := range map[string]string{keySeat: seatNext, flagHumanText: flagTrue} {
		if _, given := flags[name]; !given {
			flags[name] = value
		}
	}
	flags[keyKind], flags[keyCredential] = p.Type, apply.CredPassword
	out := flagList(flags, flagTeam, keyPrefix, keySeat, keyKind, flagHumanText, keyCredential, keyAvoid, keyUntil, keyNote)
	return apply.OpMemberAdd, out, nil
}

// seatRemoveArgs is `seat remove` as `member park`, which `member return` undoes, or with
// --for-ever as `member retire`, which nothing undoes.
func seatRemoveArgs(args []string) (string, []string, error) {
	flags, err := parseFlags(args, []string{flagTeam, keyHandle}, flagForEver)
	if err != nil {
		return "", nil, err
	}
	if _, err := teamFlag(flags); err != nil {
		return "", nil, err
	}
	if _, given := flags[keyHandle]; !given {
		return "", nil, usagef("--%s is required", keyHandle)
	}
	op := apply.OpMemberPark
	if _, forEver := flags[flagForEver]; forEver {
		op = apply.OpMemberRetire
	}
	return op, flagList(flags, flagTeam, keyHandle), nil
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
