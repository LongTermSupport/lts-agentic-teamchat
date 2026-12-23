package cli

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/kit"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// pruneKits is the pruning of a kit root, over the running processes of this host; tests replace it.
var pruneKits = func(root string, apply bool) (kit.Plan, error) {
	return kit.Prune(root, apply, func() ([]kit.Use, error) { return kit.ScanUsesAtEverySpelling(os.DirFS("/proc"), root) })
}

// countOtherNamespaces is how many running processes are in a mount namespace other than this
// process's own, which the prune cannot judge; tests replace it.
var countOtherNamespaces = func() (int, error) { return kit.CountOtherMountNamespaces(os.DirFS("/proc")) }

// runKitPrune is `kit prune [--root DIR] [--apply]` (Plan 00027, issue 192): every kit of the host's
// kit root with its verdict and why, one line each on stdout; only with --apply are the removable
// ones removed, each then named on a line "removed". Run by hand as root, never scheduled. A
// verdict that could not be reached, or a removal that failed, is an error on stderr and a failing
// exit, with nothing claimed on stdout.
func runKitPrune(e Env, inv Invocation) term.ExitCode {
	root := paths.HostKitRoot
	if r, given := inv.Flag("root"); given {
		root = r
	}
	_, apply := inv.Flag("apply")
	plan, err := pruneKits(root, apply)
	if err != nil {
		return exits.Write(e.Stderr, err)
	}
	other, err := countOtherNamespaces()
	if err != nil {
		return exits.Write(e.Stderr, fmt.Errorf("counting the processes in other mount namespaces: %w", err))
	}
	if other > 0 {
		if _, err := fmt.Fprintf(e.Stderr, "%d process(es) in other mount namespaces were not judged\n", other); err != nil {
			return exits.Write(e.Stderr, err)
		}
	}
	var b strings.Builder
	for _, v := range plan.Verdicts {
		fmt.Fprintf(&b, "%s\t%s\t%s", v.Kit, v.Keep, v.Why)
		if len(v.PIDs) > 0 {
			b.WriteString("\tpids ")
			for i, pid := range v.PIDs {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(strconv.Itoa(pid))
			}
		}
		b.WriteByte('\n')
	}
	for _, k := range plan.Removed {
		fmt.Fprintf(&b, "removed\t%s\n", k)
	}
	_, err = fmt.Fprint(e.Stdout, b.String())
	return exits.Write(e.Stderr, err)
}
