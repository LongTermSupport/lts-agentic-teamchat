package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/reltag"
)

func TestRunRefusesWhatItCannotCheck(t *testing.T) {
	for name, c := range map[string]struct {
		args []string
		code int
		says string
	}{
		"too few arguments": {[]string{"."}, exitUsage, "usage:"},
		"no repository":     {[]string{t.TempDir(), "v1.2.3", "abc"}, exitRefused, "there is no tag v1.2.3"},
	} {
		var out, diag bytes.Buffer
		code := run(t.Context(), c.args, &out, &diag)
		if code != c.code || out.Len() != 0 || !strings.Contains(diag.String(), c.says) {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, out.String(), diag.String())
		}
	}
}

// signed is a repository whose main lists the key that signed the tag v1.2.3, and its commit.
func signed(t *testing.T) (dir, commit string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir = t.TempDir()
	keys := t.TempDir()
	key := filepath.Join(keys, "key")
	do := func(name string, args ...string) string {
		c := exec.CommandContext(t.Context(), name, args...)
		c.Dir = dir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v: %s", name, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git := []string{"-c", "user.name=t", "-c", "user.email=t@host.example", "-c", "gpg.format=ssh", "-c", "user.signingkey=" + key}
	do("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
	pub, err := fs.ReadFile(os.DirFS(keys), "key.pub")
	if err != nil {
		t.Fatal(err)
	}
	do("git", "init", "-q", "-b", "main")
	if err := os.Mkdir(filepath.Join(dir, ".github"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, reltag.ListPath), append([]byte("tagger "), pub...), 0o600); err != nil {
		t.Fatal(err)
	}
	do("git", "add", "-A")
	do("git", append(git, "commit", "-q", "--no-gpg-sign", "-m", "c")...)
	do("git", "update-ref", "refs/remotes/origin/main", "HEAD")
	do("git", append(git, "tag", "-s", "-m", "release", "v1.2.3")...)
	return dir, do("git", "rev-parse", "HEAD")
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestRunAcceptsASignedTagAndSaysWho(t *testing.T) {
	dir, commit := signed(t)
	var out, diag bytes.Buffer
	if code := run(t.Context(), []string{dir, "v1.2.3", commit}, &out, &diag); code != exitOK || out.String() != "v1.2.3 is signed by tagger\n" {
		t.Fatalf("code %d, stdout %q, stderr %q", code, out.String(), diag.String())
	}
	if code := run(t.Context(), []string{dir, "v1.2.3", commit}, broken{}, &diag); code != exitRefused {
		t.Fatalf("an answer that cannot be written gave code %d", code)
	}
}
