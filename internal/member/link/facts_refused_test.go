package link

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// secondClaude adds a second Claude Code to the process table under the session's process, with
// its hook shell and the CLI the hook runs, and is the facts that CLI tells: claude is its pid.
func (w *factsWorld) secondClaude(t *testing.T, claude int, ticks int64) Facts {
	t.Helper()
	w.proc.add(claude, pidSession, ticks)
	w.proc.add(claude+1, claude, ticks+1)
	w.proc.add(claude+2, claude+1, ticks+2)
	sock, err := paths.InboxSocket(w.inbox, claude)
	check(t, err)
	return Facts{
		Op: wire.OpHookPrompt, Peer: claude + 2, SessionID: sessA, Socket: sock,
		Transcript: w.cfgDir + "/projects/-work-my-repo-x/" + sessA + ".jsonl",
	}
}

// started is a world whose first Claude Code has been accepted.
func (w *factsWorld) started(t *testing.T) {
	t.Helper()
	w.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	check(t, w.s.AcceptFacts(w.facts(wire.OpHookSessionStart, sessA, state.SourceStartup)))
}

func (w *factsWorld) refusedClaude(t *testing.T) *state.RefusedClaude {
	t.Helper()
	return w.sessionFile(t).Refused
}

func refusedLines(w *factsWorld) int {
	return strings.Count(w.log.String(), "second Claude Code")
}

// A second Claude Code is refused as it always was, and the refusal is now recorded: the process,
// when, and a count, in session.json, with one log line naming both processes.
func TestARefusedSecondClaudeIsRecorded(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	second := w.secondClaude(t, 201, 2000)
	w.clk.Advance(5_000_000_000)
	refusedWith(t, w.s.AcceptFacts(second), exits.CodeClaude, "one Claude Code per run")
	got := w.refusedClaude(t)
	want := state.RefusedClaude{PID: 201, StartTicks: 2000, AtMS: w.clk.WallMS(), Count: 1}
	if got == nil || *got != want {
		t.Fatalf("refused_claude = %+v, want %+v", got, want)
	}
	if n := refusedLines(w); n != 1 {
		t.Fatalf("%d log lines about the second Claude Code, want 1: %q", n, w.log.String())
	}
	if line := w.log.String(); !strings.Contains(line, "pid 201") || !strings.Contains(line, "pid 101") {
		t.Fatalf("the log line does not name both processes: %q", line)
	}
	if f := w.sessionFile(t); f.Claude == nil || f.Claude.PID != pidClaude {
		t.Fatalf("the refusal changed the run's own Claude Code: %+v", f.Claude)
	}
}

// The same process refused again is counted in memory and written at the tens, never logged
// again; another process is a new record and a new line; a new link carries on from the file.
func TestARefusedProcessIsWrittenAtTheFirstAndEachPowerOfTen(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	second := w.secondClaude(t, 201, 2000)
	written := map[int64]bool{}
	for i := int64(1); i <= 101; i++ {
		refusedWith(t, w.s.AcceptFacts(second), exits.CodeClaude, "one Claude Code per run")
		if r := w.refusedClaude(t); r.Count != lastWritten(i) {
			t.Fatalf("after %d refusals session.json counts %d, want %d", i, r.Count, lastWritten(i))
		}
		written[w.refusedClaude(t).Count] = true
	}
	if !written[1] || !written[10] || !written[100] || written[2] || written[11] {
		t.Fatalf("counts written %v, want exactly the first and each power of ten", written)
	}
	if n := refusedLines(w); n != 1 {
		t.Fatalf("%d log lines for one process refused 101 times, want 1", n)
	}
	third := w.secondClaude(t, 211, 3000)
	refusedWith(t, w.s.AcceptFacts(third), exits.CodeClaude, "one Claude Code per run")
	if r := w.refusedClaude(t); r.PID != 211 || r.Count != 1 {
		t.Fatalf("another process: refused_claude = %+v, want pid 211 count 1", r)
	}
	if n := refusedLines(w); n != 2 {
		t.Fatalf("%d log lines for two processes, want 2", n)
	}
	// A pid reused with another start time is another process.
	reused := w.secondClaude(t, 211, 4000)
	refusedWith(t, w.s.AcceptFacts(reused), exits.CodeClaude, "one Claude Code per run")
	if r := w.refusedClaude(t); r.StartTicks != 4000 || r.Count != 1 || refusedLines(w) != 3 {
		t.Fatalf("a reused pid: refused_claude = %+v, %d lines", r, refusedLines(w))
	}
	// A new link knows the process from the file and says nothing again.
	again := w.open(t)
	again.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	refusedWith(t, again.AcceptFacts(reused), exits.CodeClaude, "one Claude Code per run")
	if refusedLines(w) != 3 {
		t.Fatalf("a new link logged a process the file already holds: %q", w.log.String())
	}
}

