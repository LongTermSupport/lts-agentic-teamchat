package land

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// Runner runs one command and returns its standard output. A failure carries the command's
// standard error.
type Runner func(name string, args ...string) ([]byte, error)

// ExecRunner is the Runner that runs the command on this machine.
func ExecRunner(name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(stderr.String()))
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
	out, err := f.Run("gh", "api", "--paginate",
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

// PushMain pushes sha to main over HTTPS with gh's git credential helper set for this push only.
func (f *ExecForge) PushMain(sha string) error {
	_, err := f.Run("git",
		"-c", "credential.helper=",
		"-c", "credential.helper=!gh auth git-credential",
		"push", f.URL, sha+":refs/heads/main")
	return err
}
