package rules

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// execGitleaks runs the real secret scanner: for its version, and, once verified, to scan.
type execGitleaks struct {
	path     string
	verified bool
}

// verifiedGitleaks is the scanner at path after its version was checked against the locked one. It
// is the only way to get a scanner that Scan accepts, so no scan runs on a binary of another version
// or on one that prints none.
func verifiedGitleaks(path, locked string) (execGitleaks, error) {
	g := execGitleaks{path: path}
	if err := checkGitleaksVersion(g, locked); err != nil {
		return execGitleaks{}, err
	}
	g.verified = true
	return g, nil
}

// command is the scanner started with the arguments given. The binary is the one found by looking
// the path up, as the shell would, so a bare name is searched for on PATH and a name that is nowhere
// is exec.ErrNotFound; the process is then described whole, rather than started from a variable.
func (g execGitleaks) command(args ...string) (*exec.Cmd, error) {
	resolved, err := exec.LookPath(g.path)
	if err != nil {
		return nil, err
	}
	return &exec.Cmd{Path: resolved, Args: append([]string{g.path}, args...)}, nil
}

// Version runs `<path> version` and returns what it printed on standard output. A missing binary
// comes back as exec.ErrNotFound, wrapped; a run that exits non-zero comes back as an error that
// names the tool and carries what it printed on standard error.
func (g execGitleaks) Version() (string, error) {
	cmd, err := g.command("version")
	if err != nil {
		return "", fmt.Errorf("%s version could not run: %w", g.path, err)
	}
	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("%s version exited with an error: %w: %s", g.path, err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("%s version could not run: %w", g.path, err)
	}
	return strings.TrimSpace(string(out)), nil
}
