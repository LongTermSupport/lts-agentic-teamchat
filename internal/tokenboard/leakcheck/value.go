package leakcheck

import "github.com/LongTermSupport/lts-agentic-teamchat/proto"

// ValueLeak is the name of the credential shape a decoded JSON value holds in any string, key or
// nested element, and whether it holds one. It is the check over a whole `teamchat.tokens` object
// before it is sent or accepted: the typed decoder refuses by field, this refuses what a field
// holds.
func ValueLeak(v proto.Value) (string, bool) {
	switch v.Kind() {
	case proto.KindString:
		return Leak(v.Str())
	case proto.KindArray:
		for _, item := range v.Items() {
			if shape, found := ValueLeak(item); found {
				return shape, true
			}
		}
	case proto.KindObject:
		for _, m := range v.Members() {
			if shape, found := Leak(m.Key); found {
				return shape, true
			}
			if shape, found := ValueLeak(m.Val); found {
				return shape, true
			}
		}
	case proto.KindNull, proto.KindBool, proto.KindInt:
	}
	return "", false
}
