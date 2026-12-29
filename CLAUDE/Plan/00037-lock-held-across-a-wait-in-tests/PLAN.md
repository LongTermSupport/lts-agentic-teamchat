# Plan 00037: lock held across a wait in tests

**Status**: In Progress
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

A test that holds a mutex while it waits for the code under test can stall that code: if the
code's callback takes the same mutex, the callback never returns, the event the test waits for
never comes, and the package runs to its time limit. The class is a lock held across a wait.

The plan adds a detector for the class (`project_lock_across_wait`, in `qa/rules`), fixes the two
instances the detector finds in the tree, and records the earlier unforced hang as an open row.

## Goals

- A lock held across a wait is a failure of the QA gate, with the rule's report naming the line.
- Both instances the rule finds on the tree are fixed, each shown by the rule's report before
  and after.
- The one hang whose cause is not shown stays an open row with its record to look for.

## Non-Goals

- No allowlist and no per-site opt-out of the rule.
- No bound added to a wait to hide a stall: a bound names a hang, it does not explain it.
- The rule's pinned holes (Phase 1, Task 1.2) are not closed here; each is its own row.

## Tasks

### Phase 1: the rule

- [x] ✅ **Task 1.1**: The rule `project_lock_across_wait`. Fixtures first: the rule was red on
  its fixtures (five expected reports missing) before the code was written. It reports a lock
  held while the code waits: a channel receive, a `select`, a call that waits, or a call into a
  function whose body waits, through any depth of calls and across packages (an analysis fact
  carried between packages by the driver). The wait test is one test, shared by the in-package
  pass and the fact. A hold ends at the same lock's unlock, at a helper that only unlocks, or at
  a block ending in `return`; a deferred unlock keeps the hold to the end of the function.

  - A polling loop is a wait by its body: a `for` loop that yields the processor with
    `runtime.Gosched` and has no other exit than its condition. This is how the kit's `Poll`
    carries the fact, with no kit name on any list.
  - The standard library is not read. One list of standard waits, matched on the type-checked
    callee (package path, receiver type, method): `sync.WaitGroup.Wait`, `os/exec.Cmd.Wait`,
    `testing.T.Run`, `testing.B.Run`, `time.Sleep`.
  - The fixed point: classification runs until nothing changes, so a chain of helpers of any
    depth is found; a plant that makes the pass single shows red on a three-deep chain.
  - Shown by id: the fixtures red, then the rule's own tests green, then the tree swept: the
    rule reports exactly two lines on the tree (the two instances of Tasks 2.1 and 2.2), on
    both architectures. An empty fact set is red on six fixtures (a plant, then reverted).

Tasks 1.2 to 1.7 are the holes: each is a shape the rule does not see. For holes (a) to (d) the
fixture already exists in `lockblind` and records today's blindness, so closing a hole turns
that fixture red; the work of each row is the rule change that turns the fixture into a
positive case. Holes (e) and (f) are named in the rule's documentation only: their row's first
step is to write the fixture and see it record the blindness.

- [ ] ⬜ **Task 1.2**: Hole (a): a wait that is a channel send. Fixture first: the send fixture
  in `lockblind`, red when the rule reports it; then the rule counts a send as a wait.

- [ ] ⬜ **Task 1.3**: Hole (b): a wait reached by the back edge of a loop (the wait is above
  the lock in the loop body and runs on the next turn with the lock held). Fixture first: the
  loop fixture in `lockblind`; then the hold is followed round the back edge.

- [ ] ⬜ **Task 1.4**: Hole (c): a call through a function value. Fixture first: the function
  value fixture in `lockblind`; then a call of a value with a known single target is read as
  that target, and a value with no known target is named by the rule, not passed over.

- [ ] ⬜ **Task 1.5**: Hole (d): a call through an interface method. Fixture first: the interface
  fixture in `lockblind`; then the rule reads the methods of the implementations it can see,
  and names an interface it cannot resolve.

