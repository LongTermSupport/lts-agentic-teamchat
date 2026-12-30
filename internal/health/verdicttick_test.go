package health

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
	"github.com/LongTermSupport/lts-agentic-teamchat/status"
)

// Plan 00003 Task 3.3 unit 3b, the tick step: a seat that holds a floor and whose newest verdict
// word is stale or unreadable is told to the team as one problem line per team per tick, handles in
// order, its fix naming the keeper's log. A seat with no verdict at all raises no line (Task 3.5
// closes that gap), and neither does any other word, role or a seat already suspended.

const verdictLine = "a seat's model verdict has no reading of its keeper"

const lxcB = "web.3+box.lxc"

// withVerdicts gives the world's view a second worker, the verdict words by handle and, for each
// member, the roster's own role (the one the record's role is a projection of).
func withVerdicts(w *world, words map[string]string) {
	w.viewer.view.Members = append(w.viewer.view.Members,
		status.Member{Handle: lxcB, Kind: status.KindLXC, Role: proto.RoleWorker, State: "enrolled", Rooms: map[string]string{"main": "join"}})
	w.viewer.view.Verdicts = words
	w.viewer.view.Roles = map[string]string{}
	for _, m := range w.viewer.view.Members {
		w.viewer.view.Roles[m.Handle] = m.Role
	}
}

// The record's role of a member is a projection (a suspended seat reads as a worker there), so the
// line takes the roster's own role: a suspended seat whose word is stale raises none, a reviewer, a
// collaborator and a deployer do, and a member the roster has no role for raises none.
func TestTheVerdictLineTakesTheRostersOwnRole(t *testing.T) {
	cases := []struct {
		name string
		role string
		want bool
	}{
		{"suspended", proto.RoleSuspended, false},
		{"reviewer", proto.RoleReviewer, true},
		{"collaborator", proto.RoleCollaborator, true},
		{"deployer", proto.RoleDeployer, true},
		{"worker", proto.RoleWorker, true},
		{"no role", "", false},
		{"a role not known", "SECRET", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, "alpha")
			withVerdicts(w, map[string]string{lxcB: proto.ModelVerdictStale})
			if c.role == "" {
				delete(w.viewer.view.Roles, lxcB)
			} else {
				w.viewer.view.Roles[lxcB] = c.role
			}
			w.run(t)
			if got := hasProblem(w.record(t, "alpha"), verdictLine); got != c.want {
				t.Fatalf("verdict line raised = %v for roster role %q, want %v", got, c.role, c.want)
			}
		})
	}
}

func TestAStaleVerdictOfAFloorHoldingSeatIsAProblemLine(t *testing.T) {
	w := newWorld(t, "alpha")
	withVerdicts(w, map[string]string{lxcA: proto.ModelVerdictStale})
	if out := w.run(t); len(out) != 1 || out[0].Result != ResultWritten {
		t.Fatalf("outcomes %+v: the line must not fail the tick", out)
	}
	rec := w.record(t, "alpha")
	i := indexOfProblem(rec, verdictLine)
	if i < 0 {
		t.Fatalf("problems %v, want one naming the seat's verdict", whats(rec.Problems))
	}
	p := rec.Problems[i]
	if !strings.Contains(p.What, lxcA) || strings.Contains(p.What, lxcB) || !strings.Contains(p.Fix, "keeper") {
		t.Errorf("problem %+v: want the stale seat named, the other not, and the keeper's log in the fix", p)
	}
	if _, err := status.NewProblem(p.What, p.Fix); err != nil {
		t.Errorf("the problem is not two lines of text: %v", err)
	}
}

