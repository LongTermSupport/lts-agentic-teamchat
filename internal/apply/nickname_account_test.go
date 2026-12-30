package apply

import (
	"slices"
	"testing"
)

func displayNameOf(t *testing.T, w *world, handle string) string {
	t.Helper()
	acct, found, err := w.admin.Account(t.Context(), user(handle))
	if err != nil || !found {
		t.Fatalf("account %s: %v %v", handle, found, err)
	}
	return acct.DisplayName
}

// Plan 00023 Task 2.2: the display name of a declared seat's account is its nickname, set when the
// team is applied and again when the nickname changes; a seat with none keeps the name it has, and
// a second run over the same declaration writes nothing.
func TestApplySetsTheDisplayNameOfASeatWithANickname(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	w.addMember(t, coord, enrolled())
	w.addMember(t, other, enrolled())
	before := displayNameOf(t, w, coord)

	doc := teamDoc()
	docTeam(doc)["nicknames"] = map[string]any{other: "Scribe"}
	in := input(t, doc)
	w.approve(t, in)
	res := w.run(t, in)
	if got := displayNameOf(t, w, other); got != "Scribe" {
		t.Fatalf("the named seat's display name = %q", got)
	}
	if got := displayNameOf(t, w, coord); got != before {
		t.Errorf("a seat with no nickname went from %q to %q", before, got)
	}
	if !slices.Contains(res.Changed, "member "+other+" nickname set") {
		t.Errorf("changed %v", res.Changed)
	}

	mark := w.mark()
	again := w.run(t, in)
	if len(again.Changed) != 0 || len(w.writes(mark)) != 0 {
		t.Errorf("a second run changed %v, writes %v", again.Changed, w.writes(mark))
	}

	docTeam(doc)["nicknames"] = map[string]any{other: "Reviewer"}
	renamed := input(t, doc)
	w.approve(t, renamed)
	w.run(t, renamed)
	if got := displayNameOf(t, w, other); got != "Reviewer" {
		t.Errorf("a renamed seat's display name = %q", got)
	}
}

// A nickname for a seat the roster does not hold, or whose account is gone, changes nothing and is
// no error: the label waits for its seat.
func TestApplyIgnoresANicknameForASeatWithNoMember(t *testing.T) {
	w := newWorld(t)
	w.applied(t, teamDoc())
	doc := teamDoc()
	docTeam(doc)["nicknames"] = map[string]any{other: "Scribe"}
	in := input(t, doc)
	w.approve(t, in)
	res := w.run(t, in)
	for _, line := range res.Changed {
		if line == "member "+other+" nickname set" {
			t.Fatalf("a nickname was set for a seat that is not a member: %v", res.Changed)
		}
	}
}
