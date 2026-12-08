package wire

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
)

// media downloads a file of up to 20 MiB, so its deadline is two minutes, and the link serves it
// at all (an op with no deadline is refused).
func TestMediaHasADeadline(t *testing.T) {
	if got := Deadline(OpMedia, 0); got != 2*time.Minute {
		t.Errorf("media's deadline is %v", got)
	}
	if !knownOp(OpMedia) {
		t.Error("the link does not know media")
	}
}

func TestMediaArgsDecodeStrictly(t *testing.T) {
	var m MediaArgs
	check(t, DecodeArgs(json.RawMessage(`{"team":"alpha","id":"$abc","room":"main","out":"/tmp/x.png"}`), &m))
	if m.Team == nil || m.Team.String() != "alpha" || m.ID != "$abc" || m.Room == nil || *m.Room != "main" || m.Out == nil || *m.Out != "/tmp/x.png" {
		t.Fatalf("%+v", m)
	}
	check(t, DecodeArgs(json.RawMessage(`{"team":null,"id":"$abc","room":null,"out":null}`), &m))
	if m.Team != nil || m.Room != nil || m.Out != nil {
		t.Fatalf("%+v", m)
	}
	for name, raw := range map[string]string{
		"unknown key": `{"team":null,"id":"$abc","room":null,"out":null,"x":1}`,
		"no out":      `{"team":null,"id":"$abc","room":null}`,
		"no room":     `{"team":null,"id":"$abc","out":null}`,
		"wrong type":  `{"team":null,"id":"$abc","room":null,"out":1}`,
		"not json":    `{`,
	} {
		err := DecodeArgs(json.RawMessage(raw), &m)
		if exit, code := refused(t, err); exit != 10 || code != exits.CodeSchema {
			t.Errorf("%s: exit %d code %s", name, exit, code)
		}
	}
}
