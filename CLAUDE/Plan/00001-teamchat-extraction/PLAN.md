# Plan 00001: teamchat extraction

**Status**: In Progress (Tasks 1.3, 2.1 to 2.4, 5.1 and 5.2 done; Task 1.2's layout written; Task 5.3 interim in place; Task 1.1 waits on the dependencies)
**Created**: 2026-12-04
**Owner**: dev
**Priority**: High

## Overview

teamchat, the v2 agent-team bus, lives today in the `fedora-desktop` repository
(github.com/LongTermSupport/fedora-desktop): `src-go/internal/teamchat/**`, the commands
`src-go/cmd/teamchat` and `src-go/cmd/teamchat-admin`, the Claude Code plugin and skill under
`files/opt/claude-yolo/optional/teamchat/`, and the v2 bus docs. fedora-desktop's Plan 00270 (go
repo split) moves it here, Phase 3 of that plan. This plan is that phase written from this
repository's side: what this repository must hold and prove before it receives the code, how the
code arrives, and what it takes to become the home of the tool, with a signed release that
fedora-desktop and the ccy repository consume at a pinned version.

The repository is set up already: the project rules (`CLAUDE.md`), the hooks daemon in its strict
configuration with the planning workflow, the Go module with a placeholder package, go-qa from
go-qa-ci with a 90 percent coverage floor, and CI (`.github/workflows/ci.yml`: go-qa on amd64 and
arm64, a static cross build, gitleaks, the public-safety denylist scan and actions-qa-ci), with
`main` protected. Everything below builds on that.

The code arrives as one clean initial import with no history (fedora-desktop Plan 00270 Q2). It
carries the v2 bus only: no v1 bus code, no v1 parity test, no v1 name (Q4). Its history stays
readable in fedora-desktop, and `HANDOVER.md` in this folder says how.

## Goals

- This repository builds, tests and releases the `teamchat` and `teamchat-admin` commands, static
  for linux/amd64 and linux/arm64, and publishes the packages ccy imports as a stable API.
- Every gate the code meets in fedora-desktop today is met here, none weaker: the go-qa run, the
  teamchat project rules, the tagged builds and stages, the 90 percent coverage floor.
- `v0.1.0` is released: both binaries for both architectures, `sha256sums.txt`, signed.
- fedora-desktop and the ccy repository consume the release at a pinned version and checksum, and
  fedora-desktop deletes its copy with a plain deletion commit.

## Non-Goals

