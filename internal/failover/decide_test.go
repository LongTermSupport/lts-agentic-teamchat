package failover

import "testing"

// Plan 00002 Task 1.2: the switch decision as one pure function of the declaration and roster facts,
// the saved runs and one reading. Every row of DESIGN.md section 1's state table and every failure row
// of section 6 is a case here; no clock, no network, no files.

const (
	primary = "team.1+site.podman"
	standby = "team.2+site.podman"
	third   = "team.3+site.podman"
)

// facts is the roster facts of a team with a primary and a standby declared, acting holding the role.
func facts(acting string) Facts {
	return Facts{
		Declared: Declared{Primary: primary, Standby: standby},
		Acting:   acting,
		Primary:  Seat{Handle: primary},
		Standby:  Seat{Handle: standby},
	}
}

func run(p Presence, n int) Run { return Run{Presence: p, Count: n} }

func online(n int) Run              { return run(Online, n) }
func absent(n int) Run              { return run(NotOnline, n) }
func reading(p, s Presence) Reading { return Reading{Primary: p, Standby: s} }

func TestDecide(t *testing.T) {
	cases := []struct {
		name  string
		facts func() Facts
		state State
		read  Reading
		want  Decision
		after State // the saved state after the call; zero means fresh runs
	}{
		{
			name:  "no standby declared: nothing, and the runs are dropped",
			facts: func() Facts { f := facts(primary); f.Declared.Standby = ""; return f },
			state: State{Primary: absent(9), Standby: online(5), Handbacks: 1},
			read:  reading(NotOnline, Online),
			want:  Decision{},
		},
		{
			name:  "the primary acts and the standby is not present: no switch",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(9), Standby: online(1)},
			read:  reading(NotOnline, Online),
			want:  Decision{},
			after: State{Primary: absent(10), Standby: online(2), Quiet: 1},
		},
		{
			name:  "the primary acts, absent for 10 readings, the standby present for 3: take over",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(9), Standby: online(2)},
			read:  reading(NotOnline, Online),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: primary, Promote: standby}, Reason: ReasonPrimaryAbsent},
		},
		{
			name:  "the primary has been absent for 9 readings only: no takeover",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(8), Standby: online(5)},
			read:  reading(NotOnline, Online),
			want:  Decision{},
			after: State{Primary: absent(9), Standby: online(6), Quiet: 1},
		},
		{
			name:  "the primary is online again: the absent run ends",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(9), Standby: online(5)},
			read:  reading(Online, Online),
			want:  Decision{},
			after: State{Primary: online(1), Standby: online(6), Quiet: 1},
		},
		{
			name:  "a parked primary is absent at once",
			facts: func() Facts { f := facts(primary); f.Primary.Gone = true; return f },
			state: State{Standby: online(2)},
			read:  reading(Unknown, Online),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: primary, Promote: standby}, Reason: ReasonPrimaryAbsent},
		},
		{
			name:  "a parked or lost standby is never a target",
			facts: func() Facts { f := facts(primary); f.Standby.Gone = true; return f },
			state: State{Primary: absent(9), Standby: online(9)},
			read:  reading(NotOnline, Online),
			want:  Decision{},
			after: State{Primary: absent(10), Standby: online(10), Quiet: 1},
		},
		{
			name:  "a standby on a kit that predates the roster key is not promoted",
			facts: func() Facts { f := facts(primary); f.Standby.OldKit = true; return f },
			state: State{Primary: absent(9), Standby: online(9)},
			read:  reading(NotOnline, Online),
			want:  Decision{},
			after: State{Primary: absent(10), Standby: online(10), Quiet: 1},
		},
		{
			name:  "an unknown reading mid-run resets that seat's run",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(9), Standby: online(5)},
			read:  reading(Unknown, Online),
			want:  Decision{},
			after: State{Standby: online(6), Quiet: 1},
		},
		{
			name:  "a break (a gap of more than 3 tick periods, or a homeserver restart) resets both runs",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(9), Standby: online(5)},
			read:  Reading{Primary: NotOnline, Standby: Online, Break: true},
			want:  Decision{},
			after: State{Quiet: 1},
		},
		{
			name:  "both seats absent: nothing, the roster keeps the seat that acts",
			facts: func() Facts { return facts(primary) },
			state: State{Primary: absent(20), Standby: absent(20)},
			read:  reading(NotOnline, NotOnline),
			want:  Decision{},
			after: State{Primary: absent(21), Standby: absent(21), Quiet: 1},
		},
		{
			name:  "the stand-in acts and the primary has been back for 3 readings: set the returning marker only",
			facts: func() Facts { return facts(standby) },
			state: State{Primary: online(2), Standby: online(30)},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindSetReturning},
			after: State{Primary: online(3), Standby: online(31), Quiet: 1},
		},
		{
			name:  "the stand-in acts and the primary has been back for 2 readings: nothing yet",
			facts: func() Facts { return facts(standby) },
			state: State{Primary: online(1), Standby: online(30)},
			read:  reading(Online, Online),
			want:  Decision{},
			after: State{Primary: online(2), Standby: online(31), Quiet: 1},
		},
		{
			name:  "returning, and the primary's run breaks: withdraw the marker",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(7), Standby: online(30)},
			read:  reading(NotOnline, Online),
			want:  Decision{Kind: KindWithdrawReturning},
			after: State{Primary: absent(1), Standby: online(31), Quiet: 1},
		},
		{
			name:  "returning, present for 9 readings: wait",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(8), Standby: online(30)},
			read:  reading(Online, Online),
			want:  Decision{},
			after: State{Primary: online(9), Standby: online(31), Quiet: 1},
		},
		{
			name:  "returning, present for 10 readings, not damped: hand back",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(9), Standby: online(30)},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: standby, Promote: primary}, Reason: ReasonPrimaryBack},
			after: State{Handbacks: 1},
		},
		{
			name:  "damped after 2 hand-backs: 59 present readings are not enough, and the status says why",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(57), Standby: online(70), Handbacks: 2, Quiet: 10},
			read:  reading(Online, Online),
			want:  Decision{Damped: true},
			after: State{Primary: online(58), Standby: online(71), Handbacks: 2, Quiet: 11},
		},
		{
			name:  "damped, present for 60 readings: hand back",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(59), Standby: online(70), Handbacks: 2, Quiet: 10},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: standby, Promote: primary}, Reason: ReasonPrimaryBack, Damped: true},
			after: State{Handbacks: 3},
		},
		{
			name:  "the damped state ends after a window with no switch",
			facts: func() Facts { f := facts(standby); f.Returning = true; return f },
			state: State{Primary: online(9), Standby: online(70), Handbacks: 2, Quiet: DamperWindow - 1},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: standby, Promote: primary}, Reason: ReasonPrimaryBack},
			after: State{Handbacks: 1},
		},
		{
			name:  "the stand-in is absent and the primary present: hand back at once",
			facts: func() Facts { return facts(standby) },
			state: State{Primary: online(2), Standby: absent(10)},
			read:  reading(Online, NotOnline),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: standby, Promote: primary}, Reason: ReasonStandInGone},
			after: State{Handbacks: 1},
		},
		{
			name:  "the stand-in is parked and the primary present: hand back at once",
			facts: func() Facts { f := facts(standby); f.Standby.Gone = true; return f },
			state: State{Primary: online(2)},
			read:  reading(Online, Unknown),
			want:  Decision{Kind: KindSwitch, Switch: Switch{Demote: standby, Promote: primary}, Reason: ReasonStandInGone},
			after: State{Handbacks: 1},
		},
		{
			name:  "the stand-in is absent and the primary too: nothing",
			facts: func() Facts { return facts(standby) },
			state: State{Primary: absent(12), Standby: absent(12)},
			read:  reading(NotOnline, NotOnline),
			want:  Decision{},
			after: State{Primary: absent(13), Standby: absent(13), Quiet: 1},
		},
		{
			name:  "a third seat acts (the declaration changed): no switch",
			facts: func() Facts { return facts(third) },
			state: State{Primary: absent(20), Standby: online(20)},
			read:  reading(NotOnline, Online),
			want:  Decision{},
			after: State{Primary: absent(21), Standby: online(21), Quiet: 1},
		},
		{
			name:  "no seat acts and a switch is recorded: finish it, no new reading",
			facts: func() Facts { f := facts(""); f.Pending = &Switch{Demote: primary, Promote: standby}; return f },
			state: State{Primary: absent(3), Standby: online(4), Quiet: 6},
			read:  reading(Online, NotOnline),
			want:  Decision{Kind: KindFinish, Switch: Switch{Demote: primary, Promote: standby}},
			after: State{Primary: absent(3), Standby: online(4), Quiet: 6},
		},
		{
			name: "the recorded target became ineligible: promote the primary, no wait",
			facts: func() Facts {
				f := facts("")
				f.Pending = &Switch{Demote: primary, Promote: standby}
				f.Standby.Gone = true
				return f
			},
			state: State{},
			read:  reading(NotOnline, Unknown),
			want:  Decision{Kind: KindFinish, Switch: Switch{Promote: primary}, Reason: ReasonTargetIneligible},
		},
		{
			name: "a recorded hand-back to the primary is finished as recorded",
			facts: func() Facts {
				f := facts("")
				f.Pending = &Switch{Demote: standby, Promote: primary}
				return f
			},
			state: State{},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindFinish, Switch: Switch{Demote: standby, Promote: primary}},
		},
		{
			name:  "the primary acts while a stale returning marker is set: withdraw it",
			facts: func() Facts { f := facts(primary); f.Returning = true; return f },
			state: State{Primary: online(2), Standby: online(2)},
			read:  reading(Online, Online),
			want:  Decision{Kind: KindWithdrawReturning},
			after: State{Primary: online(3), Standby: online(3), Quiet: 1},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, after := Decide(c.facts(), c.state, c.read)
			if got != c.want {
				t.Errorf("decision = %+v, want %+v", got, c.want)
			}
			if after != c.after {
				t.Errorf("state after = %+v, want %+v", after, c.after)
			}
		})
	}
}

