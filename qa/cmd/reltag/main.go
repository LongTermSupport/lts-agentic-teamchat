// Command reltag refuses a release whose tag is not signed by a listed key, or does not name the
// version and the commit being released.
//
//	reltag <repository root> <tag> <commit>
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/reltag"
)

const (
	exitOK      = 0
	exitRefused = 1
	exitUsage   = 2

	listRef = "origin/main"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 3 {
		return say(stderr, exitUsage, "usage: reltag <repository root> <tag> <commit>")
	}
	who, err := reltag.Check(ctx, reltag.Release{Dir: args[0], Tag: args[1], Commit: args[2], ListRef: listRef})
	if err != nil {
		return say(stderr, exitRefused, "reltag: "+err.Error())
	}
	return say(stdout, exitOK, args[1]+" is signed by "+who)
}

// say writes one line and answers code, or exitRefused when the line cannot be written.
func say(w io.Writer, code int, line string) int {
	if _, err := fmt.Fprintln(w, line); err != nil {
		return exitRefused
	}
	return code
}
