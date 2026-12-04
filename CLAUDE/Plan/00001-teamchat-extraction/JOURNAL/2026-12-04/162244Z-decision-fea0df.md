## 16:22 · decision · — — Owner decision recorded; go-qa-ci arm64 pins merged

The owner decided the docs-only question for all three extracted repositories in
LongTermSupport/lts-agentic-go-kit issue 2: CI and the public-safety scan run on every push. The two
`actionsqaci.docsOnlyPush` exceptions in `.github/actions-qa-ci.yml` now name that issue as their
decision, in place of this repository's issue 60, which recorded the interim ruling.

A plan fact-check refuted Task 5.2's "when that pull request lands": go-qa-ci pull request 24 is
merged (merge commit 8fcbc37). Task 5.2 and the seed step's comment now say the switch is ready to
do; the switch itself is not made here.
