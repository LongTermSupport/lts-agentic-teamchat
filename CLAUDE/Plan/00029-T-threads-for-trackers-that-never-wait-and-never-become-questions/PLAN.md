# Plan 00029: T threads for trackers that never wait and never become questions

**Status**: In Progress
**Created**: 2026-12-23
**Owner**: dev
**Priority**: High

## Overview

A tracker today is an ordinary numbered question thread whose headline starts `Tracker:` and whose
`Why a human` line says `preference`. Nothing in the code knows it is a tracker, so the
mechanisms that chase a question that waits on a human chase it too: `questions --waiting`,
`bump --waiting` and the digest count it. A tracker has nothing for a human to do; being chased
about it is noise, and a question that arises inside one has no place of its own.

The owner's requirement: trackers get explicit T threads, with their own number series and their
own verbs to open, post to and close. They are excluded from `questions --waiting`, `bump --waiting` and the digest counts, and a T thread never becomes a question thread. A question that
arises from one is a new question thread that links to its T thread, and the T thread links back.
The change touches the questions room's index and its verbs, which is the team's own wire and
store, so it has a wire proposal reviewed by the go-qa-ci reviewer before any build.

Finding on how trackers are counted today (the owner's third question): the counting is by
mechanism, not by design. `IndexedQuestion.Waiting()` is `!Closed && WaitingMs > 0` and does not
read the thread's `Why`; a tracker opened through `ask-human` with a waiting post is therefore
waiting. The kit's coordinator text says a tracker is not counted, and the code does not do it:
a gap between the documented rule and the code, not a regression. This plan closes it by making
the exclusion structural (a T thread never carries a waiting mark) and not a filter on a headline
word.

## Goals

- A T thread kind: its own number series, `teamchat track open`, `post` and `close` (names fixed
  in the wire proposal), kept in the questions room.
- A T thread is never counted by `questions --waiting`, `bump --waiting` or the digest, by
  construction: it has no waiting mark, mentions no human, and no verb that bumps or converts
  accepts it.
- A T thread never becomes a Q thread; a question arising from it is opened with a link to the
  T thread, and the T thread gets the reverse link, both in one verb.
- The existing `Tracker:` question threads leave the question series, by a stated migration.
- The kit's coordinator text names the T thread and drops the tracker-as-question rule.

## Non-Goals

- No cross-team threads: the change is the team's own wire only.
- No change to how a real question waits, is bumped or closes.
- No edit of a past post: a migrated tracker is closed with a note that names its T thread; its
  history stays.

## Tasks

### Phase 1: the wire proposal

- [ ] ⬜ **Task 1.1**: A wire proposal for the T thread
  ([WIRE-PROPOSAL-1-1.md](WIRE-PROPOSAL-1-1.md)), reviewed by go-qa.8 before any build.
  Acceptance: it names every format it changes (the thread's post form, the index's second
  series and how a decode at the old release treats it, the link posts in both directions, the
  store record if any), the expand then contract order behind the pin floor, the verbs and
  their refusals by name, and the skill and coordinator-text bytes.

### Phase 2: the kind and the verbs

- [ ] ⬜ **Task 2.1**: The T series in the index and the open, post and close verbs.
  Acceptance: a T thread opens with its own number, takes posts, closes; `--waiting`, `bump --waiting` and the digest never list it, with a test for each; no verb turns a T thread into
  a question (refused by name).
  Build order of the reader (N), each step test first and seen red, from the read of
  `proto/content.go`, `proto/verdict.go` (`questionIndex`), `proto/questions_fold.go` and
  `proto/forms.go`: (a) the content key and its strict decode, with frozen fixtures, and the
  `T<n>` body form beside `QuestionForm`; (b) the judge's rule 03 admitting the key from an
  agent only; (c) the tracker series in the index fold, its caps and the stream-order rule at
  the cap; (d) the `trackers` store key, its codec and the byte pin; (e) the refusal of a `T<n>`
  by `thread`, `bump`, `reopen`, `retitle` and `ask-human --re`; (f) the listing and digest mark.
  The verbs (N+1) come after the pin floor.
- [ ] ⬜ **Task 2.2**: A question that arises from a T thread. Acceptance: one verb opens the
  new question thread with a link to the T thread and posts the reverse link in the T thread;
  neither link is a waiting mark on the T thread.

### Phase 3: migration and text

- [ ] ⬜ **Task 3.1**: The open `Tracker:` question threads move. Proposed: a one-shot verb for
  the coordinator opens a T thread from a tracker question's headline and body, then closes the
  question with a note naming the T thread; a tracker question that still waits on a human is
  never moved without that human's answer. Acceptance: after it, no open question carries the
  `Tracker:` headline; the old posts are untouched.
- [ ] ⬜ **Task 3.2**: The kit's coordinator text. Acceptance: it names the T thread and its
  verbs, drops "open a tracker" as a question, and stays inside the kit's size budget, shown in
  bytes before and after.

## Success Criteria

- [ ] With a T thread open and a question waiting, `bump --waiting` and the digest name only the
  question.
- [ ] No verb converts a T thread into a question thread.
- [ ] No open question thread is a tracker.

## Delivery & Milestones

- Issue 196 tracks it. Not delivered. Next: the wire proposal of Task 1.1.
