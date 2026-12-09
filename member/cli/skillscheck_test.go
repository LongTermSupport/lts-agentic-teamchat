package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/check"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/fetch"
)

type fakeSkillsSource struct {
	result         fetch.Result
	err            error
	repo, clone, f string
}

func (f *fakeSkillsSource) Latest(context.Context, map[string]string) (fetch.Result, error) {
	return f.result, f.err
}

// skillsWorld is a store directory, a signers file and a faked source and clock.
type skillsWorld struct {
	store, signers string
	src            *fakeSkillsSource
	now            time.Time
}

func newSkillsWorld(t *testing.T) *skillsWorld {
	t.Helper()
	root := t.TempDir()
	w := &skillsWorld{store: filepath.Join(root, "skills"), signers: filepath.Join(root, "signers"), src: &fakeSkillsSource{}, now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	if err := os.Mkdir(w.store, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.signers, []byte("signer key"), 0o600); err != nil {
		t.Fatal(err)
	}
	was, wasNow := skillsSource, skillsNow
	t.Cleanup(func() { skillsSource, skillsNow = was, wasNow })
	skillsSource = func(repo, clone, signers string) (check.Source, error) {
		w.src.repo, w.src.clone, w.src.f = repo, clone, signers
		return w.src, nil
	}
	skillsNow = func() time.Time { return w.now }
	w.src.result = fetch.Result{
		Skills: skills.Skills{Version: "v1.2.3", Files: map[string][]byte{skills.Member: []byte("m"), skills.Coordinator: []byte("c"), skills.Liaison: []byte("l")}},
		Tag:    "refs/tags/v1.2.3", Object: "o",
	}
	return w
}

func (w *skillsWorld) args(extra ...string) []string {
	return append([]string{"skills", "check", "--repo", "https://skills.example/repo.git", "--store", w.store, "--signers", w.signers}, extra...)
}

func TestSkillsCheckUpdatesAndSaysSo(t *testing.T) {
	sw := newSkillsWorld(t)
	var w world
	if code := w.run(digest, sw.args()...); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err.String())
	}
	if w.out.String() != "updated v1.2.3\n" {
		t.Errorf("stdout %q", w.out.String())
	}
	if sw.src.repo != "https://skills.example/repo.git" || sw.src.f != sw.signers || sw.src.clone != filepath.Join(sw.store, "repo") {
		t.Errorf("source built with %q %q %q", sw.src.repo, sw.src.clone, sw.src.f)
	}
	var again world
	if code := again.run(digest, sw.args()...); code != term.ExitOK || again.out.String() != "not-due v1.2.3\n" {
		t.Fatalf("second run: exit %d, stdout %q", code, again.out.String())
	}
	sw.now = sw.now.Add(3 * time.Hour)
	var third world
	if code := third.run(digest, sw.args("--interval", "2h")...); code != term.ExitOK || third.out.String() != "unchanged v1.2.3\n" {
		t.Fatalf("third run: exit %d, stdout %q", code, third.out.String())
	}
}

func TestSkillsCheckFailureExitsNonZeroAndNamesTheError(t *testing.T) {
	sw := newSkillsWorld(t)
	sw.src.err = fetch.ErrUnsigned
	var w world
	if code := w.run(digest, sw.args()...); code != term.ExitFailure {
		t.Fatalf("exit %d, want failure", code)
	}
	if !strings.Contains(w.err.String(), "unsigned") && !strings.Contains(w.err.String(), "not signed") {
		t.Errorf("stderr %q does not say why", w.err.String())
	}
	if w.out.Len() != 0 {
		t.Errorf("a failed check wrote %q to stdout", w.out.String())
	}
	st, err := check.ReadState(sw.store)
	if err != nil || st.Error != "ErrUnsigned" {
		t.Fatalf("state %+v (%v)", st, err)
	}
}

func TestSkillsCheckRefusesAnIntervalOutsideTheRange(t *testing.T) {
	for _, bad := range []string{"30m", "13h", "soon"} {
		sw := newSkillsWorld(t)
		var w world
		if code := w.run(digest, sw.args("--interval", bad)...); code != exits.ExitUsage {
			t.Errorf("%s: exit %d, want usage", bad, code)
		}
	}
}

func TestSkillsCheckFailsOnAMissingSignersFileOrASourceThatCannotBeBuilt(t *testing.T) {
	sw := newSkillsWorld(t)
	if err := os.Remove(sw.signers); err != nil {
		t.Fatal(err)
	}
	var w world
	if code := w.run(digest, sw.args()...); code != term.ExitFailure {
		t.Errorf("no signers file: exit %d", code)
	}
	if err := os.WriteFile(sw.signers, []byte("k"), 0o600); err != nil {
		t.Fatal(err)
	}
	skillsSource = func(string, string, string) (check.Source, error) { return nil, errors.New("no git") }
	var w2 world
	if code := w2.run(digest, sw.args()...); code != term.ExitFailure || !strings.Contains(w2.err.String(), "no git") {
		t.Errorf("no source: exit %d, stderr %q", code, w2.err.String())
	}
}

func TestSkillsCheckTakesItsFlagsByName(t *testing.T) {
	sw := newSkillsWorld(t)
	var w world
	if code := w.run(digest, "skills", "check", "--store", sw.store); code != exits.ExitUsage {
		t.Errorf("missing flags: exit %d, want usage", code)
	}
}
