# Design: seat levels and coordinator failover

Supporting document of [PLAN.md](PLAN.md). Paths are relative to the repository root. A recommended
answer is the plan's default; the owner may overrule any of them.

## 1. Model, and the five open points of issue 18

Step one is one standby beside the primary `coordinator`. Mapping to the issue's levels: L3 controller
is the primary; L2 is a site lead (Phase 3); L1 is a worker, and devops is a duty of a worker, not a
kind of seat. The `site` in a handle is the only unit the tooling can enforce ("one lead per site").

**Who decides (presence).** The health tick on the homeserver's machine decides. It is the roster's
only writer, so two coordinators cannot be written and no vote is needed. Rejected: the standby decides
itself from a lease (two clocks make two coordinators) and a vote (too much machinery). Consequence,
to be documented: the standby helps only when the homeserver is not on the machine that goes away.

**Which signal.** Matrix presence as the homeserver ages it (its idle and offline timers are set in
`internal/host/render.go:193`). A member can set only its own presence (true of the fake homeserver; unproven for the real one,
Task 0.2), so a standby cannot fake the primary's absence; a primary that lies "online" only delays takeover; a wrong "absent" costs one
announced, reversible switch between two approved seats. Rejected for step one: a heartbeat event per
link (events in every room for ever), a lease state event (gives agents a state write), a probe the
coordinator must answer (only if presence proves too weak: Task 2.4).

**The rule, in readings, not seconds.** The tick is a short process with no clock between runs, and a
saved wall time is fooled by a suspended host. Each tick takes one reading per seat: online,
not-online, or unknown (read failed, not found, tick could not take the team lock). A run is
consecutive equal readings; every run resets on an unknown, a gap of more than 3 tick periods, or a
homeserver restart. The primary is absent after 10 not-online readings; a seat is present after 3
online readings; a hand-back needs 10 present readings. Takeover needs the primary absent and the
standby present. A parked or lost seat is absent at once and never a target. Counts live in a file the
tick owns, not in the roster file (strictly decoded, backed up, carried, and every save moves its
sequence number). Takeover follows the two presence timers, one tick period and the 10 readings, and a
hand-back has no floor beyond its 10 readings.

**Hand-back (automatic, announced first).** State table, decided from runs:

| State                                          | Action                                                     |
| ---------------------------------------------- | ---------------------------------------------------------- |
| primary acts, primary absent, standby present  | record the switch, demote the primary, promote the standby |
| standby acts, primary present (3 readings)     | set the returning marker only                              |
| returning, primary's run breaks                | withdraw the marker                                        |
| returning, present for 10 readings, not damped | record the switch, demote the standby, promote the primary |
| standby acts, absent, primary present          | hand back at once                                          |
| both absent                                    | nothing; the roster keeps naming the seat that acts        |
| no seat acting (a switch cut short)            | finish the recorded switch, no new reading                 |

The marker is the announcement: a kit that knows the key tells the stand-in "the primary is back and
leads again after the wait; write your handover note" and, if the run breaks, a withdrawal. No new
notice event (notice events are a closed set an older kit drops). A damper: after 2 hand-backs inside
the damper window, the next needs 60 present readings and the status record carries a problem; the
damped state ends after a window with no switch. Both numbers are constants in one place.

**Where roles are declared.** A new gated field `standbys`, an ordered list, capped at one entry in
step one. `coordinator` keeps its meaning and old declarations stay valid. Rejected: making
`coordinator` a list (changes an approved field's shape), a per-seat roles map now (builds the whole
level vocabulary before one standby works), and extending `duties` (a duty is a host-side fact; this is
a wire role). The gate compares list fields as sets (`declare/gate.go`, `changeSet`), so `standbys`
needs its own order-preserving change, and an approval written before the field approves no standby
(the pattern `duties` already uses in `approvedRequired`). A standby passes every rule a coordinator
passes: a member, human text, not a host member, not the primary, not parked or lost.

**Crash safety.** Today one function (`internal/apply/apply.go`, `roles`) converges the roster's
coordinator to the declared handle, safe only because the declaration cannot change between runs. With
targets derived from readings, the decision (seat to demote, seat to promote) is recorded before any
write in the existing `Pending` record, and any later run finishes it without a new reading. That
function is replaced, not wrapped; every caller other than the tick passes no reading, so it may
finish a recorded switch and keeps the acting seat but never starts one. A switch takes a lock that
respects the restore guard (the tick takes an unguarded one today, `internal/health/host.go:58`).

**Wire.** Roles stay coordinator and worker; the acting coordinator has role coordinator. One optional
top-level roster key names the primary, the standby order and the returning marker. A kit that does not
know it ignores it (`proto/roster.go:88`), so it sees an ordinary team whose coordinator changed. The
key must be added to `Encode` or the next rewrite drops it. A standby whose reported kit predates the
key is not promoted, and the tick puts a problem in the status record.

