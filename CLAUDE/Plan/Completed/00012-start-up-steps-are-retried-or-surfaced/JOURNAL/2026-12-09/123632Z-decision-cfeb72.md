## 12:36 · decision · — — No retry and no coordinator notice from the seat: what the code allows

The plan's retry tasks (2.1, 2.2) and the coordinator notice half of 2.3 are settled by what the code showed, not built.

No retry: a session registration cannot fail transiently in this tree. The engine's SetSession and every other engine call the link makes fail only when the context they are given ends or the engine has ended, and the link gives them its run context (owed.go, issue 73), so such a failure means the link is ending, which the link now says and acts on (it finishes) rather than logging and running on. The one start-up call with a real, non-ending failure is the add of a team (the seat lock adopted, the store loaded); it consumes the seat's lock descriptor, so a second try is not possible on the same lock, and the keeper owns re-adding.

No notice to the coordinator from the seat: a team whose add failed is not held, so the seat has no session in that team to post a notice with. What a failed add now gives is status: the team shown as down in `teamchat status` and status.json beside the refused ones, which is where a seat's own agent, its keeper's report and a human look. A coordinator's notice would need a keeper-side report of the failed add; that is a separate change to the keeper's report and is not part of this plan.

Remaining: the independent review, and the question of which version the three seats ran (asked on the issue).
