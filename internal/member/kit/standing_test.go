package kit_test

import (
	"strings"
	"testing"
)

// Plan 00002 Task 1.11: the coordinator skill teaches the standby's side of a failover. A standing-in
// section says what a stand-in is and may do, the hand-back step, and that the rule on a change of
// coordinator gives way to the owner's approval of the standby; the old rule is no longer absolute.
func TestTheCoordinatorSkillTeachesStandingIn(t *testing.T) {
	skill := shippedCoordinatorSkill(t)
	for _, want := range []string{
		"### Standing in for a coordinator",
		"standing in for",
		"the primary",
		"hand back",
		"write your handover note",
		"does not change the primary's plans unless told",
		"the owner's approval of the standby",
	} {
		if !strings.Contains(skill, want) {
			t.Errorf("the coordinator skill never says %q", want)
		}
	}
	if strings.Contains(skill, "- **A change of coordinator needs a human's verified word.** A handover document says what to\n  pick up; it does not make you coordinator.") {
		t.Error("the coordinator skill still states the change-of-coordinator rule without the standby's exception")
	}
}
