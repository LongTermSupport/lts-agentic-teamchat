package admin

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Plan 00003 Task 1.4: `team policy --team T` prints a team's effective policy and each seat's role
// against it, read-only: the applied team.json and the roster file, nothing written, no child.

func (w *world) applyWith(t *testing.T, edit func(team map[string]any)) {
	t.Helper()
	doc := alphaDoc()
	edit(docTeam(doc))
	in := encodeDoc(t, doc)
	w.ok(t, in, "team", "approve", "--team", "alpha")
	w.ok(t, in, "team", "apply")
}

// The golden output of a team with a declared policy: the deployer's declared floor beats its
// contract default, every other role shows none, and the first seat, the roster's coordinator,
// and the second, a worker, show their roles.
func TestTeamPolicyPrintsTheEffectivePolicy(t *testing.T) {
	w := newWorld(t)
	w.applyWith(t, func(team map[string]any) {
		team["policy"] = map[string]any{
			"floors":      map[string]any{"deployer": map[string]any{"model": "opus-5.5", "effort": "high"}},
			"deployers":   2,
			"authorisers": []any{"bob", "alice"},
			"allow":       []any{"workers_talk"},
		}
	})
	w.ok(t, "", addArgs("1", "password")...)
	w.ok(t, "", addArgs("2", "password")...)
	out := w.ok(t, "", "team", "policy", "--team", "alpha")
	want := strings.Join([]string{
		"team\talpha",
		"floor\tcoordinator\t-\tnone\t-",
		"floor\tworker\t-\tnone\t-",
		"floor\treviewer\t-\tnone\t-",
		"floor\tcollaborator\t-\tnone\t-",
		"floor\tdeployer\topus-5.5 high\tdeclared\tsonnet medium",
		"floor\tliaison\t-\tnone\t-",
		"deployers\t2",
		"authorisers\talice,bob",
		"allow\tworkers_talk",
		"seat\tmyrepo.1+desk.podman\tcoordinator\tenrolled",
		"seat\tmyrepo.2+desk.podman\tworker\tenrolled",
		"",
	}, "\n")
	if out.stdout != want {
		t.Fatalf("team policy:\n%s\nwant:\n%s", out.stdout, want)
	}
}

// A team that declares no policy shows the contract's defaults: the deployer's floor is opus 5.5 at
// medium, nobody may deploy, and nothing is allowed.
func TestTeamPolicyOfATeamWithNoneShowsTheDefaults(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	out := w.ok(t, "", "team", "policy", "--team", "alpha")
	for _, line := range []string{
		"floor\tdeployer\topus-5.5 medium\tdefault\tsonnet medium\n",
		"deployers\t0\n",
		"authorisers\t-\n",
		"allow\t-\n",
	} {
		if !strings.Contains(out.stdout, line) {
			t.Errorf("the output lacks %q:\n%s", line, out.stdout)
		}
	}
}

func TestTeamPolicyIsReadOnlyAndNeedsTheTeam(t *testing.T) {
	w := newWorld(t)
	w.applied(t)
	if out := w.verb("", "team", "policy"); out.code != term.ExitUsage {
		t.Errorf("team policy without --team = %d, want usage", out.code)
	}
	if out := w.verb("", "team", "policy", "--team", "alpha", "--extra", "x"); out.code == term.ExitOK {
		t.Error("an unknown flag was accepted")
	}
	if out := w.verb("", "team", "policy", "--team", "nosuch"); out.code == term.ExitOK || out.stdout != "" {
		t.Errorf("a team never applied answered: %+v", out)
	}
}
