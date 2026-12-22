# Plan 00025: a refused second Claude Code is loud

**Status**: Not Started
**Created**: 2026-12-22
**Owner**: dev
**Priority**: High

## Overview

Issue 183: teamchat serves one Claude Code per run. `Session.AcceptFacts`
(`internal/member/link/facts.go`) fixes the run's Claude Code process at the first accepted facts
and refuses the facts of any other process with `msgOneClaude`. Today that refusal is quiet: the
second Claude's hook gets `{}` (`answerHook`, `internal/member/link/hooks.go`), one line in the
link's log carries the error, and nothing else changes. `teamchat status` shows the seat live,
`status.json` and the status line show nothing, and the deliveries go on arriving in the first
conversation. A person using the second terminal sees a seat that says nothing is wrong and
receives nothing.

This plan makes the state visible where a person or another seat looks: the run's own record, its
logs, `teamchat status`, the status line, and the delivery the first conversation receives. It
changes no routing and refuses nothing new: option 1 of issue 183, the smaller change. The
launcher's refusal to start a second Claude Code, and a verb that ends a run whole so a restart is
one step, are separate (the first is the launcher's).

## Goals

- A refusal of a second Claude Code is recorded in the run (the refused process's pid and start
  time, when, how many facts were refused) and survives a link restart.
- The link's log says it once per distinct refused process, plainly, with both pids.
- `teamchat status` and its JSON show the run as "second Claude refused" with the pid and the count;
  the status line draws it.
- A delivery to the seat in that state carries one line saying that a second Claude Code was refused
  and that only this conversation receives deliveries.
- Released as the next tag, since it is seat-visible.

## Non-Goals

- Rebinding delivery to the second Claude, or ending either process. Only a new run rebinds.
- Changing what the second Claude's hook returns (`{}`): its output is the hook's contract.
- The launcher's refusal to start a second Claude Code, and the verb that ends a run whole.
- What a sender's receipt says: "delivered" there is the bus's word, before the seat.

## Tasks

### Phase 1: the record and the logs

- [ ] ⬜ **Task 1.1**: read before writing: where `teamchat status` renders its text, where the
  delivery text for the first conversation is assembled, whether the keeper has a log line to
  write and a channel from the link; record each place here before Task 1.3 onward.
- [ ] ⬜ **Task 1.2**: `member/state`: `session.json` gains `refused_claude` (pid, start ticks,
  at_ms, count; omitted when none, so a file written before it reads as it was); strict decode and
  its rules, tests first, including the largest session still within `MaxSession`.
- [ ] ⬜ **Task 1.3**: `internal/member/link`: `acceptWith` records the refused process in the same
  write path (`writeLocked`) before it returns `msgOneClaude`; the doc comment on `AcceptFacts`
  ("a refusal changes nothing") says what it now changes. The first refusal of each distinct
  process logs one line naming both pids; the count rises on every refusal without a new line.
  Tests: refusal records and counts, a second distinct process logs again, the same one does not, a
  restarted link reads the record back, an accepted facts leaves the record alone.

### Phase 2: what a person sees

- [ ] ⬜ **Task 2.1**: `status.json` gains `second_claude` (pid, count, at_ms; omitted when none);
  the engine carries it from the session facts into `buildStatus`; `teamchat status` text and
  `--json` show it; tests first.
- [ ] ⬜ **Task 2.2**: the status line draws a refused second Claude in the run's segment, beside
  the existing `(down)`, `(stalled)` flags of `internal/member/statusline/segment.go`.
- [ ] ⬜ **Task 2.3**: the delivery to the first conversation carries one line while the record is
  set, naming the refused pid; a test pins the line and that nothing is added when there is no
  record.

### Phase 3: review, land, release

- [ ] ⬜ **Task 3.1**: independent review by go-qa-ci.8 of the plan, then of the diff; full gate;
  CI and Public safety on the merge's own sha; land by a signed merge from `main`.
- [ ] ⬜ **Task 3.2**: tag the next release at the landed `main` by the repository's own release
  rules (signed annotated tag, the Release workflow), and report the tag and sha256 values.

## Decisions (the coordinator's engineering calls)

- **No keeper log line.** The keeper has Claude Code's pid but the link makes the refusal, so a
  keeper line needs a new link-to-keeper message. The link's log, the status and the status line are
  the deliverable; the keeper's log carries nothing for this unless Task 1.1 finds a channel that
  already exists, so nobody should expect it.
- **The record clears only when the run ends**, because a new run is the only way to rebind. The
  count is shown so a repeated refusal is visible.
- **The sender's receipt is out of reach.** "Delivered" there is the bus's word, said before the
  seat, so the delivery line to the first conversation is the place this plan can speak.

## Success Criteria

- [ ] A test refuses a second Claude's facts and finds the record, the single log line, the status
  row and the delivery line; a test of a seat with no refusal finds none of them.
- [ ] Each new check is shown to fail on its own subject before the code that satisfies it.
- [ ] The full gate is green, CI and Public safety are green on the merge, and the tag's release
  is published.

## Delivery & Milestones

- Plan opened with the first read of the code; no delivery yet.