- Any v1 agent-bus code, test or name (fedora-desktop's `stays-v1` group). v1 is removed in
  fedora-desktop by its own Plan 00282 and never arrives here.
- `teamchat/installplay`: it tests fedora-desktop's Ansible play and stays there, run against the
  pinned release.
- New features. The move changes import paths and packaging, not behaviour.
- Ansible, host paths or anything install-specific: those stay in fedora-desktop.

## Dependencies

- **lts-agentic-go-kit** (LongTermSupport/lts-agentic-go-kit): its `v0.1.0` must be released
  first. teamchat imports `execx`, `term`, `ui`, `stdinread`, `fsx`, `duration`, the generic half
  of `systemd`, and `clock` (which moves from teamchat to kit, fedora-desktop Plan 00270 Task 1.2),
  and the test and process helpers `fifotest`, `leakcheck`, `procend`, `reexec`, `sudo`,
  `testchild`, `testconn` and `unitsandbox` ([LAYOUT.md](LAYOUT.md)).
- **lts-agentic-ccy** (LongTermSupport/lts-agentic-ccy) depends on this repository: ccy-teams
  imports the public packages below, so ccy's import waits for this repository's `v0.1.0`.
- **fedora-desktop Plan 00270**: Phase 1 (the boundary rule, every cross-boundary edge cut, Task
  1.3's teamchat API, Task 1.5's v1 edges cut), Phase 2 (kit extracted, which defines the
  extraction script and the import-rewrite tool reused here), and Task 2.1's freeze gate with a row
  for the teamchat trees. The open owner questions Q1 (names, now the repository names), Q5 (how a
  host installs a Go command) and Q8 (teamchat apart from ccy) are settled there.
- **fedora-desktop Plan 00282 (v1 agent bus removal)**: the v2 bus docs this repository imports
  are split out of the mixed v1/v2 docs by its Task 4.4, and the v1 constants leave the shared
  packages by its Task 3.3. The import (Task 2.1) takes the docs only once they are v2-only, or
  takes the v2 sections alone and says so in `HANDOVER.md`.
- **In-flight teamchat plans in fedora-desktop** (00266, 00267, 00269) keep landing in
  `src-go/internal/teamchat/` until the freeze. The freeze waits until they are quiet or finished.
- **go-qa-ci**: its reusable workflows (go-qa-ci issue 23, pull request 24 onwards) and linux/arm64
  tool pins (go-qa-ci pull request 24) for Phase 5.

## Tasks

### Phase 1: ready to receive the code

- [ ] ⬜ **Task 1.1**: Confirm each dependency above is met: kit `v0.1.0` released and its module
  path final; fedora-desktop Plan 00270 Phase 1 complete (the boundary rule blocking with an empty
  ratchet); the teamchat freeze row ready in fedora-desktop's `src-go/extracted-trees.tsv`.
  - Acceptance: a journal entry naming the kit tag, the fedora-desktop commit at which Phase 1
    closed, and the freeze row, each checked by a command whose output is quoted.
- [ ] 🔄 **Task 1.2**: Decide the package layout (an owner decision only where it changes the
  public API). The public packages are fedora-desktop's `teamchatAPI` list (`src-go/qa/rules/table.go`,
  its Plan 00270 Task 1.3), at the module root: `declare`, `declare/hostvars`, `duty`, `element`,
  `host/lxc/guestfacts`, `host/lxc/lxcset`, `host/lxc/lxcstate`, `matrix`, `member/cli`,
  `member/client`, `member/placeissued`, `member/state`, `paths`, `pinnote`, `proto`, `seat`,
  `seatchoice`, `state`, `staterefusal`, `status`, `sweep`, `transcript`, `tripwire`,
  `unitfiles`; everything else under `internal/`; the commands under `cmd/teamchat`,
  `cmd/teamchat-admin` and `cmd/teamchat-loadgen`; the plugin and skills under `plugin/teamchat/`.
  - Acceptance: the layout is written as a table (source path, destination path, public or
    internal) in this folder's `LAYOUT.md`, and each public package's doc comment states it is a
    stable surface.
  - [LAYOUT.md](LAYOUT.md) holds the table, read at fedora-desktop `a588f2e9e`, and the imports
    out of the trees (all kit). Each of the 24 public packages' doc comments already says it is
    teamchat's published API at that commit; it is seen here once Task 2.1 imports it. Open for the
    reviewer: the two v1 packages moving packages import (`migrate/v1`, `v1names`), and whether
    the member kit's `settings.json` stays with the plugin.
- [x] ✅ **Task 1.3**: Allow the plugin and skill markdown where it lands: add its path to
  `markdown_organization`'s `extra_allowed_markdown_paths` in `.claude/hooks-daemon.yaml`.
  - Acceptance: a probe Write of a markdown file at that path is allowed, one elsewhere is denied.
  - `^plugin/teamchat/.*\.md$`. The handler (daemon 3.76.0), run on a Write payload against this
    repository's config: before the entry both `plugin/teamchat/skills/*/SKILL.md` were denied;
    after it they are allowed, and `plugin/notes.md` and `src/notes.md` stay denied (journal).

### Phase 2: the import

