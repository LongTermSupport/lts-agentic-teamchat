# Plan 00035: teamsync clock waits by event

**Status**: Not Started
**Created**: 2026-12-27
**Owner**: dev
**Priority**: Medium

## Overview

One test of the member sync package waits for a timer of the verdict loop to be armed and a timer was
not seen armed within its 90 second bound: it failed once on the main branch's CI (on an arm runner)
and passed on the rerun of the same commit. Repeated 200 times alone on an unloaded machine it failed
9 times (4.5%), 5 at the wait inside the loop's early looks and 4 at the wait after them: on an
unloaded machine, so not only a slow runner; a race of the test and the loop. The test waits for a timer due at a given
time and then moves the clock; a step of that pair or of the loop that goes the other way round reads
as a missing timer. An earlier red of the announce test is claimed as a member of the family and has
no run named yet: Task 1.1 names the run (id and head) or the claim is dropped.

The root is not yet known, and two hypotheses stand. What the failed log shows is that the loop had
made eleven of its looks and the twelfth timer was not seen armed, and that the same log says the
kit announce was kept and posted again after a backoff because the meta room was not yet joined.
(1) A look released early by a join of any side room (`sideWake`) re-arms the loop's timer between the
test's wait and its move. (2) The join of the meta room is late or lost in the loop's own handling, so the loop's timer was
late, or never armed, because the loop was held up by the join, not by the clock: a possible defect
of the product, not only of the test. Task 1.1 separates them: whether the timer was late or never armed, and
what a join does to the loop's timer. The failure is reproduced first, then the class and the fix.

What the repeats show so far (5 second bound, 10 failures of 200, load 8 to 14, alone): in each, the
loop did not return to its clock for five real seconds after a look that fired or was released early,
and the only timer armed was the connection loop's one second backoff; in five the loop's own timer
had been armed and cancelled at the same instant. So the loop is held after a look, or its session
ended and the next one waits for the clock to move: a possible defect of the product or of how the
test moves the clock, not of the bound, and no longer or earlier move is the fix. If the dump shows
the session ended and the next one waiting for a move of the clock, the question is why the session
ended (a request deadline on the fake clock passing during a real round trip is made by the test, but
only if the log says so); the fix is then in the test only if the product's own behaviour on a
deadline is right, which a reader of the product code, not of the test, must say.

## Goals

- The failure reproduced by the one test repeated under load, seen red with a planted late arm.
- The class named from the reproduction, with a detector proved red on every instance in the package.
- Every wait of any test of the repository on a fake clock goes through one wait that names what it
  waits for and does not depend on the runner's speed. The rule: a wait is on an event (a timer armed
  for a stated time, or a join's release), never on elapsed time. The detector runs over the whole
  repository's tests, so the sweep and the fix are repository-wide, not one package's.
- The announce test, the first red of the family if a run is named for it, is reopened as an instance
  of the class and fixed with it, or the claim is dropped.
- A reproduction that stands even when luck does not give a failure.

## Non-Goals

- No change to the code under test is excluded: hypotheses (1) and (2) are product questions first,
  and a defect found in the loop is its own task with its own test first (Task 2.1 says which once
  the diagnosis is back).
- No raising of a bound, no longer sleep, no retry of a test: those keep the class.

## Tasks

### Phase 1: the reproduction

