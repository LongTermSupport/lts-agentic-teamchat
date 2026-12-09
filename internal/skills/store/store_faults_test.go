package store_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills/store"
)

var errInjected = errors.New("injected")

func noTemporaries(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("a temporary entry was left: %s", e.Name())
		}
	}
}

func TestAFailedRenameOfTheVersionLeavesTheGoodOneAndNoTemporary(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	defer store.FailRename(errInjected)()
	if err := s.Save(set("v1.1.0")); !errors.Is(err, errInjected) {
		t.Fatal(err)
	}
	cur, err := s.Current()
	if err != nil || cur.Version != "v1.0.0" {
		t.Fatalf("%+v %v", cur, err)
	}
	noTemporaries(t, s.Dir)
}

func TestAFailedLinkSwapLeavesTheGoodOne(t *testing.T) {
	s := open(t)
	if err := s.Save(set("v1.0.0")); err != nil {
		t.Fatal(err)
	}
	defer store.FailSymlink(errInjected)()
	if err := s.Save(set("v1.1.0")); !errors.Is(err, errInjected) {
		t.Fatal(err)
	}
	cur, err := s.Current()
	if err != nil || cur.Version != "v1.0.0" {
		t.Fatalf("%+v %v", cur, err)
	}
}

func TestAFailedListingFailsTheSaveAtEachStep(t *testing.T) {
	for _, letThrough := range []int{0, 1} {
		s := open(t)
		restore := store.FailReadDirAfter(letThrough, errInjected)
		err := s.Save(set("v1.0.0"))
		restore()
		if !errors.Is(err, errInjected) {
			t.Fatalf("after %d listings: %v", letThrough, err)
		}
	}
}

func TestAFailedTemporaryDirectoryFailsTheSave(t *testing.T) {
	s := open(t)
	defer store.FailMkdirTemp(errInjected)()
	if err := s.Save(set("v1.0.0")); !errors.Is(err, errInjected) {
		t.Fatal(err)
	}
}
