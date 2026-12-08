# Plan 00009: coordinator migration

**Status**: Not Started (design only; the extraction is done, so this can start once the owner has read the open questions)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: Medium

## Overview

[Issue 102](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/102) asks for a planned handover of
the coordinator role from one seat to another, at a human's or the coordinator's choosing: a seat's model or
machine changes, a session is replaced, the work moves. It is not the automatic failover of
[issue 18](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/18) (Plan 00002), which switches
the role when a standby finds the primary absent, but the two share the roster change and the hand-back, so
this plan is built on Plan 00002's switch and does not invent a second one.

Today the coordinator is a declared field of the team, and the roster is derived from the declaration
(`internal/apply/apply.go`, `DeriveRoster`). A migration is therefore a change of the declaration that the
owner approves, followed by the roster change that follows from it. What is missing is everything around the
change: the hand-over of what the old coordinator knows, the notice to every seat, and the old coordinator's
new duty. [Issue 3](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/3) records that a change of
coordinator is never re-told to the seats; a migration needs that fixed first.

## Goals

- A migration names the old and the new coordinator and changes the roster to the new one, with the roster
  never naming two coordinators or none during it.
- Every seat and every human sees the change as a notice in the main room and in the questions room's topic.
- The new coordinator is given what it needs to carry on: the open questions, the goals and the work in flight,
  from a briefing the old coordinator writes before the switch.
- The old coordinator becomes a worker and is told so.
- A migration that fails part way leaves the old coordinator in place and says so.

## Non-Goals

- Automatic failover (Plan 00002).
- Changing who may approve a declaration: the owner's approval of the new coordinator stays the gate.
- Moving the homeserver or any seat's machine.

## Open questions (each has a recommended default; the owner may overrule)

- **OQ1** Who starts a migration: the coordinator or a human. Recommended: either, but it takes effect only on
  the owner's approval of the declaration change, like every other change of the coordinator.
- **OQ2** Whether the old coordinator keeps its questions-room privileges until the new one acknowledges.
  Recommended: yes, the switch is two steps (new seat acknowledges, then the roster changes).

## Tasks

### Phase 0: facts

- [ ] ⬜ **Task 0.1**: read where a change of coordinator reaches a session (`proto/membership.go`,
  `internal/member/link/membership.go`) and record in the journal exactly what a seat is told today, as the
  baseline for issue 3.

### Phase 1: tell every seat (issue 3)

- [ ] ⬜ **Task 1.1**: test first, `proto`: a membership notice carries the team's coordinator when it changes,
  whatever the receiving seat's own role.
- [ ] ⬜ **Task 1.2**: test first, `hooktext`: a session start from a record not known to be current says the
  coordinator is not known yet, never that there is none.
- [ ] ⬜ **Task 1.3**: the link tells a seat of a coordinator change, and the status line shows it.

### Phase 2: the handover

- [ ] ⬜ **Task 2.1**: a briefing verb for the outgoing coordinator that writes the open work into one message to
  the incoming one, test first.
- [ ] ⬜ **Task 2.2**: the two-step switch of OQ2 on top of Plan 00002's roster change, with a crash at each step
  leaving one coordinator.
- [ ] ⬜ **Task 2.3**: the old coordinator's notice and duty after the switch.
- [ ] ⬜ **Task 2.4**: the coordinator skill, both copies: how to hand over and how to take over (the skill size
  cap is the owner's to raise).
- [ ] ⬜ **Task 2.5**: end-to-end test over the fake homeserver.

## Success Criteria

- [ ] A planned handover leaves exactly one coordinator at every moment and every seat knows who it is.
- [ ] A handover that fails leaves the old coordinator in place.

## Delivery & Milestones

- Not started. Phase 1 stands alone and fixes issue 3, so it can ship first.
