# Review of origin/ci/plan-12-hold (tip 226fd5c), reviewer 5

Read: keptholds.go, holds.go, member/state/holds.go, the link/membership/opsignal diffs and keptholds_test.go, by `git show`. Tests were run from a throwaway worktree (result at the end).

## Verdict on the five findings of reviewer 4

1. Unreadable file overwritten: FIXED. keep and expireHolds return early while `kept.unreadable`; forget lets memory go without writing. TestUnreadableRecordKept proves the bytes survive a keep and a release. (See new finding M3: the in-memory hold then never expires.)
2. 17th hold lost: PARTLY FIXED. Overflow is recorded in the file (`overflow:true`), shown on restart, and never cleared by a write (writeKeptLocked keeps the hold when `next.Overflow`). The dropped identity itself is still not recorded, which is now stated. The write-failure path has the same gap, see M1.
3. Keyed per kind: FIXED. holdKey is `kind id`; release is by identity; TestHoldsOfOneKindAlone covers memory and restart.
4. Signal hold had no exit: FIXED for signals (Until = the signal's own end, or now plus 7 days when untimed; expireHolds is run from seatHolds, file first). NOT fixed for notices, see M2.
5. Release ordering race: FIXED. releaseKept writes the file first and drops memory only when the write succeeded (or the file never held it); a failed write keeps the hold (TestAHoldIsLetGoOnlyOnceTheFileSaysSo, which fails the write by making holds.json a directory, a real failure). The test no longer polls memory ahead of the file.

## New findings

M1 (MEDIUM) keptholds.go keep/writeKeptLocked. When the write fails, `kept.file` is not updated, but the hold stays in memory and "kept" is shown. A later keep or forget that succeeds writes from the old `kept.file`, so the failed hold X is not in the file, and writeKeptLocked then releases holdKept. Result: X is shown now, is lost on restart, and the "cannot be recorded" hold has vanished. This is finding 2 again through the write-failure path. Fix: on a failed write adopt `next` into `kept.file` anyway (a pending record the next write retries) or mark the record dirty and keep holdKept until a write that includes X succeeds. No test covers keep, failed write, then another successful keep.

M2 (MEDIUM) A membership hold has Until 0 and is released only by a told notice naming exactly the same set of teams (noticeID is the digest of team names). A notice whose teams later differ (a team left or joined, the usual way a bad notice is superseded) leaves the old hold standing across every restart until holds.json is removed by hand. fixNotice says so, but the hold is "can never clear by itself". Fix: expire a notice hold when any later notice is told for the seat, or give it an end like a signal's.

M3 (MEDIUM/LOW) A hold that is in memory but not in the file (unreadable record, failed write, 17th hold) never expires, because expiry works on `kept.file` only, yet fixSignal tells the operator "this clears by itself when the signal's own time has passed". Memory-only signal holds stay until restart (when the unrecorded ones vanish). The text is untrue for those cases.

L1 (LOW) Removing holds.json while the link runs does not clear memory, and the next keep writes the old `kept.file` entries back, resurrecting removed holds. The fixes all say "then restart", so this is only a caveat, but fixSignal says "remove holds.json ... and restart" only for some; fixNotice is worded the same. OK as written.

L2 (LOW) expireHolds releases memory without `l.debt.poke()`, so the status refresh waits for the next poke (holds.dirty is set, so a status call sees it; negligible).

L3 (LOW) Each status call (seatHolds) runs expireHolds, which on a failing write retries the write every call; stderr is told once (hold dedupes), so no log flood, but disk I/O repeats. Acceptable.

L4 (LOW) noticeID: an empty notice hashes to one constant; two notices for the same teams but different reasons are one identity (documented). The digest is of team names only, 8 bytes; no handle, role or reason is stored. Team names are not recoverable except by guessing.

## Checked and fine

- No crash loop: restoreHolds is non-fatal for an unreadable record or overflow; build returns ExitOK.
- Locking: kept.mu is taken before holds.mu everywhere (keep, forget, expireHolds, writeKeptLocked call hold/release which take holds.mu and debt only); holds.mu is never held while taking kept.mu. No inversion found. restoreHolds unlocks between steps but runs in build before the loops start.
- File content: kind, 16-hex id, closed why, until (a time). No text. Decoding is strict and bounded (MaxHolds 2048, cap 16, duplicate check). Tests assert SECRETTEXT absent.
- Write errors are not swallowed: each is a hold of its own, shown in status and on stderr. No `_ =` of an error seen; the Keep error is logged.
- Public leaks: the added plan and journal lines were grepped for home paths and the old repository name; none found. Examples in tests use alpha/bravo.
- Cognitive complexity: restoreHolds and expireHolds are small (est. under 12); not run through gocognit.
- Tests passing for the wrong reason: TestAFullHoldRecordKeepsItsOverflow asserts the 17th id is absent after a restart (good). No test for M1, M2 or M3.

## Test run

`go vet` and `go test -race -count=3` of member/state, paths and internal/member/link were started in the background from a throwaway worktree; they finished green: `go vet` clean; `go test -race -count=3` ok for member/state, paths and internal/member/link (no race, no flake in three runs). The findings above come from reading the code; no test covers M1, M2 or M3.
