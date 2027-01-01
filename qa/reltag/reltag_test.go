package reltag_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/qa/reltag"
)

const (
	listed   = "listed"
	unlisted = "unlisted"
	version  = "v1.2.3"
)

// repo is a repository with two signing keys, its main branch listing the first of them.
type repo struct {
	t    *testing.T
	dir  string
	keys string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &repo{t: t, dir: t.TempDir(), keys: t.TempDir()}
	for _, name := range []string{listed, unlisted} {
		r.cmd("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", filepath.Join(r.keys, name))
	}
	r.git("init", "-q", "-b", "main")
	r.commit(map[string]string{reltag.ListPath: r.entry(listed)})
	return r
}

func (r *repo) cmd(name string, args ...string) string {
	r.t.Helper()
	c := exec.CommandContext(r.t.Context(), name, args...)
	c.Dir = r.dir
	out, err := c.CombinedOutput()
	if err != nil {
		r.t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	return r.cmd("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@host.example", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}, args...)...)
}

func (r *repo) entry(key string) string {
	r.t.Helper()
	pub, err := fs.ReadFile(os.DirFS(r.keys), key+".pub")
	if err != nil {
		r.t.Fatal(err)
	}
	f := strings.Fields(string(pub))
	return "tagger namespaces=\"git\" " + f[0] + " " + f[1] + "\n"
}

// commit writes the files, commits them and returns the commit.
func (r *repo) commit(files map[string]string) string {
	r.t.Helper()
	for name, content := range files {
		path := filepath.Join(r.dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "c")
	return r.git("rev-parse", "HEAD")
}

func (r *repo) sign(tag, key string) {
	r.t.Helper()
	r.git("-c", "gpg.format=ssh", "-c", "user.signingkey="+filepath.Join(r.keys, key), "tag", "-s", "-m", "release", tag)
}

func (r *repo) check(tag, commit string) (string, error) {
	return reltag.Check(r.t.Context(), reltag.Release{Dir: r.dir, Tag: tag, Commit: commit, ListRef: "main"})
}

func TestATagSignedByAListedKeyIsAccepted(t *testing.T) {
	r := newRepo(t)
	head := r.git("rev-parse", "HEAD")
	r.sign(version, listed)
	who, err := r.check(version, head)
	if err != nil || who != "tagger" {
		t.Fatalf("signer %q, error %v", who, err)
	}
}

func TestEveryOtherTagIsRefusedByName(t *testing.T) {
	for name, c := range map[string]struct {
		make func(r *repo) (tag, commit string)
		says string
	}{
		"no such tag": {func(r *repo) (string, string) { return version, r.git("rev-parse", "HEAD") }, "no tag"},
		"lightweight": {func(r *repo) (string, string) {
			r.git("tag", version)
			return version, r.git("rev-parse", "HEAD")
		}, "not an annotated tag"},
		"unsigned": {func(r *repo) (string, string) {
			r.git("tag", "-a", "-m", "release", version)
			return version, r.git("rev-parse", "HEAD")
		}, "carries no SSH signature"},
		"unlisted signer": {func(r *repo) (string, string) {
			r.sign(version, unlisted)
			return version, r.git("rev-parse", "HEAD")
		}, "not signed by a listed key"},
		"another tag's name": {func(r *repo) (string, string) {
			r.sign("v1.0.0", listed)
			r.git("update-ref", "refs/tags/"+version, r.git("rev-parse", "refs/tags/v1.0.0"))
			return version, r.git("rev-parse", "HEAD")
		}, "names itself"},
		"another commit": {func(r *repo) (string, string) {
			r.sign(version, listed)
			return version, r.commit(nil)
		}, "not the commit being released"},
		"a list changed by the tagged commit only": {func(r *repo) (string, string) {
			r.git("checkout", "-q", "-b", "side")
			head := r.commit(map[string]string{reltag.ListPath: r.entry(unlisted)})
			r.sign(version, unlisted)
			return version, head
		}, "not signed by a listed key"},
		"no list on main": {func(r *repo) (string, string) {
			r.git("rm", "-q", reltag.ListPath)
			head := r.commit(nil)
			r.sign(version, listed)
			return version, head
		}, "the list of signers"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			tag, commit := c.make(r)
			who, err := r.check(tag, commit)
			if err == nil || who != "" || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("signer %q, error %v, want one saying %q", who, err, c.says)
			}
		})
	}
}