- [ ] ⬜ **Task 1.1**: Separate the two hypotheses and name the earlier announce red. Test-side
  aids are in the test files: the failure of a clock wait prints the state it saw (whether a timer
  is due, where the fake stands, the meta room's state and whether any loop holds a join channel,
  read without blocking so a held mutex is itself the state, and the fake's own record), which stays
  in the fix, as the rule says a test fails with the event's name and the state it saw; and the
  bound read from an environment variable. A goroutine dump (function names and file and line only,
  no values) is printed at the failed wait when a second variable is set, to name where the loop
  stands: whether its goroutine exists at all (a session that ended takes its verdict loop with it,
  and the next waits for the clock to move), or waits on a lock or a channel, and who holds it. A
  sampler of the changes since the wait began was taken out: the project's rules refuse a count of
  the fake's waiters and a wall-clock read in a test, and the kit's record replaces it. The dump and
  both variables are repro aids only, removed in the fix commit (a bound any environment can
  shorten makes a flaky suite; the fix is an event wait, no shortened or raised bound). The
  baseline stands: 9 of 200. The repeats wait for the kit fake's own record (each arm with its due
  time, each cancel, each advance, in order under the fake's lock, printed on a failed wait). Then
  repeat the one test with a 5 second bound, one job at a time on the coordinator's word, and write
  the rates here. Write which hypothesis the printed state and the record separate, from the order
  of arms and moves. To do in the fix commit: remove the dump and the repro variables. If a plant
  of a late arm is the only red, it shows the wait-and-move pair can be pulled
  apart, not that hypothesis (2) is false: the class and the fix stand either way and (2), if not
  excluded, is written down as open and not dropped by the non-goal. The earlier announce test's red
  is named by run id and head, or the claim is dropped.

  One sample from the forge, run 52082800110 on head 201f193e, the arm job, the test failing at its
  wait for a timer due 5s from now by the verdict loop, after 1m30s. The failed-wait print says:
  no such timer armed, the meta room in state joined, no loop holding a join channel, the fake at
  1h0m55s. The fake's record ends: at 1h0m55s a 30s timer armed at the sync call and cancelled, a
  5s timer armed by the verdict loop and cancelled, two timers due 1h1m0s and one due 1h1m5s
  cancelled, then a 1s timer armed at the backoff (teamsync.go, due 1h0m56s). That is the shape
  of a session that ended: its timers are cancelled and the backoff is armed in the same instant,
  and the test waits for a timer only the next session arms. What it does not show: the error
  that ended the session (the product kept none, which Task 2.2 adds). The team's own log in the
  same print says the kit announce was kept and posted again after a backoff with the meta room
  not joined yet; that is the announce's retry and not shown to be the error that ended the
  session. So this sample fits the shape and does not name the cause: the flake is not called
  explained or fixed from it. The same run's second failure,
  TestEveryHealthFieldReachesTheReportOrSaysWhyNot, was Task 2.2's own gap: the two new Health
  fields were in neither the report nor the table of fields with a reason; the table now says
  why not for each (kept in the health for a test to read; a team that stays unreached is shown
  down by the keeper's cause), and the rule test lives in another package, so the whole gate is
  the proof and not the package touched.

  The forge runs that failed, by run id: 52082800110 (head 201f193e): the report-field rule test
  on both jobs, the flake on the arm job; 52084789274 (head 18e5eaa7): the flake on one job and
  the wiring end-to-end test of an absent session on the other (its wait is a poll bounded by a
  real 30 s timer; the sender's status showed the receipt in state none; no cause is named for
  it, and it is not touched by this plan). Earlier heads of the two branches were red at the
  analyzers step, the sampler's findings, and on three at golangci. The flake, failed over total of
  the forge's attempts on the heads that reached the test step: 201f193e 1 of 1, 18e5eaa7 2 of 2
  (the first attempt and its re-run), 29b771d2 0 of 1, fa2cf13e 0 of 1, 4843526a 0 of 1, 91a6ea04
  1 of 1. Locally it fails about 1 run in 10, so a green run is the likelier outcome: nothing is
  called fixed or rarer from a green run. The failure on 91a6ea04 (run 52096975544) printed the
  session error: the same sync timeout text, the fake at 1h0m50s; the record ends with the verdict
  loop's 5 s timer armed and cancelled in the same fake instant, the 1 s backoff timer armed, and
  the 30 s and 15 s timers cancelled: the session ended in the instant after the loop armed its
  timer. It is one more failing instance of that order; the passes' side is the owed run.

  The flake by job, from the forge's job list of each run (the latest attempt of a re-run shows):
  the arm job on 201f193e (the amd64 job there failed the report-field rule test, not the flake);
  the amd64 job on the re-run of 18e5eaa7, on 91a6ea04 and on 38650edf, the arm job passing on
  those three; the first attempt of 18e5eaa7 had the flake on one job and the end-to-end test of an
  absent session on the other, and which is not kept here. So it is not one architecture. The
  main branch, read by name: the test arrived on main in a commit dated the 26th at 21:49Z, and
  from then main has 3 push runs of CI, all passing: 0 failed of 3 on this test. The runs of the
  26th and 27th before that commit are no sample of it: four of them failed, none naming this
  test (one the watchdog report test, three no failing test in the log), and a count of 28 that
  began at the start of the 26th, which an earlier note of this plan gave, counted runs from before
  the test existed and is withdrawn. The end-to-end test of an absent session failed once on main
  on the 24th. So main's own record of this test is 3 runs, a hint and no control; the dispatched
  control below is the fair one.

  The 200-run on a build with the failed-wait print carrying the session error: 183 pass, 17
  fail. In 17 of 17 failures the session error is the same text, the sync request timing out. The
  fake clock stood at 1h0m45s in 3 failures, 1h0m50s in 8 and 1h0m55s in 6, and in each the
  backoff's 1 s timer was armed at that instant: the session had ended; that the verdict loop,
  which is taken to belong to the session, ended with it is the hypothesis below, and no line of
  code is cited here that ties the loop's life to the session. The request deadline of 45 s (the
  sync's) fired in all 17 failures and in 180 of the 183 passes, and one of 15 s fired in 12 of
  the 17: the fire does not separate a failure from a pass and is not the cause. Not read: what a
  pass does after that fire. A pass printed no record, so whether its session also ends, and what
  follows the end, is unread; the next repeat prints, for every run and only with the dump
  variable set, the run line, at most 40 events from the first 45 s fire, and the session error,
  aid code only, on the coordinator's word, with its test written first and the whole gate on its
  head before a reader reads it. The new record's test was seen red only as a compile error (the
  record did not exist): its green and three planted faults (the tail unbounded, the session error
  dropped, the record printed without the variable) are owed after the local gate. For the last,
  the variable check is held by a test; the two callers' use of it is read in the diff and not
  tested, since a caller that registered the cleanup unconditionally would not fail that test.
  The class is not named from this. The three passes where the 45 s deadline did not fire are no
  control (their session never ended); the control is a pass in which it fired, beside a failure,
  at the same step. The hypothesis the next record can contradict: the
  verdict loop dies with the session, the session ends at the 45 s fire, and the test's wait for the
  next verdict timer comes after that end, with the backoff held until the test moves the clock,
  which it only does after the wait. It predicts that in a failure the order is session end, the
  backoff's 1 s timer armed, then the wait for the verdict timer; and that in a pass in which the
  deadline fired the wait for the verdict timer was met before the end, or the next session's
  verdict timer was armed before the wait. A pass whose record shows the failure's order falsifies
  it.

  The dump-on 200-run on head 0f960899, one niced process: 185 pass, 15 fail; every run printed its
  record. Read by counts, as data. In every failure the session error is the sync timing out. In 179
  of the 185 passes the record has the same session error and the same shape up to the end: the
  1 s backoff armed (teamsync.go:454), the verdict loop's timer armed and cancelled in that
  instant; then the fake is advanced, the backoff fires, and the next session arms the verdict
  timer. So the session end is in 180 of the 185 passes too and is not by itself the failure. The
  end is at the fake's 1h0m55s in all 180 passes that have a backoff; in the failures it is at
  1h0m45s in 1, 1h0m50s in 5 and 1h0m55s in 9. The failure's order (end, backoff armed, no
  verdict timer, no fire) occurred in no pass, so the hypothesis above is not falsified. The 180
  passes with a backoff are 179 whose
  session error is the sync timing out and one whose error is a different request timing out (the
  read of the room's roster state, the same kind of timeout); the other five passes show no
  session error and no backoff.

  What the code read says, labelled as a reading of the test and the loop. The test advances the
  fake clock to the 55 s of its settle in steps of one look (5 s), waiting before each step for the
  verdict loop's timer; the request deadline of 45 s lies inside that span; so the session whose
  sync the test's fake server does not answer ends inside the test, at the fake's 45 s fire or
  after it as the goroutine runs, and each wait of the test after that is a race against the end.
  The tie of the loop to the session is read in two links. First: `startReceipts` (receipts.go)
  starts the receipt loops, the verdict loop among them (only when a verdict source is configured;
  with no receipts it returns a no-op), and returns a stop that cancels their context and waits
  for them; the test's verdict team is built with both (verdicts_test.go, `startVerdictTeam`).
  Second: the session function defers that stop just before its poll (session.go,
  `defer s.startReceipts(ctx)()`), so the stop runs when the session function returns, which is
  the end of the session that `Run` takes to the backoff (read in teamsync.go, in `Run`'s loop:
  `t.session` returns, then the switch's default case calls `t.backoff`). Not read: why the end
  lands at 45 or 50 s in 6 of 15 failures and at 55 s in every pass that has a backoff (180); and
  whether a session can end by a request timing out on a return before that line, where no
  verdict loop has started. No class is named before that is read.

  Dispatched on the forge by workflow_dispatch of the existing CI workflow, by run id, side by
  side (the dispatch ref of the topic: head 1c77791b for run 52100708445 and 0f960899 for every
  topic run after it, the two differing in the plan text only, so the code and the aid code are the
  same in all; main c14db636 for every main run); failing test and job named: pair 1,
  main 52100704818 pass, topic 52100708445 the flaky test, amd64 job; pair 2, main 52103335067
  TestAFloorThatCannotBeFoundIsAHealthFaultUntilItIs, amd64 job, its log naming the same sync
  timeout, topic 52103338411 pass; pair 3, main 52105103047 pass, topic 52105106313 the flaky
  test, arm job; pair 4, main 52110217379 TestTheAnnounceIsPostedAgainEachPeriod, arm job, its log
  with no sync-timeout line, topic 52110220647 pass. The flaky test failed on 0 of 4 dispatched
  runs of main and 2 of 4 of the topic; another teamsync test failed on 2 of 4 of main. Sides
  are run to 6 each before this is read as more than "main fails too": the class is not the
  topic's change alone.

  Pairs 5 and 6, the same way: pair 5, main 52113313392 pass, topic 52113317016 pass; pair 6, main
  52117383703 pass, topic 52117387259 the flaky test on both jobs (amd64 and arm), a sync timeout
  in the log. Over the six pairs the flaky test failed on 0 of 6 runs of main and 3 of 6 of the
  topic (52100708445, 52105106313, 52117387259); another teamsync test failed on 2 of 6 of main
  (52103335067, 52110217379). Six runs a side is a hint of a difference, not a rate; the control
  with only the aid code reverted is still owed, and no cause is named from these counts.

  The aid code's checks, in a scratch clone of 0f960899 with one niced process at a time: the two
  record tests pass; with the tail unbounded the record test fails on its 150-event row
  (clockwait_test.go:493); with the session error text dropped it fails on its planted-error row
  (clockwait_test.go:478); each fault was reverted and the clone equals the commit. The third fault
  (the record registered without the variable) is held by the dumpAsked test; its two callers'
  use is read in the diff, not tested.

  The topic differs from main in three things: the kit's v0.19.0 (go.mod, go.sum), Task 2.2's
  product change and its tests, and the aid code. The first control, C1 (branch
  ci/ctl-topic-noaid-27, head 8f66fc03, parent 6ee978ef), is the topic with three test files
  restored to main's blobs, byte for byte: the aid code is gone and the kit bump and Task 2.2 stay.
  The cut removes only print and repro code: the wait helper `awaitDueWithin` has the same body
  on both, `awaitDue` differs only in what it prints on a failure, and the bound is 90 s on both
  when the environment variable is unset. Two limits, read from the cut and not shown to matter: C1
  also removes 8 tests of the package, so its run has fewer tests and another timing; and the
  topic's change of `clockWaitBound` from a constant to a variable read from the environment is
  part of what C1 reverts.

  C1's six dispatched runs of the existing CI workflow, by run id and test: 52120492134 pass;
  52120495655 the flaky test, amd64; 52132084612 the flaky test, both jobs;
  52132088340 TestTheAnnounceIsPostedAgainEachPeriod, amd64; 52133903042 the flaky test, amd64;
  52133906388 the package's watchdog ending TestABacklogDeeperThanOnePassReadsStillDrainsInOrder
  after 5 minutes, amd64. So C1 failed on 5 of 6 runs and the flaky test on 3 of 6; main failed on
  2 of 6, another test and not the flaky one in these six; the topic on 3 of 6. Kind of each red,
  read from the logs: 52120495655, 52132084612, 52133903042 and 52132088340 each fail an
  assertion, the named test's own refusal at its 90 s bound (90.1 to 90.3 s); 52133906388 is a
  hang: no test failed, the package's watchdog ended the run after 5 minutes. That test is
  mailintake_test.go:523 on main, so it runs in every run of every branch; it is not folded into
  "wait tests" until its code is read. Extra runs, named so and not
  counted in the six: the push runs of the same head, 52120364532 pass and 52120364628 pass
  (unpaired, no main run beside them), and two dispatches made beyond the six by mistake,
  52135668313 pass and 52135672293 the flaky test, amd64. Six runs a side cannot tell these
  apart or together. What the counts do show: dropping the aid code does not make the topic green,
  so the aid code is not the cause of the flaky test. What is suspected and not shown: that these
  are wait tests under the forge's timing; no timing was measured. The next fact is the second
  control, C2a, main with only the kit bump.

  The second control, C2a (branch ci/ctl-main-kit-27, head da3c4b71, parent main c14db636), is
  main with only go.mod's kit line (v0.18.0 to v0.19.0) and go.sum's two lines, the same lines
  as the topic's. Its six dispatched runs, by id and kind: 52138163016 pass; 52138167165 pass;
  52141797308 pass; 52139851717 the flaky test, an assertion at 90.12 s, arm job;
  52139855208 the flaky test, an assertion at 90.14 s, arm job; 52141800722 a hang, the
  package's watchdog ending TestABacklogDeeperThanOnePassReadsStillDrainsInOrder after 5
  minutes, amd64 job. The push run of the same head, 52138012438, passed (extra, unpaired).
  Per branch, six dispatches each: main red 2 of 6, the flaky test 0 of 6; the topic red 3 of 6,
  the flaky test 3 of 6; C1 red 5 of 6, the flaky test 3 of 6, one hang; C2a red 3 of 6, the
  flaky test 2 of 6, one hang. What the counts show: main with only the kit bump fails the flaky
  test and shows the hang, so Task 2.2's product change is not needed for either, and the kit's
  v0.19.0 is the one difference that C2a, C1 and the topic share. What they do not show: that the
  kit is the cause. Six runs a side, no timing measured, and main's 0 of 6 may be luck; the cause
  stays suspected.

  A read of the kit's diff, v0.18.0 to v0.19.0: in the fake clock it only adds a record of the
  last 256 events, written under locks the fake already held; which timer fires next, the order
  of timers, the lock order and when a timer function runs are unchanged. That makes the clock
  itself a less likely cause. The kit's two test-support packages changed
  only in how errors are reported and in one read seam, with no wait, sleep, signal or process
  end different; by a search, not a trace, the teamsync tests that were opened do not import
  them. So the live alternatives are luck in main's 0 of 6, or a path of the bump that this
  search did not find.

  What the next runs would mean, written after the first of them was dispatched and before any
  was read: six more runs of main and six more of C2a, one each side per pair so both run alike
  in time; the first of the six more of C2a is run 52143906547 and of main 52143910774. Over
  the 12 runs a side (the six read and the six new), F(main) and F(C2a) are the counts of runs
  that failed the flaky test, and the gap is |F(C2a) - F(main)|, whichever side is higher. A gap
  of 1 or less: the sides are not told apart, which may mean main's 0 of 6 was luck, and the
  bump is not shown to matter. A gap of 4 or more: the sides differ. With C2a higher, the bump
  or its source matters, and the other changed kit files that this repository uses are read
  next; with main higher, that is not explained and more runs are made. A gap of 2 or 3: not
  separated, more runs. F counts the flaky test only; the red totals and the hang counts of each
  side are written beside it as read, outside the rule, so the other reds are not lost. These
  thresholds are a choice made before the runs, not a test with a stated power: twelve runs a
  side cannot tell a rate of 0 from 1 in 6 with confidence. The rule was widened from C2a above
  main to the absolute gap, and the paragraph reflowed, before any result of the six new runs
  was read. The push run of each head stays an extra, outside these counts.

  The six new runs a side, dispatched one a side per pair together, by run id (C2a, main):
  pair 1 52143906547 pass, 52143910774 pass; pair 2 52144481285 a hang (the watchdog ending
  TestAMailInRoomWhosePowerLevelsAreBrokenIsNeverFoundJoined after 5 minutes, arm job),
  52144485084 the flaky test (90.10 s, amd64); pair 3 52145609152 the flaky test on both jobs
  (90.11 s and 90.16 s) and TestClaudeStopBlocks (2.31 s), 52145612848 the flaky test (90.15 s,
  arm); pairs 4, 5 and 6: 52146298559, 52146301821, 52147230477, 52147234278, 52148160582 and
  52148163995 all pass. Over twelve a side: F(main) 2, F(C2a) 3, a gap of 1: not told apart,
  which may mean main's first six showing 0 was luck, and the bump is not shown to matter.
  Beside it, outside the rule: red totals main 4 of 12 and C2a 5 of 12; hangs main 0 and C2a
  2 (the backlog test, and the broken-power-levels test); the other reds of main are two in its
  first six, a health-fault test and the announce test; C2a's other red is TestClaudeStopBlocks
  once. What this shows: the flaky test fails on main's own head, so the kit bump and Task 2.2
  are not needed for it, and are not shown to add to it. What stays suspected, not shown: that
  teamsync wait tests fail on the forge's timing on every head. The flaky test's counts by head
  are main 2 of 12, C2a 3 of 12, the topic 3 of 6 and C1 3 of 6; at these sizes the heads are
  not told apart.

  Two rates are named apart and one does not stand for the other: the flaky test alone failed
  2 of 12 dispatches of main and 3 of 12 of C2a; any red failed 4 of 12 of main and 5 of 12 of
  C2a. A scheduled run, a third kind of sample outside the rule and outside these counts,
  51938241869 on an earlier main (e3e2c216, many commits behind main now), failed on a hang: the
  watchdog ending TestTheAnnounceIsPostedAgainEachPeriod at 300 s, amd64 job.

  What the code read adds, read and not run, as readings: the project rule
  `project_test_wait_unbounded` exists and flags only a call of Done on `t.Context()`; the
  package `testwait` bounds a wait at its `Budget` (300 s), and the teamsync world's watchdog is
  also 300 s and starts with the test, so a wait that takes its whole Budget can end only at the
  watchdog and never by its own name: a bound not shorter than the limit above it. That is the
  shape of the announce test, whose wait takes the Budget, and of the backlog test, whose drain
  takes it too. That equality is a fact of the teamsync world: of the 53 uses of
  `testwait.Done`, 42 are in teamsync tests, and the 11 elsewhere have a package limit above
  their bound; the three direct uses of the Budget are all in teamsync tests. `leakcheck.Poll`
  has 27 uses and no time bound; it gives up only when every other goroutine is blocked, and
  the kit says a world with a goroutine in the network poller, as the teamsync world has, is
  never idle, so there a Poll can end only at the watchdog: a second shape of wait. Which hang
  has which shape is read from the test's code and the dump of its run, not from the failure
  text. The announce test's wait is the Budget wait of `announceLands`, and its dump shows the
  team in its backoff hold while the test waits with the clock still: the shape suspected for
  the flaky test, not shown. The backlog test's is the drain loop bounded by `mailDrainBudget`,
  which advances the clock every round, so it is not that shape, and why its drain stopped is
  not shown. The power-levels test's two `leakcheck.Poll` calls are a wait the dump shows is a
  deadlock in the test, a lock the test holds across its wait while the callback the product
  makes needs it: a separate cause with no clock in it, which no bound would explain. In the
  records of the 200-run, a failure ends with the verdict loop cancelled with its session, the
  1 s backoff hold armed, no verdict timer and no fire, and the test in its wait; a pass has the
  session end at 55 s, where the next 5 s advance carries the backoff hold with it. That matches
  a wait whose event needs an advance of the clock that only the waiting test makes. It is
  suspected, not shown: why the session ends at 45 s or 50 s in some runs and at 55 s in others
  is a race in real time that is not read.

  Root problem and what stops it coming back are written after this task, from its result.

### Phase 2: the class and the fix

A cause is called suspected until the detector for it is red on the defect; the plan and every
message of this work say "suspected" for it and say "shown" only after that.

- [ ] ⬜ **Task 2.1**: The class and its hazard named from Task 1.1; a detector red on the instances
  (the plan 00033 shape) over the whole repository's tests, the sweep of every instance (the end-to-end
  and mail tests of the same job that ran for a minute are looked at first), then the fix, each test
  first. The rule is written to say what a test does when the event never comes: it fails at once
  with the event's name and the state it saw, not after a wall bound; and the detector reads for a
  wall bound on a fake-clock wait, since a detector for elapsed time with no such definition is a
  list of names.
- [ ] ⬜ **Task 2.6**: A wait's bound is shorter than the limit above it. Two parts, each test
  first, nothing built before both readers read this text. (a) The teamsync world's watchdog is
  derived from `testwait.Budget`, the one definition in the lower package, as `Budget` plus a
  margin, and a test reads both values and is red on a plant that makes them equal; the margin
  is any value above zero (a wait starts after its test, so any margin puts the named failure
  first), and the cost is named: a real hang shows a margin later. The claim is the teamsync
  world's, not the 56 sites'. (b) The 27 uses of `leakcheck.Poll` (no use of `PollSeen` in
  this repository), 10 of them in teamsync tests, whose world has a listener and so is never
  idle: the other 17 are counted by world, listener or none, before the kit's default is fixed.
  The bound they lack is given in the kit, in `Poll` and `PollSeen`, where the give-up test
  cannot fire: the kit gives a named default with its own stated reason and a parameter form,
  and this repository passes a bound derived from `testwait.Budget`; that the bound is below the
  watchdog is held by part (a)'s test on this side, since the kit cannot read this repository's
  constants. It is the kit's own task, test first with a planted never-true condition on a world
  with a goroutine in the network poller, and this repository takes it only through a released
  version. Until then nothing here is built for it, and no allowlist or per-site opt-out is
  written. A bound only names a hang; no hang counts as fixed when it becomes a named failure,
  and why the event did not come stays Task 2.1's.
- [ ] ⬜ **Task 2.7**: The mail-in room test that deadlocks on its own lock is Plan 00037's
  (Tasks 2.2 and 3.1); it has no text here.
- [ ] ⬜ **Task 2.8**: The backlog test that was still running at the watchdog. Read from the
  dump of a hanging run, not explained: the drain loop advances the clock every round and was
  still in it at the end, and the team's loop was in a long poll, not in a hold. It gets a
  record, not a guess: the next failing run's dump, with the drain's progress counters named
  here, read on the forge only; no cause and no fix is claimed until a dump or a test shows one.
  Task 2.6(a)'s bound would name this hang and not explain it.
- [ ] ⬜ **Task 2.9**: The announce test's hang. Read from the dump of a hanging run: the team's
  session had ended and its loop was in its backoff hold while the test waited with the clock
  still, the end state of the flaky test's records. It joins that class's reading, suspected,
  and becomes one unit with Task 2.1 only if the probe's run shows the shape; until then it is
  a separate reading with its own dump lines.
- [ ] ⬜ **Task 2.2**: A session that ends says why. The connection loop keeps the last session
  error and its time in the member's health, so a test can read why a session ended; an operator's
  surface for it (the status or the report) is not built here and is a named open task, Task 2.4,
  since the report's field table now says why not; there is no new log line for every transient failure. Its own test first: a session that ends on a
  planted error shows that error and its time, and a quiet run shows none. It is its own unit after
  the request record and the repeat that names the error, which named none: a 200-run on 509102e7
  failed in 19 of its 200 runs (the count of that run's log, not committed) and the product kept no
  session error to read. Written on `ci/clockwait-session-error-27`: `Health.SessionErr` and
  `SessionErrAtMS`, set by `Team.noteSessionEnd` after each session that ends on an error, and left
  as they were by a session that ends with no error, a cancelled run, a removed team or an asked
  restart. Shown: red without the call, green with it, for a failed session and a quiet run; a
  table test over the four sessions that set nothing, green, and red on its own row alone when
  that row's condition is dropped from `noteSessionEnd` (four plants, each reverted); the package
  green and the scoped lint passed. Still to do: one 200-run that reads the error by name at the
  failed wait.
- [ ] ⬜ **Task 2.3**: A later failure of the same test: after the wait for the timer passes, the
  one unreadable verdict is not in the meta room within the test's own wait (one of seventeen in the
  repeat with the goroutine dump). Whether it is the same ended session is read from the request
  record before it is judged; it is not taken to be the same until then.
- [ ] ⬜ **Task 2.4**: An operator reads why a session ended. A surface carries the last session
  error and its time (the status, or a field of the keeper's report with its cause text names only,
  no value, token or header), with its own test first and the report's field table updated to carry
  it instead of saying why not. Open, and decided by the owner of the report's shape before it is
  built; until then only a test reads the field.
- [ ] ⬜ **Task 2.5**: The matrix error text carries no query value by construction (its type has
  no query field and its doc says the path is as sent, never the query); a row of the matrix
  package's tests that plants a query value and shows it absent from the error's text holds that.
  Open, its own small unit, not this plan's fix; the failed-wait print prints that text. Its
  trigger: the next change to the matrix package's tests, or the removal of this plan's print.

### Phase 3: wait-tests that stall on the gate

Two teamsync tests fail the gate on a sha that no change of ours touched, and they are two
defects until a run shows one cause. Neither fix is claimed to cover the other. Each task is its
own fixture first, seen red by run id, its cause suspected until a dump or a record shows it,
then the fix, then a plant. The rule of Plan 00037 passed its analyzers step in every job run of
the tree that carried these two failures (run 52181481703, both attempts, both architectures);
that is all this plan says of it.

- [ ] ⬜ **Task 3.1**: `TestAFileThatStaysUnreadableIsPostedAsUnreadable` fails at 90 s. Red on
  main's own sha: runs 52145612848 (arm job) and 52144485084 (amd64 job); green on the same sha:
  52148163995, 52147234278, 52143910774; red on both architectures in the first attempt of
  52181481703, in a tree that does not touch this test. The 90 s is the budget of a wait that
  ended, not a stall to the watchdog, so there is no goroutine dump: the record to look for is
  the failed-wait lines in those logs.
  Cause suspected, not shown. Fixture first, then the fix; the unit is this test alone.

  What is shown: in the red runs the session ended on the sync request's own limit (45 s on the
  fake clock: a 30 s hold plus 15 s of grace, `matrix/client.go:473-485`), and the test's looks
  had moved the fake clock past it. The join was read and is closed as a cause: the meta room
  was joined in those runs. Not shown: why the sync had no answer by then (the runner's speed
  against the looks of 5 s is suspected only).

  The defect is read on the driver's side: the limit ends the session by the code's own rule,
  and the test moved the clock past a request in flight. A held-sync run on the real server was
  tried and dropped: it was red on one architecture and green on the other, so it proved
  nothing. The unit is: one function, `deadlineAhead`, that names the request deadline a look
  would fire, tested on synthetic records (`clockdrive_test.go`); the helper that moves the
  clock by looks, and is the one place a test moves the clock by looks.

  Tried and dropped, so it is not added again: a rule that, when the record cannot tell which
  of two timers armed at one due fired or was cancelled, names the deadline. It deadlocks. The
  verdict loop's next timer falls at the same due as an earlier, already cancelled request
  limit at every look, and only the look ends the verdict timer, so the wait named a deadline
  that was no request and could not end except by the advance it blocked (runs 52195413248 and
  52198000357: five verdict tests failed at look 2 on both architectures, the record in the
  log). The record carries no site on a cancel or a fire, so timers cannot tell armed-and-ended
  from armed-and-live.

  Also tried and dropped: a count of the requests in flight on the fake homeserver, with the
  look waiting until the count is 0 while a client deadline lies in reach. The team's own sync
  is held by the fake homeserver on the fake clock, so a request is in flight all the time and
  the count is never 0; the wait could end only by the advance it blocked (run 52205183854,
  arm job 161435968621 and amd64 job 161435968651: the three tests that must pass failed at
  look 2, the record in the log). Count and record together could not tell a live request
  deadline from the verdict loop's timer at a shared due.

  The way that remains is the kit's record with the arming site on each cancel and fire line
  (kit v0.22.0). Order: the unit that takes the bump alone (landed on main), then the parser
  unit, then the unit of the kit's known lines, then the pairing. The parser unit reads the new
  form only; a line of the old form and a timer line of no known form are each refused by name
  with their own tests; red run 52215930956, plants each red by their own test (runs
  52223426784, 52223483506, 52223527098). The known-lines unit reads only the six forms the kit
  prints (`clock/fake.go`, `event.String`, lines 376 to 388 of v0.22.0) and refuses any other by
  name; red run 52226778392, green run 52228959564, plants 52231269544 and 52231313237. Neither
  unit lands alone. The pairing is a design ruled on in writing before any helper code, by
  fixtures red first:

  - A timer armed at a client site and not ended is a request deadline, counted per site and
    due as armed minus ended, so two requests from one site at one due count two and one
    cancel leaves one.
  - The verdict loop's timer is never a request deadline though it shares a due.
  - A request deadline beyond the look is no hazard; within the look it is; ended, by a
    cancel or a fire, it is not.
  - The record holds the last 256 events: a cancel or a fire whose arm is not in the record,
    or a record whose first event is a cut, is refused by name, never counted as zero.
  - The held sync's 45 s limit, with its limit beyond the look, gives no wait.

  That the first failure of the no-reading test was caused by this is not shown. What the
  record of run 52218904159 (amd64 job 161479984465) shows, in the 43 lines of that one
  test: at the due the look names, 9 arms and 9 ends from the client site, one arm from the
  verdict loop's site with no end, and the one request in flight is the held sync with a later
  due. Read by due alone that is 10 armed and 9 ended, so the look names the verdict timer as a
  request deadline. The limits of that reading: 43 lines of one run on one architecture, the
  arm64 job of that run was never read, and the 256 event window is not seen.

  What the runs do show is the defect: pairing by due alone names the verdict loop's timer as a
  request deadline. The fixture of the held sync at its later due, balanced client pairs and
  one verdict loop arm at the due of the look was red before the code on the amd64 job (run
  52234359757; the arm job was cut by the timeout) and is green with the pairing on both
  architectures (run 52237075849, both attempts). With the pairing put back to due alone, the
  fixture is red on both architectures and the no-reading test, both subtests, is red on both
  (run 52240873266); with the pairing restored it is green. The first failure of the
  no-reading test is consistent with that defect; it is not said to be caused by it.

  The wait no longer returns early on a count: the count is gone, and the wait reads the record
  on every poll, so a record that cannot be read fails the look by name. One test outside this
  unit, `TestADMIN1TheDefaultCheckRefusesAServerOutsideTheUnit` (`internal/ctl`, which reads
  the host's connection table and does not import any package this unit changes), failed on
  both architectures in the first attempt of run 52237075849 and on the arm job of runs
  52240820385 and 52243427293; it passed on both in the second attempt of 52237075849 and on
  the amd64 job of the other two; its cause is unproven, and the branch is not called clean
  while it can fail. The acceptance is
  as given below, unchanged: the no-reading test (both subtests) and the unreadable-file test
  go green by the pairing, on both architectures. The pass of the no-reading test on the head
  before the kit bump is not read as evidence that the test was sound: why it passed there is
  not shown.

  The in-flight count of the dropped road (the server's counter, its gate fixtures, the wait
  on it, the refusal of a long look) goes whole in the unit that adds the pairing: nothing of
  that road lands. The acceptance is the three tests that are not red by design (the 90 s
  test, the settle test, the no-reading test) green on both architectures with their bodies
  unchanged; the two tests that want the session to end by the client's own limit go through
  their own units, each naming the deadline it expects.

  The check that no test moves the clock another way is a test of the package's test files
  (parsed, not run): an advance of the fake clock inside a loop, outside the helper, fails by
  naming file and line. Its property, in one sentence: any advance of the fake clock in a loop
  outside the driver can pass the limit of a request in flight, because the driver is where the
  armed limits are known. The check is specified and tested on source here (red by run id
  52191224791\) and is not run over the package's test files in this unit: the package holds 30
  such sites (Task 3.3), so it is wired into the gate in the unit of Task 3.3 that takes the last
  one through the driver, with no baseline list and no exemption. Until then the hazard is open
  at those sites and nothing is declared clean. This unit takes the verdict loop's looks (this
  task) and the announce loop (Task 3.2) through the driver.

  Expected red lines in this branch's runs, so a reader does not take them for this task's:
  `TestTheLooksOfTheVerdictLoopCarryOnIntoTheNextSession` and
  `TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed` (Tasks 2.1 and 2.2,
  red by design), the 90 s test above and Task 3.2's test. Only
  `TestALookNamesTheRequestDeadlineItWouldFire` belongs to this unit, red on both architectures
  in run 52189363680 until the function is written.

  Data since: `TestAFileThatStaysUnreadableIsPostedAsUnreadable` was green on both architectures
  in main's push run 52346165468 and in the five attempts of run 52335933093, and red at 90 s on
  the arm job of run 52349721241 (job 161914042667), on a tree that differs from main only in
  the 17 files of the lockwait landing branch; the amd job of that run was green. It was red on
  both architectures in run 52289835775 (jobs 161710469023 and 161710469061). Cause not shown.

  The looks now wait for the homeserver to hold the member's sync.
  `TestALookWaitsForTheHomeserverToHoldTheMembersSync` was red on both architectures without the
  wait (run 52629003303) and green with it (run 52630704004). The failed-wait record of job
  162847792939 is consistent with what that test reproduces; that it is the cause of every earlier
  red of the 90 s test is not shown, so the task stays open.

