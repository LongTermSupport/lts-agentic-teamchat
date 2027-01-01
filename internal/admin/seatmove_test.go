package admin

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

const betaCoord = "otherrepo.1+desk.podman"

func beta(t *testing.T) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID("beta")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// twoTeams applies alpha with a coordinator and one more seat, and writes beta's applied files
// beside it: alpha's under beta's name, with its own coordinator. A dry run reads no more.
func twoTeams(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.applied(t)
	for _, seat := range []string{"1", "3"} {
		w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", seat)
	}
	names := strings.NewReplacer(`"alpha"`, `"beta"`, "alpha.teamchat.internal", "beta.teamchat.internal", coord, betaCoord, sampleHandle, "otherrepo.3+desk.podman")
	for from, to := range map[string]string{
		paths.TeamDeclaration(alpha(t)): paths.TeamDeclaration(beta(t)),
		paths.RosterFile(alpha(t)):      paths.RosterFile(beta(t)),
		paths.RoomsFile(alpha(t)):       paths.RoomsFile(beta(t)),
	} {
		raw, err := os.ReadFile(w.root + from)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.MkdirAll(filepath.Dir(w.root+to), 0o700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(w.root+to, []byte(names.Replace(string(raw))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// asLXC records an alpha member as of the kind lxc.
func (w *world) asLXC(t *testing.T, handle string) {
	t.Helper()
	raw, err := os.ReadFile(w.root + paths.RosterFile(alpha(t)))
	if err != nil {
		t.Fatal(err)
	}
	key := `"` + handle + `":{`
	before, entry, found := strings.Cut(string(raw), key)
	entry = strings.Replace(entry, `"kind":"podman"`, `"kind":"lxc"`, 1)
	if !found || !strings.Contains(entry, `"kind":"lxc"`) {
		t.Fatalf("roster %s", raw)
	}
	w.editFile(t, paths.RosterFile(alpha(t)), string(raw), before+key+entry)
}

func moveDry(handle string) []string {
	return []string{"seat", "move", "--from", "alpha", "--to", "beta", "--handle", handle, "--dry-run"}
}

// editFile replaces old, which the file must hold, by with.
func (w *world) editFile(t *testing.T, name, old, with string) {
	t.Helper()
	raw, err := os.ReadFile(w.root + name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("%s holds no %q: %s", name, old, raw)
	}
	if err = os.WriteFile(w.root+name, []byte(strings.Replace(string(raw), old, with, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSeatMoveDryRunListsTheStepsAndChangesNothing(t *testing.T) {
	w := twoTeams(t)
	before := w.roster(t)
	d := decodeDoc(t, w.ok(t, "", moveDry(sampleHandle)...))
	if len(d.Changed) != 0 || d.Handle != "myrepo.1+desk.podman" {
		t.Fatalf("answer %+v", d)
	}
	want := []string{
		"park " + sampleHandle + " in alpha, which revokes its credential there",
		"add myrepo.1+desk.podman to beta and print its credential",
		"then, where the session runs: place that credential",
		"then the session takes the new seat and releases the old",
		"the work ledger stays with alpha: close its open rows or hand them on first",
	}
	if !slices.Equal(d.Notes, want) {
		t.Fatalf("notes %q", d.Notes)
	}
	if after := w.roster(t); after.Seq != before.Seq {
		t.Fatalf("roster changed: %+v", after)
	}
}

// Every reason a move cannot start is listed at once.
func TestSeatMoveDryRunRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		handle string
		change func(*testing.T, *world)
		says   []string
	}{
		"not a member":    {handle: "myrepo.9+desk.podman", says: []string{"is not a member of alpha"}},
		"the coordinator": {handle: coord, says: []string{"is the coordinator of alpha"}},
		"a parked seat": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			w.ok(t, "", "seat", "remove", "--team", "alpha", "--handle", sampleHandle)
		}, says: []string{"is parked in alpha"}},
		"named by the source declaration": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			w.editFile(t, paths.TeamDeclaration(alpha(t)), `"coordinator":`, `"nicknames":{"`+sampleHandle+`":"Sam"},"coordinator":`)
		}, says: []string{"alpha's declaration names"}},
		"an unfinished operation": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			w.editFile(t, paths.RosterFile(beta(t)), `"pending":null`, `"pending":{"handle":"`+betaCoord+`","op":"member.park","since_ms":1,"step":"revoke"}`)
		}, says: []string{"beta has an unfinished member.park"}},
		"an unfinished team apply": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			w.editFile(t, paths.RosterFile(alpha(t)), `"pending":null`, `"pending":{"op":"team.apply","since_ms":1,"step":"rooms"}`)
		}, says: []string{"alpha has an unfinished team.apply;"}},
		"an LXC seat": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			w.asLXC(t, sampleHandle)
		}, says: []string{"is an LXC seat"}},
		"a team with no rooms file": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			if err := os.Remove(w.root + paths.RoomsFile(beta(t))); err != nil {
				t.Fatal(err)
			}
		}, says: []string{"team beta has no main room"}},
		"a destination that is not applied": {handle: sampleHandle, change: func(t *testing.T, w *world) {
			t.Helper()
			if err := os.Remove(w.root + paths.TeamDeclaration(beta(t))); err != nil {
				t.Fatal(err)
			}
		}, says: []string{"team beta is not applied"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := twoTeams(t)
			if c.change != nil {
				c.change(t, w)
			}
			got := w.verb("", moveDry(c.handle)...)
			if got.code != ExitRefused || got.stdout != "" {
				t.Fatalf("%+v, want 70", got)
			}
			for _, says := range c.says {
				if !strings.Contains(strings.TrimSpace(got.stderr)+";", says) {
					t.Errorf("stderr %q lacks %q", got.stderr, says)
				}
			}
			w.lockIsFree(t)
		})
	}
}

