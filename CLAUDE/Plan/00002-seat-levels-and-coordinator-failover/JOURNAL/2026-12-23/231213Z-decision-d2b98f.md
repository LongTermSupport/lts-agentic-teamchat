## 23:12 · decision · — — The remote failover-175 branch holds nothing main lacks

The remote branch `ci/failover-175` (tip 87e0233c9df973c299472cfa85079446ad5a2522) holds a made-up access-token literal in its commit baef1cbe, which the history secret scan flags on every branch of the repository (the scan walks every remote branch). Its work is on main in a later form; this is the account of the twelve files, so that its removal loses nothing.

The branch's four commits touch twelve files over their base f6ab57ef28b5. Compared with main (`git diff origin/main 87e0233c9df973c299472cfa85079446ad5a2522` over those twelve), eight are byte-identical: internal/admin/wire/failover.go, wire.go, wire_test.go, internal/apply/switch_test.go, internal/health/health.go, health_test.go, internal/health/view/announce.go and failover_e2e_test.go. Four differ, and in each main holds the later, lint-driven form with the same behaviour:

- internal/health/failover.go: main has the method `problemWithCause`; the branch has the same code as a closure `bad` inside `failoverStep`. Same checks, the same call to the diagnostic sink, the same problems returned, at each of its call sites.
- internal/health/failover_test.go: the helper `diagFor` returns (error, bool) on the branch and (bool, error) on main; the three callers swap their results. Nothing else.
- internal/admin/wire/failover_test.go: main puts the made-up token together from pieces at run time and has a `checkCause` helper; the branch has the literal token and the same cases written inline. The same cases (a newline, an access token, a bearer header, a password, a long run) are in both.
- internal/admin/wire/failoverswitch_test.go: main walks the tree with `os.OpenRoot`, the branch with `filepath.WalkDir`; the same sweep, the same allowed list and the same check.

Read line by line from the diffs; no test was run on the branch. The squashed replacement (faf22255) is an ancestor of origin/main, so the earlier verdict that the replacement is unmerged no longer holds.
