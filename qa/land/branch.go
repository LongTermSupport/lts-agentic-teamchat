package land

import (
	"errors"
	"fmt"
	"strings"
)

// landingPrefix starts every name a landing merge is pushed under, so the verb can never push to
// main or to a topic branch.
const landingPrefix = "ci/land-"

// Branch pushes the landing merge sha to a new branch of the remote and is the line saying so. A
// name the remote already holds is refused, naming the sha there: its check runs and its history
// are another commit's.
func Branch(f Forge, sha, branch string) (string, error) {
	switch {
	case sha == "":
		return "", errors.New("land: no sha given")
	case branch == "":
		return "", errors.New("land: no branch given")
	case !fullSHA.MatchString(sha):
		return "", fmt.Errorf("land: %q is not a full commit sha", sha)
	case !strings.HasPrefix(branch, landingPrefix) || branch == landingPrefix:
		return "", fmt.Errorf("land: a landing merge is pushed to a %s<topic> branch, not %q", landingPrefix, branch)
	}
	head, found, err := f.BranchHead(branch)
	if err != nil {
		return "", fmt.Errorf("land: read branch %s: %w", branch, err)
	}
	if found {
		return "", fmt.Errorf("land: branch %s exists on the remote at %s: a branch name is never reused", branch, head)
	}
	line, err := f.PushBranch(sha, branch)
	if err != nil {
		return "", fmt.Errorf("land: push %s to %s: %w", sha, branch, err)
	}
	return line, nil
}
