package brief

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

const (
	workRows = `{"kind":"work","team":"team-a","id":"W1","what":"land the plan","owner":"seat-b","waits_on":"CI","next_check_ms":null,"links":["https://example.invalid/pr/1"],"status":"waiting","opened_ms":1,"updated_ms":2,"overdue":true}
{"kind":"work","team":"team-a","id":"W2","what":"write the docs","owner":null,"waits_on":null,"next_check_ms":null,"links":[],"status":"open","opened_ms":1,"updated_ms":2,"overdue":false}
`
	questionRows = `{"kind":"question","team":"team-a","n":4,"state":"open","headline":"which region","asked_by":["coord"],"for":["human"]}
{"kind":"question","team":"team-a","n":3,"state":"closed","headline":"settled long ago","asked_by":["coord"],"for":["human"]}
{"kind":"question","team":"team-a","n":5,"state":"waiting","headline":"May we rotate the key","asked_by":["coord"],"for":["human"]}
`
	goals = "Finish the migration; keep CI green.\n"
)

// sub is what one fake verb saw: that it ran, its team and --to, and its stdin.
type sub struct {
	ran   bool
	team  string
	to    string
	stdin string
}

type world struct {
	work, questions, say    sub
	workOut, questionsOut   string
	workExit, questionsExit term.ExitCode
	sayExit                 term.ExitCode
	out, stderr             bytes.Buffer
}

func newWorld() *world { return &world{workOut: workRows, questionsOut: questionRows} }

func (w *world) verbs() map[string]cli.RunFunc {
	return map[string]cli.RunFunc{
		"work": func(e cli.Env, inv cli.Invocation) term.ExitCode {
			w.work.see(inv, e)
			if w.workExit != 0 {
				return failed(e, w.workExit)
			}
			return printed(e, w.workOut)
		},
		"questions": func(e cli.Env, inv cli.Invocation) term.ExitCode {
			w.questions.see(inv, e)
			if w.questionsExit != 0 {
				return failed(e, w.questionsExit)
			}
			return printed(e, w.questionsOut)
		},
		"say": func(e cli.Env, inv cli.Invocation) term.ExitCode {
			w.say.see(inv, e)
			if w.sayExit != 0 {
				return failed(e, w.sayExit)
			}
			return printed(e, `{"kind":"sent"}`+"\n")
		},
	}
}

func (s *sub) see(inv cli.Invocation, e cli.Env) {
	s.ran = true
	if inv.Team != nil {
		s.team = inv.Team.String()
	}
	if v, ok := inv.Flag("to"); ok {
		s.to = v
	}
	if e.Stdin != nil {
		b, err := io.ReadAll(e.Stdin)
		if err != nil {
			s.stdin = "READ ERROR " + err.Error()
			return
		}
		s.stdin = string(b)
	}
}

func failed(e cli.Env, code term.ExitCode) term.ExitCode {
	if _, err := io.WriteString(e.Stderr, "fake failure\n"); err != nil {
		return exits.ExitInternal
	}
	return code
}

func printed(e cli.Env, s string) term.ExitCode {
	if _, err := io.WriteString(e.Stdout, s); err != nil {
		return exits.ExitInternal
	}
	return term.ExitOK
}

func (w *world) run(t *testing.T, stdin string, args ...string) term.ExitCode {
	t.Helper()
	inv, err := cli.Parse(append([]string{"brief"}, args...))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	e := cli.Env{Args: args, Stdin: strings.NewReader(stdin), Stdout: &w.out, Stderr: &w.stderr, Verbs: w.verbs()}
	return Main(e, inv)
}