- [ ] ⬜ **Task 1.6**: Hole (e): a call into a package the pass did not analyse. Fixture first:
  a fixture with a callee in an unanalysed package; then that is a named report, not a pass.

- [ ] ⬜ **Task 1.7**: Hole (f): a block that ends in a panic does not end the hold today.
  Fixture first: a fixture that holds, panics and is followed by a wait; then a block ending in
  a panic stops the hold as a block ending in `return` does.

### Phase 2: the instances

The order is fixed: the two instances are fixed before the rule lands, so the gate is green on
the tree the rule arrives in.

- [ ] ⬜ **Task 2.1**: The engine's delivery test held its lock across a call that waits for the
  engine's goroutine, which in turn takes the same lock in a failpoint callback. The lock is now
  taken only around the check of the recorded phases, in a closure, and the waiting calls run
  outside it. Root problem: a lock spanning a wait. What stops it coming back: the rule's report
  on that line, red before and gone after, by run id.
- [ ] ⬜ **Task 2.2**: The mail-in room test whose power levels are broken held its lock across a
  wait for the log line the code writes after the callback returns, and the callback takes that
  lock. The callback now records into an atomic flag and holds no lock the test can hold; the
  order the old form stalled in is forced by a gate. Root problem: a lock spanning a wait. What
  stops it coming back: the rule's report on that line, and a forced order that is a named
  test failure rather than a hang.
  - Shown by run id for the forced order: the old locking form with the callback gated stalls
    to the five-minute watchdog on both architectures, with the dump showing the code's callback
    blocked on the mutex the test holds and the test waiting for the line written after the
    callback returns (run 52177468427). The same gated order with the fix body passes on both
    architectures (run 52179135809); the test file is byte-identical to the fix topic's.

### Phase 3: what stays open

- [ ] ⬜ **Task 3.1**: The earlier hang, the one met without the gate. Cause suspected, not
  shown: the forced order of Task 2.2 shows that this shape stalls, not that the earlier hang
  took it. There is no reproduction and no record of it: the record to look for is a CI log or
  a goroutine dump of that earlier run. The row closes when such a record shows the cause, or is
  dropped when the fixed test has run clean on a record of runs and the owner agrees.
- [ ] ⬜ **Task 3.2**: Read a lock held across a wait in code under test, before any rule. The
  rule runs on test files only; a lock held across a wait in product code is a different
  hazard. The row closes with that reading: what the code does, whether the hold is a defect,
  and whether a rule is wanted.
- [ ] ⬜ **Task 3.3**: `TestQX3AQueuedQuestionWaitsForTheIndexAndIsDroppedWhenItsNumberIsTaken`
  failed on the arm job in two runs, each time at `questionsend_test.go:160` with "leakcheck:
  every other goroutine is blocked and the condition does not hold" after 0.03 s: run
  52152085562 (job 161265183318, whose amd job 161265183183 was green) and run 52349721241 (job
  161914042667, whose amd job 161914042554 was green). Cause not shown. How often the test fails
  is not known: two arm-only reds in two runs say nothing about it. The test's source was read:
  it waits on the count of the engine's check of the questions index and then advances the fake
  clock, while the engine arms the retry hold only after counting the check, so an advance
  between the two fires nothing. That reading is a suspect, not a cause. The test change for
  this instance is on main (it landed in merge 1ef8ae53; main was at cbb3dd27 when this was
  written): a helper that waits for the hold to be armed before the advance, a new test whose
  fake holds after the check (red at `questionhold_test.go:39` by run 52355014835, jobs
  161932213749 and 161932214109),
  five green attempts of one head (run 52356543737), a plant that removes the wait (red once per
  architecture, run 52364421043: a race, not a certain red) and its tree-equal revert (green
  once, run 52366011081). The present test's use of the helper is proof by reading only. What
  is not shown: the cause of the two arm reds above, and how often the test fails. The class (an
  advance of the fake clock in a test not preceded by the wait for the timer it fires) has no
  detector yet; Plan 00035 Task 3.3 names this test and its new test as the detector's first
  case and Task 3.7 lists the engine world's `awaitDue`, which is bounded only by the test's
  end.
