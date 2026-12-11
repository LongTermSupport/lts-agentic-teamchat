## 17:19 · decision · — — Task 2.7 round 3: a later notice releases notice holds; failed writes carried

Reviewer 5's findings on the Task 2.7 fixes, verified and fixed.

M1 reproduced (red seen): a hold whose write failed was in memory but not in the file, so the next successful write lost it and let go the record's own hold. A keep now adopts its result into the record before writing, so the next write that succeeds carries every hold kept.

M2 reproduced: a notice hold cleared only for the same team set. This changes the earlier decision: a later notice told, for any teams, now lets go every notice hold (the input is fixed), file first. The identity stays for display and the file.

M3: the next steps no longer claim a signal hold ends by itself when only memory has it. fixSignal says it ends by itself once holds.json records it, and otherwise names removing holds.json and restarting the member; fixKeptWrite names the retry (when a hold is next kept or one ends, not on every status) and the removal. A memory-only signal hold (unreadable record, failed write, dropped at overflow) has no end time of its own; that bound is accepted rather than adding a second expiry mechanism. Expiry now pokes the status refresh.
