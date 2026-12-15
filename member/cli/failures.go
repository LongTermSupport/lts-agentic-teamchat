package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	hostfailures "github.com/LongTermSupport/lts-agentic-teamchat/internal/failures"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// verbFailures is the failed delivery record's verb (Plan 00018, issue 131).
const verbFailures = "failures"

// ExitFailuresPartial is the exit of `failures` that read some stores and not all: its output is
// partial data, and its stderr names each store it could not read or trust.
const ExitFailuresPartial term.ExitCode = 3

const (
	flagSince      = "since"
	flagMember     = "member"
	flagAllMembers = "all-members"
	groupMembers   = "members"
)

// failuresIdentify tells whose store a seat directory holds, for --member; a seam, so a test
// need not write a whole store.
var failuresIdentify = state.StoreHandle

func validSeatID(s string) bool {
	h, ok := proto.ParseHandle(s)
	return ok && h.String() == s
}

const msgFailuresHome exits.Template = "HOME does not name a home directory, so the default places of member stores are unknown; name them with --state"

var checkSeatID = &checker{validSeatID, "--{} takes a full seat ID such as repo.2+site.podman, never a nickname"}

var failuresVerb = Verb{
	Name: verbFailures,
	Flags: []Flag{
		{Name: flagSince, Value: "MS", Required: true, check: checkCount},
		teamFlag,
		{Name: flagAllMembers, Group: groupMembers},
		{Name: flagMember, Value: "SEAT", Repeat: true, Group: groupMembers, check: checkSeatID},
		{Name: flagState, Value: valueDir, Repeat: true, check: checkDir},
	},
	Does: "the failed deliveries recorded by this host's members, one JSON object per line on stdout, oldest first, " +
		"each newer than --since (Unix milliseconds); a plain host process runs it, not a seat session",
	Notes: failuresNotes,
}

func failuresNotes() string {
	return strings.Join([]string{
		"    Each line has the keys v (1), team, seat (the addressee's full seat ID), reason (bounced or no-receipt), at_ms and item (the send's event ID); it carries no message text.",
		"    at_ms is when the record was written, never earlier than the record before it in its store: read again with a 60 s overlap and de-duplicate by (item, seat). A record dated ahead of the clock (it stepped back) is kept and printed with at_ms read as now; a note on stderr counts those more than two minutes ahead, and the exit is not changed by it.",
		"    --all-members reads every member store the host owns: the host member's seat state, and the owner's seat store (its sessions' seats and its pool's seats); --member SEAT, repeatable, reads those seats' stores only;",
		"    --state DIR, repeatable, reads the team directories under DIR instead of the default places; --team T limits the read to one team.",
		"    Stderr says how many stores were reached. A store it cannot read, a record it cannot trust or a name it cannot place is named there, the records of the rest are still printed, and the exit is 3: output with exit 3 is partial data.",
		"    Not reachable from a plain host process, and never reported as none: the stores of another OS user, of an LXC guest, and a container's own state; run the verb in that user, guest or seat.",
		"    Exit 0 with no output means at least one store was reached and held no failure newer than --since. A host that reaches no store at all exits 3 with \"no member store was reached\" on stderr: that is not a none.",
	}, "\n") + "\n"
}

// runFailures is `failures`.
func runFailures(e Env, inv Invocation) term.ExitCode {
	src, err := failuresSource(e, inv)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	since, given := inv.Flag(flagSince)
	ms, err := strconv.ParseInt(since, 10, 64)
	if !given || err != nil {
		return exits.Write(e.Stderr, usage(checkCount.msg, exits.Name(flagSince)))
	}
	q := hostfailures.Query{SinceMS: ms, NowMS: clock().Now().UnixMilli(), Members: inv.Values(flagMember)}
	if inv.Team != nil {
		q.Team = inv.Team.String()
	}
	if len(q.Members) > 0 {
		q.Identify = failuresIdentify
	}
	res := hostfailures.Collect(src, q)
	if err := hostfailures.Encode(e.Stdout, res.Records); err != nil {
		return exits.Write(e.Stderr, err)
	}
	for _, p := range res.Problems {
		if _, err := fmt.Fprintf(e.Stderr, "teamchat failures: %s\n", p); err != nil {
			return term.ExitFailure
		}
	}
	for _, n := range res.Notes {
		if _, err := fmt.Fprintf(e.Stderr, "teamchat failures: note: %s\n", n); err != nil {
			return term.ExitFailure
		}
	}
	if _, err := fmt.Fprintf(e.Stderr, "teamchat failures: reached %d stores\n", res.Reached); err != nil {
		return term.ExitFailure
	}
	if len(res.Problems) > 0 {
		return ExitFailuresPartial
	}
	return term.ExitOK
}

// failuresSource is where the verb looks: the --state roots, else the host member's seat state
// and the owner's seat store, either of which may be absent.
func failuresSource(e Env, inv Invocation) (hostfailures.Source, error) {
	if dirs := inv.Values(flagState); len(dirs) > 0 {
		var src hostfailures.Source
		for _, d := range dirs {
			src.States = append(src.States, hostfailures.Root{Path: d})
		}
		return src, nil
	}
	home := e.Getenv("HOME")
	l, err := paths.HomeLayout(home, e.Getenv("XDG_RUNTIME_DIR"))
	if err != nil {
		return hostfailures.Source{}, exits.New(exits.CodeRuntime, nil, msgFailuresHome)
	}
	stateHome, err := paths.StateHome(home, e.Getenv("XDG_STATE_HOME"))
	if err != nil {
		return hostfailures.Source{}, exits.New(exits.CodeRuntime, nil, msgFailuresHome)
	}
	return hostfailures.Source{
		States:     []hostfailures.Root{{Path: l.State(), Optional: true}},
		SeatStores: []hostfailures.Root{{Path: stateHome, Optional: true}},
	}, nil
}
