package tlsverb

import (
	"io"
	"net/netip"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// The command line parser already holds --port, --listen and --per-source to their forms, so
// the verb's own checks of them are a second line: they are tested here on the text itself,
// which no parsed invocation can carry past the parser.

func testTeam(t *testing.T) paths.TeamID {
	t.Helper()
	inv := parsed(t, listenArgs...)
	return *inv.Team
}

func TestPortOfRefusesWhatIsNotAPortAndNamesTheFlag(t *testing.T) {
	team := testTeam(t)
	for name, c := range map[string]struct {
		text  string
		given bool
	}{
		"not given":                 {"", false},
		"a value that is not given": {"8448", false},
		"not a number":              {"http", true},
		"zero":                      {"0", true},
		"too large":                 {"65536", true},
		"negative":                  {"-1", true},
	} {
		t.Run(name, func(t *testing.T) {
			port, err := portOf(c.text, c.given, team)
			if err == nil {
				t.Fatalf("port %d accepted for %q", port, c.text)
			}
			if !strings.Contains(err.Error(), flagPort) {
				t.Errorf("the refusal does not name --%s: %v", flagPort, err)
			}
			requireRuntimeExit(t, err)
		})
	}
	for text, want := range map[string]uint16{"1": 1, "8448": 8448, "65535": 65535} {
		if port, err := portOf(text, true, team); err != nil || port != want {
			t.Errorf("port %s: got %d, %v", text, port, err)
		}
	}
}

// requireRuntimeExit holds a refusal to the runtime exit the unit's journal reports.
func requireRuntimeExit(t *testing.T, err error) {
	t.Helper()
	if code := exits.Write(io.Discard, err); code != term.ExitCode(78) {
		t.Errorf("the refusal exits %d, want 78: %v", code, err)
	}
}

func TestListenOfRefusesAnAddressThatIsNotOneAndNamesTheFlag(t *testing.T) {
	team := testTeam(t)
	if _, err := listenOf([]string{"192.0.2.10", "not-an-address"}, team, 8448); err == nil {
		t.Fatal("an address that does not parse was accepted")
	} else {
		if !strings.Contains(err.Error(), flagListen) {
			t.Errorf("the refusal does not name --%s: %v", flagListen, err)
		}
		requireRuntimeExit(t, err)
	}
	got, err := listenOf([]string{"192.0.2.10", "2001:db8::1"}, team, 8448)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.AddrPort{netip.MustParseAddrPort("192.0.2.10:8448"), netip.MustParseAddrPort("[2001:db8::1]:8448")}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("listen %v, want %v", got, want)
	}
}

func TestPerSourceOfRefusesWhatIsOutsideTheCapAndNamesTheFlag(t *testing.T) {
	team := testTeam(t)
	for name, text := range map[string]string{
		"not a number": "many",
		"zero":         "0",
		"negative":     "-3",
		"over the cap": strconv.Itoa(paths.MaxConnectionsPerSource + 1),
	} {
		t.Run(name, func(t *testing.T) {
			n, err := perSourceOf(text, true, team)
			if err == nil {
				t.Fatalf("per-source %d accepted for %q", n, text)
			}
			if !strings.Contains(err.Error(), flagPerSource) {
				t.Errorf("the refusal does not name --%s: %v", flagPerSource, err)
			}
			requireRuntimeExit(t, err)
		})
	}
	for text, want := range map[string]int{"1": 1, strconv.Itoa(paths.MaxConnectionsPerSource): paths.MaxConnectionsPerSource} {
		if n, err := perSourceOf(text, true, team); err != nil || n != want {
			t.Errorf("per-source %q: got %d, %v, want %d", text, n, err, want)
		}
	}
	if n, err := perSourceOf("", false, team); err != nil || n != 0 {
		t.Errorf("per-source not given: got %d, %v, want the terminator's default 0", n, err)
	}
}
