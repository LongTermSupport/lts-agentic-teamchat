# Plan 00025: a refused second Claude Code is loud

**Status**: In Progress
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
log, `teamchat status`, the status line, and the delivery the first conversation receives. It
changes no routing and refuses nothing new: option 1 of issue 183, the smaller change. The
launcher's refusal to start a second Claude Code, and a verb that ends a run whole so a restart is
one step, are separate (the first is the launcher's).

## Goals

- A refusal of a second Claude Code is recorded in the run (the refused process's pid and start
  time, when, how many facts were refused) and survives a link restart.
- The link's log says it once per distinct refused process, plainly, with both pids.
- `teamchat status` and its JSON show the run as "second Claude refused" with the pid and the
  count, and whether the first Claude Code is still alive; the status line draws it. These two and
  the log are the places a person learns it.
- A delivery to the first conversation carries one line while the record is set. It is a
  secondary place: the conversation nobody reads may be the first one.
- Released as the next tag, since it is seat-visible.

## Non-Goals

- Rebinding delivery to the second Claude, or ending either process. Only a new run rebinds.
- Changing what the second Claude's hook returns (`{}`): its output is the hook's contract.
- The launcher's refusal to start a second Claude Code, and the verb that ends a run whole.
- What a sender's receipt says: "delivered" there is the bus's word, said before the seat, and
  out of reach of this plan.

## Tasks

### Phase 1: the record and the logs

- [x] ✅ **Task 1.1**: read before writing. What the code says:
  - **Status text.** `teamchat status` prints `records.Team` rows built by `teamRecords`
    (`internal/member/engine/status.go`); `records.Team.Problems` is "what is wrong with this seat's
    team and what to run" and `teamProblems` builds it, so the refusal is one more problem on each
    team row, with its fix. `status.json` (read by the status line) is built by `buildStatus` and
    gets the new `second_claude`.
  - **How the engine learns it.** A refused hook returns before `tellSession`, and
    `SessionFacts` carries `Idle`, which `takeSession` always takes, so the refusal must not ride
    on `SessionFacts`. It gets its own engine call, `SetSecondClaude`, run on the state goroutine
    like `SetSession`; the link repeats it from `session.json` when it starts, so a restarted link
    shows a record already made. The first Claude's liveness is a function the link gives the
    engine's configuration (pid and start ticks from `session.json`, checked with the link's own
    process reader), nil read as alive.
  - **The delivery's line (not built in the change that carries Tasks 1.1 to 2.1; a later task).**
    The facts lines after a delivery's entries (`answered:`, `held back:`, and the others) are rendered in `proto/delivery.go`; the refusal is one more such line,
    `second claude:`, taken from the engine's trailing facts.
  - **Keeper.** The messages the link handles from the keeper are add, remove, owed, pid, claude
    and token; I found no link-to-keeper kind to carry a refusal, so no keeper line (the decision
    below stands).
  - **One binary.** `link` is a verb of the one member binary (`internal/member/wiring`), and the
    engine runs inside the link, so those two cannot differ; the keeper is the same binary's verb
    by the kit's one-binary tree, which Task 1.2 confirms by reading the keeper's start before it
    claims no migration.
- [x] ✅ **Task 1.2**: `member/state`: `session.json` gains `refused_claude` (pid, start ticks,
  at_ms, count; omitted when none, so a file written before it reads as it was); strict decode and
  its rules, tests first, including the largest session still within `MaxSession` and the count's
  cap. The effect on an older reader is named in the task's commit: the strict reader of a binary
  from before this key refuses a file that has it as an unknown key, which holds no harm only while
  one run's processes share a binary (Task 1.1).
- [x] ✅ **Task 1.3**: `internal/member/link`: `acceptWith` records the refused process before it
  returns `msgOneClaude`; the doc comment on `AcceptFacts` ("a refusal changes nothing") says what
  it now changes. A refused hook fires on every tool call of the second Claude, so the file is not
  written per refusal: it is written on the first refusal of each distinct process and then when
  the count reaches 10, 100 and each further power of ten, the count between those writes kept in
  memory and given to the status. The first refusal of each distinct process logs one line naming
  both pids. Tests: the record and the log line on the first refusal, no write on the second,
  a write at 10, a second distinct process logs again, a restarted link reads the record back, an
  accepted facts leaves the record alone.

### Phase 2: what a person sees

