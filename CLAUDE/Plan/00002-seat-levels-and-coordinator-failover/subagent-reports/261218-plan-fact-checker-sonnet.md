# Fact check: Task 4.9 and the failover doc warning

| # | Claim | Verdict | Evidence |
|---|---|---|---|
| 1 | A member sees only the roster; facts.go derives StandbyDeclared from the roster failover key; fenceIfDue arms from it | VERIFIED | internal/member/teamsync/facts.go:24 `standby: r.DeclaresStandby()`, :92 sets h.StandbyDeclared; proto/roster.go:182 DeclaresStandby = r.Failover.set(); teamsync.go:384 fenceIfDue requires h.StandbyDeclared |
| 2 | Fence and replay arm with a standby declared even with TEAMCHAT_FAILOVER unset | VERIFIED | The only non-test read of TEAMCHAT_FAILOVER is internal/admin/wire/failover.go:24 (admin side); nothing under internal/member reads it. Fence: teamsync.go:384. Replay: questions.go:202 `resume: ... r.DeclaresStandby()` |
| 3a | Every roster derivation goes through apply.DeriveRoster; callers apply.go, member.go, serverestore.go, view.go | VERIFIED | Non-test callers: apply.go:294, member.go:755, view.go:453, serverestore.go:270. Only other proto.Roster literal that builds a roster is internal/loadgen/team.go:191, a load-generator fixture that sets no failover key, so it is no counterexample (a plan reader may want it named) |
| 3b | deriveFailover writes the failover key from the declaration alone | VERIFIED, one nuance | apply.go:467-488 reads only team.Coordinator, team.Standbys and member eligibility, with no switch input. DeriveRoster:512 also sets Returning from the roster file (f.Returning), only when a primary is named. The key's presence is from the declaration alone |
| 4 | docs/coordinator-failover.md carries the matching warning | VERIFIED | docs/coordinator-failover.md:31-36 (uncommitted): fence arms on the declaration alone, three minutes of failed syncs, blocking item. Duration matches proto.FenceAfter by the doc's own wording; I did not check its value (3m) |

No REFUTED claims.
