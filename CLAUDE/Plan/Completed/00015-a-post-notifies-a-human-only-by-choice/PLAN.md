# Plan 00015: a post notifies a human only by choice

**Status**: Complete (built, documented, reviewed and released; on main in 10e6f89, the commit v0.1.25 is tagged at)
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium
**Issue**: [#117](https://github.com/LongTermSupport/lts-agentic-teamchat/issues/117)

## Overview

A post addressed to a human always carries a mention: the matrix.to pill on a last line of the
formatted body and the human's entry in `m.mentions` (the composer's `pilled` and `agentContent`
in `proto/send.go`). It is not a choice, so a status update that needs no attention notifies the
human exactly as a question that waits for them does. The owner asks that notifying be chosen for
each message.

Today the one quiet post is `thread --note`, a notice with no mention. A post that awaits or
answers a human (`ask-human`, a waiting `thread` post, a reply to a human's post, a link back) and
a `say` to a human notify. This plan makes the choice explicit on every verb that posts to a human,
with a safe default: a human is never left unaware of a question because an agent forgot a flag.

## Goals

- `--quiet` on every verb that posts to a human posts without the pill and without the human's
  `m.mentions` entry; the post is still delivered and held in its thread.
- The defaults, stated in help: `ask-human` and a waiting `thread` post always notify (no quiet
  form); a reply that answers a human, a link back and a `say` to a human notify unless `--quiet`;
  `thread --note` stays quiet, and `--notify` on it is the opt-in where the verb is quiet by
  default.
- A refusal on send names the contradiction (for example `--quiet` on `ask-human`).
- The coordinator skill says when to use `--quiet`.

## Non-Goals

- The `m.mentions` work of issue 88 (this plan only decides whether the entry is written).
- Which human is mentioned (the roster's rule is unchanged).
- A per-team or per-human default.

## Decisions

- **D1. The default is to notify** where a post awaits or answers a human; quiet is the explicit
  opt-out, never the default, so no human is left unaware of a question.
- **D2. A quiet post is a post.** It is delivered to every addressee and held in the thread; only
  the mention is omitted.

## Tasks

### Phase 1: the composer

- [x] ✅ **Task 1.1**: Pin today's mention behaviour per verb with tests (`say`, `reply`, `thread`,
  `thread --note`, `ask-human`, link back): which carry the pill, which carry the `m.mentions`
  entry. Frozen fixtures.
- [x] ✅ **Task 1.2**: A `Quiet` choice on the composer's inputs; when set, no pill and no human in
  `m.mentions`; refused where the post awaits a human. Table test, one row per verb and a control.

### Phase 2: the verbs

- [x] ✅ **Task 2.1**: `--quiet` on `say`, `reply` and a non-waiting `thread` post; `--notify` on
  `thread --note`; refusals named; help and the verb table updated. Verb tests first.
- [x] ✅ **Task 2.2**: The coordinator skill's guidance, in the repository that holds the skill
  at the time, and the member skill's one line. (Done: the coordinator skill is in this repository
  now, so its two copies, `internal/member/kit/coordinator.txt` and the plugin's `SKILL.md`, say
  that a `say` or `reply` to a human notifies, that `--quiet` is for information nothing waits on,
  and that a waiting post cannot be quiet.)

### Phase 3: documentation and review

- [x] ✅ **Task 3.1**: A page for team owners: the defaults, the flags, what a quiet post looks
  like to the human: [docs/quiet-posts.md](../../../../docs/quiet-posts.md).
- [x] ✅ **Task 3.2**: An independent review of the whole diff; every blocking finding resolved.
  Done by a reader who had not written it: no blocking defect. Corrected from its notes: the page
  listed a quiet non-waiting `thread` post, which the `thread` verb refuses (a non-waiting post
  exists only inside `reply`). Left, minor: an old client against a new engine gets a strict-decode
  refusal that does not name the stale client; a note given `--notify` with no question number
  falls through to a plain notice (unreachable today, the engine always passes one); no engine test
  drives `say --quiet` or `reply --quiet` in the main room, which the composer table and client
  tests cover.

## Success Criteria

- [x] A `--quiet` post carries no pill and no mention of a human, and is delivered as any post
  (`proto/quiet_test.go`, `internal/member/engine/quiet_test.go`).
- [x] A question that awaits a human cannot be posted quietly
  (`TestQuietRefusalsNameTheContradiction`).
- [x] Every new test was seen red before its code; the go-qa gate is green (it was, on each landed
  merge, and the change ships in v0.1.25).

## Delivery & Milestones

- Delivered: issue 117's design built, documented and reviewed; on main in 10e6f89, released as
  v0.1.25.
