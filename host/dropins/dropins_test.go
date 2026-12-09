package dropins_test

import (
	"bytes"
	"net/netip"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/host/dropins"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/host"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func fixture(t *testing.T) (paths.TeamID, dropins.Pin) {
	t.Helper()
	team, err := paths.ParseTeamID("ops")
	if err != nil {
		t.Fatal(err)
	}
	version, err := paths.ParseServerVersion("1.9.4")
	if err != nil {
		t.Fatal(err)
	}
	return team, dropins.Pin{Version: version, MemoryHigh: "512M", CacheCapacityModifier: "0.5"}
}

// The two drop-ins are the host package's own render: the homeserver's, then the terminator's,
// each carrying the ExecStart= a unit runs.
func TestTheDropInsAreTheHostPackagesOwn(t *testing.T) {
	team, pin := fixture(t)
	listen := []netip.Addr{netip.MustParseAddr("192.0.2.10")}
	networks := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	server, terminator := dropins.Render(team, 8448, pin, listen, networks, nil)
	wantServer, wantTerminator := host.DropIns(team, 8448, pin, listen, networks, nil)
	if !bytes.Equal(server, wantServer) || !bytes.Equal(terminator, wantTerminator) {
		t.Fatal("a drop-in differs from the host package's")
	}
	for name, text := range map[string][]byte{"homeserver": server, "terminator": terminator} {
		if !strings.Contains(string(text), "ExecStart=") {
			t.Errorf("the %s drop-in has no ExecStart=:\n%s", name, text)
		}
	}
}
