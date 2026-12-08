## 18:11 · action · — — Phases 1 and 2 written, waiting for CI

Phases 1 and 2 are written, with no Go toolchain in the session, so CI is their first compile and test run.

- Typing: the sync answer's `m.typing` is read in `matrix/sync.go`, the member filter asks for it (goldens updated), teamsync tells the engine through the optional `team.TypingSink`, and `window.dueAtTyping` holds HUMAN items while a human types, to `typing_cap`. A typing report the link was given longer ago than the cap is treated as over, so a lost answer cannot hold a delivery.
- Limits: `human_settle_s`, `human_ceiling_s`, `typing_cap_s`, `coalesce_quiet_s` and `coalesce_ceiling_s` are roster limits with today's values as defaults; `Engine.windowOf` builds a team's window, a ceiling never under its settle.
- Not built: edit folding (Task 2.3), the batch verb (Phase 3) and the counters (Phase 4). The batch verb needs a verb in the wire, client and CLI tables and in the help goldens, which is too much to write without a compiler; it waits for a session with Go.
- A fact-check of the plan found the overview still speaking of Phases 1 and 2 as unbuilt, and Task 1.4 naming the event's own timeout, which the code does not read; both are corrected.
