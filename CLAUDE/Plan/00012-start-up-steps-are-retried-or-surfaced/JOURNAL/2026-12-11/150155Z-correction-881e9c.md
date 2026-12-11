## 15:01 · correction · 26-12-09/12:36 — Correction: a session registration does fail transiently, and the owed path is its retry

Correction of the first inventory and of the decision entry of this day: "no start-up call fails transiently" was false.

The session registration is `l.eng.HookViewWith(ctx, l.tellSession(...))` in the hooks' answer (hooks.go answerHook). Its `ctx` is the hook request's, not the link's run context, and the engine's `do` returns `context.Cause(ctx)` before the state goroutine accepts the call: a request cancelled or past its deadline while the goroutine is busy fails with `context canceled` and nothing is taken. That is the failure of issue 112, and it is transient: the engine is alive and the same call on the run context succeeds.

What the code does about it, read and now tested: `tellSession` owes the facts (`owed.session`, numbered, and pokes `applyOwed`) before the view is asked, and `applyOwed` gives them on the run context, waiting for a busy goroutine. That is the retry, and it is the right mechanism: a call on the run context fails only when the engine has ended or the link's context has, both meaning the link is ending, and no backoff mends either. A bounded retry loop beside it would retry a failure that cannot be mended, so none is added.

What was missing, now built:
- `applyOwed` gave up on its first failure with a log line and left the link running. It now fails the link (`link.fail`: logged, the teams ended, exit non-zero), and a failed give owes the facts again (`giveOwed`, `owed.restore`).
- Nothing showed a seat whose registration was owed. The link now tells the engine its debt (`Config.SessionOwed`, `Config.SessionTaken`): while numbered facts are not yet taken the seat is down in status.json and the keeper's report, and `teamchat status` carries a problem saying it cannot receive.
- Tests: a registration failed on a cancelled context is owed and then given, one that cannot be given ends the link, a hook whose request ended still registers the session, and the engine's status shows the owed registration.

Task 2.3's coordinator notice is not built: it is a keeper report, a change to the keeper's report which this plan does not make. The seat's own `teamchat status` and status.json say it cannot receive.
