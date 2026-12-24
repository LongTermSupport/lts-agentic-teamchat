# Plan 00026: liveness alarm

**Status**: In Progress
**Created**: 2026-12-22
**Owner**: dev
**Priority**: High

## Overview

Issue 186. A seat can be online, its link up and its member present, while its acting Claude Code
does not answer, and nobody is told. A seat that reached production went deaf for a window and
the team learned of it by chance. This plan makes the member report it to the seat's coordinator,
automatically, once per episode.

One cause shows two ways, so there is one alarm, not two. **Refused hooks:** every hook the
session's Claude Code runs is refused (a process outside the recorded session's tree, so the
descent check fails), answered `{}` and counted nowhere. **Unproven deliveries:** a delivery was
written to the session and its nonce is not in the transcript. Refused hooks leave deliveries
unproven, so both belong to one episode and give one notice.

What the code gives, read for this plan:

- **Delivery proof exists, and the entry does not stay.** The engine records a `state.Awaiting`
  entry per delivery, keyed by the nonce, with a boot-clock `AtMS` (`engine/deliverloop.go`
  `awaitIn`); a delivery is proven when its nonce is found in the session transcript
  (`engine/proof.go`). An entry is due `missingCap` (one hour) after its write, or `quietAfter`
  (180 s) after the later of the session's stop and the last transcript growth, whichever is first
  (`dueAt`). **`declareMissing` then deletes the entry** from `Awaiting`, puts the items back to
  pending (`Repeat`, `Held`) and adds a `state.Missed` entry stamped with the time it was declared,
  not the time of the write, watched for a late find. So an age read off `Awaiting` never reaches
  15 minutes for a seat that went idle, and `Missed.AtMS` is not the write time. The alarm cannot
  age from stored entries; it keeps its own episode clock.
- **Hook refusals are invisible.** Eight refusals are raised in `internal/member/link/facts.go`
  (`acceptWith`), each answered `{}` by `answerHook`. Only the second-Claude refusal is recorded (PR
  185); a refusal for the descent check, socket, transcript, session id or source is logged per
  call and counted nowhere, and the member keeps **no timestamp of the last accepted hook**. A hook
  that never reaches the link at all (the socket gone) is counted nowhere either; the unproven
  delivery is the cover for that.
- **A member can tell the coordinator a fact on its own.** A link posts its own lifecycle NOTICE
  (`internal/member/ends/ends.go` `post`) built by `proto.Composer`, with a caller-given
  transaction id, addressed by `notice.Addressees`, and the engine holds the same `team.Notices`
  per team. The event set is closed (A 7.4, `proto.NoticeEvents`): an event the decoder does not
  know returns `schema` (`proto/content.go`), so **an older reader drops the notice and counts it**;
  it is neither shown raw nor fatal. `teamchat report` is CLI-only and goes to a room for humans.
- **Time.** The engine has no periodic tick; it uses one-shot `Clock.AfterFunc` timers on its state
  goroutine, and tests drive a fake clock (`clock.NewFake`, `Advance`). Stored `AtMS` values are the
  boot clock: they mean nothing across a host reboot.

## Goals

- One notice per seat per episode to each held team's coordinator, naming the seat, the oldest
  unproven delivery's id and how many, how long the seat has been silent, when its transcript last
  grew and when it last accepted a hook, and the refusals by kind.
- **Silence** is the time since the last sign of life: a hook accepted or an owed delivery's nonce
  proven, and nothing else. The transcript growing is **not** a sign of life: in the real case the
  refusing process is the one writing the transcript, so it grows while every hook is refused and
  every delivery stays unproven, and counting it would stop the alarm firing. Its last growth is a
  field of the notice (Decision 3). An **episode** is silence while something is owed (a delivery
  written and not proven, or a hook refused since the last accepted one). The notice is made when
  the silence reaches 15 minutes with the seat live and none made in this episode; a sign of life
  ends the episode and clears the "made" mark, so a later episode reports again.
- Every hook refusal is counted by kind at the one place it becomes `{}`, and names the peer process
  and its ancestors up to where the check stopped in the log (the diagnosis the real case lacked).
- A check that cannot tell is named in `teamchat status`, never read as answered.

## Non-Goals

- No loosening of the descent rule: it is the only proof a hook comes from this run's Claude Code
  (agreed with the coordinator).
- No restart of the seat; no human paged beyond what the decision below settles.
- Not the delivery line of issue 183 (PR 185, deliberately not built).
- Stopping the daemon at the source is the image's work, not this plan's.
- A seat whose delivery mode has no transcript proof (`wait`, `none`) gets no unproven-delivery
  alarm, since there is nothing to prove; it gets the refused-hooks alarm only where hooks exist.

## Decisions

1. **Channel.** One new NOTICE event posted by the link process (so it holds whatever Claude Code
   is doing or not doing), added to A 7.4's closed table with its gloss; an older reader drops it.
   It reaches a coordinator only once that member has the version that knows the event, which is why
   it releases with the change that adds it.
