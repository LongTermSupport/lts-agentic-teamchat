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

## 9. Conditions of the approval of 1.2 (C1 to C4)

**C1, the mark needs two stored stamps.** The mark of T1 cannot be derived from posts the index
does not keep for trackers, so each tracker record holds two stored values, `last_human_ms` and
`last_agent_ms` (the origin times of the newest human post and newest agent post in the thread, 0
for none). The mark shows when `last_human_ms > last_agent_ms` and the tracker is open. The
invariant is that nothing stored says "waiting": there is no waiting field, and the stamps feed
no count. Both stamps are in the byte bound below.

**C2, the fold at the cap.** Every seat folds the room in the same stream order, so the rule is a
function of that order alone: an open of a tracker is counted only while fewer than 32 trackers
are open and only with the next number (a number already used, or beyond the next, is not
counted, as a question's is not). The 33rd open in stream order is therefore not counted by any
seat, alike. The posting seat is told locally: after it posts, `track open` reads the folded index
and, if its post was not counted, says so by name ("not counted: the cap of 32 open trackers was
reached first") and exits non-zero; the post stays in the room as an ignored event, as an
uncounted question does. Two seats opening at the same moment therefore agree on which one counts.

**C3, the byte bound, stated.** The `trackers` key holds at most 96 records (32 open, 64 closed).
One record's worst case, as the strict codec writes it: `n` up to 7 bytes, `id` and `latest` up
to 255 bytes each, `headline` up to 120 code points at 6 bytes each (720), `hash` 64, `from` up to
128, the two stamps 19 digits each, `closed` and the keys and punctuation about 120: about 1,590
bytes, rounded to 1,600. The bound is `MaxTrackersStateBytes = 96 × 1,600 + 1,024` (the key's
own wrapper) = 154,624 bytes, against the 1,125,888 of `questions`. A test builds the worst-case
record, encodes it and pins that its size is at most 1,600, so a field added later fails the test
before it exceeds the bound. The arithmetic is mine and is shown so the reviewer can check it; the
test is what holds it.

**C4, how the floor is enforced.** `track open` refuses by name below the floor: it reads the pin
floor the drift check establishes (the record Plan 00002's check names; until that record exists
the verb refuses unconditionally, so the floor is a refusal and not only an order of releases). A
member left behind below N after the floor was met would see a human's reply to a T post in the
unattached list; that noise is the accepted cost of a member left behind, and no tracker is
opened before the floor. The UNVERIFIED read of the previous release's judge stays in the plan;
option B stays the fallback only until the reader N ships, after which the index change is paid
for.

## 10. The post kinds of the key (a gap found at the build, for the reviewer)

Sections 1 to 9 name the verbs `open`, `post`, `close` and `reopen` but not how each is encoded.
Proposed, kept to what the question thread already does: the object of `teamchat.tracker` is
`{"v":1,"n":N}` for the opening post, whose body starts `T<n> ` with a headline and whose
relation is none; a later post in the thread has the same key with `n`, a relation of the thread
form to the opening post (as a question's thread posts have), and a body of its own; `close` and
`reopen` are optional booleans of the object, each valid only on a thread-related post and never
both. No field names a human, a wait or a reason, so the exclusion by construction holds for
every kind. The decoder refuses the other combinations by name. This adds the two booleans to
the object of the key and no other key; the reader (N) takes all kinds and the verbs (N+1) write
them.

## 11. The reviewer's findings on the fold (F1 to F3, N1) and the three checks

**F1, the root.** The decoder cannot see the root, so the fold does: a tracker thread post whose
`n` is not the number of the opening post its relation names, whose root is a question or no
tracker opening, is not counted; a `teamchat.thread` post (the key that carries `wait`) rooted at
a tracker opening is not counted and never attached to a tracker; a second opening of a used
number is not counted. Each is a test in `proto/tracker_fold_test.go`. A tracker post is also kept
out of the agent-post list, which names question numbers, so a human's reply to it cannot attach
to a question of the same number.

**F2, humans.** A human's reply in a T thread is plain text with the thread relation (or a reply
to the opening post) and no typed key; it stamps `last_human_ms`, belongs to no question and is
not listed unattached. A human cannot close or reopen a tracker: those are booleans of the key,
which only an agent's post carries.

**F3, golden bytes.** The four forms (opening, plain thread post, close, reopen) and the rejected
combinations get frozen fixtures in the place the other keys keep theirs, before the reader is
released; the inline strings of the decoder tests are not the freeze.

**N1, `"close":false`.** The question thread's key accepts `"close":false` too (its own tests
write it), so a plain post has two encodings there; the tracker key keeps the same for consistency
and the writer (N+1) omits the false.

**Check C3, the worst character.** The bound's headline term assumed 6 bytes per code point, which
is the escape of a code point in the basic plane. If the codec writes an astral code point as two
`\uXXXX` escapes it is 12 bytes, so the worst case is 120 x 12 = 1,440 for the headline, a record
of about 2,310, rounded to 2,400, and `MaxTrackersStateBytes` = 96 x 2,400 + 1,024 = 231,424
bytes. The test encodes a record whose headline is 120 astral code points through the codec and
pins the size; if the codec writes them as raw UTF-8 (4 bytes each) the pin and the bound come
down and this paragraph is corrected to the measured number.

**Check C2, the race.** `track open` waits for its own post's event to appear in the fold, with a
timeout, before it says counted or not counted; on the timeout it reports "unknown: the post was
sent and its place in the index is not yet known", never "counted".

**Check C4.** The pin-floor record is the one Plan 00002's drift check names; until it exists the
refusal is unconditional, as section 9 says.
