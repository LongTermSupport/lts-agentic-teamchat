# Review of Plan 00012 (range 142e237^..f53f548)

Read from git show/diff only. I did not run tests, so nothing below is verified by execution.

## Findings

### 1. MEDIUM: the "no start-up call fails transiently" justification is false for the hook path

The plan's Task 2.1/2.2 skip rests on the claim that the engine calls get the link's run context.

- `internal/member/link/hooks.go:124` is `l.eng.HookViewWith(ctx, l.tellSession(...))`.
  - It carries the session facts, which is the session registration.
  - Its `ctx` comes from `serveHook(ctx, ...)` (hooks.go:55). That is the request's context, not the run context.
  - `engine.go` `do` (line ~234) returns `context.Cause(ctx)` when that context is cancelled or its deadline passes. The result is `context canceled` and nothing registered.
  - This is the failure issue 112 describes. The hook only logs it (hooks.go:126) and returns `bareFrame()` or `Empty()`.
- The recovery already exists but is undocumented and untested.
  - `tellSession` owes the facts, `o.session` pokes, and `applyOwed` (owed.go:93) re-gives them on the run context.
  - So a transient retry exists, but only through `applyOwed`.
  - The journal says no retry is needed and never mentions this path.
  - No test in the range covers it. `git grep` finds no test naming `applyOwed`, `AddFailed` or `howKeeperDied` in link (only `engine/status_test.go` names `AddFailed`).
  - Task 2.1 ("a registration failing with a cancelled context, then succeeding") is buildable and was skipped.
- Failing scenario: a hook's request context is cancelled mid-`do`, `applyOwed` is delayed or never woken (for example `l.debt.wake` is full or the link is busy), and status stays "online" with no session registered.
  - Nothing in status shows that facts are owed.
  - Goal 4 is not met on this path.

### 2. MEDIUM: the detector's shapes are narrow

`qa/rules/startlog.go`:

- `errorGivenToLogErr` (about line 72) flags only `logErr(what, f())`, where the second argument is a call.
  - `err := l.eng.SetDesired(...); l.logErr("...", err)` is not flagged.
  - Neither is `l.logErr("...", err)` inside an `if`.
  - The fixture has no such case, so the gap is not shown and not closed.
- `testsErrorAndOnlyLogs` accepts only `ExprStmt` calls named `logf` or `logErr` on any selector.
  - `fmt.Fprintf(l.cfg.Log, ...)`, a `log.Printf`, or an `else` branch is missed.
- Scope is only `link.dispatch` and `link.add` (`startPathFunctions`, startlog.go:15-18).
  - The plan names hooks, `applyOwed`, the engine start and the presence announcement, so the scope is declared but does not cover what the plan says.
  - Instances still present in the link package and not covered:
    - `hooks.go:79` (count an unusable input)
    - `hooks.go:182` and `hooks.go:275` ("record the frame told")
    - `hooks.go:295`
    - `link.go:630` (RecordRender)
    - `membership.go:133`, `membership.go:154` and `membership.go:175`
    - `opsignal.go:51`, `opsignal.go:87` and `opsignal.go:116`
    - `link.go:481` and `link.go:483` (set offline, post leave), at ending
    - `link.go:186` (close the pidfd)
  - Which of these are start path was never journalled. The journal lists only five items and says the engine start and presence announcement were "not yet read". It never records reading them later.
  - Task 1.1 is therefore only partly done, though it is ticked.
- Red-first is not demonstrable.
  - The detector, fixture and `startlog_test.go` arrive together in c8c462c.
  - The commit is "not yet registered" and `link.go` is untouched in it, so nothing shows the table test red.
  - The red run on the real repo (`rules.All()` in `table.go`, registered in 1a5b1a3 with the fixes) was not recorded.
  - The registration in `table.go` and the fixes land in the same commit (1a5b1a3). That is the opposite of the Defence Before Fix order: detector blocking, then fix.
- Blocking in QA: it is in `All()` (`table.go`), which `qa/driver/main.go:18` returns. That is blocking through the driver. I did not check a `go-qa.toml` entry.

### 3. MEDIUM: no link test for the changed behaviour

No `_test.go` under `internal/member/link` changed.

- `add` now returns an error and calls `AddFailed`.
- `dispatch` ends the link on a `SetDesired` or `Refuse` failure.
- `awaitAdds` returns `&received{err: err}`.
- Coverage is by engine status tests only (`status_test.go`).
- Negative cases are untested: `AdoptSeat` failing leads to an `AddFailed` row, and an `AddFailed` error finishes the link with `howKeeperDied`.
- A bug here, such as `awaitAdds` mapping the engine error to the keeper-died path (`received.err` is the channel for keeper messages), would not be caught.
  - A test should confirm the exit code and message for each case.

### 4. LOW/MEDIUM: Task 2.3 and Goal 3 (coordinator notice) are not met

- The notice is deferred as a "keeper report". The plan and the Success Criteria stay ticked.
- `Task 2.3` is ticked "✅" while half is not built.
- The Success Criterion "says plainly that it cannot receive" is met for an add that failed, via a Down row.
- It is not met for the hook-registration case in finding 1. Status has no row for facts owed and never taken.
- `AddFailed` with the same `Down` row as `Refused` gives no reason in status (the cause is only in the log).

### 5. LOW: unrelated Plan 00005 changes in this range

`hook/pretooluse.go`, `hooks.json`, `kit`, `subagent/classify_test.go` and `member/cli/verbs.go` belong to Plan 00005 (commits ad56b93, ae1f454, 6cb471c, a576754).

- The range mixes two plans. Review and release of Plan 00012 therefore carries Plan 00005 code.
- Two points on the 00005 code I looked at:
  - `pretooluse.go` swallows read errors and returns `Empty()` (allow). That is fail-open, against Fail Fast, though its comment justifies it.
  - It ignores the `json.Marshal` error but falls back to a deny line. That is acceptable.

### 6. Tests

- In `status_test.go` I found no wall-clock `time.Now` or `time.Sleep`. I did not read `startlog_test.go` beyond its table; it has none.
- Positive and negative detector cases exist in the fixture (`add` is clean). There is no case for the second argument being a variable.
- `TestAFailedAddIsNotShownOnceTheTeamIsHeld` is good. There is no test for `AddFailed` after the engine stops (the error path of `do`).

## Questions answered

1. The detector exists and is registered, with scope declared (`scopes_test.go`). It catches `logErr(what, f())` and "if err != nil that only logs". It misses the variable form, and red-first is not demonstrable (finding 2).
2. `SetDesired`, `Refuse` and `add` are fixed (end the link or show Down). `applyOwed` was left as it was: it logs and returns, which is fine because the link ends. The hook path (`HookViewWith`) is not covered (finding 1).
3. The registration call is `HookViewWith` (hooks.go:124) with the request context, and `applyOwed` re-gives it. A cancelled context can make it fail transiently. The justification is false in that respect.
4. `teamchat status` shows a failed add with a test (`TestStatusShowsATeamWhoseAddFailed`). A seat whose hook-path registration failed still shows online until `applyOwed` runs.

## Success Criteria

- Detector red then green and blocking: partly verifiable (registered, driver); the red run is not shown.
- A seat whose registration fails at start recovers or says it cannot receive: verifiable for adds, not met for the hook path.
- The go-qa gate and CI are green: not verifiable here.
