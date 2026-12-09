package statusline

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// observed is the run's observed.json, and whether the run has one.
func (w *world) observed() (state.Observed, bool) {
	w.t.Helper()
	o, err := state.Read(w.root, w.run.Observed(), state.MaxObserved, state.DecodeObserved)
	if errors.Is(err, fs.ErrNotExist) {
		return state.Observed{}, false
	}
	if err != nil {
		w.t.Fatal(err)
	}
	return o, true
}

// recorded is the run's observed.json, which the test requires.
func (w *world) recorded() state.Observed {
	w.t.Helper()
	o, ok := w.observed()
	if !ok {
		w.t.Fatal("the run records no observation")
	}
	return o
}

// renderWith renders one payload.
func (w *world) renderWith(payload string) string {
	w.t.Helper()
	w.noInner()
	w.stdin = strings.NewReader(payload)
	w.out.Reset()
	_, out := w.render()
	return out
}

// Plan 00003 Task 3.1: the model id and the effort level of the input are recorded in the run.
func TestTheInputsModelAndEffortAreRecorded(t *testing.T) {
	w := newWorld(t)
	w.renderWith(`{"model":{"id":"claude-opus-5-5","display_name":"Opus"},"effort":{"level":"high"}}`)
	o := w.recorded()
	if o.Model != "claude-opus-5-5" || o.Effort == nil || *o.Effort != "high" || o.AtMS != wall0 {
		t.Fatalf("observed %+v", o)
	}
}

// An input with a model and no effort records the model and no effort, which a floor fails (D17).
func TestAnInputWithNoEffortRecordsNone(t *testing.T) {
	w := newWorld(t)
	w.renderWith(`{"model":{"id":"claude-haiku-5-5"}}`)
	if o := w.recorded(); o.Model != "claude-haiku-5-5" || o.Effort != nil {
		t.Fatalf("observed %+v", o)
	}
}

// An input with no model, or no input that reads, records nothing and draws no note.
func TestAnInputWithNoModelRecordsNothing(t *testing.T) {
	for name, payload := range map[string]string{
		"no model": `{"effort":{"level":"high"}}`, "an empty model": `{"model":{"id":""}}`,
		"not json": `not json`, "an empty object": `{}`,
	} {
		w := newWorld(t)
		if out := w.renderWith(payload); strings.Contains(out, "could not") {
			t.Errorf("%s: a note %q", name, out)
		}
		if _, ok := w.observed(); ok {
			t.Errorf("%s: recorded", name)
		}
	}
}

// A model that changes (a fallback) is recorded again; an unchanged one is not rewritten.
func TestAChangedModelIsRecordedAndAnUnchangedOneIsNot(t *testing.T) {
	w := newWorld(t)
	opus := `{"model":{"id":"claude-opus-5-5"},"effort":{"level":"high"}}`
	w.renderWith(opus)
	w.clk.Advance(time.Minute)
	w.renderWith(opus)
	if o := w.recorded(); o.AtMS != wall0 {
		t.Fatalf("an unchanged input was rewritten at %d", o.AtMS)
	}
	w.renderWith(`{"model":{"id":"claude-sonnet-5-5"},"effort":{"level":"high"}}`)
	if o := w.recorded(); o.Model != "claude-sonnet-5-5" || o.AtMS != wall0+time.Minute.Milliseconds() {
		t.Fatalf("observed %+v", o)
	}
}

// A model id that is not a model id is a note, and is not echoed.
func TestAnUnrecordableModelIsANote(t *testing.T) {
	w := newWorld(t)
	out := w.renderWith(`{"model":{"id":"SECRET model"},"effort":{"level":"high"}}`)
	if !strings.Contains(out, "could not record the model") || strings.Contains(out, "SECRET") {
		t.Fatalf("out %q", out)
	}
	if _, ok := w.observed(); ok {
		t.Fatal("recorded")
	}
}