**Display.** Status line: standby `(s)`; acting stand-in `(c)` plus a "standing in" mark; the primary
while away `(w)` plus a mark. Session frame: "coordinator: S, standing in for P". Questions room topic:
names S and "standing in for P". A live session is never renamed. Level numbers appear nowhere in step
one (OQ4).

**Questions room.** The declared humans and the acting coordinator post (a human's right never drops,
issue 127); a switch is the same power-level write a coordinator change is today, and in the moment
between demotion and promotion only the humans post. A
human post made to a coordinator that had vanished is today in the room and index and delivered to
nobody (`proto/membership.go:216` says so). Step one closes it: on promotion the link delivers every
human post in the index that no coordinator has answered.

## 2. Facts, checked against this repository

| Fact                                                                  | Verdict                                                                                                                                                                                                                                                                                                                                                |
| --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The tick can read another member's presence                           | The view child already reads `last_active_ago` as the control user (`internal/health/view/view.go:241`); it needs the presence state added, not a new child                                                                                                                                                                                            |
| An old kit trusts a roster with an unknown key                        | True for the decoder (`proto/roster.go:88`); `Encode` writes a fixed key set, so the new key must be encoded. No old-decoder fixture exists yet                                                                                                                                                                                                        |
| The roster file survives backup, carry and restore                    | Strictly decoded and versioned (`internal/apply/files.go`, backup, carry, restore); a new field must pass all four                                                                                                                                                                                                                                     |
| The fake homeserver ages presence                                     | False: `internal/matrix/fakehs/session.go` answers the last set value; it needs the two timers                                                                                                                                                                                                                                                         |
| Presence after a homeserver kill, and what else marks a member online | Proven on a real server, Tuwunel v1.9.4 (the pinned version) and v2.1.1, the same on both: only a sync marks online, a member sets only its own presence, a kill leaves nobody online (`matrix/presence_facts_tuwunel_test.go`); a presence read omits `last_active_ago` while the member is active, and the view says "active now" for it (issue 157) |
| The tick can tell the homeserver restarted                            | Not proven; unit state code exists (`internal/units`), a start-time change needs a fake-systemd test                                                                                                                                                                                                                                                   |
| A declaration writer for hot edits                                    | Outside this repository; so are launch, duty hand-off to a seat on another machine, and the board display                                                                                                                                                                                                                                              |
| Declared crons attach to a seat                                       | Not in this repository; the skill can only say the acting seat runs them                                                                                                                                                                                                                                                                               |
| Wind-down state                                                       | Only a verb (`proto/verbs.go`); no stored "resting" fact exists, and none is added: resting is derived from the main room (OQ5)                                                                                                                                                                                                                        |

Nothing for levels, standby, failover or a controller exists in code today. Reusable: the single
coordinator invariant and demote-before-promote (`proto/roster.go:467`, `internal/apply/apply.go:331`),
the `Pending` crash record, the role notice with its `Told` memory (`internal/member/link/membership.go`),
the presence readers, the host-side duty, and the periodic tick with a team lock taken without waiting.

Role assignment from the declaration appears in three places (`internal/apply/apply.go:445`,
`internal/apply/member.go`, `internal/health/view/view.go:223`): the class to detect first.

## 3. Declaration edits while a stand-in acts

| Edit                                                   | Result                                                        |
| ------------------------------------------------------ | ------------------------------------------------------------- |
| the acting stand-in becomes the declared `coordinator` | allowed, no wire change; the way out when the primary is gone |
| the acting stand-in is removed from `standbys` alone   | refused                                                       |
| `coordinator` changed to a third seat                  | allowed; it becomes the primary through the hand-back rows    |
| a non-acting standby is removed or replaced            | allowed                                                       |

The declaration (`declare`, Task 1.1) decides alone the first and third rows, and it consumes the
standbys entry in the first. It cannot tell an acting stand-in from a non-acting one, so the second
row's refusal, and the fourth's allowance, belong to the host tick (Task 1.5): until then a standby
is removed or replaced whenever the declaration is approved so.

## 4. Open questions

Recommended answer first. OQ1 and OQ7 were answered yes by the owner (Task 0.1), and the owner is
told of each switch; OQ3 gates Phase 3 only.

- **OQ1, a switch with no human present.** Yes: approving the standby is the word for every later
  switch between those two seats. Without it the standby cannot act when needed. Changes the coordinator
  skill's rule that a change of coordinator needs a human's verified word. Alternatives: the switch is
  proposed in the questions room and waits; takeover yes, hand-back waits.
- **OQ2, hand-back.** Automatic, announced, after 10 present readings.
- **OQ3, the controller is away and several machines are up.** One stand-in for the whole team; a site
  lead leads its own machine only when the acting coordinator says so. The questions room, answers to
  humans and cross-machine work cannot be split. The issue says one lead per machine, so this is the owner's.
