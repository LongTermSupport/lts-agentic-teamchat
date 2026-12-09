package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// Plan 00008 D4: `batch` reads JSON Lines on stdin, one action a line, each the arguments of one
// speaking verb and the text it reads on stdin. PlanBatch parses every line before anything is
// sent, and refuses the whole batch for one that does not parse.

var batchEvent = "$" + strings.Repeat("a", 43)

func plan(t *testing.T, stdin string, args ...string) ([]Planned, error) {
	t.Helper()
	inv, err := Parse(append([]string{"batch"}, args...))
	if err != nil {
		t.Fatal(err)
	}
	return PlanBatch(Env{Stdin: strings.NewReader(stdin)}, inv)
}

// Each action is the verb it names, in order, with its body; an action without --team takes the
// batch's.
func TestBatchPlansEachActionInOrderWithItsBody(t *testing.T) {
	in := `{"args":["reply","` + batchEvent + `"],"body":"first"}` + "\n\n" +
		`{"args":["close","Q4"]}` + "\n" +
		`{"args":["report","--team","other"],"body":"third"}` + "\n"
	got, err := plan(t, in, "--team", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("planned %d actions", len(got))
	}
	for i, want := range []struct {
		line int
		verb string
		team string
		body string
	}{{1, "reply", "alpha", "first"}, {3, "close", "alpha", ""}, {4, "report", "other", "third"}} {
		p := got[i]
		if p.Line != want.line || p.Inv.Verb.Name != want.verb || p.Inv.Team == nil || p.Inv.Team.String() != want.team || p.Body != want.body {
			t.Errorf("action %d = line %d %s team %v body %q", i, p.Line, p.Inv.Verb.Name, p.Inv.Team, p.Body)
		}
	}
}

func TestBatchWithoutATeamLeavesEachActionsOwn(t *testing.T) {
	got, err := plan(t, `{"args":["say","--to","bob"],"body":"x"}`+"\n")
	if err != nil || got[0].Inv.Team != nil {
		t.Fatalf("plan = %+v, %v", got, err)
	}
}

// One line that fails its grammar refuses the whole batch, naming the line.
func TestBatchRefusesAWholeBatchForALineThatDoesNotParse(t *testing.T) {
	good := `{"args":["reply","` + batchEvent + `"],"body":"x"}` + "\n"
	for name, c := range map[string]string{
		"not json":               good + "reply now\n",
		"an unknown field":       good + `{"args":["close","Q4"],"extra":1}` + "\n",
		"a verb that is no send": good + `{"args":["recv"]}` + "\n",
		"a bad event id":         good + `{"args":["reply","nope"],"body":"x"}` + "\n",
		"no args":                good + `{"body":"x"}` + "\n",
		"a batch inside":         good + `{"args":["batch"]}` + "\n",
		"two values":             good + `{"args":["close","Q4"]} {"args":["close","Q5"]}` + "\n",
		"a non-error parse":      good + `{"args":["say","--nope"],"body":"x"}` + "\n",
	} {
		_, err := plan(t, c)
		xe, ok := errors.AsType[*exits.Error](err)
		if !ok || xe.Exit != term.ExitUsage || !strings.Contains(xe.Message, "line 2") || !strings.Contains(xe.Message, "nothing was sent") {
			t.Errorf("%s: %v, want a usage refusal naming line 2 and that nothing was sent", name, err)
		}
	}
}

func TestBatchRefusesNoActionAndTooManyOrTooBig(t *testing.T) {
	if _, err := plan(t, ""); err == nil {
		t.Error("an empty batch was planned")
	}
	line := `{"args":["close","Q4"]}` + "\n"
	if _, err := plan(t, strings.Repeat(line, maxBatchActions+1)); err == nil {
		t.Error("a batch over its action bound was planned")
	}
	if _, err := plan(t, `{"args":["say","--to","bob"],"body":"`+strings.Repeat("x", maxBatchBytes)+`"}`); err == nil {
		t.Error("a batch over its byte bound was planned")
	}
	if _, err := PlanBatch(Env{}, Invocation{}); err == nil {
		t.Error("a batch with no stdin was planned")
	}
}
