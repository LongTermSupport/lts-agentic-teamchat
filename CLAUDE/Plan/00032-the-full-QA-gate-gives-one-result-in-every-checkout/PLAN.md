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

- [ ] ⬜ **Task 1.1**: reproduce in a disposable copy of the main checkout (state included: ignored
  files, the git configuration, the exclude files), never in the main checkout itself. Record
  which differences between that copy and a fresh clone of the same commit are needed to produce
  the 47 diffs, by removing them one at a time.
- [ ] ⬜ **Task 1.2**: name the cause and its class, and the hazard of the class, in this plan. If
  the cause is in the QA tool (how its fmt stage lists files), say so and open the unit upstream
  with the reproduction; this repository then waits on a release of it.

First finding, before Task 1.1: the stock `gofmt -l qa/rules/testdata` lists the same two files in
the main checkout and in a linked worktree of the same commit, not 47. So the stage's 47 files do
not come from stock `gofmt` over the tree; the difference lies in how the gate's own `fmt` stage
picks its files or which formatter it runs. Task 1.1 reproduces with the stage's own command.

Second finding, the likely cause: the `fmt` stage is the QA tool's formatter step, which runs the
`golangci-lint` formatters (`gofumpt`, `goimports`) over the working tree, not over the files git
tracks. The main checkout holds an ignored `untracked/` tree of scratch and linked worktrees: 88833
Go files under it against 1589 tracked. The formatter run there did not finish in 42 minutes, and
the same command in a clean linked worktree reports no file to change. So the checkout differs from
a worktree by what it holds that git ignores, and the stage reads ignored files, including other
copies of this repository's own fixtures. What stops it coming back is the file listing, not a
pattern added for one directory: the stage must work on the files git lists (tracked, plus untracked
and not ignored), the same set in every checkout. Excluding `untracked/` in the lint configuration
would narrow a rule, which is the owner's decision, and fixes one directory, not the class; the
fix is in the QA tool's stage (upstream) with the Task 2.1 test as the detector here. Still to
prove, not yet shown: that the 47 files are the fixtures of the copies under `untracked/`.

### Phase 2: the detector, then the fix

- [ ] ⬜ **Task 2.1**: a test that lists the files the fmt stage works on in a checkout and in a
  linked worktree of the same commit and requires the same list; red on the defect first.
- [ ] ⬜ **Task 2.2**: the fix of the named cause, with what stops it coming back stated in the plan:
  the detector of Task 2.1 blocking in QA.

### Phase 3: review and land

- [ ] ⬜ **Task 3.1**: independent review of the cause and the fix; the full gate from a worktree
  and from a fresh copy; land by a signed merge from `main`.

## Success Criteria

- [ ] The cause is named in the plan, with the evidence that produced it.
- [ ] The full gate gives the same result from a checkout and a worktree of the same commit.
- [ ] A test fails when the two file lists differ.

## Delivery & Milestones

- None yet.
