## 19:44 · decision · — — Task 3.3 unit 3b: the verdict's age and the unreadable verdict

Task 3.3 unit 3b, before its first commit: the verdict's age and the unreadable verdict.

Question (from review): the keeper writes verdict.json only when the verdict changes, so a steady ok ages; a bound on the file's own time would then drop a healthy seat to no reading.

Decision 1, the age. The keeper rewrites verdict.json with a fresh at_ms when the file's at_ms is older than proto.KitAnnouncePeriod, even when the verdict is unchanged: a heartbeat on the period, taken at the poll it already does every 5 s of its clock. The link posts a verdict only while its at_ms is no older than proto.ModelVerdictFresh by the link's wall clock; an older one counts as no reading (nothing posted, said once in the link's log by name). So a keeper that stopped and left its file behind is no longer posted as ok by a live link; the host's own bound on the event's server time still covers a link that stopped. The premise that the keeper and the link live and die together is tested in this unit (a link whose keeper's file stops being refreshed posts nothing after the bound, on the fake clock).

Decision 2, the unreadable verdict. state.ErrNoVerdict stays as it is: a missing file is its own error, not nil. A file that is there and cannot be read is a different case, and the host's view must tell it from none. The link posts the word "unreadable" for it (the grammar admits any lowercase word; the period limit applies), and the host's tick says a problem for any carried word that is none of ok, unverified, below, so an unreadable verdict file reaches the team and not only the link's log. Open for the readers: whether the word is "unreadable" or the problem is raised from the file's absence of refresh alone.

What stops it coming back: both are tests on the fake clock (a stale file, a refreshed file, an unreadable file) and the view test that a carried word outside the three is a problem.
