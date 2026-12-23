# Wire proposal for Task 1.1 of Plan 00029: the T thread

Status: proposal for review before any build. It changes the questions room's index and its
verbs, which are frozen formats, so it needs the reviewer's approval first. Nothing here is
built. Own team only.

## 1. What a tracker is today, read from the code

A question is a post in the questions room whose text starts `Q<n>` then a space, `:` or `.`
(`proto/questions.go`, `questionPrefixRe`). The index folds the room in stream order into
`IndexedQuestion` records (open and closed, capped, with byte sums the store counts: QX6). A
question is *waiting* when `!Closed && WaitingMs > 0`; `WaitingMs` is the time of the newest
waiting agent post no human post or close followed, and the thread's `Why` is stored but never
read by `Waiting()`. So a `Tracker:` question whose thread posts wait is counted by
`questions --waiting`, `bump --waiting` and the digest. The exclusion in the coordinator text is
a convention nothing enforces.

## 2. Two ways to give trackers their own kind

| Option | What it is                                                               | Cost                                                                                                          |
| ------ | ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------- |
| A      | A `T<n>` prefix in the same room: a second series in the same index      | the index and its store record gain a second map; a decode at an older release sees a post it does not number |
| B      | A separate room for trackers, created by the admin, with no index change | a new room purpose and an admin creation path; the questions index and its store are untouched                |

Proposed: **A**. B needs the admin's room-creation request path that Plan 00028 unit B is still
proposing, so it would wait on that and add a room every team must have. A keeps the humans'
view (one room) and needs only a second series, which the exclusion can be built into.

## 3. Option A in detail

- **The form.** `T<n>` in any case, then a space, `:` or `.`, as `Q<n>` has; its own number
  series, allocated like the question series (`foldedNext`) and never shared with it.
- **The index.** A second `map` of tracker records, folded in stream order, with its own caps
  (proposed 64 open and 128 closed, as the question caps) and its own byte sums in the same
  store record under a new optional key `trackers`, expand then contract behind the pin floor.
  A T thread has no `WaitingMs` field at all, so the exclusion is by construction: nothing in
  the tracker record can say "waiting", and `waitingNumbers`, `bump --waiting` and the digest
  read only the question series.
- **Verbs.** `teamchat track open` (headline on stdin or the skeleton form), `teamchat track post T<n>` and `teamchat track close T<n>`; no `--waiting`, no mention of a human, never `thread Q<n>`. `thread`, `bump`, `reopen`, `retitle` and `ask-human --re` refuse a `T<n>` by name.
- **Never a question.** There is no verb from a T thread to a Q thread. A question that arises
  is `teamchat ask-human --from T<n>`: it opens a new question thread whose first lines name
  the T thread, and posts a reply in the T thread naming the new `Q<m>`, in one verb. If the
  second post fails after the first, the verb says so and names both ids; it never rolls back.
- **Humans.** A human may post in a T thread; that post is read by nobody as an answer, and the
  tracker never waits on it. A human post in a T thread that needs an answer is the coordinator's
  to turn into a question with `ask-human --from`.

## 4. UNVERIFIED, read at build before the proposal is approved for it

- How the digest builds its counts and whether it reads `Why` anywhere else.
- What a member at the previous release does with a `T<n>` post in the questions room: whether
  it ignores it, lists it as an `unattached` top-level post (a 14-day list capped at 64), or
  refuses the room's fold. If it lists it as unattached, the build ships the reader first (N) and
  the first `track open` after the pin floor (N+1), as every format here does.
- The redaction rule for a number whose event was redacted (QX7) in the second series.
- The skill and coordinator-text bytes: the kit skill stands at 8700 of 8704, so the verbs go in
  the coordinator text only, which is a different file with its own budget; the member skill gets
  at most a one-line pointer, shown in bytes.

## 5. Migration of the open `Tracker:` questions (Task 3.1)

After the T kind ships: a one-shot coordinator verb takes one open `Tracker:` question, opens a
T thread with its headline and a pointer to the question, then closes the question with a note
naming the T number. The old posts are not edited. A tracker question that still waits on a
human is not moved without that human's answer. The coordinator leaves the trackers quiet
meanwhile; nothing is closed before the kind exists.

