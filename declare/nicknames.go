package declare

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// A team's `nicknames` (Plan 00023, issue 160): a sparse map of agent handle to a short label a
// person reads in place of the handle. The handle stays the identity: a nickname decides no
// authority and no routing, so the field is not gated as `duties` is.

const keyNicknames = "nicknames"

// maxNicknames caps a team's `nicknames` entries; MaxNicknameRunes is a label's length in code
// points.
const (
	maxNicknames     = 256
	MaxNicknameRunes = 24
)

const nicknameMsg = "is not a nickname: 1 to 24 letters, digits, spaces, hyphens or underscores, " +
	"with no leading, trailing or doubled space"

// ValidNickname is whether s is a nickname: 1 to MaxNicknameRunes code points of letters, digits,
// hyphen, underscore and single inner spaces. A handle has a dot and a plus, so no nickname has a
// handle's shape.
func ValidNickname(s string) bool {
	if n := utf8.RuneCountInString(s); n < 1 || n > MaxNicknameRunes {
		return false
	}
	if strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") || strings.Contains(s, "  ") {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// nicknames reads n as a `nicknames` object: at most maxNicknames agent handles, each to a
// nickname, no two alike apart from case; nil for an empty one.
func (n node) nicknames() (map[string]string, error) {
	if n.v.Kind() != proto.KindObject {
		return nil, n.fail("is not an object")
	}
	members := n.v.Members()
	if len(members) > maxNicknames {
		return nil, n.fail("holds more than " + strconv.Itoa(maxNicknames) + " entries")
	}
	var out map[string]string
	taken := map[string]string{}
	for _, m := range members {
		at := node{path: n.key(m.Key).path, v: m.Val}
		if !validHandle(m.Key) {
			return nil, at.fail(problemNotHandle)
		}
		nick, err := at.checked(ValidNickname, nicknameMsg)
		if err != nil {
			return nil, err
		}
		folded := strings.ToLower(nick)
		if other, dup := taken[folded]; dup {
			return nil, at.fail("is worn by " + other + " already: a team's nicknames differ, apart from case")
		}
		taken[folded] = m.Key
		if out == nil {
			out = map[string]string{}
		}
		out[m.Key] = nick
	}
	return out, nil
}

// nicknamesValue is nicknames as a JSON object, keys in order.
func nicknamesValue(nicknames map[string]string) proto.Value {
	members := make([]proto.Member, 0, len(nicknames))
	for _, h := range slices.Sorted(maps.Keys(nicknames)) {
		members = append(members, proto.M(h, proto.Str(nicknames[h])))
	}
	return proto.Obj(members...)
}
