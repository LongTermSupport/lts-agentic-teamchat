package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

func set(version string) skills.Skills {
	f := map[string][]byte{}
	for _, name := range skills.Required {
		f[name] = []byte(name + " " + version)
	}
	return skills.Skills{Version: version, Files: f}
}

func open(t *testing.T) store.Store {
	t.Helper()
	return store.Store{Dir: filepath.Join(t.TempDir(), "skills")}
}

func TestNothingSavedIsNone(t *testing.T) {
	s := open(t)
	if _, err := s.Current(); !errors.Is(err, store.ErrNone) {
		t.Fatal(err)
	}
	if _, err := s.Previous(); !errors.Is(err, store.ErrNone) {
		t.Fatal(err)
	}
}

func TestSaveThenCurrent(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	got, err := s.Current()
	if err != nil || got.Version != "v1.0.0" || string(got.Files[skills.Liaison]) != skills.Liaison+" v1.0.0" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.Previous(); !errors.Is(err, store.ErrNone) {
		t.Fatalf("a first save has a previous: %v", err)
	}
}

func TestASecondSaveKeepsTheLastGoodBeside(t *testing.T) {
	s := open(t)
	for _, v := range []string{"v1.0.0", "v1.1.0", "v1.2.0"} {
		if err := s.Save(set(v)); err != nil {
			t.Fatal(err)
		}
	}
	cur, err := s.Current()
	if err != nil || cur.Version != "v1.2.0" {
		t.Fatalf("%+v %v", cur, err)
	}
	prev, err := s.Previous()
	if err != nil || prev.Version != "v1.1.0" {
		t.Fatalf("%+v %v", prev, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "versions", "v1.0.0")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a version older than the last good is kept: %v", err)
	}
}

func TestAnIncompleteSetNeverReplacesTheGoodOne(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	bad := set("v1.1.0")
	delete(bad.Files, skills.Coordinator)
	if err := s.Save(bad); !errors.Is(err, skills.ErrIncomplete) {
		t.Fatal(err)
	}
	cur, err := s.Current()
	if err != nil || cur.Version != "v1.0.0" {
		t.Fatalf("%+v %v", cur, err)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("a temporary entry was left: %s", e.Name())
		}
	}
}

func TestAVersionThatIsNotAStableTagIsRefused(t *testing.T) {
	s := open(t)
	for _, v := range []string{"embedded", "../escape", "v1.0.0-rc1", "main", "v1.0"} {
		if err := s.Save(set(v)); !errors.Is(err, store.ErrVersion) {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestSavingTheSameVersionWithOtherContentIsRefused(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	other := set("v1.0.0")
	other.Files[skills.Member] = []byte("changed")
	if err := s.Save(other); !errors.Is(err, store.ErrChanged) {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatalf("the same content again: %v", err)
	}
}

func TestACurrentThatIsDamagedIsAnError(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(s.Dir, "versions", "v1.0.0", filepath.FromSlash(skills.Member))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Current(); err == nil || errors.Is(err, store.ErrNone) {
		t.Fatalf("%v", err)
	}
}

func TestAStaleTemporaryDirectoryIsClearedBySave(t *testing.T) {
	s := open(t)
	if err := os.MkdirAll(filepath.Join(s.Dir, ".tmp-stale"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, ".tmp-stale")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
