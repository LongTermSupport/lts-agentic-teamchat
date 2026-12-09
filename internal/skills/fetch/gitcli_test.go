package fetch_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

// realRepo is an origin with a clone, and the pinned signer's allowed-signers file.
type realRepo struct {
	t       *testing.T
	origin  string // a work tree the tags are made in
	clone   string
	keys    string
	signers string
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
}

func needTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"git", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on PATH, so the real-git path is untested here", tool)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func (r *realRepo) key(name string) string {
	r.t.Helper()
	path := filepath.Join(r.keys, name)
	run(r.t, r.keys, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", path)
	return path
}

// pinned is the name of the key whose public half is the allowed signer.
const pinned = "pinned"

func newRealRepo(t *testing.T) *realRepo {
	t.Helper()
	needTools(t)
	root := t.TempDir()
	r := &realRepo{t: t, origin: filepath.Join(root, "origin"), clone: filepath.Join(root, "clone"), keys: filepath.Join(root, "keys")}
	for _, d := range []string{r.origin, r.keys} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	pub, err := os.ReadFile(r.key(pinned) + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	r.signers = filepath.Join(root, "allowed_signers")
	if err := os.WriteFile(r.signers, []byte("signer@example.invalid namespaces=\"git\" "+string(pub)), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, r.origin, "git", "init", "-q", "-b", "main")
	run(t, r.origin, "git", "config", "user.email", "t@example.invalid")
	run(t, r.origin, "git", "config", "user.name", "t")
	run(t, r.origin, "git", "config", "gpg.format", "ssh")
	run(t, r.origin, "git", "config", "commit.gpgsign", "false")
	for name, text := range map[string]string{skills.Member: "m", skills.Coordinator: "c", skills.Liaison: "l"} {
		path := filepath.Join(r.origin, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run(t, r.origin, "git", "add", ".")
	run(t, r.origin, "git", "commit", "-q", "-m", "skills")
	run(t, root, "git", "clone", "-q", r.origin, r.clone)
	return r
}

// tag makes a tag in the origin: signed with keyName when it is not "", annotated unless light.
func (r *realRepo) tag(name, keyName string, light bool) {
	r.t.Helper()
	switch {
	case light:
		run(r.t, r.origin, "git", "tag", name)
	case keyName == "":
		run(r.t, r.origin, "git", "tag", "-a", "-m", name, name)
	default:
		run(r.t, r.origin, "git", "-c", "user.signingkey="+filepath.Join(r.keys, keyName), "tag", "-s", "-m", name, name)
	}
}

func (r *realRepo) fetcher() fetch.Fetcher {
	return fetch.Fetcher{Git: fetch.GitCLI{Dir: r.clone, Remote: r.origin, AllowedSigners: r.signers}}
}

func TestRealGitAcceptsATagSignedByThePinnedSigner(t *testing.T) {
	r := newRealRepo(t)
	r.tag("v1.0.0", "pinned", false)
	res, err := r.fetcher().Latest(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Skills.Version != "v1.0.0" || string(res.Skills.Files[skills.Coordinator]) != "c" {
		t.Fatalf("%+v", res)
	}
}

func TestRealGitRefusals(t *testing.T) {
	cases := []struct {
		name string
		make func(r *realRepo)
		want error
	}{
		{"unsigned", func(r *realRepo) { r.tag("v1.0.0", "", false) }, fetch.ErrUnsigned},
		{"other key", func(r *realRepo) { r.key("other"); r.tag("v1.0.0", "other", false) }, fetch.ErrWrongSigner},
		{"lightweight", func(r *realRepo) { r.tag("v1.0.0", "", true) }, fetch.ErrLightweight},
		{"malformed", func(r *realRepo) { r.tag("release-1", "pinned", false) }, fetch.ErrMalformedTag},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRealRepo(t)
			c.make(r)
			if _, err := r.fetcher().Latest(context.Background(), nil); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

// A tag deleted and made again on another commit is seen by the accepted map.
func TestRealGitSeesAMovedTag(t *testing.T) {
	r := newRealRepo(t)
	r.tag("v1.0.0", "pinned", false)
	res, err := r.fetcher().Latest(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	run(t, r.origin, "git", "tag", "-d", "v1.0.0")
	run(t, r.origin, "git", "tag", "-a", "-m", "moved", "v1.0.0")
	_, err = r.fetcher().Latest(context.Background(), map[string]string{res.Tag: res.Object})
	if !errors.Is(err, fetch.ErrTagMoved) {
		t.Fatalf("%v", err)
	}
}

func TestRealGitFetchFailureIsAFailure(t *testing.T) {
	r := newRealRepo(t)
	g := fetch.GitCLI{Dir: r.clone, Remote: filepath.Join(r.keys, "no-such-repository"), AllowedSigners: r.signers}
	if _, err := (fetch.Fetcher{Git: g}).Latest(context.Background(), nil); err == nil {
		t.Fatal("a fetch from nowhere passed")
	}
}
