# Plan 00008: turn economy

**Status**: In Progress (the owner asked for this after the extraction, priority high: "we MUST get some turn optimisation/efficiency stuff in"; Phases 1 to 4.1 are built and on main; open are Tasks 0.1, 0.2 and 4.2, which need a real homeserver and a recorded log of real use)
**Created**: 2026-12-08
**Owner**: dev
**Priority**: High

## Overview

Every delivery to a session is a full model turn, so the cost of a team is the number of turns, not the number of
messages. Three issues ask for fewer, fuller turns: [issue 42](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/42)
(hold a human's messages and deliver them together, longer while the human types), [issue 33](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/33)
(debounce a burst of agent messages) and [issue 15](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/15)
(one turn sends a batch of replies and actions).

Much of the inbound side is already in this code: `internal/member/engine/coalesce.go` holds a team's pending items
until they are quiet (2 s quiet and 10 s ceiling for agent items, 3 s settle and 10 s ceiling for HUMAN items, a halt
ping goes at once), `window.dueAt` weighs the arrivals, and one delivery carries every kind pending, each in its own
section. What was not built when this plan was written, and what it covers (items 1 and 2 are built in Phases 1
and 2, apart from edit folding, Task 2.3):

1. The human hold did not know the human is typing. The member's sync filter asked for no ephemeral events
   (`proto/filter.go`, `syncFilter`: `M("ephemeral", none)`), so `m.typing` never reached the engine.
2. The windows were constants, not a team's limits, and a human's edit of a held message is not folded into it.
3. There is no outbound batch verb: answering three messages and closing two threads is five commands.
4. Nothing measures turns per human message, so no change here is known to help.

## Goals

- A human who is typing in a room has their held messages kept back, up to a cap, then delivered as one delivery.
- The settle, ceiling and typing cap are team limits, with the present values as defaults, checked at the roster
  like `receipt_warn_s` (`proto/limits.go`).
- A human's edit of a held message is delivered as the final text of the original, once.
- `teamchat batch` sends a list of actions from stdin in order, validated whole before any is sent, one result per
  action.
- Turns per human message are counted and shown, so the change is measured.

## Non-Goals

- Debouncing pings that must not wait: `halt` keeps going at once.
- A model or prompt change: this plan changes when and how often a session is woken, not what it is told.

## Decisions (the owner is away; each takes the issue's recommended default, owner may change)

- **D1 Typing is a hold, not a delivery.** The human's typing extends the settle to a cap of 60 s from the first held
  HUMAN item (issue 42's "up to about 60 seconds"). A typing flag stuck on cannot hold past the cap.
- **D2 Where typing is read.** The member's own sync, with an ephemeral filter for `m.typing` in the main and the
  questions rooms only (not reports, not meta). One source of truth, no second connection.
- **D3 The windows are limits.** `human_settle_s` (default 3), `human_ceiling_s` (10), `typing_cap_s` (60),
  `coalesce_quiet_s` (2), `coalesce_ceiling_s` (10), each bounded in `proto/limits.go`. Issue 33's 30 s quiet is not
  the default: it would slow a coordinator waiting on its workers, and the present 2 s and 10 s already merge a
  burst; a team may raise it.
- **D4 The batch verb is `teamchat batch`.** JSON Lines on stdin, one action a line (`reply`, `say`, `ping`,
  `thread`, `close`, `report`), the arguments of the single verb. Validation is whole before the first send, using the
  composer's own checks; a send that then fails leaves the earlier ones sent and names the failed action, never a
  silent partial.
- **D5 The measure is a counter, not a trace.** The engine counts deliveries and items per delivery per team and shows
  them in `teamchat status`.

## Tasks

### Phase 0: facts

- [x] ✅ **Task 0.1**: prove on a real homeserver that a typing notification reaches a member's sync as an `m.typing`
  ephemeral event in the room's `ephemeral` section with the filter of D2, and that a stale flag ends on its timeout.
  Record the answer in this plan's journal. If the owner's client sends none, Phase 1 still ships: it holds nothing
  extra. Answered 2026-12-23 on Tuwunel 1.9.4: it does reach the sync under the D2 filter, and the flag ends on
  its timeout (the server raised a 1 s timeout to about 15 s); `TestTuwunelTypingReachesAMemberSyncUnderTheNarrowFilter`.
- [ ] ⬜ **Task 0.2**: count turns per human message in a recorded log, as the baseline for Phase 4.

### Phase 1: typing extends the human hold (issue 42)

- [x] ✅ **Task 1.1**: test first, `matrix`: a sync answer's `ephemeral.events` of `m.typing` is read into
  `RoomUpdate.Typing` (the user ids); a malformed one is a malformed answer; an absent one is none.
- [x] ✅ **Task 1.2**: test first, `proto`: the member's sync filter golden asks `ephemeral` for `m.typing` in the main
  and questions rooms and for nothing else; update the golden files.
- [x] ✅ **Task 1.3**: test first, `engine`: `window.dueAt` given a typing human holds the delivery until the typing
  has ended plus the settle, never past `typing_cap_s` from the first HUMAN item; no typing gives today's answer
  exactly.
- [x] ✅ **Task 1.4**: `teamsync` hands each room update's typing list to the engine, which keeps for each team the
  humans typing now; a room's typing the link was told of longer ago than `typing_cap` is over (the event's own
  timeout is not read: the hold is capped by `typing_cap` whatever it says).
- [x] ✅ **Task 1.5**: release when green and report the version (v0.1.21 carries Phases 1 to 3 built so far).

### Phase 2: the windows are team limits, edits fold (issues 42 and 33)

- [x] ✅ **Task 2.1**: test first, `proto/limits.go`: the five limits of D3 with bounds and defaults, in the roster
  and the limits table; a value out of its bounds is refused at the declaration.
- [x] ✅ **Task 2.2**: `coalesce` takes its window from the team's limits, with today's constants as the defaults.
- [x] ✅ **Task 2.3**: test first, a human's edit of a held message is delivered once, in the place of the post it
  revises, with the final text and both items delivered (`deliver.fold`, `revised`); a reply to either id is
  accepted (`TestReplyToAnEditAnswersTheOriginal` covers the reply).

### Phase 3: the outbound batch (issue 15)

`member/cli/batch.go` parses every line with `Parse` before anything is sent (`PlanBatch`); the client turns each
action into its verb's own args and text and sends them as one `batch` op (`member/client/batch.go`), which the
engine checks whole and then sends in order (`engine/batch.go`). Each action answers its own records. A line carries
`{"args":[...],"body":"text"}`; an action line without `--team` takes the batch's.

- [x] ✅ **Task 3.1**: test first, `cli`: `batch` reads JSON Lines, rejects a line that is not one known action, and
  rejects the whole batch before any send when a line fails the verb's grammar (`batch_test.go`). Not done: the
  composer's own checks (a body the composer refuses, an addressee that is no member) run when the action does, so
  such a failure stops the batch there, with the earlier actions sent and named.
- [x] ✅ **Task 3.2**: `engine`: the `batch` op (`engine/batch.go`, `TestABatch...`) resolves every action, composes
  `say`, `ping`, `reply` (in main, and `--verb`) and `report` with `composeSend`, runs the forge and reports-room checks,
  and admits each team's sends whole (`admitsAll`) before the first send, so a composer's refusal refuses the batch whole
  naming its line; then it sends in order, a send-time failure naming its line and the count sent. Not pre-composed: `thread`,
  `close` and a `reply` to a post in questions, each composed against the questions index as the earlier sends leave it; their
  args are checked up front and each runs at its turn. The request is bounded by the 64 KiB request line, so a batch is at
  most 32 KiB of stdin.
- [x] ✅ **Task 3.3**: the skill (both copies, inside the size cap, made room for by tightening other text) names
  `teamchat batch`.

### Phase 4: measure (issue 15)

- [x] ✅ **Task 4.1**: the delivery counters of D5 and their display in `teamchat status`: the team record's
  `counts` carry `deliveries` and `delivered_items` since the link started, counted where the delivery's write
  is recorded (`engine.delivered`); a delivery of facts alone is not counted.
- [ ] ⬜ **Task 4.2**: report the Task 0.2 baseline against real use after Phases 1 to 3.

## Success Criteria

- [ ] A human typing two messages in a row, pausing less than the settle while typing, gets one delivery.
- [ ] The windows are set by the team's limits and the defaults change nothing that exists.
- [ ] A batch of five actions is one command and one turn.
- [ ] Turns per human message are shown and fall.

## Risks

- A typing flag the client never clears: the cap bounds it (D1).
- The homeserver does not forward typing to a member with the narrow filter: Task 0.1 settles it before Phase 1 is
  built beyond the matrix test.
- A new speaking verb widens the surface a sub-agent guard must classify (Plan 00005): `batch` is a speaking verb.

## Delivery & Milestones

- Not started.