## 6. Tests, first, each seen red

A T post folds into the tracker series and not the question series; the question numbers are
unchanged by it; `--waiting`, `bump --waiting` and the digest list a question and not an open
tracker with a human in its thread; `thread`, `bump`, `reopen`, `retitle` and `ask-human --re`
each refuse a `T<n>` by name; `ask-human --from` leaves both links, and a failed second post
names both ids; the store record decodes with and without the `trackers` key and rewrites
dropping it at N; the previous release's decode of a T post is recorded as the 4. section says.

## 7. Order

Wire proposal (this) approved; then the reader (N) with the index and the refusals; then the
verbs (N+1) after the pin floor; then the migration and the coordinator text.

## 8. Revision 1.2: the reviewer's findings T1 to T6

**T1, a human's post in a T thread.** A human who replies in a tracker thread must be seen
without the tracker waiting. A computed, read-only mark: the tracker listing and the digest line
show `T<n>: a human posted after the last agent post`, derived at read time from the posts the
index already holds, cleared by the next agent post in that thread or by its close. It is not a
field of the tracker record and no count includes it. Test: with the mark showing,
`questions --waiting` and `bump --waiting` still skip the thread and the listing shows the mark.

**T2, `ask-human --from T<n>`.** The question is posted first, the link in the T thread second:
a failure between them leaves a real question and a missing back-link, the safe side, and the
verb prints the exact `track post T<n>` line that finishes the link by hand. A rerun does not
open a second question: `--from T<n>` is refused by name while a question opened from that T is
still open. `--from` on a closed T is refused by name ("the tracker is closed; reopen it with
`track reopen`"), which adds `track reopen T<n>` to the verbs.

**T3, option A or B, decided now from the code.** The index feeds from a questions-room post
only through `Judge.questionIndex` (`proto/verdict.go`): an agent's post carrying one of the
question keys, an agent's retitle, or the admin's question. A `T<n>` post uses a new content key,
so at the previous release `hasAnyKey` is false and the post is not fed to the index at all; what
the judge then does with an agent's post of an unknown key is UNVERIFIED (I read only the
exception), and the build records it. A human's reply to a T post is a human post attached to no
question, so the previous release lists it as `unattached` (rule 5: the last 14 days, at most 64,
oldest dropped), which could push real unattached posts out. So A cannot refuse the fold, and
its cost is bounded: noise in the unattached list at members that have not yet taken the reader.
**Decision: A stays**, with the order that removes the cost: the reader at N, `track open` only at
N+1 after the pin floor, so no tracker exists while any member is below N. B stays the fallback if
the previous release's judge refuses an unknown agent key.

**T4, caps and bytes.** The tracker records go under their own store key, `trackers`, never inside
`questions`, so the questions bound (`MaxQuestionsStateBytes`, 1,125,888 bytes for 192 questions,
1,024 human posts, 256 agent posts, 64 unattached) is untouched and does not double. The tracker
caps are lower than the question caps: 32 open and 64 closed, with a byte bound for the key worked
out at the build from one tracker record's worst case, in the document before the build is
approved. At the cap `track open` is refused by name ("close a tracker first") and nothing is
evicted silently; the index's own fold, which must stay deterministic across seats, evicts only
the oldest *closed* tracker past 64, as the question fold does.

**T5, the migration verb.** It runs from a question to a T thread and so never contradicts "no
verb from T to a question": it only closes a question with a note and posts a new T thread, it
never reads or writes the question's `Why`, and only the coordinator runs it.

**T6, tests added.** The cap refusals (open and closed); a hand-typed `T999` post (the series
numbers as the question series does: a number beyond the next allowed is not counted, and a
tracker is never numbered from a post's own claim); the human-post mark of T1; the QX7 redaction
of a T number (its slot behaves as a question's: closed, no text); and the previous release's
decode of the new store record with the `trackers` key present, recorded at the build.
