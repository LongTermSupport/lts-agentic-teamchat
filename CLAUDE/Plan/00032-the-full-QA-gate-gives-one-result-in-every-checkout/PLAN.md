# Plan 00032: the full QA gate gives one result in every checkout

**Status**: Not Started
**Created**: 2026-12-24
**Owner**: dev
**Priority**: High

## Overview

The full gate, run from the repository's main checkout, stops at its first stage with formatting
diffs on 47 fixture files under `qa/rules/testdata/`. The same commit run from a linked worktree
passes. The shared kit repository sees the same symptom (36 old fixture files in its checkout, a
fresh repository of the same tree passes), so this is one root problem seen in two repositories,
not two. The issue is [#200](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/200).

A gate whose verdict depends on where it is run cannot be a pre-commit check. Until it is fixed,
the rule is: run the gate from a worktree or a fresh copy, never from the main checkout. This
plan finds why a checkout differs, and fixes that cause, not the symptom: waving the stage through,
or excluding the 47 files, is a refused fix.

## Goals

- The named cause of the difference between a checkout and a worktree of the same commit.
- The same gate result from every checkout of the same commit.
- A check that fails when the file list the gate works on differs between a checkout and a worktree.

## Non-Goals

- No exclusion of the fixtures to make the red go away, and no change to the formatter's rules.
- No change to the gate in the main checkout by an agent running it there: it is run in a copy.

## Tasks

### Phase 1: find the cause

- [x] ✅ **Task 1.1**: reproduced in disposable clones with the stage alone (fifth finding): the 47
  files appear only at v0.10.0 with ignored Go present. The full diff of the two file lists beyond
  `testdata` is answered by the detector of Task 2.1: no difference for what the formatters change.
- [x] ✅ **Task 1.2**: cause named (the stage's file list depends on whether the checkout holds
  ignored Go; the testdata rule is in v0.12.0). The cause is in the QA tool's stage and v0.12.0
  carries its fix, so no upstream unit is needed beyond the full-list diff above.

First finding, before Task 1.1: the stock `gofmt -l qa/rules/testdata` lists the same two files in
the main checkout and in a linked worktree of the same commit, not 47. So the stage's 47 files do
not come from stock `gofmt` over the tree; the difference lies in how the gate's own `fmt` stage
picks its files or which formatter it runs. Task 1.1 reproduces with the stage's own command.

Second finding, a first cause withdrawn: an earlier version of this plan said the stage walks the
ignored scratch tree of the main checkout (88833 Go files against 1589 tracked). That was read from
a formatter run made directly, not through the gate's stage, so it says nothing about the stage.
The stage's own code, at the pin this repository uses (v0.10.0) and at the newer revision, decides
what the formatter is given in `internal/tools/ignored.go`, `fmtScope`: the scope's own paths if
any, else, where **some Go source is git-ignored**, the Go files git would publish
(`gitscope.GoFiles`), else the whole module directory.

Third finding, the working cause (read from the code, to be shown by a run): that rule makes the
file list depend on whether the checkout holds any ignored Go. The main checkout does (its ignored
scratch tree), so the formatter is handed git's list, which includes the tracked fixtures under
`testdata`; a clean linked worktree holds none, so the formatter is handed the whole module
directory and skips `testdata` as Go does. The pin has no rule dropping `testdata` from git's list
(the newer revision has `leftOutByGo`, which drops a `testdata` directory and one named with a
leading `_` or `.`). So the same commit gives two different file lists, and the fixtures that are
not formatted fail only in the first. The kit repository shows the same symptom for the same reason
(its checkout holds ignored Go, 103114 files against 469 tracked). A run that prints the files the
formatter was handed, in a checkout with one ignored Go file and in one with none, shows it (Task 1.1).

Shown by a run (fourth finding): the formatter handed the Go files git lists (1586 in a clean clone
of this commit) reports 94 header lines, which is 47 files, all under `qa/rules/testdata/`: the
count in the issue. A run through the stage itself, and the full diff of the two lists, are still
Task 1.1.

Which revision has the rule: read from the QA tool's repository, `leftOutByGo` is absent at the
released tags v0.10.0 and v0.11.0 and present at revision 56add1f04b69, which is not a released tag.
So a pin bump needs a release first, and the kit repository, pinned at v0.11.0, has the same
symptom for that reason.

Shown by the stage itself (fifth finding), three disposable clones of one commit, the stage run
alone (`go-qa run -no-fix -t fmt`):

- v0.10.0, no ignored Go: the stage passes.
- v0.10.0, one ignored copy of the fixtures: the stage fails and names 47 distinct fixture files
  under `qa/rules/testdata/`, the issue's count.
- v0.12.0, the same ignored copy: the stage passes.

So the cause is named: at v0.10.0 the stage's file list depends on whether the checkout holds any
ignored Go, and v0.12.0 (tagged, carrying the testdata rule) makes the two lists agree for this
tree. The unchecked remainder is the full diff of the two lists beyond `testdata`, below.

What stops it coming back is the file listing, not a pattern for one directory: the stage hands the
formatter the same set in every checkout. The newer revision does it for `testdata` only; a git
list and a whole-directory listing can still differ elsewhere (an untracked, unignored Go file is in
both; a generated file is in the directory and not in git's list), so Task 1.1 diffs the two lists
in full, not only for `testdata`. The fix is then a release of the stage's rule and a bump, or a
further change to the stage; Task 1.2 says which after the run. Excluding
`testdata` or `untracked/` in the lint configuration would narrow a rule, the owner's decision, and
fixes one directory, not the class. Whose stage it is: the QA tool's (go-qa-ci), so any change to the
stage is that repository's.

### Phase 2: the detector, then the fix

- [x] ✅ **Task 2.1**: the detector. The stage is the QA tool's, so the detector belongs in that
  repository's tests, and it is done there: a test that the formatting stage rewrites the same
  files with and without ignored Go (its pull request 121). Its first run at v0.12.0 showed no
  difference beyond `testdata`, which answers the open remainder of Task 1.1 for what the
  formatters change.
- [x] ✅ **Task 2.2**: the fix: the pin in `qa/go.mod` and `qa/go.sum` is bumped to v0.12.0 and
  landed on `main` (merge `b406c424`). The full gate passed from a worktree of that commit, and
  in a fresh clone of main (`89084eea`) holding an ignored copy of the fixtures named
  `testdata`: every stage passed, the formatting stage included. What stops it coming back is
  the detector of Task 2.1 plus the pin.

### Phase 3: review and land

- [ ] ⬜ **Task 3.1**: independent review of the cause and the fix; the full gate from a worktree
  and from a fresh copy; land by a signed merge from `main`.

## Success Criteria

- [ ] The cause is named in the plan, with the evidence that produced it.
- [ ] The full gate gives the same result from a checkout and a worktree of the same commit.
- [ ] A test fails when the two file lists differ.

## Delivery & Milestones

- None yet.
