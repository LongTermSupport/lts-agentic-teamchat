# Plan 00044: one number across thread kinds, and no plain reference reaches a person

**Status**: In Progress
**Created**: 2026-12-31
**Owner**: dev
**Priority**: High

## Overview

The project owner asks that a plain thread reference in an agent's message, such as `Q123`, becomes
a proper link to the thread, or that the message is refused. Threads come in kinds (questions `Q`,
trackers `T`, which report status on something and are not questions, and possibly more later), and
every kind draws from one number sequence, so a number names one thread. The numbering has to scale,
so it does not count up for ever. Every headline starts with its kind's icon.

Today only questions are numbered, from 1 per team. `[[Q<n>]]` becomes a link. Since v0.1.75 a plain
`Q<n>` of a posted question is refused in a text a person reads from the coordinator or the liaison
(issue 215), so the refusal half is delivered for them. Another seat holds no question index, so it
is refused any plain `Q<n>` in such a text where the team has a questions room. Plan
00029 (on its own branch, not on `main`) designs T threads with their own number series; this plan
replaces that one point with the shared sequence, and the rest of Plan 00029 stands.

## Goals

- A text a person reads never carries a plain reference to an existing thread: the send is refused
  and the refusal says what to write instead.
- One number sequence per team across every thread kind. The letter states the kind; the number
  alone identifies the thread. Adding a kind adds a letter, not a sequence.

- A number form that stays short: month and number within the month (`Q12.1`, `T12.2`, `Q12.123`).
  The two parts are whole numbers, so `12.1` and `12.10` differ.

- No existing number changes meaning, and no thread identity is handed out twice (issue 25).

- Every thread's headline starts with the icon of its kind, put there by the tool and never typed:
  a question mark for a question, a gear or the like for a tracker, and its own icon for every
  kind added later.

- An urgent thread (an error, or something time-sensitive) is marked with a warning triangle, so a
  person scanning the list spots it first. Proposed: a mark on a question or a tracker, with the
  triangle first and the kind's icon after it, and no number sequence of its own.

## Non-Goals

- No renumbering of existing threads: a `Q<n>` in an old message keeps naming its thread.
- No change to how a question waits on a human or is chased.
- No build before the wire proposal is reviewed.

## Open points

- A plain number that names no thread is sent as written by a seat that holds the index (it may
  be a quarter of a year); proposed to keep that. A seat without the index cannot tell, so it is
  refused and writes such a number in backticks.
- The month repeats each year. Proposed: the record keeps the year, and a typed reference without
  one means the newest thread of that form. A link already sent keeps pointing at its own thread.
- The month is read in UTC from the homeserver's time of the thread's first post.
- Agent-to-agent text is proposed to stay as written, as it does for `[[Q<n>]]`.
- A plain reference is never rewritten (issue 63). Writing the link for the sender was tried and
  dropped: Markdown is too varied for the rewrite to be safe, and the refusal already gives the
  owner what was asked: a link, or nothing sent.

## Tasks

### Phase 1: design

- [ ] ⬜ **Task 1.1**: A wire proposal, reviewed before any build. Acceptance: it names every
  format that holds a thread number (posts, index, store, verbs, envelopes), how a release that
  does not know the new form treats it, the reader-before-writer order, how two members never
  hand out one number, and the year in the record.
- [ ] ⬜ **Task 1.2**: Amend Plan 00029 for the shared sequence before its reader lands.
  Acceptance: its goals and tasks name no second series.

### Phase 2: plain references

- [ ] ❌ **Task 2.1**: sending a refused plain reference as a link. Dropped: rewriting an agent's
  Markdown could change the text it was sent, and the refusal already meets the request.
- [x] ✅ **Task 2.2**: A seat that does not hold the question index. Acceptance: its text for a
  person with a plain reference is refused too, or the plan records why it cannot be. Where the
  team has a questions room, such a seat is refused any plain `Q<n>`, and backticks pass one that
  is no question.
- [x] ✅ **Task 2.3**: a new headline given on retitle is held to the same rule as other text.
  Acceptance: a test seen red. A headline has no room for a link, so a new one with a `[[...]]`
  token, or with a plain number of a question that could be linked, is refused.

### Phase 3: numbering

- [ ] ⬜ **Task 3.1**: Readers of the new number form and the thread kinds. Acceptance: old and
  new forms decode, proved by frozen fixtures.
- [ ] ⬜ **Task 3.2**: The shared sequence and the month form are written, after the pin floor.
  Acceptance: a test across a month boundary, a year boundary and a member restart hands out no
  identity twice.

### Phase 4: icons

- [ ] ⬜ **Task 4.1**: The tool puts the kind's icon first on every headline it writes, and the
  warning triangle before it on an urgent thread. Acceptance: tests seen red for each kind, for an
  urgent one, for a headline that already carries an icon (not doubled), and for a retitle; the
  wire proposal of Task 1.1 says how urgency is recorded, set and cleared.

## Success Criteria

- [ ] No headline lacks its kind's icon, and an urgent thread shows the triangle first.
- [ ] No text a person reads from a seat that holds the index carries a thread reference that is not
  a link.
- [ ] A question and a tracker never share a number.
- [ ] Threads opened before the change are still reachable by their old references.

## Delivery & Milestones

- Issue 224 tracks it. Not delivered. Next: the wire proposal of Task 1.1.
