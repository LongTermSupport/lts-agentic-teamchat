# Plan 00035: the two reds of main's push run, with their goroutine listings

Supporting document of Task 3.2. It holds data only: what failed, and what the listing printed
at each failed wait. It names no cause. A cause stays suspected until a fixture is red on it.

The listings are cut: the source frames of the log are left out, and each goroutine is given by
kind. The whole listing is in the job log named below, at the line range given.

## The run

- Run 52581523849, the push of the merge that put the hooks daemon's deployed files on main
  (head `cc26df5f`). The change touched no Go file.
- Attempt 1: the arm64 test job (162699482938) failed; the amd64 job (162699482988) passed; the
  cross-builds, the workflow linter and the public-safety run passed.
- Attempt 2, a rerun of the arm64 job alone (job 162708600951): passed. Its test step took
  8m35.9s, the analyzers passed, and the log holds no `--- FAIL` line. The amd64 result was
  carried over.
- The failed attempt stays on record by its job id. The test is not proven sound: it failed on
  the arm64 job by two named tests on the push run of that merge.

## What failed in attempt 1

Two tests, each at the 90 s bound of the wait:

- `TestTheAnnounceIsPostedAgainEachPeriod` (90.13 s), failing in the test's wait for the next
  announce post.
- `TestAFileThatStaysUnreadableIsPostedAsUnreadable` (90.09 s), failing in the test's look
  driver.

Earlier data on these tests is in Task 3.2's row. This run is the first red to carry a listing
of the goroutines at the failed wait.

## Listing at the failed wait of the announce test

Job 162699482938, log lines 15380 to 15470. Fake clock at the failed wait: 1h20m0s.

- The fake's record, last entries: an announce timer due 1h20m0s fired; a timer due 1h20m1s was
  then armed by the team's loop, and the clock stood at 1h20m0s.
- Goroutines, 9 in all: the test goroutine, in the test's wait; the test's own reader goroutine;
  the team's loop, in its hold after a session ended; the loop that forwards; three side loops;
  the fake homeserver's accept loop; the test runner's own goroutine.

## Listing at the failed look of the unreadable-file test

Job 162699482938, log lines 18440 to 18618. Fake clock at the failed look: 1h0m45s.

- The fake's record, last entries: advances of 5 s each, from 1h0m0s.
- Armed timers at the end: the look timers, every 5 s, and one timer due 1h1m0s armed by the
  sync.
- Goroutines, 19 in all: the test goroutine, in its look; three side loops; a session's long
  poll; the announce loop; the receipt waits; the wait for the set of those who heard; the fake
  homeserver's accept loop, idle client connections' read and write loops, and the test runner's
  own goroutines.

## What this does not say

It does not say why either wait ran out. Both listings show the test goroutine waiting; no
reading of them is a cause.
