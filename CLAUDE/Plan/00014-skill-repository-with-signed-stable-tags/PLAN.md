# Plan 00014: skill repository with signed stable tags

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: dev
**Priority**: High
**Issue**: [#116](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/116)

## Overview

The coordinator, liaison and member skills are text files embedded in the teamchat binary
(`internal/member/kit`: `skill.txt`, `coordinator.txt`, `liaison.txt`, mirrored under
`plugin/plugin/teamchat/skills/`). A kit is assembled from the binary, so a one-line change to a
skill needs a code release, a build and a rollout of the binary. Skill text changes far more often
than code. The owner's direction: the skill lives in its own repository, stable versions are
signed tags, and teamchat takes the latest verified tag on a schedule, with no code release.

This plan makes that decoupling: a skill repository, a signed-tag fetch that verifies before use,
a periodic check that updates the kit and rolls it out, and an honest statement of how a running
session picks the change up. The host administrators' template work, which moves the generic
coordinator rules into the skill, lands in the skill repository too, so the two are sequenced
together through the team's coordinator.

## Goals

- The coordinator skill, and the other kit skills that fit, are held in a separate repository and
  are no longer edited in this one.
- A skill version is a signed annotated tag of that repository. teamchat uses only a tag whose
  signature verifies against a pinned signer; it never uses a branch tip, an unsigned or an
  unverified commit or tag.
- teamchat checks for a newer tag on a configurable interval (from hourly to twelve-hourly),
  verifies it, updates the kit and rolls it out; a failure keeps the last good version and is
  named, never silent.
- What a running session sees, and when, is documented exactly.
- A change to skill text needs no teamchat release.

## Non-Goals

- The wording of any skill rule (the pending one-fenced-block rule lands in the new repository).
- A way for a seat to choose its own skill source: the source and the signer are the host's.
- Changing how Claude Code loads a plugin's skills.

## Decisions

Each is a default the owner may change.

- **D1. The pinned signer is host configuration,** a public key (or key set) in the host's teamchat
  configuration, never fetched from the skill repository itself. Rotating it is a host change.
- **D2. Verification happens before the files are placed.** A fetch that does not verify leaves
  the last good version in place and reports the failure by name; there is no fallback to an
  unverified version.
- **D3. The binary keeps one embedded copy** as the version of last resort for a host that has
  never fetched; it is the version that was current at the binary's build. Tests that read the
  skill text read the fetched or embedded copy through one function.
- **D4. The check runs on the host, not in a member session,** so one fetch serves every seat.
  Today the kit is placed by `teamchat kit assemble` (`member/cli/kitassemble.go`), which the
  install play runs as root, into a directory named by the binary's digest
  (`paths.HostKitDir`). So a new skill with an unchanged binary has no kit directory to land in:
  the kit's identity must become the pair (binary digest, skills version), and the host's
  check must run the same placement. How the check is scheduled on the host is settled with the
  host administrators (Task 3.1), not assumed here.

## Tasks

### Phase 1: ground truth and the contract

- [ ] ⬜ **Task 1.1**: Pin today's skill delivery with tests: where `kit.Assemble` takes each
  skill, that `kit.Missing` judges names and kinds only while `same` (used by `kit.Place`)
  judges content and so decides a kit is stale, the kit directory's naming by binary digest, the
  size caps (`maxDocument` and the tests' own), and which tests read skill text (several helpers
  today, so D3's single function is new work).
- [x] ✅ **Task 1.2**: When a running session reads its skills, from Claude Code's skills
  documentation ("Edit a skill during a session"). Stated: live change detection covers a plugin
  skill's `SKILL.md` text, as it does the user and project skill directories; the skill's text
  enters the conversation once when it is invoked and is not re-read on later turns; after a
  compaction the most recent invocation is re-attached from the earlier text; a new session reads
  the new text. Not stated by the documentation, so UNKNOWN here and to be proved by a run before
  Phase 4 words it: whether a fresh invocation re-reads the file, whether the description listing
  the model sees refreshes live, and what `/clear` and `--resume` do. Phase 4 therefore states
  that a new skill reaches a new session for certain, and a running session only as far as that
  live detection holds, never more.
- [x] ✅ **Task 1.3**: Settled with the host administrators through the coordinator (issue 116):
  the skill lives in the owner's existing skills repository, not a new one; a dedicated signing
  key, minted under the host side key plan, which is not available yet; a tag is signed by that
  repository's release job only, never by hand; the host administrators' list of upstream
  candidates moves in. Build what needs no key first: the verified fetch against a test key
  (Phase 2), the kit taking skills from one value, the check and the status facts; the pinned
  production signer is configuration and waits for the key.

### Phase 2: the verified fetch

- [x] ✅ **Task 2.1** (`internal/skills/fetch`): A package that fetches the latest stable tag and verifies its signature
  against the pinned signer, with the git operations behind an interface and fakes. Tests first:
  unsigned, signed by another key, a moved tag, a branch tip and a malformed tag all refuse by
  name.
- [x] ✅ **Task 2.2** (`internal/skills`, `kit.AssembleWith`; `kit.Place` still judges against
  the embedded set, Task 3.1's work): A verified skill set is a value (`Skills{Version, Files}`); the kit takes
  its skill text from one `Skills` value, embedded or fetched.
- [x] ✅ **Task 2.3** (`internal/skills/store`): A fetched version is kept on disk with the last good one beside it; a
  failed or partial fetch never replaces the good one (fail fast, atomic rename).

### Phase 3: the periodic check and the rollout

- [x] ✅ **Task 3.1a** (`kit.PlaceWith`, `kit.Version`): a kit's identity is (binary, skills
  version): the kit carries a `skills-version` file that `same` compares, so a new version with an
  unchanged binary is stale and replaced. The directory stays named by the binary's digest
  (`paths.HostKitDir` is unchanged; its callers are many).
- [x] ✅ **Task 3.1b** (`internal/skills/check`, `teamchat skills check`): the check, on a
  configurable interval (1h to 12h, refused by name outside) with a clock fake in tests; the
  verb is a lifecycle verb the host's timer runs. Still to do: the timer itself and the step that
  runs `kit assemble` from the store's current version (Task 3.2).
- [ ] ⬜ **Task 3.2**: Rollout to every seat the host serves, remote seats of a team served
  elsewhere included; each seat's status shows the skill version it was launched with and the
  newest verified one.
- [ ] ⬜ **Task 3.3**: A failed check is a named fact in status and in the host's report, not a
  log line. Done: the last check (time, outcome, version, error name) is a state file beside the
  store (`check.ReadState`), and a failed check exits non-zero. Not done: showing it in status.

### Phase 4: the running session, documentation, review

- [ ] ⬜ **Task 4.1**: State what a running session picks up and when, from Task 1.2's finding;
  where it needs a restart, say so, and where a restart request exists (Plan 00013) point at it.
- [ ] ⬜ **Task 4.2**: A page for host administrators: the repository, the signer, the interval,
  the failure facts, the rollback (pin a tag).
- [ ] ⬜ **Task 4.3**: An independent review of the whole diff; every blocking finding resolved.

## Success Criteria

- [ ] A skill change in the skill repository, tagged and signed, reaches every seat's kit within
  the configured interval with no teamchat release.
- [ ] An unsigned, wrongly signed or branch-tip version is refused by name and the last good
  version stays.
- [ ] The documentation says what a running session sees, from a finding, not a guess.
- [ ] Every new test was seen red before its code; the go-qa gate is green.

## Delivery & Milestones

- Not started: issue 116 filed; this plan is its design.
