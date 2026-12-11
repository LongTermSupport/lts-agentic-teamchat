# Plan 00012: start up steps are retried or surfaced

**Status**: Complete (merge 58405f9 with fix bca3681; released in v0.1.21; the coordinator notice is not built, it is a keeper report; Task 2.7, added after v0.1.21, keeps the holds of a bad signal or notice across a restart)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High

## Overview

Issue 112: on a host starting a dozen seats at about the same moment, with the homeserver under
heavy load, three seats logged that telling the engine the session failed with `context canceled`.
The link never registered the session, deliveries to those seats were held as absent at the addressee,
and each seat still showed online. Nothing retried the step and nothing told the seat, its coordinator
or a human.

The class is a start-up step whose failure is logged but neither retried nor surfaced, leaving the member
in a state that looks healthy. This plan names the class, writes its detector first, finds every instance
in the member's start path, and gives each one a bounded retry and, when the retry is spent, a surfaced
failure: the seat's own `teamchat status` says it cannot receive, and its coordinator is told by notice.

First reading of the tree: neither logged string of the issue exists in this repository or its history, so the
seats ran an earlier build. In this tree a hook whose engine view misses its deadline owes the session's facts
(`internal/member/link/owed.go`, issue 73) and `applyOwed` gives them on the link's run context, but it returns
on the first failure and says nothing to the seat. Task 1.1 settles from the code which start-up calls
still log and continue.

## Goals

- A detector, blocking in QA, for a start-up call whose error is logged and passed over.
- A session registration failing at start is retried with a bounded backoff.
- A registration that cannot succeed is shown: in `teamchat status` of the seat and as a notice to its coordinator.
- A seat never shows online while it cannot receive.

## Non-Goals

- A change to the hook deadlines or to the homeserver's load handling.
- Sends to an idle session (issue 97).

## Tasks

### Phase 1: the class and its detector

- [x] ✅ **Task 1.1**: Read the member's start path (link start, engine start, hooks, `applyOwed`, the
  presence announcement) and list each call whose error is logged and passed over; say which of them can
  leave the seat online and unable to receive. Journal it.
- [x] ✅ **Task 1.2**: Name the class and write its detector (an analyzer, or an ast-grep rule) over the start path;
  prove it red on the present instances.

### Phase 2: retry and surface

- [x] ✅ **Task 2.1**: A test of a registration failing at start with a cancelled context, then succeeding, and of one that keeps failing (`startsteps_test.go` in the link): red first.

- [x] ✅ **Task 2.2**: The failure is owed (`applyOwed` re-gives it on the run context: that is the retry; no bounded loop is added, since only an ended engine or link can fail it, see the journal) and visible: the seat is down in status while the registration is owed, and a registration that cannot be given fails the link.

- [x] ✅ **Task 2.3** (half built): A registration that stays owed is in `teamchat status` (a problem saying the seat cannot receive) and status.json. The coordinator notice is not built: it is a keeper report, a change to the keeper's report which this plan does not make.

- [x] ✅ **Task 2.4**: Every other instance of the widened detector (24 sites) is fixed: ends the link, is returned, or is shown; the detector blocking in QA.

- [x] ✅ **Task 2.5**: The independent review's findings: a content-dependent, persisted input (a signal, a membership notice) or a record that cannot be written is shown as a seat hold (status, status.json, stderr) and never ends the link; the detector's scope is guarded by a test against the start-path files and its clearing rules are tightened; the debt wiring in `build` is tested.

- [x] ✅ **Task 2.6**: The third review's findings: an `ErrStopped` refresh at shutdown is not a failure; a stale signal no longer releases a hold; a signal is taken once; an identical hold is logged once; the scope guard enumerates every non-test file of the start-path packages; the SlotError and Render-error paths are tested through a `noticeHook` seam (no signal the file's rules accept can reach them). Holds stayed in memory by design (journal); Task 2.7 reverses that.

- [x] ✅ **Task 2.7** (added after v0.1.21, the coordinator's decision, which the owner can reverse): a hold for a signal or a membership notice is kept in `holds.json` in the run directory (`paths.Run.Holds`), keyed by the signal's id or a digest of the teams a notice names (never its text), bounded at 16 with the closed `ErrHoldsFull` and an `overflow` marker for a hold dropped for want of room, written through the member state codec. A restart of the link shows each hold again (one per kind and identity, bounded display, told on stderr) without meeting the input again. A hold is let go file first, then memory: a signal hold when that signal is told, a notice hold when any later notice is told, and a hold whose write failed is carried by the next write. Otherwise, when a signal's own end time has passed (a signal that cannot be timed: after a week), or when `holds.json` is deliberately removed and the member restarted. A record that cannot be read, or that has overflowed, stays a hold and is never written over; the fourth review's findings (reviewer 4) are fixed in this task.

### Phase 3: review and release

- [x] ✅ **Task 3.1**: Three independent reviews (Tasks 2.5 and 2.6 answer their findings); the release v0.1.21 carries the fix.

## Success Criteria

- [x] The detector was seen red, then green once every instance was fixed, and is blocking in QA.
- [x] A seat whose registration fails at start recovers by itself or says plainly that it cannot receive.
- [x] The go-qa gate and CI are green.

## Delivery & Milestones

- Phase 1 and 2: the branch that merges the detector, the retry and the surfacing.