- **OQ4, role names.** Keep `coordinator`, add `standby`; settle level names when levels are built.
- **OQ5, a wound-down team.** No takeover for a resting team; it starts when a coordinator next works.
  A resting team is derived, never stored, so there is no new write path to forge or to forget
  (Task 0.3). A team rests when the newest post in its main room that is not a receipt, a notice or
  the tick's own is a coordinator's `wind-down` or `shut-down` ping. Any later post ends the rest: a
  human's, because a human speaking means someone is there, and an agent's, because work resumed. A
  team never wound down never rests. The tick reads that room as the control user, a read it does
  not make today (the view reads presence and room state, never a room's messages). If the read fails the tick cannot say whether the
  team rests, so it makes no switch and puts a problem in the status record: unknown is never
  "not resting". A resting team gets no switch, and its runs are kept as they were, so the readings
  start again once someone posts; a switch the roster already records is half made and is still
  finished.
- **OQ6, what a stand-in may do.** Everything a coordinator may, on and off the bus, but it does not
  change the primary's plans unless told.
- **OQ7, may the online indicator decide a takeover.** Yes, for this one use, at 10 readings. Reverses
  the display-only wording in `member/cli/statusnotes.go:34`. Alternatives: fewer readings, more
  readings, or no, and build an explicit check the coordinator must answer.
- **OQ8, a primary cut off from the bus while the owner works at it.** The standby takes over and the
  cut-off primary stands down until it reconnects (the fence, section 6).
- **OQ9, parking the primary.** The standby takes over at once and the role returns on un-park. Today a
  parked coordinator leaves the questions room to the humans: `questionsSpec` (`proto/rooms.go`) keeps
  every declared human able to post in every state and lists a coordinator as a poster only while
  `Coordinator()` finds a non-parked one.

## 5. Tests

All with fakes and one fake clock; no real time, no second machine.

1. The decision function: a table test of every state-table row and every failure row (an unknown
   mid-run, a 4-period gap, a restart, a dropped tick, each parked or lost seat, the damper at its cap).
2. Every caller of role convergence with a stand-in acting plans no role step and touches no run.
3. The tick through its real seams: the child that reads presence, the decision, the child that writes
   the switch under the team lock; a busy lock reads unknown; a restore in progress makes no switch.
4. The fake homeserver's presence timers, and a tagged test against the real server.
5. End to end in the keeper and link world: stop the primary's link, advance the clock, the standby is
   told it is coordinator with the cause, the unanswered human post is delivered, the questions room
   names it; the returned primary's coordinator-only messages are refused; then returning, withdrawal,
   wait and hand-back.
6. The fence: a link whose sync has failed past the bound says so; when sync returns it says who leads.
7. Crash points at "switch recorded" and "between demote and promote", each followed by a run with a
   different reading.
8. Compatibility: a frozen copy of today's roster decoder trusts a roster with the new key; a standby on
   an older kit is not promoted.
9. Declaration: `standbys` table tests (not a member, no human text, a host member, the primary, two
   entries, parked), each edit of section 3, and the gate (an order change needs approval; an old
   approval approves no standby).

Not testable: that a session follows an instruction (the fence line, the caretaker rule, the handover note).

## 6. Messages to a session, the fence, and failure modes

The one real split brain: a primary that loses the bus but still runs reads not-online like a shut
machine; after takeover two seats act as coordinator, only one of them on the bus. The fence: a link
whose sync has failed longer than a bound well inside the shortest takeover time tells its session "you
have lost the team's bus; a standby is declared; treat yourself as not the coordinator until the roster
is verified again", and when sync returns, says who leads. It is an instruction, not a lock: it narrows
the window and cannot close it.

A sender whose coordinator-only message is dropped because it was demoted is told "you are no longer
the coordinator" (one line, one test). A ping already sent is not re-addressed; `--to-coordinator`
resolves at send time and follows the acting coordinator afterwards.

| Failure                                         | Result                                                                                      |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------- |
| two coordinators in the roster                  | cannot be written: one writer, demote before promote, validation                            |
| the primary is alive but cut off                | reads absent; the standby takes over; the fence tells the primary to stand down             |
| the primary woke believing it leads             | old roster until its next sync; receivers and the questions room refuse; the sender is told |
| the primary's kit is old                        | sees an ordinary coordinator change and acts as a worker; no fence line                     |
| the standby's kit is old                        | not promoted; a status problem                                                              |
| presence flaps                                  | every online reading ends the absent run; a hand-back needs an unbroken run; the damper     |
| the tick cannot read presence or was dropped    | reading unknown; runs reset; no switch on a failed read                                     |
| the host suspended or the tick stalled          | a gap of more than 3 periods resets runs; saved time is never compared with the clock       |
| the tick dies between demote and promote        | the next run finishes the recorded switch; the team briefly has no coordinator              |
| the recorded target became ineligible           | promote the primary, no wait                                                                |
| both seats absent                               | no switch                                                                                   |
| the homeserver is on the machine that went away | no bus, no takeover; documented                                                             |
