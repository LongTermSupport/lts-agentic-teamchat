# Plan 00009: coordinator migration

**Status**: In Progress (Phase 1 was found built; Phase 2, the handover itself, is to build)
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

Today the coordinator is a declared field of the team, and the roster is derived from the roster file's
coordinator field (`internal/apply/apply.go`, `DeriveRoster`), which the declaration's coordinator reaches
through apply's convergence step. A migration is therefore a change of the declaration that the owner
approves, followed by the roster change that follows from it. The two-step switch (Task 2.2) needs the switch
of Plan 00002 Phase 1, which is not built, so Phase 2 waits on it or builds the roster change itself. What is missing is everything around the
change: the hand-over of what the old coordinator knows, the notice to every seat, and the old coordinator's
new duty. [Issue 3](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/3) recorded that a change of
coordinator was never re-told to the seats; that is built in this repository already (Phase 1 below), so a
migration starts from a team whose seats are told of a change.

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

- [x] ✅ **Task 0.1**: where a change of coordinator reaches a session was read: `proto/membership.go`
  (`ClaimCoordinator`, `Membership.Coordinators`, `coordinatorLine`) and `internal/member/link/membership.go`
  (`told.Coordinators`, a worker whose role is unchanged is told a different coordinator).

### Phase 1: tell every seat (issue 3), built before this plan was written

- [x] ✅ **Task 1.1**: a membership notice carries the coordinator when it changes for a worker
  (`TestMembershipCoordinatorChange`, `TestMembershipFirstLineNamesACoordinatorOnlyChange`).
- [x] ✅ **Task 1.2**: a record not verified current is told as not known, never as no coordinator
  (`TestClaimCoordinator`, `TestStaleStartCoordinator`).
- [x] ✅ **Task 1.3**: the link tells a worker of a coordinator change, a removal, and stays quiet when it is
  unchanged (`TestCoordinatorHandover`, `TestCoordinatorRemoved`, `TestSameCoordinatorQuiet`).
- [ ] ⬜ **Task 1.4**: check the open items of issue 3 against this and close it only on the owner's word: whether
  a promoted seat and a seat demoted to worker are both told (`roleLine` tells a role change, a coordinator is
  told to load its skill).

### Phase 2: the handover

- [x] ✅ **Task 2.1**: a briefing verb for the outgoing coordinator that writes the open work into one message to
  the incoming one, test first. Built as `teamchat brief --to N` (`internal/member/brief`): goals on stdin, the
  work ledger (`work list`) and the open questions (`questions`), sent as one `say`; nothing is sent unless every
  part was read, over 4096 bytes is refused whole. Remains: the briefing does not name the work "in flight" beyond
  the ledger and the goals text, and the coordinator skill's use of it is Task 2.4.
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

## Owner decisions

- **Task 1.4, closing issue 3:** decide when issue 3 closes. Options: (a) after Task 1.4 shows that a promoted seat and a seat demoted to worker are both told, and on the owner's word; (b) now, on Phase 1 as built. Recommended: (a).