// lastWritten is the count session.json holds after n refusals of one process: the largest
// power of ten, or one, that is at most n.
func lastWritten(n int64) int64 {
	last := int64(1)
	for p := int64(10); p <= n; p *= 10 {
		last = p
	}
	return last
}

// The engine is owed each refusal that is written to session.json, and a new link starts with the
// record the file holds.
func TestTheEngineIsOwedWhatIsWritten(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	if w.s.Refused() != nil {
		t.Fatalf("a session that refused nothing holds %+v", w.s.Refused())
	}
	second := w.secondClaude(t, 201, 2000)
	for range 12 {
		refusedWith(t, w.s.AcceptFacts(second), exits.CodeClaude, "one Claude Code per run")
	}
	counts := []int64{}
	for _, r := range w.owedRefusals {
		counts = append(counts, r.Count)
	}
	if len(counts) != 2 || counts[0] != 1 || counts[1] != 10 || w.owedRefusals[1].PID != 201 {
		t.Fatalf("the engine is owed counts %v (%+v), want 1 then 10", counts, w.owedRefusals)
	}
	if r := w.open(t).Refused(); r == nil || r.PID != 201 || r.Count != 10 {
		t.Fatalf("a new link starts with %+v, want pid 201 count 10", r)
	}
}

// The first Claude Code is gone when it is no longer the process it was: not in the process
// table, or its pid there with another start time. One that cannot be told is not called gone,
// and a session with no first Claude Code has none to be gone.
func TestTheFirstClaudeIsGoneWhenItIsNoLongerThatProcess(t *testing.T) {
	w := newFactsWorld(t)
	if w.s.ClaudeGone() {
		t.Fatal("a session with no Claude Code yet has a first one gone")
	}
	w.started(t)
	if w.s.ClaudeGone() {
		t.Fatal("a Claude Code in the process table is gone")
	}
	w.proc.add(pidClaude, pidSession, 7777)
	if !w.s.ClaudeGone() {
		t.Fatal("a pid reused with another start time is the first Claude Code")
	}
	w.proc.drop(pidClaude)
	if !w.s.ClaudeGone() {
		t.Fatal("a Claude Code that is not in the process table is called alive")
	}
}

// The refusal stays in session.json when the run's own Claude Code's next fact is accepted: its
// facts are written from the file as it is, the record and its count untouched.
func TestAnAcceptedFactAfterARefusalKeepsTheRecord(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	refusedWith(t, w.s.AcceptFacts(w.secondClaude(t, 201, 2000)), exits.CodeClaude, "one Claude Code per run")
	before := w.refusedClaude(t)
	if before == nil {
		t.Fatal("the refusal was not recorded")
	}
	check(t, w.s.AcceptFacts(w.facts(wire.OpHookPrompt, sessA, state.SourceStartup)))
	if after := w.refusedClaude(t); after == nil || *after != *before {
		t.Fatalf("an accepted fact changed refused_claude from %+v to %+v", before, after)
	}
}

