# Review of origin/ci/plan-12-hold (tip 3c939f2), reviewer 4

Ran: git diff origin/main...origin/ci/plan-12-hold, read the changed code and tests in an extracted copy. `go test -race ./member/state ./paths ./internal/member/link` was started in the background from the extracted tree; its output file was still empty when this report was written, so NO race verdict is reported here.

## Defects

1. MEDIUM, internal/member/link/keptholds.go:93-106 (keep, forget, writeKeptLocked). An unreadable holds.json is shown as hold "kept" (restoreHolds), but l.kept.file stays empty. The next keep() of any signal or notice writes a fresh file over the corrupt one and calls l.release(holdKept), so the "cannot be read" hold vanishes without anyone fixing anything, and the corrupt record's content is replaced. Scenario: corrupt holds.json, restart, a signal cannot be told; holds.json is rewritten with one entry and the unreadable-record hold is gone. This breaks "never treated as empty". Fix: keep a flag that the record is unreadable and refuse to write (or keep the hold) until the file is removed.

2. MEDIUM, keptholds.go:90-106 and holds.go:96-103. The 17th hold: keep() gets ErrHoldsFull and shows hold "kept", but the 17th identity is in no file, so a restart loses it. holdKept is also released by any later successful write: forget() after a signal is told writes successfully and clears "a hold cannot be kept" while the dropped identity is still not recorded. The drop is visible only until the next successful write.

3. MEDIUM, keptholds.go:50-52 with holds.go (map keyed by kind). The file can hold up to 16 identities, but memory shows one hold per kind (last identity wins), and release(kind) drops every identity of that kind. A restart shows only one hold per kind (the last restored), so 16 held signals read as one. Held identities are not individually visible or clearable.

4. MEDIUM (the builder-noted gap), opsignal.go:98-107, 114-121. Real stuck state: a signal hold (and its kept entry) is cleared only by a later signal that is successfully told (release(holdSignal) at lines 120 and 146). A signal that disappears, or is stale/past (`!current` path, line 102), does not clear it. Reboot signals are rare, so a seat can stay shown down for weeks, and across restarts, with the only exit being "send a valid signal". The fix text (fixSignal) does not mention deleting holds.json, and fixKeptUnreadable is not shown for these holds. Suggested exit: an explicit operator verb (or admin command) that releases a named hold, plus naming holds.json removal in fixSignal; or expire a signal hold when its signal's own end time has passed (the signal is then moot).

5. LOW, keptholds.go:109-127 noticeID. The digest is of the team names and line kinds only (8 bytes of sha256, 16 hex). Two different bad notices naming the same teams share one identity, and an empty notice hashes to a constant. This is deterministic and stable, and contains no text, but the identity cannot tell a repaired notice from another bad one for the same team. Release is by kind anyway, so impact is low.

6. LOW, restoreHolds (keptholds.go:38-54). A restored hold is not logged on stderr (l.holds.set direct, not l.hold), so a restart shows it in status only. Minor against "diagnostics go to stderr". A holds.json with a different run's identities cannot happen (path is per run); a stale file with an old signal shows as a hold until a signal is told (see 4).

7. LOW, tests. keptholds_test.go has no test for: the corrupt file then a later keep (defect 1), the 17th then a forget (defect 2), a restart with two identities of one kind (defect 3). TestAFullHoldRecordIsShown does not check that the 17th identity is absent from a restart. `until` polling is used in TestASignalToldLetsTheKeptHoldGo (a poll, not a sleep; acceptable if it is the package helper).

## Checked and fine

- (1) restartedLink shows the hold without meeting the input: restoreHolds is called at the end of build; test asserts exit code 0 and no frames; no crash loop (a read failure is a hold, not an exit).
- (2) holds.json holds kind, id (16 hex, validated by SignalIDRule), why (closed set); no text; the tests check that SECRETTEXT is absent.
- (5) Write goes through homefs Root.Replace with mode 0600 (state.Write); path is in Run.Dir so the paths separation tests list Run.Holds; the in-link set is guarded by kept.mu (keep, forget, restore all lock).
- Plan edits: Plan 00017 note says the token name is held back until the owner rules (PLAN.md Owner line and the journal entry). Plan 00004, 00003, 00012 notes match the journals as far as read (00012 PLAN.md status line and Task 2.7 text are accurate to the code, except "let go only when ... the input is fixed" which has no code path, see defect 4).

## Race run result (added after the run finished)

go test -race: member/state ok, paths ok, internal/member/link FAILED:
TestASignalToldLetsTheKeptHoldGo (keptholds_test.go:81): after a told signal, the restarted link still shows the hold for 00000000000000a2.

8. HIGH (test), keptholds_test.go:78-81 with holds.go:96-102. release() deletes the in-memory hold first, then calls forget() to rewrite holds.json. The test polls the in-memory list (until len(l.holds.list())==0) and then restarts from the file, so it can read holds.json before forget() has written it. A flaky test under -race, and it shows the real ordering gap: memory says the hold is gone while the file still keeps it (a restart in that window, or a failed write, resurrects the hold). Fix: forget the file first or poll the file; surface a write failure (it is already shown as hold kept).
