package failover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Plan 00002 Task 1.5: the runs the tick keeps between its runs are a file of the tick's own, read
// strictly, and a break (a boot, a homeserver restart, or a gap of more than three tick periods) is
// judged from two stamps of the boot clock, never from the wall clock.

func sampleSaved() Saved {
	return Saved{
		State: State{Primary: absent(7), Standby: online(4), Handbacks: 1, Quiet: 12},
		Stamp: Stamp{BootID: "boot-a", BootMS: 600_000, HomeserverSinceMS: 1_760_000_000_000},
	}
}

func TestSavedRunsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "failover.json")
	if _, found, err := Load(path); err != nil || found {
		t.Fatalf("a missing file: found %v, %v", found, err)
	}
	if err := Save(path, sampleSaved(), -1); err != nil {
		t.Fatal(err)
	}
	got, found, err := Load(path)
	if err != nil || !found || got != sampleSaved() {
		t.Fatalf("Load = %+v, %v, %v", got, found, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o022 != 0 {
		t.Fatalf("the file is writable by others: %v, %v", info, err)
	}
}

func TestSavedRunsAreReadStrictly(t *testing.T) {
	const ok = `{"v":1,"primary":{"presence":"not-online","count":7},"standby":{"presence":"online","count":4},` +
		`"handbacks":1,"quiet":12,"boot_id":"boot-a","boot_ms":600000,"hs_since_ms":1760000000000}`
	for name, raw := range map[string]string{
		"an unknown key":                  strings.Replace(ok, `"v":1,`, `"v":1,"extra":true,`, 1),
		"another version":                 strings.Replace(ok, `"v":1`, `"v":2`, 1),
		"trailing data":                   ok + ` {}`,
		"a presence of unknown":           strings.Replace(ok, `"not-online"`, `"unknown"`, 1),
		"a presence of none with a count": strings.Replace(ok, `"presence":"online","count":4`, `"presence":"","count":4`, 1),
		"a negative count":                strings.Replace(ok, `"count":7`, `"count":-1`, 1),
		"a count past the cap":            strings.Replace(ok, `"count":7`, `"count":1001`, 1),
		"a negative hand-back":            strings.Replace(ok, `"handbacks":1`, `"handbacks":-1`, 1),
		"not an object":                   `[]`,
		"empty":                           ``,
		"a stamp without a boot":          strings.Replace(ok, `"boot_id":"boot-a"`, `"boot_id":""`, 1),
	} {
		path := filepath.Join(t.TempDir(), "failover.json")
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Load(path); err == nil {
			t.Errorf("%s: read without an error", name)
		}
	}
	path := filepath.Join(t.TempDir(), "failover.json")
	if err := os.WriteFile(path, []byte(ok), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := Load(path); err != nil || !found {
		t.Fatalf("the sample itself: found %v, %v", found, err)
	}
}

func TestSaveRefusesWhatLoadWouldRefuse(t *testing.T) {
	bad := sampleSaved()
	bad.State.Primary = Run{Presence: Unknown, Count: 1}
	if err := Save(filepath.Join(t.TempDir(), "failover.json"), bad, -1); err == nil {
		t.Fatal("an unknown run was saved")
	}
}

func TestABreakIsJudgedFromTheBootClock(t *testing.T) {
	const period = time.Minute
	prev := Stamp{BootID: "boot-a", BootMS: 600_000, HomeserverSinceMS: 5}
	cases := []struct {
		name string
		now  Stamp
		want bool
	}{
		{"the next tick", Stamp{BootID: "boot-a", BootMS: 660_000, HomeserverSinceMS: 5}, false},
		{"three periods on", Stamp{BootID: "boot-a", BootMS: 600_000 + 3*period.Milliseconds(), HomeserverSinceMS: 5}, false},
		{"a gap of more than three periods", Stamp{BootID: "boot-a", BootMS: 600_001 + 3*period.Milliseconds(), HomeserverSinceMS: 5}, true},
		{"a new boot", Stamp{BootID: "boot-b", BootMS: 660_000, HomeserverSinceMS: 5}, true},
		{"a homeserver that restarted", Stamp{BootID: "boot-a", BootMS: 660_000, HomeserverSinceMS: 6}, true},
		{"a boot clock that went back", Stamp{BootID: "boot-a", BootMS: 500_000, HomeserverSinceMS: 5}, true},
	}
	for _, c := range cases {
		if got := Broken(prev, c.now, period); got != c.want {
			t.Errorf("%s: Broken = %v, want %v", c.name, got, c.want)
		}
	}
	if !Broken(Stamp{}, prev, period) {
		t.Error("no earlier stamp is not a continuation")
	}
}
