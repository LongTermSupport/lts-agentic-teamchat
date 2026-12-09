package statusline

import (
	"encoding/json"
	"errors"
	"io/fs"

	"github.com/LongTermSupport/lts-agentic-go-kit/clock"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/homefs"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/client"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/state"
)

// noteNotRecorded is the red note for an input whose model or effort the run cannot record.
const noteNotRecorded = "teamchat could not record the model"

// input is the part of Claude Code's status line input a floor reads: the model id, and the
// effort level, which is present only for a model that has an effort.
type input struct {
	Model struct {
		ID string `json:"id"`
	} `json:"model"`
	Effort struct {
		Level string `json:"level"`
	} `json:"effort"`
}

// observe records the model and the effort of the input in the run (Plan 00003 Task 3.1), and is
// the note to draw when it cannot: "" for a recording made, one already held, or an input that
// names no model, which records nothing. The file is rewritten only when the model or the
// effort changes, so a status line drawn on every turn writes at most once per change.
func observe(getenv func(string) string, raw []byte, clk clock.Clock) string {
	var in input
	if len(raw) > maxPayload || json.Unmarshal(raw, &in) != nil || in.Model.ID == "" {
		return ""
	}
	obs := state.Observed{Model: in.Model.ID, AtMS: clk.WallMS()}
	if in.Effort.Level != "" {
		obs.Effort = &in.Effort.Level
	}
	if _, err := obs.Encode(); err != nil {
		return noteNotRecorded
	}
	run, err := client.Runtime(getenv)
	if err != nil {
		return ""
	}
	root, err := homefs.Open(run.Dir(), homefs.Private)
	if err != nil {
		return noteNotRecorded
	}
	note := record(root, run.Observed(), obs)
	if err := root.Close(); err != nil && note == "" {
		return noteNotRecorded
	}
	return note
}

// record writes obs to path unless the file already holds the same model and effort.
func record(root *homefs.Root, path string, obs state.Observed) string {
	held, err := state.Read(root, path, state.MaxObserved, state.DecodeObserved)
	if err == nil && held.Model == obs.Model && sameEffort(held.Effort, obs.Effort) {
		return ""
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, state.ErrInvalid) {
		return noteNotRecorded
	}
	if state.Write(root, path, obs) != nil {
		return noteNotRecorded
	}
	return ""
}

// sameEffort is whether two efforts are both none or the same level.
func sameEffort(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
