package land

import (
	"fmt"
	"io"
)

const usage = "usage: land check <sha> <branch> | land push <sha> <branch>"

// Run is the command: args are the verb and its arguments, requiredPath the actions-qa-ci
// configuration. The verdict goes to stdout, every diagnostic to stderr; the result is the exit
// code (0 ok, 1 refused or failed, 2 bad usage).
func Run(args []string, requiredPath string, f Forge, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 3 && args[0] == "check":
		return act(stderr, requiredPath, func(required []string) error {
			if err := Check(f, required, args[1], args[2]); err != nil {
				return err
			}
			_, err := fmt.Fprintf(stdout, "ok %s: every required check succeeded on it\n", args[1])
			return err
		})
	case len(args) == 3 && args[0] == "push":
		return act(stderr, requiredPath, func(required []string) error {
			line, err := Push(f, required, args[1], args[2])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(stdout, line)
			return err
		})
	}
	if _, err := fmt.Fprintln(stderr, usage); err != nil {
		return 1
	}
	return 2
}

func act(stderr io.Writer, requiredPath string, do func(required []string) error) int {
	required, err := ReadRequired(requiredPath)
	if err == nil {
		err = do(required)
	}
	if err != nil {
		if _, werr := fmt.Fprintln(stderr, err); werr != nil {
			return 1
		}
		return 1
	}
	return 0
}
