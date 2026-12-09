package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

func TestASaveUnderAFileFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (store.Store{Dir: filepath.Join(file, "skills")}).Save(set("v1.0.0")); err == nil {
		t.Fatal("saved under a file")
	}
}

func TestALinkToAnythingButAVersionIsRefused(t *testing.T) {
	s := open(t)
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(s.Dir, "current")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Current(); !errors.Is(err, store.ErrVersion) {
		t.Fatal(err)
	}
}

func TestACurrentThatIsNotALinkIsAnError(t *testing.T) {
	s := open(t)
	if err := os.MkdirAll(filepath.Join(s.Dir, "current"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Current(); err == nil || errors.Is(err, store.ErrNone) {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.0.0")); err == nil {
		t.Fatal("saved over a current that is not a link")
	}
}

func TestAPreviousThatCannotBeReplacedFailsTheSaveAndKeepsCurrent(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(s.Dir, "previous", "inside")
	if err := os.MkdirAll(blocker, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.1.0")); err == nil {
		t.Fatal("a previous that is a directory was replaced")
	}
	cur, err := s.Current()
	if err != nil || cur.Version != "v1.0.0" {
		t.Fatalf("%+v %v", cur, err)
	}
}

func TestAPreviousThatIsNotALinkFailsThePrune(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, "previous"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.0.0")); err == nil {
		t.Fatal("a store with a damaged previous was pruned")
	}
}

func TestAVersionDirectoryThatIsDamagedBlocksASave(t *testing.T) {
	s := open(t)
	if err := os.MkdirAll(filepath.Join(s.Dir, "versions", "v1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.0.0")); err == nil {
		t.Fatal("saved over a damaged version")
	}
}

func TestAnUnreadableStoreDirectoryFailsTheSave(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(s.Dir, "versions")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "versions"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(set("v1.1.0")); err == nil {
		t.Fatal("saved with versions not a directory")
	}
}
