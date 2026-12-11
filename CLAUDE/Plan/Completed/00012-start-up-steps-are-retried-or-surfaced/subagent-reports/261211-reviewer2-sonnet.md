# Review of ci/plan-12-defence (bc2406c), reviewer 2

Ran (HEAD equals the branch, nothing switched): `go vet` and `go test -count=1` for internal/member/link and internal/member/engine, and `go -C qa test` for ./rules and ./driver. All pass. I did not run the detector against the unfixed tree myself; I rely on the journal entry (24 diagnostics) and the commit order (detector commit 586d08b precedes the fix commit bc2406c).

## Defects

1. HIGH, opsignal.go:51 and :81, membership.go:128 and :156 (ending the link on a SlotError or unparseable signal time).

   - Scenario: the operator signal is a persisted local file, and the SlotErrors it can raise are content-dependent (proto/opsignal.go "minutes" and "kind"; proto/membership.go "membership", "teams", "reason", "handle", "role"). One bad signal or one over-long reason or handle now calls `l.fail`, which exits non-zero.
   - Each restart reads the same signal or membership and fails again, so the seat never comes up until a human edits state, and the failing link also takes down the other seats of the session.
   - Before the change the notice was recorded as told and dropped, which was wrong but not fatal. The unrenderable case should be shown (a status problem or a hooktext line, plus an error return to the server) and marked taken, not end a healthy session.
   - `notice` (opsignal.go:51), where `s.UntilMS()` fails on a corrupt time field, is the same: fatal on every restart while the file stays.
   - The journal calls this "owner's to confirm", but it is a crash-loop risk and not just a policy change.

2. MEDIUM, link.go:~667 (writeRender) and membership.go:173 (recordTold). A transient session.json write failure (disk full, an EIO) now permanently ends the link. A write failure on a record the seat can live without should be surfaced (status problem, retried on the next render), not fatal. Note that recordTold failing is also reached from the hook path (owedMembership) and so kills the link from inside a hook.

3. MEDIUM, link.go dispatch/read (ErrProtocol). One malformed keeper message, which was logged and skipped before, now ends the link and the reader stops. awaitLaunch turns it into exit 78. The doc says the link closes on this, so this one is defensible. But `read()` now returns on any err, so a protocol error followed by a valid `end` is never seen. This is acceptable only if the keeper treats a dead control socket as fatal, and no test covers that.

4. MEDIUM, qa/rules/startlog.go (scope). The scope is a list of function names (startPathFunctions). A new function in link.go, hooks.go and the other listed files, or a renamed one, is silently outside the detector. No test asserts that every non-ending function of those files is in the table. Defence-before-fix wants the class covered, so add a meta-test or scope by file.

5. MEDIUM, startlog.go `actsOnError`/`changesState` (too broad, false negatives).

   - Any field assignment, atomic Store/Add, or `return <any error>` in the same block clears the log call, even when it has nothing to do with the logged error. Example: `l.logf("x: %v", err); l.count = 1` is not flagged.
   - `usesError` counts `_ = err` as acting.
   - Narrow in the other direction: a log of `err.Error()` (a string) or of a formatted string is not seen, since `errorArgument` needs an error-typed argument. The fixture proves the clear cases but not these negatives. I could not confirm which ones the fixture lacks without reading it in full.

6. LOW, the Goal 4 test gap.

   - applyOwed does re-give after a hook failure. Facts are owed (numbered, with a poke) in tellSession before the view is asked. applyOwed gives them on the run context, and `giveOwed` restores them on a failure. That mechanism is sound, and TestACancelledGiveIsOwedThenGiven and TestAHookEndedStillRegisters exercise it.
   - Nothing shows that the real wiring makes a seat Down in an integrated link while the registration is owed. The engine test uses a fake `SessionOwed`, and the link test only checks `debt.pending()`. `build` passing `SessionOwed: l.debt.pending, SessionTaken: l.debt.taken` is never asserted, so deleting that line leaves every test green.
   - `publish` runs only on engine changes. When a hook's request fails before reaching the state goroutine and the registration is owed, nothing publishes until the engine's next change, so status.json can read Up until then. This is a short window, because applyOwed gives the facts almost at once.

7. LOW, engine/startsteps_test.go `TestATeamWithNoGoroutineIsStoppedAndSaysWhy`. The assertion `row.Failed == nil && !row.Down` is weak, because it passes if either field is set. It does not say a stopped team is shown with the cause.

8. LOW, startsteps_test.go (link). `until(...)` and `leakcheck.Poll` are polls, not sleeps, and there is no `time.Now`/`time.Since` in the diff. Flake risk is low. `TestAGiveThatCannotEndsTheLink` relies on `eng.Run` returning with a cancelled context before `applyOwed` runs, which is deterministic here.

9. LOW, link.go `fail` and `exitCode`. `fail` closes `failed`, but only `run` and `awaitAdds` select on it, not `awaitLaunch`. A fail before the launch (unlikely) is noticed only when `run` starts. The exit code maps every `fail` to ExitInternal, including the protocol refusal, which the detector's doc calls "refuse" at launch but "internal" afterwards.

## Checked and fine

- No swallowed error remains at the 24 sites that I read in the diff. All are returned, joined into `hookReply.err` (which the server logs with the op), failed, or shown in status.
- Journal entries record the red run (24 sites) before the fixes. The corrected entry on transient registration failure is accurate against applyOwed. The detector was made blocking by being wired into the driver (I did not re-verify the driver registration by hand; the qa/driver tests pass).
- No install-specific names found in the diff. The only proper name used is "issue 112", which is this repository's own tracker.
- No suppression directives added. I saw no De Morgan or gocognit hazards by eye, but I did not run the linter.
