package admin

import (
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/apply"
)

// TestSeatAddNeedsOnlyTheTeamAndThePrefix: the next free seat of the prefix's type, a pool
// password, and a seat that reads human text.
func TestSeatAddNeedsOnlyTheTeamAndThePrefix(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	d := decodeDoc(t, w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix))
	if d.Handle != coord || d.Bundle == nil || d.Bundle.Kind != "password" || !w.signsIn(t, d.Handle, d.Bundle.Secret) {
		t.Fatalf("answer %+v", d)
	}
	m := w.roster(t).Members[d.Handle]
	if !m.HumanText || m.Kind != "podman" {
		t.Fatalf("member %+v", m)
	}
	if again := decodeDoc(t, w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix)); again.Handle != other {
		t.Fatalf("the second seat is %q", again.Handle)
	}
}

func TestSeatAddTakesANumberAndHumanText(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	d := decodeDoc(t, w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "3", "--human-text", "false"))
	if d.Handle != sampleHandle || w.roster(t).Members[sampleHandle].HumanText {
		t.Fatalf("answer %+v", d)
	}
}

// TestSeatRemoveParksAndForEverRetires: what a plain remove did can be undone by member return.
func TestSeatRemoveParksAndForEverRetires(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "3")
	parked := decodeDoc(t, w.ok(t, "", "seat", "remove", "--team", "alpha", "--handle", sampleHandle))
	if !slices.Contains(parked.Changed, "member "+sampleHandle+" parked") {
		t.Fatalf("remove %+v", parked)
	}
	gone := decodeDoc(t, w.ok(t, "", "seat", "remove", "--team", "alpha", "--handle", sampleHandle, "--for-ever"))
	if !slices.Contains(gone.Changed, "member "+sampleHandle+" deactivated") {
		t.Fatalf("remove for ever %+v", gone)
	}
}

// TestSeatRemoveRefusesTheCoordinator: in either form, as member park does, and with nothing
// changed.
func TestSeatRemoveRefusesTheCoordinator(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "1")
	before := w.roster(t)
	for _, more := range [][]string{nil, {"--for-ever"}} {
		args := append([]string{"seat", "remove", "--team", "alpha", "--handle", coord}, more...)
		got := w.verb("", args...)
		if got.code != ExitRefused || !strings.Contains(got.stderr, "is the coordinator") || got.stdout != "" {
			t.Errorf("%v: %+v, want 70", args, got)
		}
	}
	if after := w.roster(t); after.Seq != before.Seq || after.Members[coord].State != before.Members[coord].State {
		t.Fatalf("roster changed: %+v", after)
	}
	got := w.verb("", "member", "park", "--team", "alpha", "--handle", coord)
	if got.code != ExitRefused || !strings.Contains(got.stderr, "is the coordinator") || got.stdout != "" {
		t.Errorf("member park: %+v, want 70", got)
	}
	w.lockIsFree(t)
}

func TestSeatVerbsRefuseTheirBadFlags(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"no team":              {[]string{"seat", "add", "--prefix", prefix}, "--team is required"},
		"no prefix":            {[]string{"seat", "add", "--team", "alpha"}, "--prefix is required"},
		"a prefix that is not": {[]string{"seat", "add", "--team", "alpha", "--prefix", "myrepo"}, "is not <repo>+<site>.<type>"},
		"a fixed flag":         {[]string{"seat", "add", "--team", "alpha", "--prefix", prefix, "--kind", "host"}, `unknown flag "--kind"`},
		"no handle":            {[]string{"seat", "remove", "--team", "alpha"}, "--handle is required"},
		"an unknown flag":      {[]string{"seat", "remove", "--team", "alpha", "--handle", sampleHandle, "--now"}, `unknown flag "--now"`},
	} {
		got := w.verb("", c.args...)
		if got.code != term.ExitUsage || !strings.Contains(got.stderr, c.says) || got.stdout != "" {
			t.Errorf("%s: %+v, want 64 %q", name, got, c.says)
		}
	}
}

// TestSeatAddRecordsAnEndDateAndNote: member list shows both and flags a date that has passed,
// and the seat stays enrolled.
func TestSeatAddRecordsAnEndDateAndNote(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	for seat, until := range map[string]string{"1": "2001-02-03", "2": "2999-01-01"} {
		w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", seat, "--until", until, "--note", "a short job")
	}
	w.ok(t, "", "seat", "add", "--team", "alpha", "--prefix", prefix, "--seat", "3")
	out := w.ok(t, "", "member", "list", "--team", "alpha", "--prefix", prefix).stdout
	for _, want := range []string{
		`"until":"2001-02-03","note":"a short job","past":true`,
		`"until":"2999-01-01","note":"a short job","past":false`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("member list %s lacks %s", out, want)
		}
	}
	if n := strings.Count(out, `"past"`); n != 2 {
		t.Errorf("%d seats carry past, want the two with a date: %s", n, out)
	}
	if m := w.roster(t).Members[coord]; m.State != apply.MemberEnrolled {
		t.Errorf("a seat past its date is %s", m.State)
	}
}

func TestSeatAddRefusesABadEndDateOrNote(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	for name, c := range map[string][2]string{
		"not a date":      {"--until", "tomorrow"},
		"no such day":     {"--until", "2030-02-30"},
		"an empty note":   {"--note", ""},
		"a second line":   {"--note", "one\ntwo"},
		"a note too long": {"--note", strings.Repeat("a", apply.MaxNote+1)},
	} {
		got := w.verb("", "seat", "add", "--team", "alpha", "--prefix", prefix, c[0], c[1])
		if got.code != term.ExitUsage || !strings.Contains(got.stderr, c[0]) || got.stdout != "" {
			t.Errorf("%s: %+v, want 64 naming %s", name, got, c[0])
		}
	}
}
