package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// Plan 00008 D4: `batch` reads JSON Lines on stdin, one action a line, and runs each as the verb it
// names, in order, with the line's body as that verb's stdin.

var batchEvent = "$" + strings.Repeat("a", 43)

// batchWorld is a run of batch over fake speaking verbs that record what they were given.
type batchWorld struct {
	ran    []string
	out    strings.Builder
	errOut strings.Builder
	failAt string
}

func (b *batchWorld) verb(name string) RunFunc {
	return func(e Env, inv Invocation) term.ExitCode {
		body, err := io.ReadAll(e.Stdin)
		if err != nil {
			return exits.Write(e.Stderr, err)
		}
		b.ran = append(b.ran, name+" "+strings.Join(inv.Args, " ")+" <"+string(body)+">")
		if b.failAt == name {
			return exits.Write(e.Stderr, exits.New(exits.CodeRuntime, nil, "the homeserver refused it"))
		}
		_, err = io.WriteString(e.Stdout, `{"kind":"sent","name":"`+name+`"}`+"\n")
		return exits.Write(e.Stderr, err)
	}
}

func (b *batchWorld) run(stdin string) term.ExitCode {
	return Run(Env{
		Args: []string{"batch"}, Stdin: strings.NewReader(stdin), Stdout: &b.out, Stderr: &b.errOut, Digest: digest,
		Getenv: func(string) string { return "" },
		Verbs: map[string]RunFunc{
			"reply": b.verb("reply"), "say": b.verb("say"), "ping": b.verb("ping"),
			"thread": b.verb("thread"), "close": b.verb("close"), verbReport: b.verb("report"),
		},
	})
}

// Each action runs in order as its own verb with its body on stdin, and answers its own record.
func TestBatchRunsEachActionInOrderWithItsBody(t *testing.T) {
	var b batchWorld
	in := `{"args":["reply","` + batchEvent + `"],"body":"first"}` + "\n" +
		`{"args":["close","Q4"]}` + "\n" +
		`{"args":["report"],"body":"third"}` + "\n"
	if code := b.run(in); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, b.errOut.String())
	}
	want := []string{"reply " + batchEvent + " <first>", "close Q4 <>", "report  <third>"}
	if strings.Join(b.ran, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %q, want %q", b.ran, want)
	}
	if got := strings.Count(b.out.String(), `"kind":"sent"`); got != 3 {
		t.Errorf("%d result records, want one per action: %q", got, b.out.String())
	}
}

// One line that fails its grammar refuses the whole batch before anything is sent, naming the line.
func TestBatchRefusesTheWholeBatchBeforeAnythingIsSent(t *testing.T) {
	good := `{"args":["reply","` + batchEvent + `"],"body":"x"}` + "\n"
	for name, c := range map[string]string{
		"not json":               good + "reply now\n",
		"an unknown field":       good + `{"args":["close","Q4"],"extra":1}` + "\n",
		"a verb that is no send": good + `{"args":["recv"]}` + "\n",
		"a bad event id":         good + `{"args":["reply","nope"],"body":"x"}` + "\n",
		"no args":                good + `{"body":"x"}` + "\n",
		"a batch inside":         good + `{"args":["batch"]}` + "\n",
	} {
		var b batchWorld
		if code := b.run(c); code != term.ExitUsage {
			t.Errorf("%s: exit %d, want usage; stderr %q", name, code, b.errOut.String())
		}
		if len(b.ran) != 0 {
			t.Errorf("%s: %q was sent before the batch was refused", name, b.ran)
		}
		if !strings.Contains(b.errOut.String(), "line 2") {
			t.Errorf("%s: the refusal does not name line 2: %q", name, b.errOut.String())
		}
	}
	var b batchWorld
	if code := b.run(""); code != term.ExitUsage || len(b.ran) != 0 {
		t.Errorf("an empty batch: exit %d, ran %q", code, b.ran)
	}
}

// A send that fails after the first leaves the earlier ones sent, runs no later one, names the
// failed line and the lines already sent, and keeps the failed verb's own error.
func TestBatchStopsAtAFailedActionAndNamesIt(t *testing.T) {
	b := batchWorld{failAt: "close"}
	in := `{"args":["reply","` + batchEvent + `"],"body":"a"}` + "\n" +
		`{"args":["close","Q4"]}` + "\n" +
		`{"args":["say","--to","repo.2"],"body":"never"}` + "\n"
	if code := b.run(in); code == term.ExitOK {
		t.Fatalf("exit %d, want the failed verb's", code)
	}
	if len(b.ran) != 2 {
		t.Fatalf("ran %q, want the first two only", b.ran)
	}
	msg := b.errOut.String()
	if !strings.Contains(msg, "line 2") || !strings.Contains(msg, "sent before it: 1") {
		t.Errorf("the failure does not name line 2 and what was sent: %q", msg)
	}
	if !strings.Contains(msg, "the homeserver refused it") {
		t.Errorf("the failed verb's own error is lost: %q", msg)
	}
}
