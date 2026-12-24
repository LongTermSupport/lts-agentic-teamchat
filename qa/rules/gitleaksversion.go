package rules

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// versioned is the part of the secret scanner this check asks first: its version.
type versioned interface {
	Version() (string, error)
}

var lockedGitleaks = regexp.MustCompile(`(?m)^gitleaks\s*=\s*"([^"]+)"`)

// lockedGitleaksVersion reads the gitleaks version from the text of the QA tool's tools.lock.
func lockedGitleaksVersion(lock string) (string, error) {
	m := lockedGitleaks.FindStringSubmatch(lock)
	if m == nil {
		return "", errors.New("the QA tool's tools.lock names no gitleaks version")
	}
	return m[1], nil
}

// checkGitleaksVersion fails by name when the scanner is missing, prints no readable version, or
// is not the locked version.
func checkGitleaksVersion(tool versioned, locked string) error {
	out, err := tool.Version()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("gitleaks is not installed, so the fixture check has no verdict: %w", err)
		}
		return fmt.Errorf("gitleaks version could not be read: %w", err)
	}
	got := strings.TrimSpace(out)
	if got == "" {
		return errors.New("gitleaks printed no version, so the fixture check has no verdict")
	}
	if got != locked {
		return fmt.Errorf("gitleaks is version %s, the QA tool locks %s", got, locked)
	}
	return nil
}