// Task 2.1: the briefing is one say to the incoming seat that holds the goals the outgoing
// coordinator wrote, every open work row and every open question, and not a closed one.
func TestBriefSaysTheOpenWorkToTheIncomingSeat(t *testing.T) {
	w := newWorld()
	if code := w.run(t, goals, "--to", "seat-c"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	if !w.say.ran || w.say.to != "seat-c" {
		t.Fatalf("say ran %v to %q", w.say.ran, w.say.to)
	}
	for _, want := range []string{
		"Finish the migration; keep CI green.",
		"W1", "land the plan", "seat-b", "CI", "https://example.invalid/pr/1", "overdue",
		"W2", "write the docs",
		"Q4", "which region", "Q5", "May we rotate the key",
	} {
		if !strings.Contains(w.say.stdin, want) {
			t.Errorf("the briefing lacks %q:\n%s", want, w.say.stdin)
		}
	}
	if strings.Contains(w.say.stdin, "settled long ago") {
		t.Errorf("the briefing holds a closed question:\n%s", w.say.stdin)
	}
	if !strings.Contains(w.out.String(), `"kind":"sent"`) {
		t.Errorf("the say's record is not on stdout: %q", w.out.String())
	}
}

// Task 2.1: a team named is the team of all three calls.
func TestBriefCarriesTheTeamToEveryCall(t *testing.T) {
	w := newWorld()
	if code := w.run(t, goals, "--to", "seat-c", "--team", "team-a"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	for name, s := range map[string]sub{"work": w.work, "questions": w.questions, "say": w.say} {
		if s.team != "team-a" {
			t.Errorf("%s ran for team %q", name, s.team)
		}
	}
}

// Task 2.1: an empty ledger and no open question still send the goals, saying there are none.
func TestBriefWithNothingOpenSaysSo(t *testing.T) {
	w := newWorld()
	w.workOut, w.questionsOut = "", ""
	if code := w.run(t, goals, "--to", "seat-c"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
	if !strings.Contains(w.say.stdin, "no open work") || !strings.Contains(w.say.stdin, "no open question") {
		t.Errorf("the briefing does not say nothing is open:\n%s", w.say.stdin)
	}
}

// Fail fast: with no goals on stdin nothing is read and nothing is sent.
func TestBriefNeedsTheGoals(t *testing.T) {
	for _, in := range []string{"", "\n  \n"} {
		w := newWorld()
		if code := w.run(t, in, "--to", "seat-c"); code != exits.ExitUsage {
			t.Errorf("stdin %q: exit %d, want usage", in, code)
		}
		if w.work.ran || w.questions.ran || w.say.ran {
			t.Errorf("stdin %q: work %v questions %v say %v ran", in, w.work.ran, w.questions.ran, w.say.ran)
		}
		if !strings.Contains(w.stderr.String(), "goals") {
			t.Errorf("stdin %q: stderr does not name the goals: %q", in, w.stderr.String())
		}
	}
}

// Fail fast: a read that fails stops the briefing, with its own exit, and nothing is sent.
func TestBriefStopsWhenAReadFails(t *testing.T) {
	w := newWorld()
	w.workExit = exits.ExitConfig
	if code := w.run(t, goals, "--to", "seat-c"); code != exits.ExitConfig {
		t.Errorf("work failing: exit %d", code)
	}
	if w.say.ran {
		t.Error("work failed and a say was sent")
	}
	if !strings.Contains(w.stderr.String(), "fake failure") {
		t.Errorf("the failure's words are lost: %q", w.stderr.String())
	}

	w = newWorld()
	w.questionsExit = exits.ExitNoRuntime
	if code := w.run(t, goals, "--to", "seat-c"); code != exits.ExitNoRuntime {
		t.Errorf("questions failing: exit %d", code)
	}
	if w.say.ran {
		t.Error("questions failed and a say was sent")
	}
}

// Fail fast: a record that is not one the briefing reads is a failure, not a row left out.
func TestBriefRefusesARecordItCannotRead(t *testing.T) {
	for _, bad := range []string{"not json\n", `{"kind":"work","id":7}` + "\n"} {
		w := newWorld()
		w.workOut = bad
		if code := w.run(t, goals, "--to", "seat-c"); code != exits.ExitInternal {
			t.Errorf("work line %q: exit %d", bad, code)
		}
		if w.say.ran {
			t.Errorf("work line %q: a say was sent", bad)
		}
	}
	w := newWorld()
	w.questionsOut = "not json\n"
	if code := w.run(t, goals, "--to", "seat-c"); code != exits.ExitInternal || w.say.ran {
		t.Errorf("questions line: exit %d, say %v", code, w.say.ran)
	}
}

// Fail fast: a briefing over say's cap is refused whole, never cut.
func TestBriefTooLongForOneMessageIsRefused(t *testing.T) {
	w := newWorld()
	if code := w.run(t, strings.Repeat("g", MaxMessage)+"\n", "--to", "seat-c"); code != exits.ExitRefused {
		t.Errorf("exit %d, want size", code)
	}
	if w.say.ran {
		t.Error("an over-long briefing was sent")
	}
	if !strings.Contains(w.stderr.String(), "size") {
		t.Errorf("stderr does not say size: %q", w.stderr.String())
	}
}

// Fail fast: the say's own refusal is the briefing's exit.
func TestBriefReturnsTheSaysFailure(t *testing.T) {
	w := newWorld()
	w.sayExit = exits.ExitRole
	if code := w.run(t, goals, "--to", "seat-c"); code != exits.ExitRole {
		t.Errorf("exit %d, want the say's", code)
	}
}