func TestSeveralSeatsAreOneLineWithTheirHandlesInOrder(t *testing.T) {
	w := newWorld(t, "alpha")
	withVerdicts(w, map[string]string{lxcB: proto.ModelVerdictUnreadable, lxcA: proto.ModelVerdictStale})
	w.run(t)
	rec := w.record(t, "alpha")
	n := 0
	for _, p := range rec.Problems {
		if strings.HasPrefix(p.What, verdictLine) {
			n++
			if a, b := strings.Index(p.What, lxcA), strings.Index(p.What, lxcB); a < 0 || b < 0 || a > b {
				t.Errorf("problem %q: want both handles, in order", p.What)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d lines, want one per team per tick: %v", n, whats(rec.Problems))
	}
}

// A problem is one line of at most 512 bytes, and a record with one longer is refused whole, so a
// team with many seats without a reading must not turn into a team with no status at all: the
// line names as many seats as fit and counts the rest.
func TestManySeatsWithoutAReadingAreOneLineThatFitsTheRecord(t *testing.T) {
	w := newWorld(t, "alpha")
	words, roles := map[string]string{}, map[string]string{}
	for i := 10; i < 70; i++ {
		h := fmt.Sprintf("web.%d+box.lxc", i)
		roles[h] = proto.RoleWorker
		w.viewer.view.Members = append(w.viewer.view.Members,
			status.Member{Handle: h, Kind: status.KindLXC, Role: proto.RoleWorker, State: "enrolled", Rooms: map[string]string{"main": "join"}})
		words[h] = proto.ModelVerdictStale
	}
	w.viewer.view.Verdicts, w.viewer.view.Roles = words, roles
	if out := w.run(t); len(out) != 1 || out[0].Result != ResultWritten {
		t.Fatalf("outcomes %+v: sixty seats with no reading must not stop the team's status", out)
	}
	rec := w.record(t, "alpha")
	i := indexOfProblem(rec, verdictLine)
	if i < 0 {
		t.Fatalf("problems %v, want the verdict line", whats(rec.Problems))
	}
	p := rec.Problems[i]
	if _, err := status.NewProblem(p.What, p.Fix); err != nil {
		t.Fatalf("the line is not two lines of text: %v (%d bytes)", err, len(p.What))
	}
	if !strings.Contains(p.What, "web.10+box.lxc") || !strings.Contains(p.What, " more") {
		t.Errorf("line %q: want the first handles named and the rest counted", p.What)
	}
	var more int
	at := strings.LastIndex(p.What, " and ")
	if _, err := fmt.Sscanf(p.What[at:], " and %d more", &more); at < 0 || err != nil {
		t.Fatalf("line %q: no count of the rest", p.What)
	}
	if named := strings.Count(p.What, "+box.lxc"); named+more != len(words) {
		t.Errorf("line names %d and counts %d more, want %d seats in all", named, more, len(words))
	}
}

// A first handle that alone does not fit still leaves one line of single-spaced text.
func TestAHandleThatAloneDoesNotFitIsCounted(t *testing.T) {
	line := verdictLineText([]string{strings.Repeat("a", 600), "b"})
	if _, err := status.NewProblem(line, "fix"); err != nil || strings.Contains(line, "  ") || !strings.HasSuffix(line, " and 2 more") {
		t.Fatalf("line %q (err %v): want a valid line that counts both, with no double space", line, err)
	}
}

func TestNoVerdictLineForAnyOtherWordRoleOrNoVerdict(t *testing.T) {
	words := map[string]map[string]string{
		"below":       {lxcA: state.VerdictBelow},
		"ok":          {lxcA: state.VerdictOK},
		"unverified":  {lxcA: state.VerdictUnverified},
		"unknown":     {lxcA: "SECRET"},
		"empty":       {lxcA: ""},
		"none":        {},
		"coordinator": {podman: proto.ModelVerdictStale},
	}
	for name, ws := range words {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "alpha")
			withVerdicts(w, ws)
			w.run(t)
			if rec := w.record(t, "alpha"); hasProblem(rec, verdictLine) {
				t.Fatalf("problems %v, want no verdict line", whats(rec.Problems))
			}
		})
	}
}

func TestAViewThatFailedHasNoVerdictLine(t *testing.T) {
	w := newWorld(t, "alpha")
	withVerdicts(w, map[string]string{lxcA: proto.ModelVerdictStale})
	w.viewer.err = ErrViewChild
	w.run(t)
	if rec := w.record(t, "alpha"); hasProblem(rec, verdictLine) {
		t.Fatalf("problems %v, want no verdict line from a view that did not read", whats(rec.Problems))
	}
}
