# Review of ci/plan-12-defence (efd61d5), reviewer 3

Ran: `go test -race -count=1 ./internal/member/engine ./internal/member/link` on a `git archive` of origin/ci/plan-12-defence (both ok, no data race). Rest by reading the diff and the extracted tree. I did not run the QA gate or the qa module tests.

Verdict: the high finding is fixed. No SlotError or unparseable time reaches `l.fail` any more. The signal is taken and the notice recorded as told, so a restart does not meet it again. Each failure is on stderr (`hold` logs) and in status. The holds mutex, the dirty flag and the wake poke are ordered correctly. A release between `refreshDue` and `publish` sets dirty again, so no lost update. No status JSON field set changed (a hold reuses `down` and the problems list), and nothing in plugin/ or the skills quotes the old wording.

## Defects

1. MEDIUM, internal/member/link/owed.go:122-130 (Refresh failure ends the link). `Engine.Refresh` returns `ErrStopped` once the engine is done, and `applyOwed` then calls `l.fail` whenever `ctx` is still live. A hold made during shutdown (the final `writeRender` on `quit` failing, or a signal held after the engine ended) wakes `applyOwed`. If `wake` and `quit` are both ready, `select` picks at random, so a clean end can turn into ExitInternal because a status refresh cannot be shown on an engine that has gone. Scenario: session.json becomes unwritable at the end of the session, the final render write fails, and the link exits non-zero instead of 0. Fix: treat `ErrStopped` from Refresh as the link ending (as for a done ctx), or check `quit` before Refresh.

2. MEDIUM, internal/member/link/holds.go (holds are memory only). The signal and notice are taken, so after a restart the hold is gone and the seat reads healthy, though the session was never warned or told. The cause is on stderr only for that run. This is the price of not looping, but the status claim "never healthy while held" holds only for the life of this link. Either say so in the plan or persist the hold, for example as a record in session.json.

3. LOW, opsignal.go:97-110 (release on a stale signal). `signal` calls `release(holdSignal)` when the next signal is `!current` (past its time), though nothing was told. A bad signal followed by one that is past its time clears the hold while the session still was not warned. The doc says "until a signal is told".

4. LOW, opsignal.go:114-137 (`owedSignalLines`). `defer l.taken(s.ID)` plus the `l.taken` inside `holdSignalErr` send `KindTaken` twice for the same ID on the error paths. Harmless only if the keeper tolerates a duplicate taken; no test pins this.

5. LOW, internal/member/link/opsignal_test.go (`TestBadSignalHeld`). The comment says "slots cannot render", but kind "bogus" fails in `notice`/`UntilMS` ("cannot be timed"), not at the slot. Not covered by a test: the `SendSignal` SlotError branch in `signal` (opsignal.go:96), the `Render` error branch in `owedSignalLines` (`cannot be told`), and `announce`'s SlotError branch. The first two are the paths the high finding named.

6. MEDIUM-LOW, qa/rules/startlog_scope_test.go (guard). `declared` reads only the files in `startPathFiles`, so a new file added to those packages, with new functions, is outside both the scope tables and the test; the guard checks that named files' functions are classified, not that the files are complete. `TestTheStartPathFilesAreNamedOnce` checks only duplicates, despite its comment "the whole start path". A directory listing of `internal/member/link` and `engine` against the table (with a declared-out list for non-start-path files) would close this. `declared` also keys on function name only: two same-named methods on different receivers share one entry (one classification covers both). `key()` is an identity function, which is dead weight.

7. LOW, wall clock and flake. No `time.Now` or sleeps added. `until` and `statusHolding` are polls, `TestToldWriteHeld` and `TestRenderWriteHeld` are synchronous. `TestTheLaunchWaitEndsOnAFailedLink` passes a never-ready channel and relies on `failed` being closed, deterministic. The engine package took 120 s under `-race`; this is not new in the diff, I did not compare to the base.

8. LOW, holds.go:84 (log noise). `hold` logs on every call, including a repeat of an identical hold (each prompt re-meets an unrenderable owed notice when `recordTold` also fails). Not a swallowed error, but unbounded stderr lines while the record cannot be written.
