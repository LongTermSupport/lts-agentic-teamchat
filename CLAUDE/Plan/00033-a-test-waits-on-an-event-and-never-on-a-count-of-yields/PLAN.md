# Plan 00033: a test waits on an event and never on a count of yields

**Status**: Not Started
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

Issue 201: a test that waits for a request by calling `runtime.Gosched()` a counted number of
times fails on a slow runner although nothing is wrong. The time that count allows is whatever
the runner makes of it, so the wait is a function of runner speed, and the failure it reports
("no request") names the symptom, not the slowness. The instances found by a search of the test
files are in `internal/member/teamsync` (`announce_test.go`, `receipts_join_test.go`).

The class is a test whose wait is bounded by a count of yields instead of by an event or a
deadline. Its hazard is a flake by construction on a loaded host. The fix is a detector for the
class, proved red on the instances, the sweep of every instance, and one shared helper that every
such wait goes through: a counted signal the fake raises, and a wait that blocks on a channel up
to a real bound.

## Goals

- A detector for the class, blocking in QA, red on the current instances before any is fixed.
- One small package: the fake calls `Add()` on a counter; the test calls `Await(tb, n, bound)`,
  which waits on a channel, never on a yield count, reports with `Errorf` and returns false on
  timeout (so any goroutine may call it), and names what it waited for.
- Every instance the detector finds waits through that helper; the announce put count becomes the
  counted signal.

## Non-Goals

- No change to the code under test.
- No raising of a count, no longer sleep, no retry of a flaky test: those keep the class.

## Tasks

### Phase 1: the detector

- [x] ✅ **Task 1.1**: the rule `project_gosched_loop` (`qa/rules/goschedloop.go`) flags a
  `runtime.Gosched` call inside a for or range statement in a test file. Its test was seen red on
  all five bad fixtures against an empty rule, then green.
- [x] ✅ **Task 1.2**: the instances: three loops in the announce test and one in the receipts-join
  test, all in `internal/member/teamsync`; a search of every test file for `Gosched` finds no other
  call outside the rule's own fixtures. The rule itself is run over the tree by the gate's
  analyzers stage (Task 2.3).

### Phase 2: the helper and the sweep

- [x] ✅ **Task 2.1**: the counted signal is `testwait.Counter` (`internal/testwait`): `Add()`
  raises the count, `Await(tb, n, bound)` waits on a channel, reports a wait that ran out with
  `Errorf` and returns false, `Within(n, d)` waits quietly; safe from any goroutine. The fake
  server (`fakehs`) gained `Options.OnRequest`, called with each recorded request outside its lock.
  Each was red as a compile failure first.
- [x] ✅ **Task 2.2**: the announce waits and the receipts-join wait go through the counter, which
  the fake server raises as each announce post arrives; the clock is advanced and the post given a
  slice of real time, and the meta room read until a real deadline. The tests pass five times
  under the race detector.
- [ ] ⬜ **Task 2.3**: the rule is registered with the others, so the gate's analyzers stage runs it
  over the tree; the full gate from a worktree finds nothing.

### Phase 3: review and land

- [ ] ⬜ **Task 3.1**: independent review, the full gate from a worktree, a signed merge from
  `main`.

## Success Criteria

- [ ] The detector is red on the instances before the fix and green after, and blocks in QA.
- [ ] No test file waits on a count of yields.
- [ ] The announce test passes on a loaded host because it waits on an event.

## Delivery & Milestones

- None yet.
