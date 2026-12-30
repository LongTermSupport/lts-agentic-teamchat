package wire

import (
	"slices"
	"testing"
)

// Ops is every op the link socket names, once each, in a fixed order: the table the engine's
// allow-list for a mail account is walked against (Plan 00024 Task 1.12).
func TestOpsNamesEveryOpOnceInAFixedOrder(t *testing.T) {
	ops := Ops()
	if !slices.IsSorted(ops) || len(slices.Compact(slices.Clone(ops))) != len(ops) {
		t.Fatalf("Ops is not sorted and distinct: %v", ops)
	}
	for _, want := range []string{
		OpRecv, OpWait, OpInbox, OpStatus, OpVerify, OpHistory, OpReply, OpSay, OpPing, OpRestart, OpReport,
		OpQuestions, OpAskHuman, OpThread, OpClose, OpReopen, OpRetitle, OpBump, OpBatch, OpSentStatus,
		OpDropped, OpPermalink, OpMedia, OpHookSessionStart, OpHookPrompt, OpHookStop, OpHookSessionEnd, OpHookPreToolUse,
	} {
		if !slices.Contains(ops, want) {
			t.Errorf("Ops lacks %q", want)
		}
	}
	if len(ops) != len(deadlines) {
		t.Errorf("Ops has %d names, the deadline table %d", len(ops), len(deadlines))
	}
}