- [ ] ⬜ **Task 3.2**: `TestTheAnnounceIsPostedAgainEachPeriod` stalls to the five-minute
  watchdog. Seen in the second attempt of run 52181481703 (amd64 job 161365506514, passed on the
  arm job) and in Task 2.9's earlier runs. The watchdog's dump of that run, read as lines and not
  as a cause: the test goroutine waits in `announceLands`'s wait (`announce_test.go:86`, called
  from `:160`) and the test's own reader goroutine of waits and polls (`:145`) is in its
  select; the team's loop is in its select at `teamsync.go:444`, the hold that follows a
  session's end, called from `teamsync.go:351`. That matches Task 2.9's reading and is not a
  cause: cause suspected until a fixture is red on it. Fixture first, then the fix; the unit is
  this test alone, and it does not claim to cover Task 3.1.

  New data, no cause: the test failed once by name on the arm64 job of run 52566486976 (job
  162647113233), the merge that landed the lock-across-wait rule, after its own two-minute wait:
  four announce posts were waited for and three were seen, the third health's session error was
  that the homeserver did not answer a room-state read in time, and the team's log held the
  connection dropped and the session started again after a freeze or suspend. The same job passed
  on a rerun of that one job (job 162655018604); the failed attempt stays on record. The five
  earlier push runs of main carried none of these lines. The test is not proven sound; it failed
  once on that merge by a homeserver session error.

  Second data point, no cause: on the push run of the merge that put the daemon's deployed files
  on main (run 52581523849, a change with no Go file), the arm64 job (162699482938) failed by two
  tests at the 90 s bound, this test (90.13 s) and
  `TestAFileThatStaysUnreadableIsPostedAsUnreadable` (90.09 s); a rerun of that job alone passed
  (job 162708600951). Both goroutine listings are in
  [PUSH-RUN-RED-LISTINGS.md](PUSH-RUN-RED-LISTINGS.md). The test is not proven sound; it failed
  on the arm64 job by two named tests on that push run.

