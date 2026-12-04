## 16:18 · decision · — — Every push runs CI; arm64 runs the full go-qa

Ruling applied (reversible, pending the owner; recorded as issue 60): CI and the public-safety scan
run on every push, documentation included, because branch protection needs the checks on every
commit main moves to and the leak scan must see documentation. The public-safety job moved to its
own workflow so each is excepted on its own. actions-qa-ci v0.2.0 has no `docsOnly.exempt` (it is
on actions-qa-ci main, unreleased, and v0.2.0 would refuse the key), so the two entries are
`exceptions` with hazard, scope and issue 60 as the decision; Task 5.3 converts them.

The arm64 job now runs the full go-qa run: golangci-lint 2.14.0 and ast-grep 0.50.0 are seeded from
their linux/arm64 archives, each checked against go-qa-ci pull request 24's sha256 pins before
unpacking. Verified locally on an arm64 machine first: both archives matched the pins,
`go-qa install-tools --check` found both, and the full run passed (fmt, golangci, summary and every
other tool). Task 5.2 now tracks removing the seed step.
