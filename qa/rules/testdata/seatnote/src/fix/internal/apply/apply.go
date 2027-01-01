// Package apply stands for the package that holds a seat's records.
package apply

import (
	"fmt"
	"strconv"
	"strings"
)

// Member is a roster entry.
type Member struct{ Note, Until string }

// MemberRequest is what an add was asked with.
type MemberRequest struct{ Note string }

type other struct{ Note string }

func refusedf(format string, args ...any) error { return fmt.Errorf(format, args...) }

func keep(v string) string { return v }

func bad(m Member, r *MemberRequest) []any {
	return []any{
		refusedf("note %q", m.Note),    // want `a seat's note in a message`
		fmt.Sprintf("note %s", r.Note), // want `a seat's note in a message`
		strconv.Quote(m.Note),          // want `a seat's note in a message`
		"note " + m.Note,               // want `a seat's note in a message`
		refusedf("%d", len(other{}.Note)),
		refusedf("%q", strings.ToUpper(m.Note)), // want `a seat's note in a message`
	}
}

func good(m Member, o other) []any {
	return []any{
		m.Note != "",
		keep(m.Note),
		refusedf("until %q", m.Until),
		refusedf("%q", o.Note),
	}
}
