package wire

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// Issue 175: a failover step's cause goes to the diagnostic output as one line naming the team, the
// problem and the cause, and a machine with no diagnostic output gives the tick no sink, which the
// tick refuses, so a failed step never loses its cause quietly.
func TestTheFailoverSeamWritesACauseToTheDiagnosticOutput(t *testing.T) {
	var out strings.Builder
	m := (&fakeMachine{root: t.TempDir()}).machine()
	m.failover, m.diag = true, &out
	seam := m.failoverSeam(nil)
	if seam.Diag == nil {
		t.Fatal("the seam has no diagnostic sink")
	}
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := seam.Diag(team, "the coordinator switch could not be made", errors.New("the child could not write the roster")); err != nil {
		t.Fatal(err)
	}
	want := "health: team alpha: the coordinator switch could not be made: the child could not write the roster\n"
	if out.String() != want {
		t.Fatalf("diagnostic output %q, want %q", out.String(), want)
	}
}

// A cause is journal text: one line, bounded, and nothing in it that looks like a secret. The child's
// own output inside a switch error is the case that matters, and the rule does not rest on that
// output being clean.
// The token fixture is put together from pieces, so no line of this file reads as a credential to a
// secret scanner: a made-up value, in the shape of a homeserver's access token, behind its key.
var (
	tokenKey   = "access" + "_" + "token"
	tokenValue = "s" + "yt" + "_YWxwaGE" + "_AbCdEfGhIj" + "KlMnOpQr" + "_1a2B3c"
)

// causeCase is one cause and what the line written for it must and must not hold.
type causeCase struct {
	cause      string
	mustNot    []string
	mustHave   []string
	mustBeLess int
}

// checkCause writes tc's cause through the seam's sink and holds the line to tc.
func checkCause(t *testing.T, tc causeCase) {
	t.Helper()
	var out strings.Builder
	m := (&fakeMachine{root: t.TempDir()}).machine()
	m.failover, m.diag = true, &out
	team, err := paths.ParseTeamID("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.failoverSeam(nil).Diag(team, "the coordinator switch could not be made", errors.New(tc.cause)); err != nil {
		t.Fatal(err)
	}
	line := out.String()
	if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") {
		t.Fatalf("diagnostic output %q is not one line", line)
	}
	for _, s := range tc.mustNot {
		if strings.Contains(line, s) {
			t.Errorf("diagnostic output %q carries %q", line, s)
		}
	}
	for _, s := range tc.mustHave {
		if !strings.Contains(line, s) {
			t.Errorf("diagnostic output %q lost %q", line, s)
		}
	}
	if tc.mustBeLess != 0 && len(line) >= tc.mustBeLess {
		t.Errorf("diagnostic output is %d bytes, want under %d", len(line), tc.mustBeLess)
	}
}

func TestACauseIsWrittenAsOneBoundedLineWithNothingSecretInIt(t *testing.T) {
	long := strings.Repeat("x ", 400)
	for name, tc := range map[string]causeCase{
		"plain":           {cause: "the child could not write the roster", mustHave: []string{"the child could not write the roster"}},
		"a path":          {cause: "open /var/lib/teamchat/alpha/failover.json: permission denied", mustHave: []string{"/var/lib/teamchat/alpha/failover.json", "permission denied"}},
		"a newline":       {cause: "first\nsecond\r\nthird", mustNot: []string{"\r", "first\nsecond"}, mustHave: []string{"first second", "third"}},
		"a long cause":    {cause: long, mustBeLess: 700},
		"an access token": {cause: "M_UNKNOWN: " + tokenKey + "=" + tokenValue, mustNot: []string{"YWxwaGE", "AbCdEfGhIj"}, mustHave: []string{"M_UNKNOWN"}},
		"a bearer header": {cause: "request failed: Authorization: Bearer abcdef0123456789.abcdef0123456789", mustNot: []string{"abcdef0123456789"}, mustHave: []string{"request failed"}},
		"a password":      {cause: "login refused: password: hunter2hunter2 for web.1", mustNot: []string{"hunter2"}, mustHave: []string{"login refused"}},
		"a long run":      {cause: "the child said 0123456789abcdef0123456789abcdef0123456789abcdef", mustNot: []string{"0123456789abcdef0123456789abcdef"}, mustHave: []string{"the child said"}},
	} {
		t.Run(name, func(t *testing.T) { checkCause(t, tc) })
	}
}

func TestAMachineWithNoDiagnosticOutputGivesTheSeamNoSink(t *testing.T) {
	m := (&fakeMachine{root: t.TempDir()}).machine()
	m.failover, m.diag = true, nil
	if seam := m.failoverSeam(nil); seam.Diag != nil {
		t.Fatal("a sink was made over no output")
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

// Plan 00002 Task 4.9: the child verbs run with a bare environment, so the timer's run records the
// host's switch where every roster derivation reads it; building the system for any other verb
// writes nothing, so an operator's verb in another environment cannot flip it.
func TestTheTimersRunRecordsTheHostSwitchWhereTheChildrenRead(t *testing.T) {
	for _, on := range []bool{true, false} {
		f := &fakeMachine{root: t.TempDir()}
		if err := os.MkdirAll(f.root+paths.StatusRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		m := f.machine()
		m.failover = on
		sys, err := m.system(digest)
		if err != nil {
			t.Fatalf("switch %v: %v", on, err)
		}
		marker := f.root + paths.FailoverArmedFile
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("switch %v: building the system for a verb wrote the marker", on)
		}
		tick, err := sys.Health()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tick.RunAll(t.Context()); err != nil {
			t.Fatalf("switch %v: RunAll: %v", on, err)
		}
		got, err := failover.Armed(marker)
		if err != nil || got != on {
			t.Fatalf("host switch %v recorded as %v, %v", on, got, err)
		}
	}
}

func TestTheTimersRunFailsWhereTheSwitchCannotBeRecorded(t *testing.T) {
	f := &fakeMachine{root: t.TempDir()} // no status directory: a fresh host
	m := f.machine()
	m.failover = true
	sys, err := m.system(digest)
	if err != nil {
		t.Fatal(err)
	}
	tick, err := sys.Health()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tick.RunAll(t.Context()); err == nil {
		t.Fatal("RunAll went on with a switch it could not record")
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
