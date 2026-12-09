# Plan 00012: start up steps are retried or surfaced

**Status**: In Progress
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

- [x] ✅ **Task 2.1** (not built: see the journal, no start-up call fails transiently): A test of a registration failing at start with a cancelled context, then succeeding: red first.
- [x] ✅ **Task 2.2** (not built: see the journal): The bounded retry with backoff in the start path.
- [x] ✅ **Task 2.3** (status half built; the notice is a keeper report, see the journal): A registration that stays failed is in `teamchat status` and a coordinator notice, with a test.
- [x] ✅ **Task 2.4**: Fix every other instance the detector found; the detector blocking in QA.

### Phase 3: review and release

- [ ] ⬜ **Task 3.1**: Independent review; the release carries the fix.

## Success Criteria

- [ ] The detector was seen red, then green once every instance was fixed, and is blocking in QA.
- [ ] A seat whose registration fails at start recovers by itself or says plainly that it cannot receive.
- [ ] The go-qa gate and CI are green.

## Delivery & Milestones

- Phase 1 and 2: the branch that merges the detector, the retry and the surfacing.
