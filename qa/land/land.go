// Package land decides whether a merge commit may move main, and moves it.
//
// A landing is allowed only when the branch the merge was pushed as still points at the merge,
// and every required check has completed with success on that very sha. A read that cannot
// reach a verdict is a refusal, never a pass.
package land

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// fullSHA is a whole commit sha. Anything shorter, or a name, could be read as one commit by
// the forge and as another by git.
var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

// CheckRun is one check of a commit as the forge reports it.
type CheckRun struct {
	Name       string
	Status     string
	Conclusion string
}

// Forge is the remote: where a branch points, the check runs of a sha, and the push to main.
type Forge interface {
	// BranchHead is the sha the named branch points at on the remote; false when it is not there.
	BranchHead(branch string) (string, bool, error)
	// CheckRuns are the check runs of exactly this sha, never of the branch's other commits.
	CheckRuns(sha string) ([]CheckRun, error)
	// PushMain moves main to sha and is the line saying from where to where.
	PushMain(sha string) (string, error)
	// PushBranch creates the named branch at sha, and fails when the remote holds the name.
	PushBranch(sha, branch string) (string, error)
}

// Check refuses unless branch points at sha on the remote and every required check has
// completed with success on sha. Every refusal found is named.
func Check(f Forge, required []string, sha, branch string) error {
	switch {
	case sha == "":
		return errors.New("land: no sha given")
	case branch == "":
		return errors.New("land: no branch given")
	case !fullSHA.MatchString(sha):
		return fmt.Errorf("land: %q is not a full commit sha", sha)
	}
	var refusals []string
	head, found, err := f.BranchHead(branch)
	if err != nil {
		return fmt.Errorf("land: read branch %s: %w", branch, err)
	}
	switch {
	case !found:
		refusals = append(refusals, fmt.Sprintf("branch %s is not on the remote", branch))
	case head != sha:
		refusals = append(refusals, fmt.Sprintf("branch %s is at %s, not %s: the name was reused, its runs are not the merge's", branch, head, sha))
	}
	return judge(f, required, sha, refusals)
}

// Push is Check, then the push of sha to main; the line says from where to where it moved.
func Push(f Forge, required []string, sha, branch string) (string, error) {
	if err := Check(f, required, sha, branch); err != nil {
		return "", err
	}
	line, err := f.PushMain(sha)
	if err != nil {
		return "", fmt.Errorf("land: push %s to main: %w", sha, err)
	}
	return line, nil
}

func judge(f Forge, required []string, sha string, refusals []string) error {
	if len(required) == 0 {
		return errors.New("land: no required checks to judge by")
	}
	runs, err := f.CheckRuns(sha)
	if err != nil {
		return fmt.Errorf("land: read check runs of %s: %w", sha, err)
	}
	if len(runs) == 0 {
		refusals = append(refusals, "no check runs for "+sha)
		return refuse(refusals)
	}
	// One name may have several runs on a sha, from two branches: each must have succeeded.
	byName := make(map[string][]CheckRun, len(runs))
	for _, r := range runs {
		byName[r.Name] = append(byName[r.Name], r)
	}
	for _, name := range required {
		if len(byName[name]) == 0 {
			refusals = append(refusals, name+" has no run")
		}
		for _, r := range byName[name] {
			switch {
			case r.Status != "completed":
				refusals = append(refusals, fmt.Sprintf("%s is %s", name, r.Status))
			case r.Conclusion != "success":
				refusals = append(refusals, fmt.Sprintf("%s concluded %s", name, r.Conclusion))
			}
		}
	}
	return refuse(refusals)
}

func refuse(refusals []string) error {
	if len(refusals) == 0 {
		return nil
	}
	return fmt.Errorf("land: refused: %s", strings.Join(refusals, "; "))
}