2. **Addressing, decided by the coordinator: the coordinator only.** The humans are told only when
   the silent seat is the coordinator or the coordinator is parked. `notice.Addressees` also sends
   to the team's humans, so this needs a narrower addressing function (Task 2.5).
3. **A busy seat reads as unproven.** The nonce reaches the transcript only when Claude Code takes
   the delivery, so a seat in one long turn can be silent. The notice carries the discriminator, "the
   transcript last grew N minutes ago" and "the last accepted hook N minutes ago": a busy seat has
   both recent, a deaf one neither. The word is "silent", never "deaf".
4. **The episode clock is the engine's boot clock, held in memory.** It starts when the link first
   sees something owed, never from a stored `AtMS`, so a restart or a host reboot cannot make a
   fresh delivery look 15 minutes old. A link restart restarts the silence, so a deaf seat reports
   once more 15 minutes after the restart: at most one repeat per link run, said here and not hidden.
   The coordinator accepted this and asked for no persisted mark.
   The transaction id is derived from the seat and the episode's start in wall milliseconds, so a
   retried send of one episode is one event. Persisting the mark is the alternative if the
   coordinator wants no repeat.
5. **The 15 minutes** is one named setting with that default.

## Tasks

### Phase 1: read what the plan builds on

- [x] ✅ **Task 1.1**: how a notice is posted, and what an older reader does with an unknown event
  (above: closed set, `schema`, dropped and counted).
- [x] ✅ **Task 1.2**: what `declareMissing` does to the entry (above: deletes it, `Missed` is
  stamped at the declaration), and which clock the age uses (the engine's own, Decision 4).
- [x] ✅ **Task 1.3**: read `answerHook` and `sessionEnd` (`internal/member/link/hooks.go`) for every
  non-nil error path, to place the counter where an error becomes `{}`; read how a coordinator's
  delivery renders a NOTICE entry, for Task 2.7's test.

### Phase 2: test first, then build

- [x] ✅ **Task 2.1** (a pure tracker, in a new package): `Tracker` holds the last sign of life, what
  is owed, the refusals by kind, and whether this episode was reported, with the clock passed in.
  Tests first with the fake clock: 14 minutes nothing; 15 minutes one report; a sign of life (a
  hook accepted, a nonce proven) clears it; a second episode reports again; many unproven
  deliveries are one report (oldest id, count); a restart that starts the clock afresh does not
  report a fresh delivery as 15 minutes old; **the real case's shape: one hook accepted, then only
  refusals, the transcript growing every minute for 15 minutes, one notice**, and transcript
  growth alone never clears a reported episode.
- [x] ✅ **Task 2.2** (link): the counter at `answerHook`, by kind, and "last accepted" set where the
  facts are accepted. A test asserts that every non-nil error path of `answerHook` goes through the
  counter (an AST check of the function), so a refusal added later in `facts.go` cannot escape: the
  defence for the class "a refusal answered `{}` that records nothing". Each refusal's log line names
  the peer pid and its ancestors up to where the walk ended.
- [x] ✅ **Task 2.3** (engine): the owed state from `Awaiting` and unfound `Missed` entries, the
  signs of life from proof and the transcript's growth, fed to the tracker; one one-shot timer
  re-armed at the next due time. Tests with the fake clock: no report for a seat that is down, parked
  or stopped, nor for items held back by the flood limit; proven after the report clears it.
- [x] ✅ **Task 2.4** (the event): the new notice event in A 7.4's table, its fields (a reason from a
  closed set: unacknowledged, hooks refused), its decoder and composer, its gloss with the ages; a
  round-trip test, and a test that an event this decoder does not know stays `schema`.
- [x] ✅ **Task 2.5** (addressing): `notice.CoordinatorAddressees`: the non-parked coordinator
  only; the humans when the silent seat is the coordinator, or the coordinator is parked or absent.
- [x] ✅ **Task 2.6**: the setting, its name, its default and where it is read.
- [x] ✅ **Task 2.7**: a test with the fake clock that a coordinator's delivery shows the notice, from
  the tracker to the rendered entry.
- [x] ✅ **Task 2.8**: `teamchat status` names a check that cannot tell (no proof state, an
  unreadable record) and the alarm's own state; a test.

### Phase 3: review, land, release

- [ ] ⬜ **Task 3.1**: independent review of the diff; full gate; CI and Public safety green on the
  merge's own sha; land by a signed merge from `main`.
- [ ] ⬜ **Task 3.2**: release this first, as `v0.1.70`, the moment it is built, reviewed and
  green; the refused-second-Claude change (PR 185) follows as `v0.1.71` when the owner's answer
  (Q175) is in; the alarm does not wait for it. A coordinator reads the alarm only with the new
  member binary, so the tag and its sha256 values go to the image's seat as soon as the tag exists.

## Success Criteria

- [ ] Issue 186's acceptance points hold, each with a test shown to bite, including the real case's
  shape: a seat that is live and accepted hooks, then only had them refused for 15 minutes.
- [ ] The coordinator's delivery shows the notice in a test.
- [ ] Gate green and CI green on the merge.

## Delivery & Milestones

- Plan filed on branch `ci/alarm-186`; reviewed by go-qa-ci.8, six points taken in.
