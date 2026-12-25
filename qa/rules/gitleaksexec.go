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

// scannerName is the one name the scanner is started by; the gate puts the pinned release first on
// PATH under it.
const scannerName = "gitleaks"

// verifiedGitleaks is the scanner found on PATH under its name, after its version was checked against
// the locked one. The file that printed the version is the file every scan runs: the path is looked
// up once and kept, so a binary put earlier on PATH afterwards takes no scan. It is the only way to
// get a scanner that Scan accepts, so no scan runs on a binary of another version or on one that
// prints none.
func verifiedGitleaks(locked string) (execGitleaks, error) {
	resolved, err := exec.LookPath(scannerName)
	if err != nil {
		return execGitleaks{}, fmt.Errorf("the secret scanner %s is not on PATH: %w", scannerName, err)
	}
	g := execGitleaks{path: resolved}
	if err := checkGitleaksVersion(g, locked); err != nil {
		return execGitleaks{}, err
	}
	g.verified = true
	return g, nil
}

// command is the scanner started with the arguments given: the constant name and the arguments,
// run from the resolved file. A scanner not yet verified is resolved here, as the shell would, so a
// name that is nowhere is exec.ErrNotFound.
func (g execGitleaks) command(args ...string) (*exec.Cmd, error) {
	resolved := g.path
	if !g.verified {
		found, err := exec.LookPath(g.path)
		if err != nil {
			return nil, err
		}
		resolved = found
	}
	cmd := exec.Command(scannerName, append([]string{"--no-banner"}, args...)...)
	cmd.Path = resolved
	cmd.Err = nil
	return cmd, nil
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
