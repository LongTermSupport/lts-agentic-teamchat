# Plan 00026: liveness alarm

**Status**: Not Started
**Created**: 2026-12-22
**Owner**: dev
**Priority**: High

## Overview

Issue 186. A seat can be online, its link up and its member present, while its acting Claude Code
does not answer, and nobody is told. A seat that reached production went deaf for a window and
the team learned of it by chance. This plan makes the member report it to the seat's coordinator,
automatically, once per episode.

There are two ways a live seat is deaf, and both must be caught. **Unacknowledged delivery:** a
delivery was written to the session and its nonce is not in the transcript 15 minutes later.
**Refused hooks:** every hook the session's Claude Code runs is refused (a process outside the
recorded session's tree, so the descent check fails), answered `{}` and counted nowhere, for 15
minutes while the seat is live. The second is the real case that prompted the issue; the first is
the general one.

What the code gives, read for this plan:

- **Delivery proof exists.** The engine records a `state.Awaiting` entry per delivery, keyed by the
  nonce, with a boot-clock `AtMS` (`internal/member/engine/deliverloop.go`, `awaitIn`), and a
  delivery is proven when its nonce is found in the session transcript (`proof.go`). An unproven
  one is declared missing after 180 s of transcript quiet or one hour (`dueAt`, `declareMissing`).
  Nothing reports an unproven delivery to anyone at 15 minutes.
- **Hook refusals are invisible.** Eight refusals are raised in `internal/member/link/facts.go`
  (`acceptWith`); each answers `{}`. Only the second-Claude refusal is recorded (PR 185,
  `refused_claude`); a refusal for the descent check, the socket, the transcript, the session id or
  the source is logged per call and counted nowhere, and the member keeps **no timestamp of the last
  accepted hook**.
- **A member can tell the coordinator a fact on its own.** A link posts its own lifecycle NOTICE
  with no agent involved (`internal/member/ends/ends.go`, `post`; the events are listed in
  `proto/content.go`), addressed by `internal/notice/notice.go` `Addressees`: the team's humans and
  the non-parked coordinator, less the subject. `teamchat report` is CLI-only and goes to the
  reports room for humans; there is no engine-originated report. TIMEOUT is the nearest precedent
  for an engine-originated fact on a clock (`engine/timeout.go`), and it goes only to the session
  that pinged.
- **Time.** The engine has no periodic tick; it uses one-shot `Clock.AfterFunc` timers that run on
  its state goroutine, and tests drive a fake clock (`clock.NewFake`, `Advance`).

## Goals

- A seat that is live, with a delivery written to it and its nonce absent from the transcript for
  15 minutes, produces exactly one report to its coordinator naming the seat, the delivery's id and
  its age.
- A seat that is live and has refused every hook for 15 minutes (at least one refused, none
  accepted since) produces exactly one report to its coordinator naming the seat and how long.
- Once per episode: no repeat on later passes or restarts of the link; the episode ends when the
  delivery is proven or a hook is accepted, and a later episode reports again.
- Every kind of hook refusal is counted, and each names the peer process and its ancestors up to
  where the check stopped, in the log (the diagnosis the real case lacked).
- A check that cannot tell is said by name in `teamchat status`, never read as answered.

## Non-Goals

- No loosening of the descent rule: it is the only proof a hook comes from this run's Claude Code
  (agreed with the coordinator).
- No restart of the seat and no paging of a human beyond what the existing notice addressing does.
- Not the delivery line of issue 183 (PR 185, deliberately not built).
- Stopping the daemon at the source is the image's work, not this plan's.

## Decisions to take with the coordinator

1. **Channel.** One new NOTICE event, posted by the link through the existing lifecycle-notice
   path, so no new kind of line enters the delivery grammar. The addressing is the existing one: the
   humans and the non-parked coordinator, less the subject. That means a team human also sees it in
   the room, which the issue's "no paging of humans" leaves as the existing behaviour of notices,
   not a page. If the coordinator is the silent seat the notice reaches the humans only.
2. **A busy seat reads as unacknowledged.** The nonce reaches the transcript only when Claude Code
   takes the delivery, so a seat in one long turn reports at 15 minutes though it is not deaf. The
   report says "unacknowledged for N minutes", never "deaf", and the coordinator judges.
3. **The 15 minutes** is one named setting with that default.

## Tasks

### Phase 1: read what the plan builds on

- [ ] ⬜ **Task 1.1**: read how `ends.post` is called, from which process and when (the keeper's
  end? the link's?), what a notice event needs (`proto/content.go`), how its text is rendered in a
  delivery, and whether the link can post one while the seat is up; write the answers here.
- [ ] ⬜ **Task 1.2**: read how the state goroutine's timers and `Awaiting` are shown in tests
  (`proof_test.go`'s `quietFor`) so Task 2.2's tests drive the same fake clock.

### Phase 2: test first, then build

- [ ] ⬜ **Task 2.1** (state): the member keeps the last accepted hook's time and the refusals
  since it, by kind (in memory, with the episode's start; whether session.json holds them is
  settled by Task 1.1's finding on restarts). Tests first: a refusal of each kind moves its count;
  an accepted hook clears the episode.
- [ ] ⬜ **Task 2.2** (link): every refusal in `acceptWith` goes through one function that counts it
  and logs the peer pid and its ancestors up to where the walk ended (today `msgChain` logs no
  chain). A test lists every `exits.Template` constant of `facts.go` by parsing the file and drives
  each refusal once, asserting the counter moved, so a new refusal that records nothing fails: this
  is the defence for the class "a refusal answered `{}` that records nothing".
- [ ] ⬜ **Task 2.3** (engine): a detector on the state goroutine for the unacknowledged delivery:
  an `Awaiting` entry older than the setting, unproven, the seat live, arms once and reports once
  per delivery. Tests with the fake clock: 14 minutes nothing; 15 one report; proven after clears
  the episode; a second delivery is a second report; no report for a seat that is down, parked or
  stopped, or for items held back by the flood limit.
- [ ] ⬜ **Task 2.4** (link): the same for refused hooks: at least one refusal and no accepted hook
  for the setting, the seat live. Tests: 14 minutes nothing; 15 one report; an accepted hook clears;
  a new episode reports again; the real case's shape (accepted first, then only chain refusals).
- [ ] ⬜ **Task 2.5** (report): the notice event, its text (seat, delivery id or "hooks", age), its
  posting through the existing path, and a test that a link restart does not repeat a report it
  made (the way Task 1.1 settles). `teamchat status` names a check that cannot tell.
- [ ] ⬜ **Task 2.6**: the setting (`15m`), its name and where it is read.

### Phase 3: review, land, release

- [ ] ⬜ **Task 3.1**: this plan reviewed by go-qa-ci.8 before any build; the diff reviewed before
  landing; full gate; CI and Public safety green on the merge's own sha; land by a signed merge
  from `main`.
- [ ] ⬜ **Task 3.2**: release with the refused-second-Claude change (PR 185) as `v0.1.70` when both
  are ready, else this first; name the tag's number when it is cut and report the sha256 values.

## Success Criteria

- [ ] Issue 186's eleven acceptance points hold, each with a test shown to bite.
- [ ] The real case's shape (a live seat whose hooks are all refused for 15 minutes) is a test.
- [ ] Gate green and CI green on the merge.

## Delivery & Milestones

- Plan filed on branch `ci/alarm-186`.
