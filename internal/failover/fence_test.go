package failover

import (
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// healthTick is the health timer's period, the unit's OnUnitActiveSec (internal/unitfiles).
const healthTick = time.Minute

// Plan 00002 Task 1.8c: the fence tells a coordinator whose sync has failed to stand down, so it
// must fire well inside the shortest takeover. A seat is absent after AbsentAfter not-online
// readings one tick apart, so the earliest takeover is AbsentAfter-1 ticks after the first of
// them; the fence fires inside a third of that.
func TestTheFenceFiresWellInsideTheShortestTakeover(t *testing.T) {
	shortest := (AbsentAfter - 1) * healthTick
	if proto.FenceAfter <= 0 || 3*proto.FenceAfter > shortest {
		t.Fatalf("FenceAfter %s is not within a third of the shortest takeover %s", proto.FenceAfter, shortest)
	}
}
