package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/skills"
)

func setOf(version string) skills.Skills {
	return skills.Skills{Version: version, Files: map[string][]byte{
		skills.Member:      []byte("m-" + version),
		skills.Coordinator: []byte("c-" + version),
		skills.Liaison:     []byte("l-" + version),
	}}
}

// A kit's identity is its binary and its skills version: the same binary with another version is
// stale and replaced, the same pair is left alone.
func TestPlaceWithJudgesAKitStaleWhenTheSkillsVersionDiffers(t *testing.T) {
	k := tempKit(t)
	if placed, err := PlaceWith(k, strings.NewReader("bin"), setOf("v1.0.0")); err != nil || !placed {
		t.Fatalf("first: placed %v, %v", placed, err)
	}
	if placed, err := PlaceWith(k, strings.NewReader("bin"), setOf("v1.0.0")); err != nil || placed {
		t.Fatalf("same pair: placed %v, %v; want left alone", placed, err)
	}
	if placed, err := PlaceWith(k, strings.NewReader("bin"), setOf("v1.0.1")); err != nil || !placed {
		t.Fatalf("new version: placed %v, %v; want assembled again", placed, err)
	}
	got, err := os.ReadFile(filepath.Join(k.String(), "plugin/teamchat/skills/coordinator/SKILL.md"))
	if err != nil || string(got) != "c-v1.0.1" {
		t.Fatalf("the coordinator skill is %q (%v), want the new version's", got, err)
	}
}

// A kit carries the version it was assembled with, in a file of the kit.
func TestPlaceWithRecordsTheSkillsVersionInTheKit(t *testing.T) {
	k := tempKit(t)
	if _, err := PlaceWith(k, strings.NewReader("bin"), setOf("v2.3.4")); err != nil {
		t.Fatal(err)
	}
	if got, err := Version(k); err != nil || got != "v2.3.4" {
		t.Fatalf("Version = %q (%v), want v2.3.4", got, err)
	}
}

// A kit whose version file was removed is not whole.
func TestMissingNamesTheVersionFile(t *testing.T) {
	k := tempKit(t)
	if _, err := Place(k, strings.NewReader("bin")); err != nil {
		t.Fatal(err)
	}
	if got, err := Version(k); err != nil || got != "embedded" {
		t.Fatalf("Version = %q (%v), want embedded", got, err)
	}
	if err := os.Remove(filepath.Join(k.String(), VersionFile)); err != nil {
		t.Fatal(err)
	}
	if missing, err := Missing(k); err != nil || len(missing) != 1 || missing[0] != VersionFile {
		t.Fatalf("missing %v (%v), want the version file", missing, err)
	}
	if _, err := Version(k); err == nil {
		t.Fatal("Version read a kit with no version file")
	}
}

// An incomplete set is refused before anything is placed.
func TestPlaceWithRefusesAnIncompleteSet(t *testing.T) {
	k := tempKit(t)
	if placed, err := PlaceWith(k, strings.NewReader("bin"), skills.Skills{Version: "v1.0.0"}); err == nil || placed {
		t.Fatalf("placed %v, %v; want a refusal", placed, err)
	}
	requireAbsent(t, k.String())
}
