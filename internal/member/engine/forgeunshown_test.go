package engine

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Issue 128: a held fetch whose facts cannot render as a line was skipped with no word. The
// delivery's other holds are told, and take names the one it cannot show, once.
func TestAHeldFetchThatCannotRenderIsReportedOnce(t *testing.T) {
	a := tid(t, "alpha")
	n := namer{server: paths.ServerName(a)}
	hold := func(id int, cause string) proto.ForgeHold {
		return proto.ForgeHold{From: agent(a, 2), ID: evID(id), Ref: "-", Cause: cause, UntilMS: startWall + proto.ForgeRetryLimitMs}
	}
	holds := []proto.ForgeHold{hold(1, "corrupt-cause"), hold(2, proto.CauseNotFound)}
	d := &deliveryState{}
	first := d.take("", n, holds, nil)
	if want := []string{evID(2)}; !slices.Equal(first.forge, want) {
		t.Errorf("told holds %q, want %q", first.forge, want)
	}
	if want := []string{evID(1)}; !slices.Equal(first.unshown, want) {
		t.Errorf("unshown holds %q, want %q", first.unshown, want)
	}
	if again := d.take("", n, holds, nil); len(again.unshown) != 0 {
		t.Errorf("a hold already named is named again: %q", again.unshown)
	}
}
