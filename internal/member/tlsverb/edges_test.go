package tlsverb

import (
	"net/netip"
	"strings"
	"testing"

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
		"not given":    {"", false},
		"not a number": {"http", true},
		"zero":         {"0", true},
		"too large":    {"65536", true},
		"negative":     {"-1", true},
	} {
		t.Run(name, func(t *testing.T) {
			port, err := portOf(c.text, c.given, team)
			if err == nil {
				t.Fatalf("port %d accepted for %q", port, c.text)
			}
			if !strings.Contains(err.Error(), flagPort) {
				t.Errorf("the refusal does not name --%s: %v", flagPort, err)
			}
		})
	}
	port, err := portOf("8448", true, team)
	if err != nil || port != 8448 {
		t.Errorf("port 8448: got %d, %v", port, err)
	}
}

func TestListenOfRefusesAnAddressThatIsNotOneAndNamesTheFlag(t *testing.T) {
	team := testTeam(t)
	if _, err := listenOf([]string{"192.0.2.10", "not-an-address"}, team, 8448); err == nil {
		t.Fatal("an address that does not parse was accepted")
	} else if !strings.Contains(err.Error(), flagListen) {
		t.Errorf("the refusal does not name --%s: %v", flagListen, err)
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
		"over the cap": "257",
	} {
		t.Run(name, func(t *testing.T) {
			n, err := perSourceOf(text, true, team)
			if err == nil {
				t.Fatalf("per-source %d accepted for %q", n, text)
			}
			if !strings.Contains(err.Error(), flagPerSource) {
				t.Errorf("the refusal does not name --%s: %v", flagPerSource, err)
			}
		})
	}
	for text, want := range map[string]int{"1": 1, "256": 256} {
		if n, err := perSourceOf(text, true, team); err != nil || n != want {
			t.Errorf("per-source %q: got %d, %v, want %d", text, n, err, want)
		}
	}
	if n, err := perSourceOf("", false, team); err != nil || n != 0 {
		t.Errorf("per-source not given: got %d, %v, want the terminator's default 0", n, err)
	}
}
