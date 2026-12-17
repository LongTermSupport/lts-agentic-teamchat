package declare

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/duty"
)

// Plan 00002 Task 1.9: the declared standby's duty is `standby`, derived from `standbys` and never
// declared. It is a worker on the wire until the host tick makes it the coordinator.

func TestAStandbyHasTheStandbyDuty(t *testing.T) {
	const other = "myrepo.4+desk.podman"
	tm, err := decodeTeam0(t, func(m map[string]any) { m["standbys"] = []any{podman2} })
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	for handle, want := range map[string]duty.Duty{
		podman2:  duty.Standby,
		primary1: duty.Coordinator,
		other:    duty.Worker,
		host3:    duty.Host,
	} {
		if got := tm.DutyOf(handle); got != want {
			t.Errorf("DutyOf(%q) = %q, want %q", handle, got, want)
		}
	}
	none, err := decodeTeam0(t, func(map[string]any) {})
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got := none.DutyOf(podman2); got != duty.Worker {
		t.Errorf("with no standbys DutyOf(%q) = %q, want a worker", podman2, got)
	}
}

func TestTheStandbyDutyIsNeverDeclared(t *testing.T) {
	_, err := decodeTeam0(t, func(m map[string]any) {
		m["duties"] = map[string]any{podman2: "standby"}
	})
	var fe *FieldError
	if !errors.As(err, &fe) || !strings.Contains(err.Error(), "derived from standbys") {
		t.Fatalf("err %v, want a field error saying the duty is derived from standbys", err)
	}
}