// A process table that fails to answer, for another reason than the process being absent, does
// not make the first Claude Code gone: gone is said only when it is proven.
func TestAnUnreadableProcessTableDoesNotMakeTheFirstClaudeGone(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	w.proc.ticksErr = errors.New("the process table cannot be read")
	if w.s.ClaudeGone() {
		t.Fatal("a read error was taken for the first Claude Code being gone")
	}
}

// The keeper tells the run's Claude Code before any of its hooks is accepted: a second Claude
// Code refused then is still recorded in session.json, with no error but the refusal's.
func TestASecondClaudeIsRecordedWhenTheKeeperToldTheFirstAndNoFactIsAccepted(t *testing.T) {
	w := newFactsWorld(t)
	w.s.SetSessionPID(state.Process{PID: pidSession, StartTicks: 1000})
	w.s.SetClaude(state.Process{PID: pidClaude, StartTicks: 1001})
	err := w.s.AcceptFacts(w.secondClaude(t, 201, 2000))
	refusedWith(t, err, exits.CodeClaude, "one Claude Code per run")
	if strings.Contains(err.Error(), "record the refused") {
		t.Fatalf("the refusal could not be recorded: %v", err)
	}
	if len(w.owedRefusals) != 1 || w.owedRefusals[0].Count != 1 {
		t.Fatalf("the engine was told %+v, want the refusal once, count 1", w.owedRefusals)
	}
	if r := w.s.Refused(); r != nil {
		t.Fatalf("session.json holds %+v before the run's own Claude Code has a session", r)
	}
	check(t, w.s.AcceptFacts(w.facts(wire.OpHookSessionStart, sessA, state.SourceStartup)))
	refusedWith(t, w.s.AcceptFacts(w.secondClaude(t, 201, 2000)), exits.CodeClaude, "one Claude Code per run")
	if r := w.refusedClaude(t); r == nil || r.PID != 201 || r.Count != 2 {
		t.Fatalf("refused_claude = %+v, want pid 201 count 2 once the session has begun", r)
	}
}

// A refusal whose record cannot be written is still shown: the engine is told it, the error is
// returned with the refusal, and the next refusal of the same process writes again instead of
// waiting for the tenth (the review of issue 183's change).
func TestARefusalThatCannotBeWrittenIsStillShownAndWrittenAgain(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	second := w.secondClaude(t, 201, 2000)
	path := w.layout.Run(w.run).Session()
	check(t, os.Remove(path))
	check(t, os.Mkdir(path, 0o700))
	check(t, os.WriteFile(path+"/held", []byte("x"), 0o600))
	err := w.s.AcceptFacts(second)
	refusedWith(t, err, exits.CodeClaude, "one Claude Code per run")
	if !strings.Contains(err.Error(), "record the refused second Claude Code") {
		t.Fatalf("the refusal does not carry the failed write: %v", err)
	}
	if len(w.owedRefusals) != 1 || w.owedRefusals[0].Count != 1 {
		t.Fatalf("the engine is owed %+v after a failed write, want the first refusal", w.owedRefusals)
	}
	check(t, os.RemoveAll(path))
	refusedWith(t, w.s.AcceptFacts(second), exits.CodeClaude, "one Claude Code per run")
	if r := w.refusedClaude(t); r == nil || r.Count != 2 {
		t.Fatalf("the next refusal after a failed write left session.json with %+v, want count 2", r)
	}
	if len(w.owedRefusals) != 2 {
		t.Fatalf("the engine is owed %+v, want both", w.owedRefusals)
	}
}

// The first Claude Code's own facts are never taken for a refusal.
func TestTheFirstClaudeIsNotRecordedAsRefused(t *testing.T) {
	w := newFactsWorld(t)
	w.started(t)
	check(t, w.s.AcceptFacts(w.facts(wire.OpHookPrompt, sessA, "")))
	if r := w.refusedClaude(t); r != nil || refusedLines(w) != 0 {
		t.Fatalf("the first Claude Code recorded as refused: %+v", r)
	}
}
