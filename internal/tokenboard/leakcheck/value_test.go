package leakcheck_test

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

func TestValueLeakFindsACredentialAnywhereInAnObject(t *testing.T) {
	secret := "sk-" + "ant-oat01-" + strings.Repeat("a1B2", 8)
	cases := map[string]proto.Value{
		"a string member": proto.Obj(proto.M("reason", proto.Str(secret))),
		"a key":           proto.Obj(proto.M(secret, proto.Int(1))),
		"nested in array": proto.Obj(proto.M("windows", proto.Arr(proto.Obj(proto.M("resets_at", proto.Str(secret)))))),
	}
	for name, v := range cases {
		shape, found := leakcheck.ValueLeak(v)
		if !found || shape == "" {
			t.Errorf("%s: no leak found", name)
		}
	}
}

func TestValueLeakPassesAnAnswerObject(t *testing.T) {
	obj := proto.Obj(proto.M("v", proto.Int(1)), proto.M("windows", proto.Arr(proto.Obj(
		proto.M("window", proto.Str("5h")), proto.M("percent_hundredths", proto.Int(4200)), proto.M("resets_at", proto.Str("2026-12-15T10:00:00Z"))))),
		proto.M("read_ms", proto.Int(1765000000000)))
	if shape, found := leakcheck.ValueLeak(obj); found {
		t.Fatalf("leak %q in an answer", shape)
	}
}