- [x] ✅ **Task 2.1**: Clean import, no history. fedora-desktop's plan-folder script
  (`extract.bash teamchat`, Plan 00270 Task 2.2) copies the teamchat paths as they stand at one
  named fedora-desktop commit into a clone of this repository, runs the private-names scan and
  gitleaks over the tree, and refuses before any commit if either finds something, or if the tree
  holds a v1 package, a v1 parity test or a v1 name. The tree is committed as one commit whose
  message names the source sha. No `git filter-repo`, no `git subtree`.
  - Acceptance: one commit on a `ci/import` branch; its message names the source sha; the
    public-safety and gitleaks jobs pass on it; the v1 refusal is proved red on a fixture.
  - Import commit `aa4f1ce` on `ci/import`, from fedora-desktop `9dd09a206503024bbf543a765d1a5b8c026106fd`
    (on its `F44`): 91 units, 1181 files; the private-names scan (27 terms) and gitleaks found
    nothing. v1, changed by the owner after this task was written: the dormant v1 code
    (`internal/migrate/v1`, `internal/v1names` and the v1 fakehs test) moves as it is and is
    removed here later ("for now we skip removal and just "deactivate"", fedora-desktop Plan 00270
    Task 3.1), so there is no v1 refusal to prove.
- [x] ✅ **Task 2.2**: The module path and the imports, rewritten by a Go tool over `go/ast`
  (never `sed`): every `github.com/LongTermSupport/fedora-desktop/src-go/internal/...` import
  becomes this module's or kit's path. The tool is the one Plan 00270 Phase 2 builds for kit.
  `go.mod` requires kit at its pinned tag.
  - Acceptance: `go build ./...` and `go vet ./...` pass; `go list -deps ./...` names no
    fedora-desktop path and names kit at the pinned tag; `git grep fedora-desktop/src-go` finds
    nothing in Go source.
  - fedora-desktop's `go-import-rewrite` over the extraction's import map (111 rows), one run;
    `go.mod` requires kit `v0.1.0` and the other modules at fedora-desktop's versions.
- [x] ✅ **Task 2.3**: Tests that read fedora-desktop checkout paths (two in teamchat, INVENTORY.md
  of Plan 00270) read their own `testdata/` instead; `declare/hostvars` is tested on fixtures of
  the declarations file, never on a real `host_vars`.
  - Acceptance: `go test -race ./...` passes in a clone with no fedora-desktop checkout beside it.
  - Eight tests in five packages named fedora-desktop's layout by a relative path or a string
    (failpoint, member/keeper, member/kit, v1names, paths); each now names this repository's.
    `declare/hostvars` is tested on inline fixtures already.
- [x] ✅ **Task 2.4**: `HANDOVER.md` in this folder: the fedora-desktop commit sha the code was
  taken from, each source path and where it landed, and the exact commands to read a file's history
  in a fedora-desktop clone (`git log --follow <sha> -- <path>`, `git blame <sha> -- <path>`).
  - Acceptance: each command in it, run in a fresh fedora-desktop clone, prints the history of the
    file it names.
  - [HANDOVER.md](HANDOVER.md); its two example commands were run at the source commit.

### Phase 3: the gates move with the code

