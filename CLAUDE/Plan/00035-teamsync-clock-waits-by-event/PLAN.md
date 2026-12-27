# Plan 00035: teamsync clock waits by event

**Status**: Not Started
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

One test of the member sync package waits for a timer of the verdict loop to be armed and a timer was
not seen armed within its 90 second bound: it failed once on the main branch's CI (on an arm runner)
and passed on the rerun of the same commit. Repeated 200 times alone on an unloaded machine it failed
9 times (4.5%), 5 at the wait inside the loop's early looks and 4 at the wait after them: it is a race
of the test and the loop on any runner, not a slow runner. The test waits for a timer due at a given
time and then moves the clock; a step of that pair or of the loop that goes the other way round reads
as a missing timer. An earlier red of the announce test is claimed as a member of the family and has
no run named yet: Task 1.1 names the run (id and head) or the claim is dropped.

The root is not yet known, and two hypotheses stand. What the failed log shows is that the loop had
made eleven of its looks and the twelfth timer was not seen armed, and that the same log says the
kit announce was kept and posted again after a backoff because the meta room was not yet joined.
(1) A look released early by a join of any side room (`sideWake`) re-arms the loop's timer between the
test's wait and its move. (2) The join of the meta room is late or lost in the loop's own handling, so the loop's timer was late,
or never armed, because the loop was held up by the join, not by the clock: a possible defect of the
product, not only of the test. Task 1.1 separates them: whether the timer was late or never armed, and
what a join does to the loop's timer. The failure is reproduced first, then the class and the fix.

## Goals

- The failure reproduced by the one test repeated under load, seen red with a planted late arm.
- The class named from the reproduction, with a detector proved red on every instance in the package.
- Every wait of any test of the repository on a fake clock goes through one wait that names what it
  waits for and does not depend on the runner's speed. The rule: a wait is on an event (a timer armed
  for a stated time, or a join's release), never on elapsed time. The detector runs over the whole
  repository's tests, so the sweep and the fix are repository-wide, not one package's.
- The announce test, the first red of the family if a run is named for it, is reopened as an instance
  of the class and fixed with it, or the claim is dropped.
- A reproduction that stands even when luck does not give a failure.

## Non-Goals

- No change to the code under test is excluded: hypotheses (1) and (2) are product questions first,
  and a defect found in the loop is its own task with its own test first (Task 2.1 says which once
  the diagnosis is back).
- No raising of a bound, no longer sleep, no retry of a test: those keep the class.

## Tasks

### Phase 1: the reproduction

- [ ] ⬜ **Task 1.1**: Result so far: 200 repeats of the one test, alone, one process, 5-minute load 3
  to 6: 9 failures, each at the 90 second bound, 5 at the wait inside the loop's early looks and 4 at
  the wait after them. Next, two test-side aids on this branch, the bound read from the environment
  for repeat runs only (a repro aid, not the fix: the fix is an event wait, and no shortened or
  raised bound is it) and the failure printing the fake's armed timers, whether one is due, where the
  fake stands, the meta room's state and whether any loop holds a join channel (this part stays in the
  fix, as the rule says a test fails with the event's name and the state it saw). Then repeat with the
  short bound, one job at a time, and write here which of the two hypotheses the printed state
  separates. Original text: repeat the one test under load, in the one package, and say whether it
  fails and at which wait; with a planted late arm of the loop's timer the failure is seen red for the right
  reason. The repeats are one job at a time, on the coordinator's word and, overnight, on the
  operator's (heavy host work). If the test does not fail in 200 repeats under load, the planted late
  arm seen red stands as the reproduction, and the class is named from the plant: a wait on a
  fake-clock timer whose wait-and-move pair a delay can pull apart; not from luck. The earlier run of
  the announce test's red is named here too. If only the plant is red, it shows the wait-and-move
  pair can be pulled apart, not that hypothesis (2) is false: the class and the fix (wait on the
  event) stand either way, and hypothesis (2), if it cannot be excluded, is written down as open, a
  possible defect of the loop's own join and not of the test, and not dropped by the non-goal on the
  code under test. Root problem and what stops it coming back are written
  after this task, from its result.

### Phase 2: the class and the fix

- [ ] ⬜ **Task 2.1**: The class and its hazard named from Task 1.1; a detector red on the instances
  (the plan 00033 shape) over the whole repository's tests, the sweep of every instance (the end-to-end
  and mail tests of the same job that ran for a minute are looked at first), then the fix, each test
  first. The rule is written to say what a test does when the event never comes: it fails at once
  with the event's name and the state it saw, not after a wall bound; and the detector reads for a
  wall bound on a fake-clock wait, since a detector for elapsed time with no such definition is a
  list of names.

## Success Criteria

- [ ] The failure is reproduced and explained before any fix.
- [ ] No test of the repository waits for a timer by a pair that the runner's speed can pull apart.

## Delivery & Milestones

- Created with the plan; delivery commits are named here when they land.
