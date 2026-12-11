## 16:35 · decision · — — Task 2.7 review fixes: identity-keyed holds, overflow marker, exits

Reviewer 4's findings on Task 2.7, verified in the code and fixed (the decision stands: the hold persists, by identity, and clears only when the session is warned or the input is fixed).

1. An unreadable holds.json was shown as a hold, but the next keep rewrote the file and cleared it. Now the link remembers the record is unreadable, never writes over it, and the hold names the one action: remove holds.json from the run directory, then restart the member.
2. The 17th hold was shown but not recorded. Now the file carries an overflow marker (closed, no text), written when a hold is dropped for want of room. A restart shows it; a write or a release never clears it; it clears only when the file is deliberately removed (the dropped identities cannot be re-found, their input is taken). The hold of a dropped signal exists in memory only and has no end until restart.
3. Memory kept one hold per kind and release(kind) dropped all. Now a hold is keyed by kind and identity, released alone, each shown after a restart; the display is bounded at 8 with a count of the rest.
4. A signal hold had no exit. Each signal hold now records the signal's own end (UntilMS); a signal that cannot be timed is held for a week, the longest a signal can run. The hold lets go by itself then, file first. A notice has no end time: it clears when a notice for the same teams is told, or by removing the file. fixSignal and fixNotice name these actions.
5. noticeID is by the set of teams alone, on purpose: a repaired notice for the same teams must have the same identity to release the hold, so the failing reason cannot be part of it; a different bad notice for the same teams replaces the reason of the same hold. Restored holds are logged on stderr once at link start.
6. (coordinator) release deleted the memory hold before rewriting the file, so a restart or a failed write in that window brought a hold back although the session was warned, and the test polled memory. Now the file is written first (a failed write keeps the hold shown), then memory is dropped; the test waits on the taken report, which follows the release.

Could not reproduce: none of the reviewer's scenarios; finding 6's cross-run file cannot happen (the path is per run).
