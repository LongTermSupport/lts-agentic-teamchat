package kitparts_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/kit"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/kitparts"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func testKit(t *testing.T) paths.Kit {
	t.Helper()
	d, err := paths.ParseDigest("0123456789abcdef0123456789abcdef01234567")
	if err != nil {
		t.Fatal(err)
	}
	return paths.HostKitDir(d)
}

// The parts a consumer checks an assembled kit against are the parts the assembler places: one
// list, read from the kit package, never a copy.
func TestThePartsAreTheKitPackagesOwn(t *testing.T) {
	k := testKit(t)
	if got, want := kitparts.Parts(k), kit.Parts(k); !slices.Equal(got, want) || len(got) == 0 {
		t.Fatalf("Parts = %q, want %q", got, want)
	}
	if got, want := kitparts.Dirs(k), kit.Dirs(k); !slices.Equal(got, want) || len(got) == 0 {
		t.Fatalf("Dirs = %q, want %q", got, want)
	}
}

// Every directory is one of the parts, so a consumer that reads each part as a directory or a
// file by this list reads every directory as one.
func TestEveryDirIsAPart(t *testing.T) {
	k := testKit(t)
	parts := kitparts.Parts(k)
	for _, d := range kitparts.Dirs(k) {
		if !slices.Contains(parts, d) {
			t.Errorf("directory %q is no part of the kit", d)
		}
	}
}
