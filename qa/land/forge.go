package land

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Runner runs one command and returns its standard output. A failure carries the command's
// standard error, and its standard output, where git's porcelain says why a push was refused.
type Runner func(name string, args ...string) ([]byte, error)

// ExecRunner is the Runner that runs git, unpaged, or gh api on this machine, and nothing else.
func ExecRunner(name string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	switch name {
	case "git":
		cmd = exec.CommandContext(context.Background(), "git", append([]string{"--no-pager"}, args...)...)
	case "gh":
		cmd = exec.CommandContext(context.Background(), "gh", append([]string{"api"}, args...)...)
	default:
		return nil, fmt.Errorf("%s: not a command land runs", name)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		said := strings.TrimSpace(stderr.String() + "\n" + string(out))
		return nil, fmt.Errorf("%s: %w: %s", name, err, said)
	}
	return out, nil
}

// ExecForge is the Forge over git and gh. Repo is owner/name; URL is the HTTPS address git
// reads and pushes. No credential is passed in an argument: the push takes it from gh's git
// credential helper, set for that one push.
type ExecForge struct {
	Repo string
	URL  string
	Run  Runner
}

// BranchHead asks the remote itself where the branch points, never a local ref.
func (f *ExecForge) BranchHead(branch string) (string, bool, error) {
	ref := "refs/heads/" + branch
	out, err := f.Run("git", "ls-remote", "--heads", f.URL, ref)
	if err != nil {
		return "", false, err
	}
	text := strings.TrimSpace(string(out))
	if text == "" {
		return "", false, nil
	}
	sha, gotRef, ok := strings.Cut(text, "\t")
	if !ok || gotRef != ref || strings.ContainsRune(text, '\n') {
		return "", false, fmt.Errorf("land: unexpected ls-remote line %q", text)
	}
	return sha, true, nil
}

// CheckRuns reads the check runs of exactly this sha through gh.
func (f *ExecForge) CheckRuns(sha string) ([]CheckRun, error) {
	out, err := f.Run("gh", "--hostname", "github.com", "--paginate",
		"repos/"+f.Repo+"/commits/"+sha+"/check-runs",
		"--jq", `.check_runs[] | [.name, .status, (.conclusion // "")] | @tsv`)
	if err != nil {
		return nil, err
	}
	var runs []CheckRun
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 || parts[0] == "" {
			return nil, fmt.Errorf("land: unexpected check run line %q", line)
		}
		runs = append(runs, CheckRun{Name: parts[0], Status: parts[1], Conclusion: parts[2]})
	}
	return runs, nil
}

// PushMain pushes sha to main over HTTPS with gh's git credential helper set for this push only,
// and is git's own account of the move. A push that moved nothing is a failure.
func (f *ExecForge) PushMain(sha string) (string, error) {
	out, err := f.Run("git",
		"-c", "credential.helper=",
		"-c", "credential.helper=!gh auth git-credential",
		"push", "--porcelain", f.URL, sha+":refs/heads/main")
	if err != nil {
		return "", err
	}
	// A porcelain line is the flag, a tab, from:to, a tab, the summary.
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 || parts[1] != sha+":refs/heads/main" {
			continue
		}
		if parts[0] == "=" {
			return "", fmt.Errorf("land: main did not move: it is at %s already", sha)
		}
		return parts[2] + " -> main", nil
	}
	return "", fmt.Errorf("land: unexpected push answer %q", out)
}
