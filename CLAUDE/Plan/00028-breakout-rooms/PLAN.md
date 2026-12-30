# Plan 00028: breakout rooms

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: Medium

## Overview

A breakout room is a topic room where a human, the coordinator and chosen seats talk about one
subject, apart from the team's main room (issue 195 is the request and design). It builds on
issue 125 (ad hoc rooms, plan 00020; its first slice, `CheckAdHocInvitees`, is on branch
`ci/rooms-125`; no dated owner message holds it, so it is built on here, own team only) and on issue 123 (closed: a delivery carries the
room it came from).

Rulings taken from the owner's words, relayed by the coordinator:

- Who opens a room: the coordinator and any declared human.
- Permanence, chosen at open: permanent (closes only on request) or temporary (expires after a
  stated time of silence).
- Who invites: the opener and the coordinator.
- A seat of another team: own team first; cross-team is a separate, later unit.

Order: concurrent with the email work (plan 00024), never blocking it; email stays first if they
compete. One gate at a time.

## Goals

- A room kind with a spec the admin creates from a request; the spec lists the coordinator and
  the invitees, refuses an unknown invitee, and never grants a role.
- Verbs to open, invite and close, usable only by who may; a human's request reaches the admin.
- A seat sees which room a delivery came from and answers in that room, with two rooms and one
  seat never crossing replies.
- The coordinator stays in every room as the roster changes, and a closing note reaches the main
  room.
- Status, archive and temporary expiry.

## Non-Goals

- Cross-team seats (see Risks).
- Deciding a human's power level in a breakout room (owner's call).
- Anything on a host; this plan builds and releases, it does not run.

## Tasks

Each unit is test first: the test file is seen to fail before the code that passes it.

### Phase 1: room kind and spec (unit A)

- [ ] ⬜ **Task 1.1**: A breakout room kind whose members come from a stored list; the admin
  creates it on a request. Acceptance: the spec lists the coordinator and the invitees; an unknown
  invitee is refused using the issue 125 check (`CheckAdHocInvitees`); the spec never grants a
  role. Done: the spec (`BreakoutSpec`, tested). Open: the admin creating the room on a request,
  which needs the request path of unit B. A human in the room holds the main room's level, which
  is option (c) of the power-level risk below, provisional until the owner chooses.

### Phase 2: open, invite, close (unit B)

- [ ] ⬜ **Task 2.1**: The open, invite and close verbs and who may use each. Acceptance: the
  coordinator and a declared human open; the opener and the coordinator invite; a human's request
  reaches the admin; a seat that may not is refused, by name.

### Phase 3: seat view (unit C)

- [ ] ⬜ **Task 3.1**: A delivery names its room and a seat answers in the room it was addressed
  in. Acceptance: with two rooms and one seat, each reply lands in the room it answers.
  Composing half done (`Outgoing.Room`, `AnsweringIn`). Open: the delivery's `room:` line and the
  store's record of an item's room change the envelope and the store, so they need a wire
  proposal approved by go-qa-ci before they are built, as Plans 00002 and 00004 had
  ([WIRE-PROPOSAL-3-1.md](WIRE-PROPOSAL-3-1.md), awaiting that review).

### Phase 4: coordinator in the loop (unit D)

- [ ] ⬜ **Task 4.1**: Room membership follows the roster. Acceptance: a succession test (a new
  coordinator takes the old one's place in every open room); a closing note is posted to the main
  room.

### Phase 5: status, archive, expiry (unit E)

- [ ] ⬜ **Task 5.1**: A status view of open rooms, an archive on close, and expiry of a temporary
  room after its stated time of silence. Acceptance: a permanent room never expires; a temporary
  one expires only after silence for its stated time.

## Risks and Not in scope

- Cross-team seats: a later, separate unit; trust and routing across teams are not designed here.
  Open question for the owner's list: how another team's records are reached from the opening
  team's coordinator, and whose credentials a seat of another team uses. `BreakoutSpec` checks
  invitees against the opening team's records alone; `CheckAdHocInvitees` still takes other
  teams' records, and nothing in this plan passes any.
- Power levels of a human in a breakout room, the owner's call. Options: (a) ordinary member,
  (b) moderator in that room only, (c) the same level as in the main room.
- Question room: fold into the breakout kind, or keep its own index (open in issue 125).
- Contention with the email work (plan 00024): email wins, this plan yields.

## Success Criteria

- [ ] Every unit's acceptance holds in tests seen red first, and the Go gate is green.
- [ ] No spec grants a role, and an unknown invitee never opens a room.

## Delivery & Milestones

- Plan created; no unit built.
