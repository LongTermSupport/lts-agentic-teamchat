# Review of ff637b1 (round three), reviewer 6

Read by `git diff 226fd5c ff637b1` and `git show ff637b1:<file>`; no tests were run.

## Verdicts

- M1 (failed write drops a hold): FIXED. keep adopts `next` into `kept.file` before the write, so a later successful write of any kind includes the hold, and holdKept is released only by a write that carries it. TestFailedWriteIsCarried fails on the old code (the file would hold 2, not 3) and checks the restart.
- M2 (notice hold exit): FIXED. releaseKind drops every membership hold, file first, whenever a notice is told (announce and owedMembership). Both callers hold `mem.sending`, as holdNotice does, so the hold and release of notices are serialized. TestLaterNoticeLetsNoticeHoldGo covers memory and restart with different teams.
- M3 (memory-only hold text): FIXED. fixSignal now says the self-clear applies once holds.json records it, and names the holds.json removal otherwise. The text is true: a recorded signal hold expires file first from seatHolds and restore.

## New findings

No high or medium defect found. Lock order is unchanged (kept.mu then holds.mu then debt); forgetKind and releaseKind follow it. No discarded error, no persisted text, no install names in the added lines.

- L1 (low) TestNextStepsNameWhatClears is nearly a tautology: each constant contains "remove holds.json" or "notice told", so it can hardly fail. It does not cover fixKeptWrite. It guards little.
- L2 (low) A failed write now keeps the hold in `kept.file` while the disk lacks it; a restart before any write succeeds still loses it. The fixKeptWrite text says the hold is recorded again "when next kept or ends"; true, but it does not say a restart in between loses it. Accepted by design, as the residual.
- L3 (low) releaseKind pokes the debt on every told notice, even with no hold; cheap.
