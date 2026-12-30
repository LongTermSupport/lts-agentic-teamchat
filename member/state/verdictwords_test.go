package state

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// Plan 00003 Task 3.3 unit 3b: every word the keeper's verdict can hold is in the closed set of words a
// model verdict event carries, so a word the keeper learns cannot be ignored or become a problem
// unseen by the host.
func TestEveryWordAVerdictCanHoldIsAModelVerdictWord(t *testing.T) {
	words := proto.ModelVerdictWords()
	for _, state := range verdictStates {
		if !slices.Contains(words, state) {
			t.Errorf("the keeper's verdict %q is not in proto.ModelVerdictWords %v", state, words)
		}
	}
	for _, state := range []string{VerdictUnverified, VerdictOK, VerdictBelow} {
		if proto.ModelVerdictIsProblem(state) {
			t.Errorf("the keeper's own word %q is a problem word", state)
		}
	}
}
