# Plan 00021: landing command

**Status**: Complete (682d3bc3)
**Created**: 2026-12-15
**Owner**: dev
**Priority**: High

## Overview

Landing a change on `main` is a run of by-hand commands that no file of the repository writes down:
`CLAUDE.md` states the rules (a signed `--no-ff` merge made on a `ci/` branch, CI testing the merge
commit, `main` then moving to it) and none of the steps. In practice they are a push of the merge, a
read of the CI and Public safety runs, a push of the merge to `main`, and a read of that push's log.
Twice in one day a careful reader got it wrong in the same way: a run list by
branch name returned the runs of an older commit under a reused name, and a push to a name that already
held an older landing was rejected without anyone reading the rejection. The class is a landing step that
trusts a name where it should trust a commit (issue 139).

This plan builds one Go command that does the reads and refuses. It lives in the `qa` module as project
tooling, beside the driver and the rules, because it is a developer's tool and no part of the shipped
commands in `cmd/`. It never decides what to land; it takes the merge commit and the branch name it was
pushed under, and it says yes only when the commit's own checks say yes.

## Goals

- A run of a check is matched to the merge by the commit's sha; a run of any other sha is no run.
- A push to a branch name that already exists on the remote is refused, naming the sha the name holds.
- The push to `main` happens only when every required check has a completed success on the merge's
  sha (the list holds the Public safety jobs among the others); the command prints the push's
  `old..new -> main` line, or fails with the refusal it read.
- A check that could not reach a verdict (no run yet, still running, the list unreadable, a required
  check absent from the runs) is a failure, never a pass.
- The required checks are read from `.github/actions-qa-ci.yml` (`requiredChecks`), the one place the
  list is kept, so the command cannot drift from branch protection.

## Non-Goals

- Making the merge, signing it, or choosing the branch name: those stay with the person landing.
- Waiting: the command reports the state it read and exits; the caller decides when to ask again.
- Replacing branch protection, which stays the hard refusal on the remote.
- Any change to the hooks daemon's push guard; whether a reused-name refusal also belongs there is a
  question for that tracker once this command exists.

Every run of a required check on the sha must have succeeded, only a full sha is judged, and `push`
takes the branch and repeats the branch read.

## Tasks

### Phase 1: The reads, against a fake forge

- [x] ✅ **Task 1.1**: A package `qa/land` with a `Forge` interface (the remote's branch heads, the check
  runs of a sha, the push) and a fake of it, and tests that fail first: a reused branch name, runs of
  another sha, runs not yet started, a required check missing from the runs, a failed required check,
  a Public safety job missing, and a refused push.
- [x] ✅ **Task 1.2**: The decision function over the fake: one verdict per merge sha, each refusal named.
- [x] ✅ **Task 1.3**: The required-checks reader for `.github/actions-qa-ci.yml`, tested on the file's
  shape and on a file with no `requiredChecks` (a failure).

### Phase 2: The real forge and the command

- [x] ✅ **Task 2.1**: The real `Forge` over `git` and `gh`, with no credential in argv: the push goes
  over HTTPS with the credential taken from `gh auth git-credential`, set by the command for that one
  push and not by the caller's configuration.
- [x] ✅ **Task 2.2**: `qa/cmd/land/main.go`, thin: read the arguments, call one `run` that returns an exit
  code. Two verbs: `check <sha> <branch>` (reads and prints the verdict, pushes nothing) and `push <sha> <branch>`
  (the same reads, then the push to `main`).
- [x] ✅ **Task 2.3**: Coverage at the module's floor, and the gate green.

### Phase 3: The one place landing is documented

- [x] ✅ **Task 3.1**: Write the landing steps into `CLAUDE.md`'s QA section as the command's two verbs,
  after the rules it already states (signed merge, `ci/` branch, no force push), which stay as they are.
  The steps are written nowhere in the repository today, so this adds them.
- [x] ✅ **Task 3.2**: Land it with the command's own `check`, once it exists, as its first use.

## Success Criteria

- [x] The two by-hand failures of issue 139 each fail a test, and the command refuses each.
- [x] A merge whose runs are all on another sha is reported as having no runs, never as green.
- [x] `push` cannot move `main` without a completed success on every required check, the Public safety
  jobs among them, for the merge's own sha.
- [x] `qa/land` meets the module's coverage floor and the gate passes.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/YYYY-MM-DD/<entry>.md — see CLAUDE/PlanJournalling.md. -->

- Issue 139 is the request; this plan is its design.
- Landed on `main` at 682d3bc3, moved there by the command itself.
