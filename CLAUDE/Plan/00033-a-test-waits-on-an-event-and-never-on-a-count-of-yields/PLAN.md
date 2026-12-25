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

- [ ] ⬜ **Task 1.1**: name the class and its hazard in the detector's own comment, and write the
  analyzer: a loop in a test file bounded by a count that calls `runtime.Gosched`. Its test is
  written first and seen red on a fixture holding the pattern, green on a fixture waiting on a
  channel.
- [ ] ⬜ **Task 1.2**: run it over the repository and list every instance, including any in
  another form of the loop; record the list in this plan.

### Phase 2: the helper and the sweep

- [ ] ⬜ **Task 2.1**: the counted-signal package, test first: `Add()` raises the count, `Await`
  returns true once the count reaches n and false, reported with `Errorf`, when the bound passes;
  it is safe to call from any goroutine.
- [ ] ⬜ **Task 2.2**: replace each instance of Task 1.2 with the helper; the announce put count
  becomes the counted signal. Each replaced test is run many times under the race detector.
- [ ] ⬜ **Task 2.3**: the detector is blocking in QA and finds nothing.

### Phase 3: review and land

- [ ] ⬜ **Task 3.1**: independent review, the full gate from a worktree, a signed merge from
  `main`.

## Success Criteria

- [ ] The detector is red on the instances before the fix and green after, and blocks in QA.
- [ ] No test file waits on a count of yields.
- [ ] The announce test passes on a loaded host because it waits on an event.

## Delivery & Milestones

- None yet.
