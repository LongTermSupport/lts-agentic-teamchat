## 14:49 · action · — — The widened detector seen red on the present tree: 24 sites

The widened detector (project_start_error_only_logged, now over the scope of the previous entry) run red on the unfixed tree: `go vet -vettool=<qa/driver> ./internal/member/link/ ./internal/member/engine/`, 24 diagnostics, before any fix. Its table test and fixture (qa/rules/testdata/src/startlog) are green: the fixture now holds the variable form, other log helpers, an else branch, an error in a condition and the clears (return, keep, count, owe, end the link, surface as a hooktext line).

Sites, file:line:
internal/member/link/hooks.go:63 internal/member/link/hooks.go:126 internal/member/link/hooks.go:167 internal/member/link/hooks.go:173 internal/member/link/hooks.go:229 internal/member/link/hooks.go:322 internal/member/link/hooks.go:342 internal/member/link/hooks.go:369 internal/member/link/hooks.go:387 internal/member/link/hooks.go:409 internal/member/link/link.go:263 internal/member/link/link.go:336 internal/member/link/link.go:365 internal/member/link/link.go:630 internal/member/link/membership.go:128 internal/member/link/membership.go:154 internal/member/link/membership.go:159 internal/member/link/membership.go:175 internal/member/link/opsignal.go:51 internal/member/link/owed.go:94 internal/member/link/owed.go:100 internal/member/engine/teams.go:163 internal/member/engine/teams.go:182 internal/member/engine/teams.go:265 

Every one is fixed in the commits that follow, or listed for the owner.
