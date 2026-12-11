## 18:09 · decision · P6 — the liaison runtime is built read-only, as Phase 6

The previous builder found that a liaison has no questions-room runtime: the link holds, syncs and
verifies the questions room for the coordinator alone, so the filter's liaison form (Task 1.4) is never
reached, and the engine's questions verbs and `proto.Composer.Thread` refuse a non-coordinator.

The coordinator ruled (message `$CejABun7E29ENNsTFauTRgOBd_x1ukWT8jXbDaTxwIU`, 2026-12-11), option A:
build the runtime as its own phase, placed before Tasks 1.5, 3.1 and 3.2, **read-only**. The liaison
joins, verifies, becomes ready and shows its status; it folds the room into an index in memory and
never writes the index (no store key, floor, item or ready line).

Checked in code before building: the claims hold, and the runtime generalises with no wire change. The
sync filter and the verdicts already name the liaison; the index fold (`QuestionIndex.Feed`) is
independent of the reader's role; only the link's room hold, the builder's write and the verdict that
ignored every human post for a non-coordinator needed work. Recorded as Phase 6 (Tasks 6.1 to 6.4);
the verb refusals, the history window and the questions event fetch stay with Tasks 1.5, 2.3 and 3.1.
