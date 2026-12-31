// Package helpcheck is the help detector: every command under cmd/, and every verb it names,
// answers --help and -h with help on stdout, nothing on stderr and exit 0.
package helpcheck

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/admin"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/loadgen"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// Result is what one run of a command gave.
type Result struct {
	Code           int
	Stdout, Stderr string
}

// Runner runs the binary at bin. An error is a run that gave no result, not a non-zero exit.
type Runner func(ctx context.Context, bin string, args ...string) (Result, error)

// Builder builds the command cmd/<name> and returns its binary's path.
type Builder func(ctx context.Context, name string) (string, error)

// Command is one command and the verbs it names, each as its words.
type Command struct {
	Name  string
	Verbs [][]string
}

// Commands are the repository's commands, each with the verbs its own table lists.
func Commands() []Command {
	return []Command{
		{Name: "teamchat", Verbs: cli.HelpVerbs()},
		{Name: "teamchat-admin", Verbs: admin.HelpVerbs()},
		{Name: "teamchat-loadgen", Verbs: loadgen.HelpVerbs()},
	}
}

// Check runs the command at bin alone and with each verb, under --help and -h, and returns one
// line for each run that did not answer with help.
func Check(ctx context.Context, run Runner, bin string, c Command) ([]string, error) {
	if len(c.Verbs) == 0 {
		return nil, fmt.Errorf("%s lists no verb, so nothing was judged", c.Name)
	}
	var found []string
	for _, words := range append([][]string{nil}, c.Verbs...) {
		for _, flag := range []string{"--help", "-h"} {
			args := append(slices.Clone(words), flag)
			line := c.Name + " " + strings.Join(args, " ")
			got, err := run(ctx, bin, args...)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", line, err)
			}
			if got.Code != 0 || got.Stderr != "" || !strings.Contains(got.Stdout, c.Name) && !strings.Contains(got.Stdout, "usage:") {
				found = append(found, fmt.Sprintf("%s: exit %d, stdout %q, stderr %q", line, got.Code, clip(got.Stdout), clip(got.Stderr)))
			}
		}
	}
	return found, nil
}

// clip is the start of s, enough to know what answered.
func clip(s string) string {
	const most = 80
	if len(s) > most {
		return s[:most]
	}
	return s
}

// Detect judges every command directory of cmds: one that listed does not name is a finding.
func Detect(ctx context.Context, cmds fs.FS, listed []Command, build Builder, run Runner) ([]string, error) {
	entries, err := fs.ReadDir(cmds, ".")
	if err != nil {
		return nil, fmt.Errorf("read the commands: %w", err)
	}
	if len(entries) == 0 {
		return nil, errors.New("no command to judge")
	}
	var found []string
	for _, entry := range entries {
		at := slices.IndexFunc(listed, func(c Command) bool { return c.Name == entry.Name() })
		if at < 0 {
			found = append(found, entry.Name()+": a command the help detector has no verbs for; add it to Commands")
			continue
		}
		bin, err := build(ctx, entry.Name())
		if err != nil {
			return nil, err
		}
		lines, err := Check(ctx, run, bin, listed[at])
		if err != nil {
			return nil, err
		}
		found = append(found, lines...)
	}
	return found, nil
}
