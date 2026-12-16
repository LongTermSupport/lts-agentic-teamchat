# Plan 00022: a queued post is not a settled one

**Status**: In Progress (built and tested; the gate, CI and landing remain)
**Created**: 2026-12-16
**Owner**: dev
**Priority**: High

## Overview

Issue 98: a question was closed with `teamchat close Q<n>` and a note. The caller's own timeout
killed the command while the machine was loaded. A retry answered "Q<n> is closed already", yet the
closing note was not in the room's history and the human never saw it. A lost message a human should
have seen is the worst kind.

The cause, read from the code: `qpost` charges the closing post into the outbox and, in the same
store step, places it on the local question index. The index then reads the question as closed
before the homeserver has the post. `closeQuestions` refuses a question the index reads as closed,
so a retry meets its own optimistic placement and is told the close is settled while the post is
still only queued. The first step on the issue (a test already on main) showed that a cancelled
caller does not lose the post on that path; it also pinned the retry's "closed already" refusal as
correct, which is the misleading answer.

The class: a verb's guard reads the question index, which holds both settled state and the
provisional placement of an own post not yet echoed, as if all of it were settled. The hazard is a
retry told the work is done when it is only queued, so the caller never learns the post is pending.

## Goals

- A retry of a close, and of a reopen, whose first post is still in the outbox does not report it
  settled and does not post a second one: it answers as the first call did, with the post queued,
  and the outbox still holds exactly one.
- Once the post has been sent and echoed, the same retry is refused as before ("closed already",
  "is not closed").
- Every other verb that refuses on the question index is read for the same class, and each instance
  is fixed or recorded here with the reason it is not one.

## Non-Goals

- Why `say`, `reply` and `close` can take over 20 s on a loaded machine (item 3 of the issue). That
  needs a profile of a loaded run, not a reading; it stays open on the issue.
- A detector. No `go/analysis` analyzer or ast-grep rule can express "this guard treats provisional
  placement as settled fact": both kinds of state sit in one index type and the difference is in the
  data, not the syntax. Said here as the rules ask; the class is fixed by a sweep of every
  index-based refusal and a test for each.

## Tasks

### Phase 1: the sweep and the tests, first

- [x] ✅ **Task 1.1** (list and verdicts in the journal: two instances, close and reopen): Sweep every refusal in the engine that reads the question index (`close`,
  `reopen`, `retitle`, `ask-human` duplicate, `thread`, `bump`) and decide for each whether a queued
  own post can make it answer wrongly. Record the list and each verdict in the journal.
- [x] ✅ **Task 1.2** (`TestACancelledCloseLeavesItsPostInTheOutbox`, seen red: "Q1 is closed already"): Test, red first: a close whose caller is cancelled while its post is held for
  a retry, then a second close of the same question, exits 0 with a queued sent record and the
  question's record, and the outbox holds exactly one closing post. After the post is sent, a third
  close is refused as closed.
- [x] ✅ **Task 1.3** (`TestARetryOfAQueuedReopenAnswersQueued`, seen red: "is not closed"): The same test for a reopen of a closed question.
- [x] ✅ **Task 1.4** (the existing test is that test, changed in place): The existing test that pins the retry's refusal while the post is queued is
  changed to the new behaviour, with the reason in its comment.

### Phase 2: the fix

- [x] ✅ **Task 2.1** (`queuedFlagPost`, `queuedPosts`, `queuedRetry` in `questionsverbs.go`): A pure function over the store's outbox that says whether a closing (or
  reopening) post for question `n` is queued, built the way the digest's `threadPostOnItsWay` reads
  the outbox. The close and reopen verbs use it before they refuse on the index.
- [x] ✅ **Task 2.2** (the sweep found no instance beyond close and reopen): Every other instance the sweep finds, each with its test.

### Phase 3: the coordinator's words and release

- [x] ✅ **Task 3.1** (the help text of close and reopen says it, and so does the coordinator skill, in both copies; the skill is 25751 of its 32768 bytes before the sentence, so there was room): The coordinator skill and `teamchat help` for `close` and `reopen` say a retry
  of a queued close answers queued, and what that means; the skill stays under its byte cap.
- [ ] ⬜ **Task 3.2**: Land, release, and comment on issue 98 with what is built and what is not.

## Success Criteria

- [x] A retry of a close whose post is still queued answers queued and posts nothing twice; seen red
  before the fix (`TestACancelledCloseLeavesItsPostInTheOutbox`).
- [x] The same for reopen (`TestARetryOfAQueuedReopenAnswersQueued`).
- [x] After the post is sent, a retry is refused as closed; both tests end on that refusal.
- [x] The sweep's list is in the journal, and every instance it names is fixed or explained.
- [ ] The go-qa gate and CI are green.

## Delivery & Milestones

- Issue 98's first step, a test of a cancelled close, is on main (103ee5d).
