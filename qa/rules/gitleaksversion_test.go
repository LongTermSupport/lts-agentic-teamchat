package rules

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

// fakeVersion is a gitleaks stand-in: it answers the version question with a fixed text or error.
type fakeVersion struct {
	out string
	err error
}

func (f fakeVersion) Version() (string, error) { return f.out, f.err }

const lockWithGitleaks = "[tools]\nactionlint = \"1.7.1\"\ngitleaks = \"8.30.1\"\n"

func TestTheLockedGitleaksVersionIsRead(t *testing.T) {
	got, err := lockedGitleaksVersion(lockWithGitleaks)
	if err != nil {
		t.Fatalf("a lock naming gitleaks failed: %v", err)
	}
	if got != "8.30.1" {
		t.Fatalf("locked version = %q, want 8.30.1", got)
	}
}

func TestALockWithNoGitleaksLineFailsByName(t *testing.T) {
	_, err := lockedGitleaksVersion("[tools]\nactionlint = \"1.7.1\"\n")
	if err == nil || !strings.Contains(err.Error(), "gitleaks") {
		t.Fatalf("a lock with no gitleaks line gave %v, want an error naming gitleaks", err)
	}
}

func TestTheInstalledGitleaksMustBeTheLockedVersion(t *testing.T) {
	cases := []struct {
		name    string
		tool    fakeVersion
		wantErr string
	}{
		{"the locked version passes", fakeVersion{out: "8.30.1\n"}, ""},
		{"another version fails by name", fakeVersion{out: "8.29.0\n"}, "8.29.0"},
		{"a missing binary fails by name", fakeVersion{err: exec.ErrNotFound}, "gitleaks"},
		{"an unreadable version fails by name", fakeVersion{out: "\n"}, "version"},
		{"a failing version call fails", fakeVersion{err: errors.New("exit status 2")}, "exit status 2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := checkGitleaksVersion(c.tool, "8.30.1")
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("got %v, want an error containing %q", err, c.wantErr)
			}
		})
	}
}
