package wiring

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A receiver's inbox is what tells a stuck receipt wait whether the message reached the receiver
// (held there, its receipt unpublished) or never arrived: its failure text must carry the verb,
// its exit code and both streams, and must not stop at a failing exit.
func TestDescribeVerbCarriesTheExitAndBothStreams(t *testing.T) {
	got := describeVerb([]string{"inbox", "--team", "alpha"}, execx.Result{
		ExitCode: 3, Stdout: []byte(`{"id":"$x"}` + "\n"), Stderr: []byte("not ready\n"),
	})
	for _, want := range []string{"inbox --team alpha", "exit 3", `{"id":"$x"}`, "not ready"} {
		if !strings.Contains(got, want) {
			t.Fatalf("describeVerb %q lacks %q", got, want)
		}
	}
}

func TestDescribeVerbOfAnEmptyAnswerSaysSo(t *testing.T) {
	got := describeVerb([]string{"inbox"}, execx.Result{})
	if !strings.Contains(got, "exit 0") || !strings.Contains(got, "(empty)") {
		t.Fatalf("describeVerb %q does not say the answer was empty", got)
	}
}