- [x] ✅ **Task 2.1**: `status.json` gains `second_claude` (pid, count, at_ms, and whether the first
  Claude Code is still alive, from its pid and start ticks in `session.json`; omitted when none);
  the engine carries it into `buildStatus`; `teamchat status` text and `--json` show it, and say
  "first Claude gone: start a new run" when it is not alive, so the record never claims a dead
  conversation receives deliveries; tests first.
- [x] ✅ **Task 2.2**: the status line draws a refused second Claude in the run's segment, beside
  the existing `(down)`, `(stalled)` flags of `internal/member/statusline/segment.go`, and draws it
  the same whichever process runs the line.
- [ ] ⬜ **Task 2.3** (deferred, not built; the coordinator decides): the delivery to the first
  conversation carries one line while the record is set, naming the refused pid, and "first Claude
  gone: start a new run" when the first is gone; a test pins both lines and that nothing is added
  when there is no record. Reading the code shows it is not a small change: a new facts line is a
  new kind in the delivery grammar (`proto/delivery.go`, A 13.1) and in the SessionStart frame text
  that lists the kinds, a public contract other readers of the envelope rely on, and the kit skills
  that describe the lines sit under a size budget that is the owner's. The refusal already reaches
  the person through `teamchat status`, `status.json` and the status line, and a gone first Claude
  Code receives no delivery to carry the line. The release does not wait for it.

### Phase 3: review, land, release

- [ ] ⬜ **Task 3.1**: independent review by go-qa-ci.8 of the diff; full gate; CI and Public
  safety on the merge's own sha; land by a signed merge from `main`.
- [ ] ⬜ **Task 3.2**: tag the next release at the landed `main` by the repository's own release
  rules (signed annotated tag, the Release workflow), name the tag's number when it is cut, and
  report it with the sha256 values.

## Decisions

The coordinator's engineering calls, and the review's:

- **No keeper log line, a stated shortfall.** The coordinator asked for the link's and the
  keeper's logs. The keeper has Claude Code's pid but the link makes the refusal, so a keeper line
  needs a new link-to-keeper message. The link's log, the status and the status line are what this
  plan delivers; the keeper's log carries nothing for this unless Task 1.1 finds a channel that
  already exists. Nobody should expect the keeper line.
- **The record clears only when the run ends**, because a new run is the only way to rebind (the
  first process exiting does not hand delivery over). The count is shown so a repeated refusal is
  visible, and the first Claude's liveness is shown with it (Task 2.1).
- **The delivery line is not the way a person learns it.** In the case issue 183 confirms, the
  conversation nobody reads is the first and the one acting is the refused second. The status and
  the log are the primary places; the delivery line stays because it is cheap.
- **An older reader of a newer member's `status.json` is accepted.** Every reader of `status.json`
  (the status line, `teamchat whoami`, `teamchat work`) is a subcommand of the one `teamchat`
  binary and decodes strictly, so a newer member that wrote `second_claude` and an older installed
  binary (a rolled-back binary, or a kit older than the member) would refuse the whole file: the
  status line, whoami and work show unusable status for that run until the member restarts. The key
  is written only while a second Claude Code is refused, the failure is visible, and the decoder is
  not loosened. The release notes carry this case: do not roll the installed binary back under a
  running seat that has a refused second Claude Code.
- **An older binary refuses a `session.json` that holds `refused_claude`**, an unknown key to its
  strict reader. Within one run the link is one binary, so it does no harm; the same rollback line
  as for `status.json` applies: do not roll the installed binary back under a running seat that has
  a refused second Claude Code.
- **`Session.ClaudeGone` can wait out one `session.json` write** on a status build, because the
  session's mutex is held across the write. It changes no answer; it is a follow-up
  (issue 197), kept out of this change's gate.

## Open question

The refused second Claude's hook returns `{}` by contract, which makes it the one channel that
reaches the second conversation and says nothing to it. Whether that hook may carry one
`additionalContext` line without breaking the contract is recorded here and not decided: nothing in
this plan changes the hook's output.

## Success Criteria

- [ ] A test refuses a second Claude's facts and finds the record, the single log line, the status
  row (with the first Claude's liveness) and the delivery line; a test of a seat with no refusal
  finds none of them.
- [ ] Each new check is shown to fail on its own subject before the code that satisfies it.
- [ ] The full gate is green, CI and Public safety are green on the merge, and the tag's release
  is published.

## Delivery & Milestones

- Plan opened with the first read of the code and reviewed and approved to build by the
  independent reviewer; no delivery yet.
