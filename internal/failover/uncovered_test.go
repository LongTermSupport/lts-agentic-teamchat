package failover

import "testing"

// Plan 00002 Task 4.5: a team whose acting coordinator is absent and whose other declared seat
// cannot take over is not covered, and the tick says so; a switch the decision makes, or one that
// is under way, is not a team left uncovered.
func TestUncovered(t *testing.T) {
	gone := func(f Facts) Facts { f.Standby.Gone = true; return f }
	oldKit := func(f Facts) Facts { f.Standby.OldKit = true; return f }
	cases := []struct {
		name  string
		facts Facts
		state State
		want  bool
	}{
		{"the primary acts and is present", facts(primary), State{Primary: online(5), Standby: online(5)}, false},
		{"the primary acts and is absent, the standby present: the switch is the decision", facts(primary), State{Primary: absent(10), Standby: online(3)}, false},
		{"the primary acts and is absent, the standby just online", facts(primary), State{Primary: absent(10), Standby: online(1)}, false},
		{"the primary acts and is absent, the standby parked", gone(facts(primary)), State{Primary: absent(10), Standby: online(5)}, true},
		{"the primary acts and is absent, the standby on an old kit", oldKit(facts(primary)), State{Primary: absent(10), Standby: online(5)}, true},
		{"the primary acts and is absent, the standby absent", facts(primary), State{Primary: absent(10), Standby: absent(10)}, true},
		{"the primary acts and is not yet absent, the standby parked", gone(facts(primary)), State{Primary: absent(4), Standby: online(5)}, false},
		{"the stand-in acts and is absent, the primary present: handed back at once", facts(standby), State{Primary: online(3), Standby: absent(10)}, false},
		{"the stand-in acts and is absent, the primary absent", facts(standby), State{Primary: absent(10), Standby: absent(10)}, true},
		{"the stand-in acts and is present", facts(standby), State{Primary: absent(10), Standby: online(5)}, false},
		{"a standby parked and acting is absent at once, the primary absent", gone(facts(standby)), State{Primary: absent(10)}, true},
		{"a recorded switch is being finished", func() Facts {
			f := facts(primary)
			f.Pending = &Switch{Demote: primary, Promote: standby}
			return f
		}(), State{Primary: absent(10), Standby: absent(10)}, false},
		{"no standby declared", func() Facts { f := facts(primary); f.Declared.Standby = ""; return f }(), State{Primary: absent(10)}, false},
	}
	for _, c := range cases {
		if got := Uncovered(c.facts, c.state); got != c.want {
			t.Errorf("%s: Uncovered = %t, want %t", c.name, got, c.want)
		}
	}
}
