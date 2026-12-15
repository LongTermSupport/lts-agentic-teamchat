# Plan 00020: ad hoc rooms

**Status**: Not Started (a design note: it settles the shape and names the decisions that are the owner's; it builds nothing)
**Created**: 2026-12-15
**Owner**: dev
**Priority**: Medium

## Overview

Issue [125](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/125) asks that a team's
coordinator can open a small room for one subject, with named humans and named seats, to settle a
situation together: a headline, open, then closed with a result note and archived, the way a numbered
question is. This plan fits that onto what the code does today and splits it where an owner decision
is needed.

What exists today, each checked against `origin/main`: a team has four rooms, whose purposes are fixed
constants (`proto/rooms.go`: main, reports, questions, meta), and every list of rooms is a field built
from them (`RoomIDs`, `SideRooms`, `proto.SyncFilter`, `internal/member/teamsync/siderooms.go`). A room is
the team's own when the admin created it and, for a side room, the admin sent a `teamchat.room` link
naming the team, the purpose and the main room (`internal/rooms/rooms.go`, `candidate`). There is no
room outside the four purposes, no archive of a room, and no concept of a seat of another team: a
roster is per team, and each team runs its own homeserver. Questions have numbers
(`QuestionIndex.Next`, `proto/questions.go`), are opened and closed by coordinator-only verbs
(`internal/member/engine/questionsverbs.go`, role check `questionsTeam`), and a closed question stays in
the index until the oldest are evicted. The prerequisite the issue names is met: every delivery and
every `verify` carries `re:` and `thread:` (issue 123).

So the feature is a new, dynamic room kind. The work is mostly the part nothing has yet: a registry of
the rooms that exist, so a member can find them without a hardcoded field, and a close that takes a room
out of the live set. Same-team rooms (humans and rostered seats of the opening team) need nothing from
outside this repository. A seat of another team does, and that part waits on the owner.

## Goals

- A coordinator opens a room with a headline, invites named humans and rostered seats of its own team,
  and closes it with a result note; the room is then archived out of the live set.
- A member of the room receives its messages with the room and the thread named, and posts in it.
- `status` lists each ad hoc room with its headline, members and state; a closed one is not listed live.
- Authority is unchanged: roster role decides who may approve, and being in a room grants no role.
- Every member checks the room as it checks the team's own rooms: the admin created it, a link names it,
  the power levels hold the invariants (`proto/verify.go`, I1 to I4).

## Non-Goals

- A seat of another team in a room. It needs a decision below and is Phase 2.
- Letting a human react in these rooms. A reaction needs invariant I3 relaxed, which is the owner's
  call (issue 133); an ad hoc room follows whatever is decided there.
- Changing the four fixed rooms, or the questions fold.
- Retention of closed rooms beyond Plan 00006's per-team retention, which already applies to every room.

## Design

**Room kind.** A fifth purpose, `adhoc`, with an id per room. The admin creates the room and sends the
`teamchat.room` link with the purpose, the main room and the room's number; adoption and the "this is
the team's own" check are the existing rule with the purpose widened. A room is a dynamic set, so a
purpose constant alone is not enough.

**Registry.** The admin keeps one admin-sent state event in main listing the rooms: number, room id,
headline, member list, state (open or closed). Members already sync main, so they read the registry from
it, and the sync filter and the side-room join add the open rooms it lists. The registry is the only
place a member learns a room exists; a room the registry does not list is not trusted, even with a link.

**Verbs.** `room open --headline <text>`, `room invite <room> <member>`, `room close <room> --result <text>`, coordinator only, refused with the role exit code as the question verbs are. `open` prints the
room's name, `adhoc-<n>`, the number from the registry as a question's number comes from its index.

**Membership.** An invitee must be a declared human or a seat on this team's roster, checked against the
team records the engine already holds, not against what the inviter writes. An unknown invitee is
refused by name.

**Power levels.** A spec for the room built from the existing `powerLevels` helper: humans at the main
room's human level, members at their messaging level, no non-message event types (the I3 rule stands), so
the check every member runs passes.

**Close and archive.** `close` posts the result note, marks the registry entry closed, removes every
member from the room, and leaves the history where retention already handles it. A closed room is dropped
from `status` and from the sync filter. Nothing deletes the room's events.

**Delivery.** Deliveries from an ad hoc room carry the room as well as `re:` and `thread:`. Task 1.1
reads what the envelope names today; if it names the team but not the room, the room line is part of
this plan.

## Decisions for the owner

1. **A seat of another team (Phase 2).** Each team runs its own homeserver, so a seat of another team has
   no account on the opening team's server. The ways in: federation between the two homeservers, or an
   account on the opening team's server made for that seat for the room, checked against the other
   team's records. Either one crosses the trust boundary between teams, and how one coordinator reaches
   another team's records is not in this repository. Default until decided: Phase 1 only.
2. **Reactions** (issue 133): decided with that issue.

## Tasks

### Phase 1: same-team rooms

- [ ] ⬜ **Task 1.1**: read what the delivery envelope names for the room today (`proto/link.go`,
  `internal/member/deliver`), and record whether a room line has to be added.
- [ ] ⬜ **Task 1.2**: test first, the registry state event: encode, decode, a malformed or oversized
  one refused, only an admin-sent one trusted.
- [ ] ⬜ **Task 1.3**: test first, the room spec: power levels pass `CheckPowerLevels`, an adopted
  room needs the admin's creation and link, a link naming another team or main is drift.
- [ ] ⬜ **Task 1.4**: test first, the verbs: open, invite, close; an unknown invitee refused; a seat
  that is not the coordinator refused; the room name returned.
- [ ] ⬜ **Task 1.5**: sync and delivery: a member joins the rooms the registry lists and delivers
  their messages with room and thread; a room the registry does not list is not joined.
- [ ] ⬜ **Task 1.6**: close and archive: result note posted, members removed, entry closed, the room
  gone from `status` and from the sync filter; a second close refused.
- [ ] ⬜ **Task 1.7**: authority: a post in an ad hoc room from a sender the roster does not name
  approves nothing; being invited changes no role. Test through the existing authority path.
- [ ] ⬜ **Task 1.8**: the coordinator skill and the kit's verb table name the new verbs.

### Phase 2: a seat of another team

- [ ] ⬜ **Task 2.1**: after the owner's decision 1, a design of the one route chosen, with its
  trust check, written into this plan before any code.

## Success Criteria

- [ ] Every Phase 1 task has a test seen failing before the code that passes it.
- [ ] A member that has never heard of an ad hoc room refuses one that is not in the registry.
- [ ] The local gate and CI pass, with the coverage floor held.

## Delivery & Milestones

- Design note only so far; nothing is built.