- [ ] ⬜ **Task 3.4**: `TestAFileThatStaysUnreadableIsPostedAsUnreadable` failed at 90 s on the
  arm job of run 52349721241 (job 161914042667), on a tree that differs from main only in this
  branch's 17 files; the amd job of that run was green. It was green on both architectures in
  main's push run 52346165468 and in the five attempts of run 52335933093, and red on both in
  run 52289835775 (jobs 161710469023 and 161710469061). The test is Plan 00035 Task 3.1's. Cause
  not shown; the rule reported nothing on any test of this tree. Main now also holds a change
  that names, when a look's wait for a request runs out, the requests the fake server had
  received (Plan 00035 Task 3.8; merge cbb3dd27) and, since merge e090b81a, the requests it
  has received and not answered (Plan 00035 Task 3.11); it is a diagnostic and is not said
  to fix the test.
- [ ] ⬜ **Task 3.5**: Other reds met on the way to this landing, each open with its ids and its
  cause not shown: one attempt of run 52296736907 failed in the mail-in room test (job
  161763606109, leakcheck at `mailinjoin_test.go:87`, 120 s) while the test under check was
  another; a catch-up test ran to the world's watchdog on the arm job of run 52271103922
  (Plan 00035 Task 3.4); the arm-only failure that Plan 00035 names beside it. Data only: runs
  of the day show a 90-second wait-test failure on both jobs of run 52289835775 and on the arm
  job of run 52349721241, a leakcheck failure on the arm job (runs 52152085562 and 52349721241),
  and a hang to the world's watchdog on the arm job (run 52271103922); none has a cause shown, and
  none is said to be the same defect as another. On head 09e67937 the second attempt of the
  repeated runs of run 52446923044 failed on its amd job (162248512679; the arm job 162248512734
  and attempt 1, jobs 162243363985 and 162243364076, were green) in
  `TestAFileThatStaysUnreadableIsPostedAsUnreadable` at 90 s. The failure carries the list of
  Plan 00035 Task 3.8: 44 requests received, the last of them a sync, and no session error; the
  fake keeps no mark of an answer, so what was in flight is not shown. It is the same test as
  the reds of this test named above (run 52289835775, jobs 161710469023 and 161710469061; run
  52349721241, job 161914042667), and it is not said to share a cause with any of them. The
  count of five stopped at this red and was not continued by reruns. The in-flight record of
  the fake server and its naming in the failure of a look are on main (Plan 00035 Task 3.11;
  merge e090b81a); they are diagnostics and are not said to fix the test. A red run of the
  branch with them is not yet seen. Another red met on the way: run 52450433571 failed one
  test of the teamsync package on its amd job (162255014911),
  `TestARefusedOwedPostIsKeptAndPostedOnTheBackoff/M_NOT_FOUND`, on a commit of another
  branch that held only a stub nothing called; cause not shown, not said to be the same as
  any other red; it did not fail in the three later runs of that branch (runs 52451566815,
  52452752668 and 52454013299).
