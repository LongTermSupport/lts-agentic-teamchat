# Plan 00016: idle seats go on standby and wake on message

**Status**: Not Started (design only; the owner's direction is to build towards it, not for now)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium
**Issue**: [#119](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/119)

## Overview

When several teams run at once, a seat with no work must not idle-loop and burn tokens. An idle
seat goes on standby: it is compacted on a warm cache and exits. A team message to a standby seat
restarts it, and the seat then receives the message. The restart half already exists in design:
[Plan 00013](../00013-coordinator-asks-for-a-stopped-seat-of-its-team-to-be-restarted/PLAN.md)
gives a coordinator a `restart` verb and the host a start path. The turn counters of
[Plan 00008](../00008-turn-economy/PLAN.md) give the first activity facts.

This plan is the design and the phases the issue's six pieces make. It decides nothing the
issue's open questions leave to a human or to the seats that run the work; those are Phase 0
tasks that end in a recorded decision.

## Goals

- Each seat's activity is easy to see: working, idle since when, last turn, turns per hour.
- An idle seat is compacted and exits, and the roster says it is on standby, not gone.
- A message to a standby seat wakes it, delivers the message, and loses nothing.
- Any active seat in a team needs the coordinator active; a wake starts the coordinator first.
- A seat declared exempt never goes on standby (a seat that polls an external system on a loop).
- One standby and wake path covers every seat kind, or the plan says plainly why not.

## Non-Goals

- Building any of it now: the plan is for sequencing and for the questions to be settled first.
- A model-free poll of GitHub or similar that wakes an exempt seat only when there is work (the
  owner's later addition, issue 119's comment). It is Phase 6, and it needs its own security design.
- Changing what a restart request or its receipt is (Plan 00013).

## Decisions to take (Phase 0)

Each is recorded here with its reason when taken; none is taken by this draft.

- **What counts as idle.** Candidate: no delivery received and no turn for a bound, with no open
  dispatch to it (a `dispatch` the coordinator has not seen answered).
- **Who decides standby.** Candidates: the seat itself, the coordinator, or the host. The host
  sees every seat of every team and can enforce a rule; the coordinator knows open dispatches; a
  seat knows its own turn. The coordinator rule (Phase 4) points at the host judging from facts
  the seat and the coordinator both publish.
- **Wake order.** A wake is delivered after the restart completes, as a normal delivery to a seat
  that has just started; the message waits on the server meanwhile, so nothing is lost. To be
  proved on a real homeserver, not assumed.

## Tasks

### Phase 0: facts and decisions

- [ ] ⬜ **Task 0.1**: Record the three decisions above, with the seats that run the work (the
  coordinator, and the host administrators for the host side) before any code.
- [ ] ⬜ **Task 0.2**: Prove on a real homeserver that a message sent to a seat with no running
  session is held and delivered when the seat starts, in order, once. Today's `deferred` and held
  facts say it should; this is the proof the wake path rests on.

### Phase 1: activity status (issue piece 1)

- [ ] ⬜ **Task 1.1**: A seat's activity as a fact in `teamchat status`: working or idle, idle
  since, last turn, turns per hour. Built on Plan 00008's counters. Test first.
- [ ] ⬜ **Task 1.2**: The same fact reaches the coordinator's view of its team, for a worker seat.

### Phase 2: standby (piece 2)

- [ ] ⬜ **Task 2.1**: A seat that is idle by the Phase 0 rule is compacted on a warm cache and
  exits, through the seat kind's own path (the ccy wind-down, the LXC unit). The roster carries
  `standby`, never `gone`.
- [ ] ⬜ **Task 2.2**: A standby seat is shown as such in `status` and in the delivery's facts, so a
  sender knows a reply needs a wake.

### Phase 3: wake on message (piece 3)

- [ ] ⬜ **Task 3.1**: A message addressed to a standby seat starts it through Plan 00013's start
  path, then is delivered. A start that fails is a named fact to the sender, never a silent hold.
- [ ] ⬜ **Task 3.2**: A burst of messages to one standby seat is one wake.

### Phase 4: the coordinator rule (piece 4)

- [ ] ⬜ **Task 4.1**: A worker is never active while its coordinator is on standby: a wake starts
  the coordinator first, then the worker. When every worker is on standby the coordinator may go
  on standby too.

### Phase 5: exempt seats (piece 5)

- [ ] ⬜ **Task 5.1**: A seat's declaration marks it exempt from standby, like
  `fresh_if_no_conversation` is declared (`declare`), with the roster showing it. A seat that
  polls on a loop is declared exempt first; the later model-free poll (Phase 6) lets it go.

### Phase 6: model-free wake for a polling seat (the owner's later addition)

- [ ] ⬜ **Task 6.1**: A design of teamchat running a scheduled external query itself (for example
  new issues or review requests matching a filter) with no model turn, waking the seat only when
  there is work. Covers: a pull on a schedule first, a push relay after; the wake carries
  identifiers only, never text from the outside as an instruction; an author allow-list applied
  before the wake; a slow fallback poll so a dropped event is caught. A separate plan if it
  grows.

### Phase 7: seat kinds (piece 6)

- [ ] ⬜ **Task 7.1**: The open question whether container-host seats should run inside the LXC
  kind so one path covers both: a written comparison of the two start and compaction paths, then a
  decision with the owner. Until then standby is built for each kind through the seat kind's own
  path (Phases 2 and 3).

## Success Criteria

- [ ] An idle seat goes on standby and a message to it wakes it with nothing lost.
- [ ] No worker is active under a coordinator on standby.
- [ ] An exempt seat never goes on standby.
- [ ] The tokens an idle team spends fall, measured with the turn counters.

## Delivery & Milestones

- Design draft only; no task started.