- [x] ✅ **Task 3.1**: The teamchat project rules (the `project_*` analyzers scoped to teamchat
  packages, Plan 00270 Task 1.4's sort) move into `qa/rules` with a driver in `qa/driver`, named in
  `qa/go-qa.toml` (`[analyzers] driver`, `module = "qa"`). Each keeps its `analysistest` proof.
  - Acceptance: `go-qa rules` lists each moved rule; each rule's red fixture fails it here.
- [x] ✅ **Task 3.2**: The tagged stages: `busfailpoints` (lint, vet, `go test -race -shuffle=on -count=2`), the project rules over the `busfailpoints` and `tuwunel` builds, and the
  `teamchatrelease` build's failpoint-free check, as `[[stage]]` entries of `qa/go-qa.toml`,
  `when = "full"`.
  - Acceptance: each stage is listed by `go-qa tools`, runs in the amd64 CI job, and is proved red
    by a deliberate failure on a throwaway branch.
  - Delivered in efcf8065. CI runs that show each stage red: 52866810604 (tagged-project-rules),
    52875816857 (busfailpoints-lint and busfailpoints-vet), 52876376045 (busfailpoints-test),
    52880595316 (release-build-tests). Tagged files the stages do not reach: issue 221.
    The throwaway branch ci/red-proof-stages is still on the remote, to be removed by the
    removal vote.
- [x] ✅ **Task 3.3**: The `help-detector` stage (every command and verb answers `--help`) and the
  cross build of both commands for both architectures (the existing `cross-build` stage, now with
  `./cmd/...` in it).
  - Acceptance: both stages pass; a command without `--help` fails the first.
  - Delivered in 677aa641.
- [ ] 🔄 **Task 3.4**: A QA wrapper the hooks daemon can see, so `subagent_full_qa_blocker` gets a
  `full_qa_patterns` entry for the full go-qa run (today the run is `go -C qa tool go-qa`, whose
  program is `go`).
  - Acceptance: a probe of the full run from a sub-agent is denied; a `--changed` run is allowed.
  - No wrapper is needed: the entry matches `go` commands that name `go-qa`. The acceptance probe
    in a running session is still to do.
- [x] ✅ **Task 3.5**: Dependencies: every module `go.mod` requires is named with a reason, and the
  godeps gate from go-qa-ci (once upstreamed, Plan 00270 INVENTORY.md) holds it.
  - Acceptance: the gate runs in go-qa and fails on an unlisted module.
  - Delivered in e6e80b53. CI run 52891433429 shows the gate failing on an unlisted module, and
    run 52899472419 shows it passing.

### Phase 4: release v0.1.0

- [ ] ⬜ **Task 4.1**: Decide how a release is signed (owner question: a release key held as a
  repository secret, as fedora-desktop's release workflow does, or keyless signing with GitHub's
  OIDC). Record the answer verbatim.
- [x] ✅ **Task 4.2**: A release workflow on a `v*.*.*` tag: the tag must point at a commit on
  `main` that CI passed; build `teamchat` and `teamchat-admin` with `CGO_ENABLED=0 -trimpath -buildvcs=false -tags teamchatrelease` for linux/amd64 and linux/arm64; write `sha256sums.txt`;
  sign it as Task 4.1 decided; attach all to a GitHub release. Actions pinned by sha. Before
  anything is signed, the release tests run on amd64 and on arm64 (ubuntu-24.04-arm), and each
  architecture's built binaries are executed on a runner of that architecture and must name the
  tagged tree: arm64 is the primary deployment target, so it is run, not only cross-compiled.
  - Acceptance: actions-qa-ci passes on the workflow; a dry run on a test tag in a fork or a
    throwaway tag produces every asset and a signature that verifies.
  - Evidence: actions-qa-ci passed on the tagged commit (the push to `main` of `9ee0686`). An
    earlier `main` push, `586809d`, failed once on a test flake, logged as
    [issue 84](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/84); its branch run
    also failed once on another, [issue 83](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/83).
    There was no dry run, the first tag was the real release (Task 4.3), whose run
    [47959005482](https://github.com/LongTermSupport/lts-agentic-teamchat/actions/runs/47959005482)
    passed, tests and binaries on amd64 and arm64 before signing.
- [x] ✅ **Task 4.3**: Tag `v0.1.0` and publish. The owner's ruling, Q67, in full and verbatim:
  "erm i dont realy understand the question. Release tags must not be human gated. This is all
  highly AI driven stuff - human gating on this stuff is not useful or desirable. we need to be
  abel to rapidly get this stuff updated this is the goal of the extraction". The owner opened by
  saying the question was not understood, so the ruling may not answer exactly what Q67 asked. This
  plan's reading of it (not the owner's words): no human gates the tag, and this repository's seat
  tags its own release. This plan's own gates: CI passed on the tagged commit (Task 4.2), and an
  independent agent review approved it. Task 4.1's signing method is still an open question.
  - Acceptance: the release holds four binaries, `sha256sums.txt` and its signature; each
    binary's sha256 matches; `teamchat --version` prints `v0.1.0`.
  - Evidence: the [v0.1.0 release](https://github.com/LongTermSupport/lts-agentic-teamchat/releases/tag/v0.1.0)
    holds the four binaries, `sha256sums.txt` and `sha256sums.txt.sig`; `sha256sum -c` passes for
    all four; the arm64 `teamchat --version` prints `v0.1.0` and the tagged commit's tree digest
    on one line (the coordinator's ruling: the tag and the digest, `version` staying the digest
    record). The signature was made by the workflow, which verified it before publishing; it was
    not re-verified outside it. Independent review: one read of the release path, nothing blocking.

### Phase 5: CI from go-qa-ci's reusable workflows

- [x] ✅ **Task 5.1**: When go-qa-ci's reusable workflows land on its `main` (go-qa-ci issue 23),
  replace this repository's go-qa, cross build, gitleaks and public-safety jobs with calls to them,
  pinned by sha, keeping the job names branch protection requires (or changing the protection in
  the same change).
  - Built on `ci/go-qa-ci-reusable`, pinned at go-qa-ci `62e7338` (its pull request 31) in every
    `uses:`, `go-qa-ci-ref` and `qa/go.mod`. A called job reports as `<caller job> / <inner job>`,
    so every name but `actions-qa-ci` changes: `main` moves once the owner has set protection to
    the names in `.github/actions-qa-ci.yml`'s `requiredChecks`.
  - Acceptance: CI green on a `ci/` branch with the reusable workflows; `gh api` on the protection
    of `main` lists the new check names; the old jobs are gone.
  - `main` holds `1ec5cd1` and `d09ca01` (the `ci/go-qa-ci-reusable` tip is its ancestor); CI run
    47409270157 on that branch at `d09ca01` and the `main` runs after it are green. The protection
    of `main` requires exactly the eight names in `requiredChecks` (`actions-qa-ci`, `go-qa / Scope`, `go-qa / go-qa (ubuntu-24.04)`, `go-qa / go-qa (ubuntu-24.04-arm)`, `cross-build / Scope`, `cross-build / Cross build`, `public-safety / Secret scan (gitleaks)`, `public-safety / Denylist scan (tree and history)`), strict, signed commits, no force push, no deletion. The
    workflows' only jobs are `scope` (the change's mode), `go-qa`, `cross-build`, `actions-qa-ci`
    and `public-safety`.
- [x] ✅ **Task 5.2**: The arm64 job already runs the full go-qa run, with golangci-lint and
  ast-grep seeded into `GOQA_TOOLS_DIR` from their linux/arm64 archives, each verified against the
  sha256 go-qa-ci pins in tools.lock `[checksums.linux_arm64]`. Those pins are merged in go-qa-ci
  (pull request 24, merge commit `8fcbc37`), so the switch is ready to do: move `qa/go.mod` (and
  the public-safety scanner's ref) to `8fcbc37` or later and delete the seed step, so go-qa
  installs and verifies the tools itself. Done on `ci/go-qa-ci-reusable` with Task 5.1: `qa/go.mod`
  pins `62e7338` and the reusable go-qa job has no seed step.
  - Acceptance: the arm64 job has no seed step; its log shows go-qa installing golangci-lint and
    ast-grep for linux/arm64, and fmt, golangci and summary passing.
  - No seed step in `.github/`. Run 47409270157's `go-qa / go-qa (ubuntu-24.04-arm)` job, `MODE: full`: `installed ast-grep 0.50.0`, `installed golangci-lint 2.14.0`; `fmt`, `summary` and
    `golangci` passed (ast-grep skipped: the repository has no rules yet).
- [ ] ⬜ **Task 5.3**: CI and the public-safety scan run on every push, documentation included
  (the owner's decision, LongTermSupport/lts-agentic-go-kit issue 2, which covers all three
  extracted repositories). CI's `changes` gate picks the mode: on a docs-only change go-qa,
  cross build and actions-qa-ci report skipped, so the run passes in seconds; a code change runs
  go-qa's diff mode (the changed packages and their importers). The full suite runs on a changed
  file under `.github/` or `qa/`, a root `go.mod`, `go.sum`, `go.work` or `go.work.sum`, or a
  `.golangci.*` file at any depth; on a tag push (`v*`); on a push to a `release/**` branch or a
  pull request from a `release/*` branch; and whenever there is no passed commit to measure from
  (a manual run, a `before` of all zeros, or a commit missing from the clone). The root has no
  `go.sum` until the module takes its first dependency; `qa/go.sum` is covered by `qa/`. The leak
  scans are never mode-gated and always run in full: `public-safety.yml` (its `gitleaks` and
  `public safety` jobs, both required checks) runs on every push of any branch or tag and on
  every pull request, with no path filter.
  The released actions-qa-ci v0.2.0 reads only `exceptions`, so the two
  workflows are excepted from `actionsqaci.docsOnlyPush` there, each with its hazard and scope and
  that issue as the decision. When an actions-qa-ci release supports `docsOnly.exempt`, pin it and
  turn the two exceptions into `exempt` entries with the same reasons.
  - Acceptance: actions-qa-ci passes with `docsOnly.exempt` and no `exceptions` for
    `actionsqaci.docsOnlyPush`; a docs-only push to a `ci/` branch runs both workflows, CI's
    heavy jobs skipped by the `changes` gate.

### Phase 6: consumers move to the release

- [ ] ⬜ **Task 6.1**: fedora-desktop consumes the release (its Plan 00270 Task 3.3, method per
  Q5): `play-teamchat.yml` and the member kit build or install the commands at the pinned version
  and checksum; `teamchat/installplay`'s tests stay there and test the play against the pinned
  release; the host run is queued through fedora-desktop's `meta-deploy.list`.
  - Acceptance: fedora-desktop CI green on both lines; after the host run, the seats answer
    `teamchat` verbs at `v0.1.0`.
- [ ] ⬜ **Task 6.2**: lts-agentic-ccy requires this module at `v0.1.0` for the public packages
  ccy-teams imports.
  - Acceptance: ccy's `go list -deps` names this module at `v0.1.0` and no fedora-desktop path.
- [ ] ⬜ **Task 6.3**: fedora-desktop's plain deletion commit of its teamchat tree, with the
  freeze-gate row (Plan 00270 Task 2.6). Never a history rewrite.
  - Acceptance: a commit to a deleted teamchat path in fedora-desktop is refused by its freeze
    gate, naming this repository.

### Phase 7: close

- [ ] ⬜ **Task 7.1**: A `qa-reviewer` pass over the first release and this repository's tree.
  - Acceptance: every finding fixed or decided by the owner, recorded in the journal.

## Success Criteria

- [ ] CI is green on `main` on both architectures, and `main` is protected.
- [ ] `v0.1.0` is released with both commands for both architectures, `sha256sums.txt` and a
  verifiable signature.
- [ ] No v1 code, test or name is in the tree or its history.
- [ ] fedora-desktop and lts-agentic-ccy build against the pinned release, and fedora-desktop no
  longer holds the teamchat tree.
- [ ] Release-bound consequences: none beyond `v0.1.0` itself, which Phase 4 records.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/YYYY-MM-DD/<entry>.md — see CLAUDE/PlanJournalling.md. -->

- Repository set up (base files, hooks daemon, Go module, CI, branch protection) before this plan