- [ ] ⬜ **Task 3.6**: another red met on this branch:
  `TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed` failed on the
  arm job of run 52414322561 (job 162133954768; the amd job 162133954725 was
  green) after 120 s, at `verdictsession_test.go:201` with "no session error in" four healths,
  none with a session error; the held sync was at the gate at look 8. The run was on a commit
  that changes plan text only (the code is main's), so the test and its wait are main's. One
  arm failure in one run; cause not shown, how often it fails is not known; it is not said to
  be the same as any other red. The wait that ran out is the test's real-time bound of two
  minutes on a session error appearing in the health; the log has no line from after the
  advance of the fake clock, so what the engine did there is not known, and that gap is the
  row's open item. Its test row is Plan 00035 Task 3.9: a diagnostic that names the team's log
  when this wait runs out, on main, and no fix. A comparison of the look dumps of green runs of
  this test with this one, by run id, is not yet made and is no claim. Repeated runs of a head
  count for that head only: a merge or a plan edit makes a new head, and the count starts again.
  This branch took main again when main was at e090b81a, so that Task 3.7 and Task 3.11 of
  Plan 00035 are on main; the count of five starts on the head after that merge and these rows.
- [ ] ⬜ **Task 3.7**: another red met on this branch: `TestTheAnnounceIsPostedAgainEachPeriod`
  hung to the watchdog of the world on the arm job of run 52433962246 (job 162200269812; the
  amd job 162200269823 was green), five minutes in, with no failed test by name. The head
  changed plan text only, so the test and its wait are main's. The goroutine dump shows the test
  waiting in `announceLands` for the second announce after the fake clock was moved on by the
  announce period, and the team's run loop in the backoff after a session that ended in an
  error. What ended that session is not shown. By reading, the failure by name of the test's
  own wait could not come first: its bound is the budget, five minutes, and the watchdog is
  armed at the same five minutes (the dump shows both as the same number). This is the second
  arm-only red on plan-only heads named by id (the first is Task 3.6, run 52414322561); they
  are not said to share a cause. Its test row is Plan 00035 Task 3.10: a bound for that wait
  below the watchdog's and a failure that names the healths' session errors and the team's
  log, each red first; neither fixes what hangs.
- [ ] ⬜ **Task 3.8**: a finding by reading, and no more. The budget that is the wait
  bound of Task 3.7 is named by 45 lines in 21 test files of the teamsync tests by a text
  search, not each read and not each a wait of this kind. Whether that is a class with a
  detector is not examined and is the owner's to say; nothing is built for it here.
- [ ] ⬜ **Task 3.9**: Hole (g): a deferred call that waits. The rule skips a deferred call, so
  `mu.Lock(); defer mu.Unlock(); defer wg.Wait()` is not reported although the wait runs first,
  with the lock still held. No fixture pins it and the list of holes in Tasks 1.2 to 1.7 does not
  name it. Fixture first: the deferred-wait fixture in `lockblind`, recording the blindness; then
  a deferred call that waits counts as a wait at the function's end. The rule's documentation
  names it when the rule is next touched. Found by a reader of the landed branch; not shown by a
  run.
- [ ] ⬜ **Task 3.10**: The success line "each hole of Task 1.2 is either closed by its own unit or
  still pinned by its fixture" is not true of holes (e) and (f): the plan says they are named in
  the rule's documentation only. The plan stays In Progress and claims no completion. The line is
  recorded here as worded and not reworded: it holds for holes (a) to (d) and, once Task 3.9's
  fixture exists, for (g).
- [ ] ⬜ **Task 3.11**: The mail-in room test whose power levels are broken holds the room's
  callback at a gate that is closed only after the first wait succeeds. By reading: the callback
  runs inside the room's loop, the team's run ends only after that loop, and the test's cleanup
  waits for the run, so a first wait that fails after the callback reached its gate leaves the
  cleanup blocked until the watchdog, not a named failure. Not shown by a run: the plant of the
  landed branch failed at once (0.11 s amd64, 0.09 s arm64, one FAIL line each), but its failure
  came before the callback was reached, so it does not cover this path. Run 52518412319 of the
  first plant ended at the linter and ran no test. Test first: a test whose first wait fails with
  the callback held, red by the cleanup blocking; then the gate is released at cleanup. The
  landed tests passed five of five on the head that landed; this row concerns the failure path
  only.

## Success Criteria

- [ ] The rule is in the QA gate and the gate is green on the tree it lands with.
- [ ] Both instances are fixed; the rule reports nothing on the tree.
- [ ] Each hole of Task 1.2 is either closed by its own unit or still pinned by its fixture.

## Delivery & Milestones

- The rule and its fixtures: topic `ci/lockwait-analyzer-27`.
- The engine delivery test: topic `ci/lockwait-fix-deliver-27`.
- The mail-in room test: topic `ci/lockwait-fix-mailinjoin-27`.
- Landing: a merge of the three topics.