func TestSeatMoveUsageAndNotYetBuilt(t *testing.T) {
	w := twoTeams(t)
	for name, c := range map[string]struct {
		args []string
		code term.ExitCode
		says string
	}{
		"no from":    {[]string{"seat", "move", "--to", "beta", "--handle", sampleHandle, "--dry-run"}, term.ExitUsage, "--from is required"},
		"no to":      {[]string{"seat", "move", "--from", "alpha", "--handle", sampleHandle, "--dry-run"}, term.ExitUsage, "--to is required"},
		"no handle":  {[]string{"seat", "move", "--from", "alpha", "--to", "beta", "--dry-run"}, term.ExitUsage, "--handle is required"},
		"a bad team": {[]string{"seat", "move", "--from", "-", "--to", "beta", "--handle", sampleHandle, "--dry-run"}, term.ExitUsage, "--from"},
		"one team":   {[]string{"seat", "move", "--from", "alpha", "--to", "alpha", "--handle", sampleHandle, "--dry-run"}, term.ExitUsage, "two different teams"},
		"no dry run": {[]string{"seat", "move", "--from", "alpha", "--to", "beta", "--handle", sampleHandle}, ExitRefused, "only --dry-run is built"},
	} {
		got := w.verb("", c.args...)
		if got.code != c.code || !strings.Contains(got.stderr, c.says) || got.stdout != "" {
			t.Errorf("%s: %+v, want %d %q", name, got, c.code, c.says)
		}
	}
}

func TestSeatAddAndRemoveDryRunsChangeNothing(t *testing.T) {
	w := twoTeams(t)
	before := w.roster(t)
	for _, c := range []struct {
		args         []string
		handle, note string
	}{
		{[]string{"add", "--team", "alpha", "--prefix", prefix}, other, "add " + other + " to alpha and print its credential"},
		{[]string{"remove", "--team", "alpha", "--handle", sampleHandle}, sampleHandle, "park " + sampleHandle + " in alpha, which revokes its credential there"},
		{[]string{"remove", "--team", "alpha", "--handle", sampleHandle, "--for-ever"}, sampleHandle, "retire " + sampleHandle + " from alpha for ever"},
	} {
		args := append(append([]string{"seat"}, c.args...), "--dry-run")
		d := decodeDoc(t, w.ok(t, "", args...))
		if d.Handle != c.handle || len(d.Changed) != 0 || d.Bundle != nil || !slices.Equal(d.Notes, []string{c.note}) {
			t.Errorf("%v: %+v", args, d)
		}
	}
	for _, args := range [][]string{
		{"seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "3", "--dry-run"},
		{"seat", "remove", "--team", "alpha", "--handle", coord, "--dry-run"},
		{"seat", "remove", "--team", "alpha", "--handle", "myrepo.9+desk.podman", "--dry-run"},
	} {
		if got := w.verb("", args...); got.code != ExitRefused || got.stdout != "" {
			t.Errorf("%v: %+v, want 70", args, got)
		}
	}
	if after := w.roster(t); after.Seq != before.Seq {
		t.Fatalf("roster changed: %+v", after)
	}
	w.lockIsFree(t)
}

// What stops the member verbs from taking a team's lock stops their preview.
func TestSeatDryRunsAskTheTeamsGuard(t *testing.T) {
	w := twoTeams(t)
	w.guardErr = errors.New("a restore of the team is recorded")
	for _, args := range [][]string{
		moveDry(sampleHandle),
		{"seat", "add", "--team", "alpha", "--prefix", prefix, "--dry-run"},
		{"seat", "remove", "--team", "alpha", "--handle", sampleHandle, "--dry-run"},
	} {
		got := w.verb("", args...)
		if got.code == term.ExitOK || !strings.Contains(got.stderr, "a restore of the team is recorded") || got.stdout != "" {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

// A pending operation is finished by the next member verb before its own work, which a preview
// does not foresee: it says so and previews nothing.
func TestSeatDryRunsRefuseOverAPendingOperation(t *testing.T) {
	w := twoTeams(t)
	w.editFile(t, paths.RosterFile(alpha(t)), `"pending":null`, `"pending":{"handle":"`+sampleHandle+`","op":"member.park","since_ms":1,"step":"revoke"}`)
	for _, args := range [][]string{
		{"seat", "add", "--team", "alpha", "--prefix", prefix, "--dry-run"},
		{"seat", "remove", "--team", "alpha", "--handle", sampleHandle, "--dry-run"},
	} {
		got := w.verb("", args...)
		if got.code != ExitRefused || !strings.Contains(got.stderr, "unfinished member.park of "+sampleHandle) || got.stdout != "" {
			t.Errorf("%v: %+v, want 70", args, got)
		}
	}
}

// A move by hand carries the seat's settings by flags, so the steps name them. The note is free
// text and the answer is pasted from, so it is not repeated: the step says where to read it.
func TestSeatMoveDryRunNamesTheSettingsToCarry(t *testing.T) {
	w := twoTeams(t)
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "4", "--human-text", "false", "--until", "2999-01-01", "--note", "Sam's $(job)")
	out := w.ok(t, "", moveDry("myrepo.4+desk.podman")...)
	d := decodeDoc(t, out)
	want := "add myrepo.1+desk.podman to beta with --human-text false --until 2999-01-01, its --note (member list shows it) and print its credential"
	if !slices.Contains(d.Notes, want) {
		t.Fatalf("notes %q", d.Notes)
	}
	if strings.Contains(out.stdout, "job") {
		t.Fatalf("the note's text is in the answer: %s", out.stdout)
	}
}
