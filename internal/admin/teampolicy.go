package admin

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/modelladder"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/roles"
)

// noneText is a column with nothing to show.
const noneText = "-"

// teamPolicy is `team policy --team T` (Plan 00003 Task 1.4): the team's effective policy and each
// seat's role, as tab-separated lines on stdout. It reads the applied team.json and the roster
// file and writes nothing: no team lock, no child.
func teamPolicy(_ context.Context, e Env, args []string) term.ExitCode {
	flags, err := parseFlags(args, []string{flagTeam})
	if err != nil {
		return failWith(e, err)
	}
	team, err := teamFlag(flags)
	if err != nil {
		return failWith(e, err)
	}
	sys, code := e.system()
	if code != term.ExitOK {
		return code
	}
	decl, _, err := readTeamFile(sys.Host.Root, team)
	if err != nil {
		return failWith(e, err)
	}
	roster, err := readRoster(sys, team)
	if err != nil {
		return failWith(e, err)
	}
	var b strings.Builder
	b.WriteString("team\t" + team.String() + "\n")
	for _, r := range roles.All {
		line, err := floorLine(r, decl.Policy)
		if err != nil {
			return failWith(e, err)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("deployers\t" + strconv.Itoa(decl.Policy.Deployers) + "\n")
	b.WriteString("authorisers\t" + listText(decl.Policy.Authorisers) + "\n")
	b.WriteString("allow\t" + listText(decl.Policy.Allow) + "\n")
	for _, handle := range slices.Sorted(maps.Keys(roster.Members)) {
		role := roles.Worker
		if handle == roster.Coordinator {
			role = roles.Coordinator
		}
		b.WriteString("seat\t" + handle + "\t" + string(role) + "\t" + roster.Members[handle].State + "\n")
	}
	return answer(e, b.String())
}

// floorLine is a role's line: its effective floor, where the floor comes from (declared, the
// contract's default, or none) and the absolute floor no team may go below.
func floorLine(r roles.Role, p declare.Policy) (string, error) {
	c, ok := roles.ContractOf(r)
	if !ok {
		return "", fmt.Errorf("role %q has no contract", r)
	}
	effective, source := noneText, "none"
	if f, declared := p.Floors[r]; declared {
		effective, source = floorText(f), "declared"
	} else if f, has := c.DefaultFloor(); has {
		effective, source = floorText(f), "default"
	}
	absolute := noneText
	if f, has := c.AbsoluteFloor(); has {
		absolute = floorText(f)
	}
	return "floor\t" + string(r) + "\t" + effective + "\t" + source + "\t" + absolute, nil
}

func floorText(f modelladder.Floor) string { return f.Model() + " " + f.Effort.String() }

func listText(list []string) string {
	if len(list) == 0 {
		return noneText
	}
	return strings.Join(list, ",")
}