// A switch never names a seat twice, and a decision is a pure function of its three inputs: the same
// call twice gives the same answer and leaves the inputs as they were.
func TestDecideIsPure(t *testing.T) {
	f := facts(primary)
	s := State{Primary: absent(9), Standby: online(2)}
	r := reading(NotOnline, Online)
	d1, a1 := Decide(f, s, r)
	d2, a2 := Decide(f, s, r)
	if d1 != d2 || a1 != a2 {
		t.Fatalf("two calls differ: %+v %+v and %+v %+v", d1, a1, d2, a2)
	}
	if d1.Kind == KindSwitch && d1.Switch.Demote == d1.Switch.Promote {
		t.Fatalf("a switch names %s twice", d1.Switch.Demote)
	}
	if s != (State{Primary: absent(9), Standby: online(2)}) {
		t.Fatalf("the saved state was changed: %+v", s)
	}
}

// A run never overflows: a seat online for ever keeps a count that stops growing.
func TestARunCountIsCapped(t *testing.T) {
	s := State{Primary: online(RunCap), Standby: online(RunCap)}
	_, after := Decide(facts(primary), s, reading(Online, Online))
	if after.Primary.Count != RunCap || after.Standby.Count != RunCap {
		t.Fatalf("counts %d and %d, want %d", after.Primary.Count, after.Standby.Count, RunCap)
	}
}
