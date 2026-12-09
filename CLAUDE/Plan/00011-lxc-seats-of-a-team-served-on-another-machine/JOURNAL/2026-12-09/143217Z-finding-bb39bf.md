## 14:32 · finding · — — The independent review: two blocking findings and four more

The independent review of the whole of this plan (an Opus reviewer, read only) found two blocking and four should-fix points. Nothing was run; each is traced through the code.

Blocking:

1. A seat whose bundle was never placed is adopted on a first apply. `adopt` refuses a seat whose record already says the bundle is not placed, but a fresh host has no record, so the seat is recorded joined and its unit placed; apply never looks in the guest for the bundle. D2 says such a seat is held back by name. The test `TestPresentAdoptsAMemberOfATeamServedElsewhere` asserts the outcome and so passes for the wrong reason.
2. A remote seat's duty is lost. The copy's duty comes from `Team.DutyOf`, and the team built for a served team has no coordinator and no duties, so a remote liaison would be written as a worker, on every apply, into the host copy and the guest's membership. Remote LXC seats are workers today, so nothing is wrong yet; a remote liaison would be.

Should-fix: the boot test stops before the session is restored (Task 2.3 is still open); one remote seat declared absent refuses every apply on the host, ignoring `--only-teams` and `--member`, and a remote seat cannot be removed at all; no test covers a mixed local and remote host, `--only-teams` or `--member`; the source check's bridge-link part is skipped for a remote seat with no stated reason.

What was checked and holds: a team cannot be both local and served elsewhere; a team flipping between the two is handled; the absent phase never removes or sets aside a remote seat; a refused seat's record is left as it was; a corrupt record fails fast; no install-specific name is in the code, comments, plan or journal.

These become tasks 5.1 to 5.6 of this plan, to be fixed before the plan closes.
