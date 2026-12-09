package kit_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/kit"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func assembleWith(t *testing.T, s skills.Skills) paths.Kit {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "kit")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	k, err := paths.KitAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := kit.AssembleWith(dir, k, bytes.NewReader([]byte("bin")), s); err != nil {
		t.Fatal(err)
	}
	return k
}

// The kit's three skill files come from the one Skills value it is given.
func TestAssembleWithTakesEachSkillFromTheValue(t *testing.T) {
	s := skills.Skills{Version: "v9.9.9", Files: map[string][]byte{
		skills.Member:      []byte("m-text"),
		skills.Coordinator: []byte("c-text"),
		skills.Liaison:     []byte("l-text"),
	}}
	k := assembleWith(t, s)
	for path, want := range map[string]string{
		kit.Skill(k): "m-text", kit.CoordinatorSkill(k): "c-text", kit.LiaisonSkill(k): "l-text",
	} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s holds %q, want %q", path, got, want)
		}
	}
}

// An incomplete set is refused before anything is written.
func TestAssembleWithRefusesAnIncompleteSet(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kit")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	k, err := paths.KitAt(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = kit.AssembleWith(dir, k, bytes.NewReader([]byte("bin")), skills.Skills{Version: "v1.0.0"})
	if err == nil {
		t.Fatal("an empty set was assembled")
	}
	names, rerr := os.ReadDir(dir)
	if rerr != nil || len(names) != 0 {
		t.Fatalf("the directory was written: %v %v", names, rerr)
	}
}

// The default is the embedded text, so Assemble behaves as it did.
func TestAssembleUsesTheEmbeddedSet(t *testing.T) {
	if err := kit.Embedded().Validate(); err != nil {
		t.Fatal(err)
	}
	k := assembleWith(t, kit.Embedded())
	got, err := os.ReadFile(kit.Skill(k))
	if err != nil || !bytes.Equal(got, kit.Embedded().Files[skills.Member]) {
		t.Fatalf("%v", err)
	}
}
