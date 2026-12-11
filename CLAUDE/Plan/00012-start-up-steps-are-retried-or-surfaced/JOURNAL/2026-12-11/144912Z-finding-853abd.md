## 14:49 · finding · — — The start path read in full: what is in the detector's scope and what is left out

Reading of the start path (Task 1.1 completed; the first entry left the engine start and the presence announcement unread).

Read in full: link/link.go, hooks.go, owed.go, membership.go, opsignal.go and engine/teams.go (Add, load, start).

- The presence announcement is not a call: a member is online because its sync sets `set_presence=online`; the only SetPresence calls (link.leave, link.finish) set it offline, at the end of a seat or the session. There is nothing to announce at start, and the ending functions have nothing left to surface to.
- The engine's start is `Engine.Run` (no logged error) and the add of a team, `Engine.Add`, `load` and `start` (teams.go): in scope.
- Start path, in scope: link.go awaitLaunch, awaitAdds, dispatch, add, build, writeRender, recordRender, reportStates; owed.go applyOwed; hooks.go every hook answer (preToolUse, serveHook, countUnusable, answerHook, tellSession, sessionStart, bareFrame, prompt, uncounted, handover, stop, workLines, floorLines); membership.go (announceTeams, announce, owedMembership, recordTold, tellFrame); opsignal.go (queueSignal, drainSignals, notice, signal, owedSignalLines).
- Left out, each because an error there has nothing left to reach: link.Run (the link.lock release after the run), link.run (the keeper's pidfd close in its exit defer), finish, leave, remove, owed (a leave), teardown, stopReading, closeFile (all end the link or a team), send (a keeper that cannot be written to shows as EOF on the control socket, which dispatch ends the link on), hooks.sessionEnd (the session's end), logf and logErr themselves. facts.go and server.go are outside the declared scope: the facts file's `Fprintf` errors are returned there, and the server's logs are of a connection that has already gone.
- Not logged-and-passed: the engine's own 92 `e.logf` lines are the delivery loops' retry reports and are not start steps; the engine is in scope only where a team is added.
