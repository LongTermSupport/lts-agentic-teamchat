package link

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// Plan 00003 Task 3.3 unit 3a: the link's verdict source is the verdict file the keeper wrote in this
// run's directory: none when there is no file yet, the verdict when it decodes, and an error, said by
// name, when the file is there and cannot be read.

func TestTheVerdictSourceHasNoVerdictBeforeTheKeeperWritesOne(t *testing.T) {
	h := newHome(t)
	v, err := readVerdict(h.root, h.layout.Run(h.run))
	if v != nil || !errors.Is(err, state.ErrNoVerdict) {
		t.Fatalf("verdict %+v, error %v, want none and state.ErrNoVerdict", v, err)
	}
}

func TestTheVerdictSourceReadsTheKeepersVerdict(t *testing.T) {
	h := newHome(t)
	run := h.layout.Run(h.run)
	model := "model-a"
	check(t, state.Write(h.root, run.Verdict(), state.Verdict{V: 1, State: state.VerdictBelow, Model: &model, AtMS: 7}))
	v, err := readVerdict(h.root, run)
	check(t, err)
	if v == nil || v.State != state.VerdictBelow {
		t.Fatalf("verdict %+v, want below", v)
	}
}

func TestTheVerdictSourceSaysAFileItCannotRead(t *testing.T) {
	h := newHome(t)
	run := h.layout.Run(h.run)
	check(t, h.root.Replace(run.Verdict(), []byte(`{"v":1,"state":"nonsense"}`), 0o600))
	if v, err := readVerdict(h.root, run); err == nil || errors.Is(err, state.ErrNoVerdict) || v != nil {
		t.Fatalf("verdict %+v, error %v, want a named error that is not ErrNoVerdict, and no verdict", v, err)
	}
}
