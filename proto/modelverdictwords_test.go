package proto

import (
	"slices"
	"testing"
)

// The keeper judges each ModelVerdictPoll and the link believes a stamp ahead of its clock by no more
// than one poll, so the two share one constant; a refresh each announce period plus one poll must be
// inside the bound a verdict is believed for, or a healthy keeper would read as stale.
func TestAKeepersRefreshPlusOnePollIsInsideTheBound(t *testing.T) {
	if ModelVerdictPoll <= 0 {
		t.Fatalf("the poll is %v", ModelVerdictPoll)
	}
	if KitAnnouncePeriod+ModelVerdictPoll >= ModelVerdictFresh {
		t.Fatalf("a refresh each %v plus a poll of %v is not inside the bound of %v", KitAnnouncePeriod, ModelVerdictPoll, ModelVerdictFresh)
	}
}

// Plan 00003 Task 3.3 unit 3b: the words a model verdict event carries are one closed set, here, so the
// link that posts them, the poster that holds them and the host that reads them never each spell one.
func TestTheModelVerdictWordsAreOneClosedSetOfFive(t *testing.T) {
	want := []string{"ok", "unverified", "below", "unreadable", "stale"}
	got := ModelVerdictWords()
	if !slices.Equal(got, want) {
		t.Fatalf("words = %v, want %v", got, want)
	}
	for _, word := range got {
		if !ModelVerdictWordForm(word) {
			t.Errorf("%q is in the set and is not a word an event may carry", word)
		}
		if _, err := ModelVerdictContent(word); err != nil {
			t.Errorf("%q is in the set and cannot be posted: %v", word, err)
		}
	}
}

// The words the link says of its own sight, never the keeper's, are the problems: a verdict the host
// cannot rely on. A word outside the set is no word at all, neither known nor a problem.
func TestOnlyTheWordsTheLinkSaysOfItsOwnSightAreProblems(t *testing.T) {
	for word, want := range map[string]bool{
		ModelVerdictOK:         false,
		ModelVerdictUnverified: false,
		ModelVerdictBelow:      false,
		ModelVerdictUnreadable: true,
		ModelVerdictStale:      true,
		"shaky":                false,
		"":                     false,
	} {
		if got := ModelVerdictIsProblem(word); got != want {
			t.Errorf("ModelVerdictIsProblem(%q) = %v, want %v", word, got, want)
		}
	}
	for _, word := range []string{"shaky", ""} {
		if ModelVerdictKnown(word) {
			t.Errorf("ModelVerdictKnown(%q) = true, want false", word)
		}
	}
	for _, word := range ModelVerdictWords() {
		if !ModelVerdictKnown(word) {
			t.Errorf("ModelVerdictKnown(%q) = false, want true", word)
		}
	}
}
