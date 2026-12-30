package apply

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
)

// Plan 00002 Task 4.9: a run reads the host's switch from the marker the admin parent keeps; a Deps
// given no path reads as off, and a marker that cannot be read is an error, never off.
func TestDepsReadTheHostSwitchFromTheMarker(t *testing.T) {
	if on, err := (Deps{}).Armed(); err != nil || on {
		t.Fatalf("a Deps with no marker path = %v, %v; want off", on, err)
	}
	path := filepath.Join(t.TempDir(), "armed.json")
	if on, err := (Deps{ArmedPath: path}).Armed(); err != nil || on {
		t.Fatalf("a host that never recorded the switch = %v, %v; want off", on, err)
	}
	if err := failover.SetArmed(path, true); err != nil {
		t.Fatal(err)
	}
	if on, err := (Deps{ArmedPath: path}).Armed(); err != nil || !on {
		t.Fatalf("a host whose switch is on = %v, %v", on, err)
	}
	if err := os.WriteFile(path, []byte("on"), 0o600); err != nil {
		t.Fatal(err)
	}
	if on, err := (Deps{ArmedPath: path}).Armed(); err == nil {
		t.Fatalf("an unreadable marker = %v, nil; want an error", on)
	}
}
