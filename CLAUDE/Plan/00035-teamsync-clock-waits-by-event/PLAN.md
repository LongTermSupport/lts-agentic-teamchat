# Plan 00035: teamsync clock waits by event

**Status**: Not Started
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

One test of the member sync package waits for a timer of the verdict loop to be armed and, on a slow
arm runner, was not seen armed within its 90 second bound: it failed once on the main branch's CI and
passed on the rerun of the same commit. It is the second red of one family: a test whose wait on the
fake clock depends on how fast the runner is (the first is the announce test). The test waits for a
timer due at a given time and then moves the clock; any step of that pair that the runner delays by
more than the loop's own steps reads as a missing timer.

The root is not yet known. What the failed log shows is that the loop had made eleven of its looks and
the twelfth timer was not seen armed; what the code allows is a look released early by a join of any
side room (`sideWake`), which re-arms the timer between the test's wait and its move. This plan
reproduces the failure first, under load, then fixes the class, not the instance.

## Goals

- The failure reproduced by the one test repeated under load, seen red with a planted late arm.
- The class named from the reproduction, with a detector proved red on every instance in the package.
- Every wait of the package's tests on the fake clock goes through one wait that names what it waits
  for and does not depend on the runner's speed.

## Non-Goals

- No change to the code under test unless the reproduction shows the defect is there; then it is its
  own task with its own test first.
- No raising of a bound, no longer sleep, no retry of a test: those keep the class.

## Tasks

### Phase 1: the reproduction

- [ ] ⬜ **Task 1.1**: Repeat the one test under load, in the one package, and say whether it fails and
  at which wait; with a planted late arm of the loop's timer the failure is seen red for the right
  reason. Root problem and what stops it coming back are written after this task, from its result.

### Phase 2: the class and the fix

- [ ] ⬜ **Task 2.1**: The class and its hazard named from Task 1.1; a detector red on the instances
  (the plan 00033 shape), the sweep of every instance, then the fix, each test first.

## Success Criteria

- [ ] The failure is reproduced and explained before any fix.
- [ ] No test of the package waits for a timer by a pair that the runner's speed can pull apart.

## Delivery & Milestones

- Created with the plan; delivery commits are named here when they land.