- [ ] ⬜ **Task 3.3**: sweep of the loops that advance the fake clock outside the driver. Order:
  after Tasks 3.1 and 3.2 are fixed on main and the lock-across-wait landing is on main. The
  check of Task 3.1, read at its widest (every advance in a loop outside the driver), printed 30
  sites in run 52192904694 (both architectures): `announce_test.go:96 :114 :159`,
  `builder_test.go:351`, `fence_test.go:54 :65 :89`, `mailintake_test.go:284 :297 :394 :462`,
  `mailintake_test.go:483 :678 :852 :860 :862 :864 :929`, `receipts_test.go:392`,
  `relay_test.go:175`,
  `reports_test.go:201`, `resend_test.go:32`, `run_test.go:165 :199 :234 :272 :318`,
  `verdicts_test.go:112 :124 :161`. The check is general, not keyed to any name; Tasks 3.1 and 3.2
  take their own sites through the driver, and the rest are this row's. Each site is classified
  by reading as
  "nothing in flight, shown by" what shows it, or "a request can be in flight": its own unit,
  fixture first. A site not yet read is open, not passed over, and no site is exempted by a
  list.

  Classification by line, read from the code and not shown by a run. What the client does:
  every request arms a limit on the clock it was built with (`matrix/client.go:425`), a sync's
  limit being 45 s. What a loop needs to be a hazard: a request of the team in flight while the
  clock steps, with the steps together reaching that limit. A recorded wait of one loop (the
  engine's backoff hold) says that loop is parked and says nothing of the team's other loops,
  which run requests on the same clock, so no site below is shown to have nothing in flight:

  - Step a constant of the test:

    - `announce_test.go:96` (1 s) and `:114` (30 s).
    - `announce_test.go:159` (10 minutes, a single step past every limit): Task 3.2's loop.
    - `mailintake_test.go:284 :297 :394 :462 :483 :678` (5 s each).
    - `mailintake_test.go:852 :860 :862 :864` (1 s each, four steps) and `:929` (30 s).
    - `verdicts_test.go:112 :124 :161` (5 s): the verdict loop's looks, Task 3.1's.

    In flight: possible at each, open until a fixture is red on it.

  - Step taken from a wait the code under test recorded (at most 30 s, the backoff cap):
    `builder_test.go:351`, `fence_test.go:54 :65 :89`, `receipts_test.go:392`,
    `relay_test.go:175`, `reports_test.go:201`, `resend_test.go:32`,
    `run_test.go:165 :199 :234 :272 :318`. In flight: not shown to be none, open. Each of these
    advances to the timer the loop armed, not past it; whether another request's limit lies
    between is the open question.

  So no site is classified "nothing in flight", and the sweep is every site above, as units
  with a fixture first, in the order a run shows one of them red.

  A second class belongs to this row's detector: an advance of the fake clock in a test that is
  not preceded by the wait for the timer it is meant to fire (a single advance, not a loop). Its
  first known instance is `TestQX3AQueuedQuestionWaitsForTheIndexAndIsDroppedWhenItsNumberIsTaken`
  (Plan 00037 Task 3.3), which waits on the count of a check and advances before the hold that
  follows the check is armed; the instance is fixed ahead of the detector, and the detector's
  first case is that test's shape, flagged before its fix and passing after it, with the new test
  of Plan 00037 Task 3.3 as its fixture. Not yet written: the detector, and the sweep of the
  other single advances for the same shape; none is declared clean.

  The loop class is closed: every loop of the package's tests that moves the clock does so through
  a step that first waits for the requests in flight, and the check runs over the package's test
  files, reading the function given to `leakcheck.Poll` as a loop too (issue #223 was one of these
  sites). The check does not follow a call, so a loop that reaches an advance through a function
  is not named. The single-advance class above stays open.

- [ ] ⬜ **Task 3.4**: `TestTheCatchUpStopsAtMailTheStoreHolds` ran to the world's watchdog on the
  arm job of run 52271103922 (job 161648140238): "panic: TestTheCatchUpStopsAtMailTheStoreHolds:
  still running after 5m0s, a wait for an event that did not come" (log line 1902), the package
  ending "FAIL ... internal/member/teamsync 307.470s". The dump shows goroutines in
  `Team.sideLoop` (`siderooms.go:163`, four minutes) and `sess.watchFilter` (`questions.go:778`).
  The test is in mail code that run's change did not touch, and the package ran green on the arm
  job of runs 52268235615 and 52269690257. Cause: not shown, and none is named until a dump or a
  record shows it. It becomes a unit with its fixture red by run id first, then the fix and a plant.
  The failure of `TestADMIN1TheDefaultCheckRefusesAServerOutsideTheUnit` named in Task 2.1 (run
  52237075849, first attempt) is the other arm-only failure of this kind that is unexplained; the
  two are tracked together here, and neither is called a flake.

- What each verdict-session test pins, read from plants by run id (the held-sync helper is in
  `internal/member/teamsync/verdictsession_test.go`). The first test,
  `TestTheLooksOfTheVerdictLoopCarryOnIntoTheNextSession`, pins the held sync (run 52271103922)
  and the gate opened after the session's end (run 52276332686), both architectures. The second,
  `TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed`, pins the held sync
  (run 52271103922) and does not pin an unopened gate (green in run 52276332686). The wait for the
  backoff hold before the clock moves through it is a proof by reading only: with it dropped both
  tests stayed green on both architectures (run 52281343861).

- Landing order of the Task 3.1 units (read from the branch's history, proposed, no landing branch
  cut before it is read). One landing branch only. No unit lands alone: the parser unit, the unit
  of the kit's known lines and the pairing unit each leave the two tests that were red by design
  (`TestTheLooksOfTheVerdictLoopCarryOnIntoTheNextSession` and
  `TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed`, red at the
  branch's merge of main in run 52264891546) red until the held-sync helper is in. The order is
  the parser unit, the known-lines unit, the pairing unit, then the helper commits with their
  plants and reverts, so that no head of the landing branch before the helper's last commit is
  offered as a landing head. The branch's revert commits are tree-equal to the commit they
  follow, each read by whole-tree difference. The first head offered is the one where both
  designed-red tests have run green on both architectures. Production code on the branch is in
  two commits only, `568bd825` (`internal/member/team/team.go` and
  `internal/member/teamsync/teamsync.go`: the member keeps the error that ended its last session
  and its time) and `f07f2adb`
  (`internal/member/team/team.go`); every other commit changes tests, the plan or the journal. What
  turns the two designed-red tests green is the helper commit `58b5ef70` alone (run 52268235615,
  both architectures, no production change), so the production commits are not what makes them
  pass. Risks to the landing run: the arm-only hang of Task 3.4 and the arm-only failure named in
  Task 2.1 are both unexplained, so a red arm job on the landing head is read by its own lines and
  is not assumed to be either; neither is called a flake.

- Task 3.4, what is shown and what is not. Shown: one arm job of run 52271103922 (attempt 1)
  ended at the world's five-minute watchdog in that test, with the two goroutine sites above; the
  second attempt of the same job did not hang and failed only by the planted fault. Not shown:
  the cause; that the hang is not a test defect; whether it can occur on the amd64 job; how often
  it occurs. A green second attempt closes nothing about it.

- [ ] ⬜ **Task 3.5**: the held-sync helper waits for a real-time arrival by a count of looks.
  On the landed head, run 52287441920 failed one test on each architecture with the helper's own
  message, "within 19 looks (1m35s of fake time) no held sync's deadline came in reach; a held
  sync arrived: true": the first verdict-session test at `verdictsession_test.go:123` on the arm
  job (161702750058), the second at `:148` on the amd job (161702750180), 0.12 s and 0.10 s. The
  same tree had been green on both architectures in two earlier runs (52283420937 and
  52285572977). What the 19 looks assume, from the code: the held sync is armed within about ten
  looks of the test's start. The arrival of that sync at the server is a real-time event of the
  member's goroutine and nothing in the loop waits for it; the long poll before it ends by fake
  time (`world_test.go:116` gives the fake server the fake clock's hold) but is armed when that
  sync arrives, also in real time. The record of the looks (fake time and order of events only,
  no real-time measure) first ran into the analyzers that forbid a real-time clock in a test and
  an unbounded wait on the test's context (runs 52294034132, 52294243923, 52294297798: the
  analyzers stage failed and no test ran); a ticker count tried next stood for real time by
  another route and was stopped before its run (52294618827, not read). Ten attempts of the
  record's head (run 52296736907) gave nine with both jobs green and one whose red is another
  test's (job 161763606109); the helper was not seen red. In the logs of failing packages the
  arrival was counted at looks 0 (the fixture's start), 7, 8, 9 and 10, and the count fails from
  11, a margin of one look.

  - Fixtures. A late answer by real time (run 52292056678, and the ten attempts above) was green
    on the helper, so it detected nothing and is removed. A fixture that holds the member's
    handle of the answer before it for twelve looks of fake time, so the next sync arrives only
    then, is red on the 19-look count: at look 13 in each of ten jobs over three heads (runs
    52312108714, 52316859141, 52318192573 attempts 1 and 2, 52321546337 attempts 1 to 5).
  - The helper now. A look is taken only while a timer is armed within a horizon of the long poll
    (30 s) plus the longest hold of the handle (12 looks, 60 s), 90 s, the two constants in the
    helper's file; the verdict loop's own timer is the one structural exclusion, because every
    look re-arms it. With none armed the wait is on the arrival itself, bounded by the world's
    wait bound, and the deadline then gets its own 11 looks counted from the arrival. A due that
    is no duration is an error. At every turn the world's real bound is checked and the test
    fails by message naming the timers armed within the horizon.
  - Shown: both go-qa jobs green with the analyzers passed on the head `02063b46`, five attempts
    of run 52335933093; with the 19-look count put back the fixture is red by message on both
    architectures (run 52332665090), and the record prints the timers armed per look: only the
    client's request deadline, the long poll and the fixture's own release ever appear, no
    announce and no join timer, and nothing re-armed for ever.
  - Read, not shown: the width of the horizon (with it widened to ten minutes every test is
    still green, run 52334279830); the check of the real bound at every turn, which no world
    reaches since a timer re-armed for ever is a failing world.
  - Named limit: a failing announce or join inside the horizon turns the wait into looks until
    the arrival, ended by the real bound, by message with the armed timers; phase 2 still counts
    from the arrival, so a late arrival cannot eat the deadline's looks. The worlds of the four
    tests have neither: the announce is armed at 1 s and 2 s at the start and then once for ten
    minutes after a post that succeeded, and the join's timer is armed and cancelled at once.
  - Not closed: what happens after a timer fires inside the member is still read only; of the
    loops that count looks in the package's tests, the helper's is the only one added by these
    units that stands for an arrival, and the others are the sites of Task 3.3, each "in flight:
    possible, open".

- [ ] ⬜ **Task 3.6**: a test may advance the fake clock before the timer it means is armed
  (suspected cause of two arm failures). The engine's queued-question test, in package
  `internal/member/engine`, is
  `TestQX3AQueuedQuestionWaitsForTheIndexAndIsDroppedWhenItsNumberIsTaken`;
  it waits on the count of the check of the questions index and then advances the fake
  clock by the retry hold (30 s). From the code, the engine counts the
  check in the fake team before it arms the retry hold, so an advance between the two fires
  nothing; this is a suspected cause of the test's leakcheck failure on the arm job of runs
  52152085562 (job 161265183318) and 52349721241 (job 161914042667), and it is not shown for
  those runs: how often the test fails is not known.

  - What the code does. `internal/member/engine/questionhold_test.go` holds the helper
    `advanceThroughTheHold(d, release)`: it lets a held check return, waits for the timer due `d`
    from now to be armed (`awaitDue`), and then advances by `d`. The fake team can hold a check
    after it is counted (`holdAfterTheCheck`), released by the test, at the test's end or when the
    wait's budget has run out. The new test, named
    `TestQX3AQueuedQuestionWhoseCheckIsHeldIsDroppedWhenItsNumberIsTaken`,
    holds the check and goes through the helper. The queued-question test above goes through
    the helper with nothing to release.
  - Shown. With the helper advancing before the release, the new test is red on both
    architectures by the leakcheck message at its wait for the send to be dropped (run
    52355014835, `53f684f6`, jobs 161932213749 and 161932214109; the package time of the test
    0.01 s and 0.02 s). With the helper as above, five attempts of run 52356543737 (`ee5e66ad`)
    are green on both jobs (161937455838, 161937455882; 161942619696, 161942619712; 161947781467,
    161947781653; 161953372576, 161953373022; 161958355369, 161958355465), analyzers passed. A
    plant that removes the wait (`c834368d`) is red on both architectures (run 52364421043, jobs
    161964421555 and 161964421600), one run on each, so a race and not a certain red; its revert
    `9512f3b9` has the tree of `ee5e66ad` and was read green once (run 52366011081, jobs
    161969824331 and 161969824397).
  - Not shown. That the arm job's two failures of the queued-question test had this cause: the
    new test shows that this order gives the same message, nothing more. That the queued-question
    test calls the helper is proof by reading only: a later edit back to a bare advance turns no
    test red; the detector of Task 3.3 (a second class there: an advance of the fake clock not
    preceded by the wait for the timer it fires) is what would catch it, and it is not written.
  - The new test uses no Go-version-gated call, no `time.Now`, `time.Since` or sleep, no count of
    waiters and no write of a descriptor or of the environment.

- [ ] ⬜ **Task 3.7**: the engine world's `awaitDue` is bounded by the test's end only
  (`internal/member/engine/engine_test.go`). It waits on the fake clock's `AwaitDue` with the
  test's context; `AwaitDue` ends when the timer is armed, when the due is ambiguous or when the
  context ends, and does not look at whether any other goroutine can still arm it. A timer that
  is never armed therefore ends the test at the package timeout and not by a message. Read in
  `clock/fake.go` of the kit at v0.18.0. Used by 22 calls in 9 test files of that package,
  counted by name (`awaitDue(` in `*_test.go`): `alarm_test` 8, `firstcontact_test` 4,
  `questionsverbs_test` 3, `report_test` 2, one each in `sender_test`, `recv_test`,
  `teams_test`, `deliver_test` and `questionhold_test`. Each is open: the helper is not bounded,
  and no claim is made that it is. The teamsync world's own `awaitDue`
  (`internal/member/teamsync/clockwait_test.go`) waits within the world's bound and is not this
  row's; its 14 calls are not counted here. Other tests of the repository call the kit's
  `AwaitDue` directly with the test's context (for example under `internal/health`,
  `internal/host` and `internal/member/inbox`); they are not counted and not read, and the
  detector of Task 3.3 is where they are swept.

  - The unit that closes it: the helper waits through the same leakcheck poll the world's other
    waits use, on the question the kit's `Fake.Armed(d)` answers without waiting, so a world in
    which nothing can arm the timer fails by message. Not read yet: whether the poll's condition
    may call the fake from its goroutine, and what it does with the ambiguous-due error. Its red
    is a world whose fake never reaches the hold; the plant that puts the old wait back is a hang
    and is shown by reading only. Order: after the unit of Task 3.6 has landed. The detector of
    Task 3.3 does not yet name this class, and is not written; the wording of both classes in
    this plan's Task 3.3 and in the matching row of Plan 00037 is brought level in the unit
    that lands after this one, on the branch that carries Plan 00037's rows.

- [ ] ⬜ **Task 3.8**: a look that waits on a request does not say which requests had arrived.
  `TestAFileThatStaysUnreadableIsPostedAsUnreadable` (`internal/member/teamsync`) ended at the
  world's wait bound of 90 s on three jobs, with two kinds of message: "a look of 5s would fire
  the request deadline due 1h0m45s, and the request did not finish within the bound" (arm job
  161914042667 of run 52349721241), and "no timer due 5s from now was armed by "verdicts" within
  1m30s" (jobs 161710469023 and 161710469061 of run 52289835775). Neither says which request was
  in the way. The cause of those failures is not shown, and no sentence here says the three share
  one.

  - What the code does. When a look's wait ends at the bound, the failure now also lists the
    requests the fake server had received (`requestsReceived` in `clockdrive_test.go`): the
    last 12, oldest first, with the count of all of them, and the text says that the list is
    what arrived and not what is in flight, because the fake keeps no mark of an answer. The fake
    server (`internal/matrix/fakehs`) is unchanged. The next failure of this kind names the
    kinds of request that had arrived; it does not name the one that is in flight.
  - Shown. The new and the changed test are red by their wording on both architectures with the
    naming function empty (run 52402500416, jobs 162094299530 and 162094299544: the same four
    tests fail in each, and no other). An earlier push of the same tests stopped at the linters
    before any test ran (run 52402152623, jobs 162093121553 and 162093121555), and the next stopped
    at them again for a limit that every caller passed alike (run 52403755867, jobs 162098567229
    and 162098567248). With the function written and the limit tested at two values, both
    go-qa jobs are green (run 52404114463, jobs 162099843051 and 162099843099).
  - Not shown. That a failure of the 90 s test is any request's fault. This is a diagnostic, not
    a reproduction and not a fix. Whether the failure recurs, and with what list, is read from
    the next red; if no red comes, the row says so and stays open. The step after it, a fixture
    that holds the meta-room join at the fake server's gate, is not written, and no word here
    says it will reproduce the failure.

- [ ] ⬜ **Task 3.9**: when the wait for a session error in the verdict tests runs out, its
  failure names what the team logged.
  `TestAVerdictsTimerAfterTheSessionEndedIsArmedOnlyOnceTheBackoffHasElapsed` failed on the
  arm job of run 52414322561 (job 162133954768; the amd job 162133954725 was green) after
  120 s, at `verdictsession_test.go:201`, with "no session error in" four healths, none with a
  session error; the commit changed plan text only. The failure did not say what the team
  logged after the fake clock moved. It now carries the team's last 20 log lines, oldest
  first, with the count of all of them, and says that it is what the team logged and not why:
  red by wording on both architectures in run 52426561035 (jobs 162175479372 and
  162175479056), then the function in run 52427715118 (jobs 162179291592 and 162179291607).
  It is a diagnostic: no reproduction and no fix; the cause is not shown and how often the
  test fails is not known. A reading of the code, not shown by any run: a session that ends by
  the freeze check ends with a restart and writes no session error in the health; this is a
  candidate by reading and no run is red on it. A second step, a fixture that makes that path
  happen in a world like this one, is built only after a red carries the new text, or the row
  says why it is built anyway; nothing here says it fixes the test.

- [ ] ⬜ **Task 3.10**: two test changes for the announce wait of the teamsync tests, on one
  branch. (B) The wait of `announceLands` was bounded by the budget, five minutes, which is
  also the bound the watchdog of the world is armed at; by reading, the failure by name could
  not come before the watchdog's report. The wait now ends after two minutes; its test is a
  pin of two constants (the wait is below the watchdog's bound), proof by reading only for the
  behaviour. Red by wording on both architectures in run 52436346289 (jobs 162208325103 and
  162208325182), green in run 52437464484 (jobs 162212069099 and 162212069164). (A) When that
  wait fails, the failure now names each health's session error, or that there is none, and
  the last lines of the team's log through the function of Task 3.9; the call in
  `announceLands` is run by no test (proof by reading only). Red by wording on both
  architectures in run 52438731651 (jobs 162216239794 and 162216239748), green in run
  52440080231 (jobs 162220783204 and 162220783405). The linters flagged a parameter every
  caller passed alike; the parameter was taken away. Neither change fixes what hangs: the cause
  is not shown. The occasion is two arm-only reds of heads that changed only plans (runs
  52414322561 and 52433962246). Whether other waits of the package share the bound of the
  watchdog has not been examined.

- [ ] ⬜ **Task 3.11**: a look that waits on a request names the requests in flight. A red of the
  90 s test (run 52446923044, amd job 162248512679) carried the list of Task 3.8 and ended on a
  sync with no session error, and the fake server keeps no mark of an answer, so what was in
  flight is not shown.

  - (1) The fake server now names the requests it has received whose handler has not ended,
    oldest first (`InFlight` in `internal/matrix/fakehs/http.go`): recorded when a request
    arrives and taken out when its handler ends, under the server lock with no wait inside it.
    In flight is received and not answered; a request held at a gate or by a fault is in flight;
    a handler that never ends stays in flight. Two tests drive it (a held request is in flight
    until it is answered; a request whose caller went is not left in flight). The clearing on
    the size refusal, the dropped connections, the failed body read and the fault answers is by
    reading only, each returning from the one handler that clears it; the test that nothing is
    in flight after an answered request passes against the stub and is red on no run. Red by
    wording on both architectures in run 52450433571 (jobs 162255014966 and 162255014911),
    green in run 52451566815 (jobs 162258762799 and 162258762749).
  - (2) The failure of a look now also names those requests and their count, or that there are
    none. Red by wording on both architectures in run 52452752668 (jobs 162262645544 and
    162262645569), green in run 52454013299 (jobs 162266759054 and 162266759153); the call in
    the look is run by no test on a failing look (proof by reading only).
  - Both are diagnostics: no reproduction and no fix; the cause of the 90 s test is not shown.
    Run 52450433571 also failed one test of the teamsync package on its amd job (162255014911),
    `TestARefusedOwedPostIsKeptAndPostedOnTheBackoff`, on the commit that held only the stub of
    `InFlight`, which no code called; cause not shown, and not said to be the same as any other
    red. It did not fail in the three later runs on this branch (runs 52451566815, 52452752668
    and 52454013299): three runs, not said to be gone.

- [ ] ⬜ **Task 3.12**: a clock wait and a look that run out carry a listing of where every
  goroutine stands. Two red logs of the 90 s test (run 52446923044, amd job 162248512679; run
  52349721241, arm job 161914042667) were read for a goroutine dump: none, because the test failed
  by its own wait of 90 s and the package timeout never fired, so no stack was printed.

  - The failed clock wait and the failed look now end with the grouped goroutine profile (one
    stack for each distinct place, with its count, and no argument value), cut at 16384 bytes with
    a line that says so (`goroutineListingCap` in `clockwait_test.go`). Each is built by one
    method (`awaitDueFailure`, `lookFailure`); that the wait and the look call it is proof by
    reading only.
  - Red by wording on both architectures in run 52495418290 (jobs 162403809443 and
    162403809426): four tests. Green in run 52496751598 (jobs 162408281009 and 162408281081). A
    plant that takes the listing out of both methods is red by wording on both architectures in
    run 52498217113 (jobs 162413264703 and 162413264783), in the two tests that name the wait and
    the look; its tree-equal revert is run 52499605463.
  - A diagnostic, not a fix: cause not shown. The failure text of a wait is longer by the listing,
    up to the cap; no bound, clock read or sleep is added.

- A revert of the landed units was cut as a branch and its run read, and it is not on main: the
  returned tree failed `TestAFileThatStaysUnreadableIsPostedAsUnreadable` at 90 s on both
  architectures (run 52289835775, jobs 161710469023 and 161710469061), the test Task 3.1 was
  opened for, though the same tree had been green in its own push run (52262470796). A tree is
  known green only by repeated runs, and the landing's YES rested on one green run per head.

## Success Criteria

- [ ] The failure is reproduced and explained before any fix.
- [ ] No test of the repository waits for a timer by a pair that the runner's speed can pull apart.
- [ ] Phase 3: each of Tasks 3.1 and 3.2 has its fixture red by run id, its fix, and its plant,
  or is dropped with the run that shows it gone.

## Delivery & Milestones

- Created with the plan; delivery commits are named here when they land.
