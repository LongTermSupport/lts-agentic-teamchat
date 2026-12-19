package wire

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/failover"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Plan 00002 Task 1.5a: the coordinator failover is off unless the host's switch is on, and then the
// tick is given the child's seam, the host's boot clock, its own period and the runs file's path.

func (f *fakeMachine) writeProc(t *testing.T, name, body string) {
	t.Helper()
	path := filepath.Join(f.root, "proc", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheFailoverSeamIsOffByDefault(t *testing.T) {
	f := &fakeMachine{root: t.TempDir()}
	seam := f.machine().failoverSeam(nil)
	if seam.Failover != nil || seam.Boot != nil || seam.Period != 0 || seam.Path != nil || seam.Guard != nil {
		t.Fatalf("seam %+v with the switch off", seam)
	}
}

// The machine the binary runs is switched off unless the host sets the variable to its on value:
// unset, empty and any other value leave the failover off.
func TestTheProductionMachineIsOffUnlessTheHostSwitchesItOn(t *testing.T) {
	t.Setenv(FailoverEnv, "")
	if err := os.Unsetenv(FailoverEnv); err != nil {
		t.Fatal(err)
	}
	if production().failover {
		t.Fatal("the failover is on with the variable unset")
	}
	for _, v := range []string{"", "0", "true", "yes", "on"} {
		t.Setenv(FailoverEnv, v)
		if production().failover {
			t.Fatalf("the failover is on with the variable %q", v)
		}
	}
	t.Setenv(FailoverEnv, FailoverOn)
	if !production().failover {
		t.Fatal("the failover is off with the host's switch on")
	}
}

// Plan 00002 Task 4.9: the child verbs run with a bare environment, so the parent records the host's
// switch where every roster derivation reads it, each time it builds the system.
func TestTheParentRecordsTheHostSwitchWhereTheChildrenRead(t *testing.T) {
	for _, on := range []bool{true, false} {
		f := &fakeMachine{root: t.TempDir()}
		if err := os.MkdirAll(f.root+paths.StatusRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		m := f.machine()
		m.failover = on
		if _, err := m.system(digest); err != nil {
			t.Fatalf("switch %v: %v", on, err)
		}
		got, err := failover.Armed(f.root + paths.FailoverArmedFile)
		if err != nil || got != on {
			t.Fatalf("host switch %v recorded as %v, %v", on, got, err)
		}
	}
}

func TestTheFailoverSeamWhenSwitchedOn(t *testing.T) {
	f := &fakeMachine{root: t.TempDir()}
	f.writeProc(t, "sys/kernel/random/boot_id", "3f1c0a52-aaaa-bbbb-cccc-0123456789ab\n")
	f.writeProc(t, "uptime", "1234.56 4321.00\n")
	m := f.machine()
	m.failover = true
	seam := m.failoverSeam(nil)
	if seam.Failover == nil || seam.Boot == nil || seam.Period != time.Minute || seam.Path == nil || seam.Guard == nil {
		t.Fatalf("seam %+v with the switch on", seam)
	}
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := seam.Path(team), f.root+paths.FailoverFile(team); got != want {
		t.Fatalf("runs file %q, want %q", got, want)
	}
	id, ms, err := seam.Boot()
	if err != nil || id != "3f1c0a52-aaaa-bbbb-cccc-0123456789ab" || ms != 1_234_560 {
		t.Fatalf("boot %q %d %v", id, ms, err)
	}
}

// A boot clock that cannot be read is the tick's error, never a made-up boot.
func TestTheBootClockRefusesWhatItCannotRead(t *testing.T) {
	for name, files := range map[string][2]string{
		"no boot id":       {"", "10.0 5.0\n"},
		"no uptime":        {"3f1c0a52-aaaa\n", ""},
		"a bad uptime":     {"3f1c0a52-aaaa\n", "soon\n"},
		"a negative clock": {"3f1c0a52-aaaa\n", "-1.0 5.0\n"},
	} {
		f := &fakeMachine{root: t.TempDir()}
		if files[0] != "" {
			f.writeProc(t, "sys/kernel/random/boot_id", files[0])
		}
		if files[1] != "" {
			f.writeProc(t, "uptime", files[1])
		}
		m := f.machine()
		m.failover = true
		if _, _, err := m.failoverSeam(nil).Boot(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The seam's guard is the whole refusal set: a restore, a carry or a drill-import record under the
// host's root refuses the failover step, and a clean team does not.
func TestTheFailoverGuardRefusesEveryRecord(t *testing.T) {
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	for name, record := range map[string]string{
		"a restore":      paths.RestoreRecord(team),
		"a carry drill":  paths.DrillRecord(team),
		"a carry import": paths.CarryImportRecord(team),
		"a seal":         paths.SealRecord(team),
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeMachine{root: t.TempDir()}
			m := f.machine()
			m.failover = true
			guard := m.failoverSeam(nil).Guard
			if guard == nil {
				t.Fatal("no guard with the switch on")
			}
			if err := guard(team); err != nil {
				t.Fatalf("a clean team is refused: %v", err)
			}
			path := filepath.Join(f.root, record)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := guard(team); err == nil {
				t.Fatalf("%s is not refused", name)
			}
		})
	}
}
