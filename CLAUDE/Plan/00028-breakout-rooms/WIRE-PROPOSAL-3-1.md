# Wire proposal for the delivery half of Task 3.1 of Plan 00028

Status: proposal for review before any build. The composing half (`Outgoing.Room`,
`AnsweringIn`) is built and landed; this is the part that changes the envelope and the store, and
so needs the reviewer's approval first, as Plans 00002 and 00004 had.

## 1. What changes on a wire or in a frozen format

| Surface                         | Change                                                                | Frozen today by                                     |
| ------------------------------- | --------------------------------------------------------------------- | --------------------------------------------------- |
| The delivery envelope           | one new line, `breakout: <room id>`, written only for such an item    | `proto/testdata/envelope/*.txt` and the deliver set |
| The store's pending item        | one new optional key `breakout` (the room id)                         | `member/state` samples and the strict decode        |
| The store's other records       | the same key on every record that names a room by purpose (section 8) | `member/state` samples and the strict decode        |
| The room's `teamchat.room` link | purpose `breakout` (written by `BreakoutSpec`, section 9)             | the link decode in `proto`                          |
| The kit's skill text            | one sentence for the `breakout:` line (section 10)                    | the skill byte cap and its guard tests              |

No event type and no sync filter. A delivery that is not from a breakout room is byte-identical
to today, so no existing envelope fixture changes.

## 2. The envelope line

An `Entry` gains `Breakout string`, the id of the breakout room the item came from, `""` for
every item of the team's own rooms. `Lines()` writes `breakout: <id>` straight after `team:`
(before the question lines), only when `Breakout` is set, and refuses it when `Questions` is set
(an item is of one room) or when it is not a Matrix room id. The line is the reader's whole
account of the room: the reader never learns it from the body.

New fixtures, each seen red first: `proto/testdata/envelope/human-breakout.txt` and
`peer-breakout.txt`, and the deliver set's `human-breakout.txt` restored once. The existing
`delivery.txt` is the unchanged control.

## 3. The store key, expand then contract

`state.Pending` gains `Breakout string` (`json:"breakout,omitempty"`), valid only on an item of
purpose breakout. Release N decodes the key and drops it on rewrite (a rewritten store carries no
`breakout`); release N+1 writes it. N+1 ships only after N is the floor of every pin, which is
the drift check of Plan 00002 (the pin-floor spec), the same rule as `coordinator` and
`relay.stale`. Two new store samples, one accepting and one refusing a `breakout` on a main item.

## 4. Where the reply gets its room

`teamchat reply '<id>'` resolves the item in the store and builds `Origin{PurposeBreakout, Room}`
from that record alone, then `Outgoing.AnsweringIn(origin)`. It never reads the room from the
event's content or from an argument. A reply to an item the store no longer holds is refused by
name, as it is now. The sender posts to `Outgoing.Room` when the purpose is breakout.

## 5. What this proposal does not decide

- How the member syncs a breakout room at all (its room list, the sync filter): unit D of the
  plan; no wire change is proposed for it here. Until it exists no delivery carries the line.
- What the judge accepts in a breakout room: which kinds, and who may approve there. The plan's
  rule is that membership never grants a role; the judge rules are a separate proposal.
- A human's level in the room: still the owner's call, option (c) provisional.

## 6. Tests, first, each seen red

`Entry.Lines` with a breakout and with a breakout plus questions (refused); a non-room id
refused; the two envelope fixtures; the store decode of the key (accepted on a breakout item,
refused on a main item) and its rewrite dropping the key at N; a `reply` to a breakout item
composing `Outgoing.Room` from the store, and to an item with no record refusing.

## 7. Order

After unit B (the verbs) and the drift check; the N release first, N+1 after the pins.

## 8. Every record that names a room by purpose (revision, finding P2a)

A room is named by purpose in more than the pending item. Each of these gains the same optional
`breakout` key, expand then contract as in section 3, or is refused for a breakout item by name:

| Record                                             | Holds the room as a purpose in     | Decision                                                             |
| -------------------------------------------------- | ---------------------------------- | -------------------------------------------------------------------- |
| `state.Pending`                                    | `Room`                             | gains `breakout`                                                     |
| `state.Dropped` (the drop ledger)                  | `Room`                             | gains `breakout`, so a drop can be refetched and told from another's |
| the bounce a drop owes (`team.Bounce`)             | `Room`                             | gains `breakout`; the bounce is posted in that breakout room         |
| `records.Pending`, `records.Dropped`               | `room` (the records a verb prints) | gain `breakout` as printed output, read by nothing at N-1            |
| `Refetch(ctx, room, id)` and `dropped --redeliver` | the purpose argument               | take the breakout room id when the record carries one                |

The list is the result of reading every `Room string` of `member/state`, `internal/member/records`,
`internal/member/team` and `internal/member/wire`; the build re-greps it and a test fails when a
record gains a room field this table does not name. A record that cannot carry the key at N-1 is
never written at N.

## 9. The room's link at the old release (finding P2b)

`BreakoutSpec` writes a `teamchat.room` link whose purpose is `breakout`. What a member at a
release before N does with a link of a purpose it does not know is UNVERIFIED here: the link decode
is not yet read for this proposal, and the build reads it and records the answer (ignore the room,
or mark it unverified) before approval. Whatever it does, no breakout room is created before N is the floor of
every pin (the drift check), and unit B's `open` verb refuses until the roster says so. The link
decode at N accepts `breakout` and nothing else new.

## 10. The skill sentence (finding P1)

The line needs a stated meaning in the kit's skill, which stands at 8700 of 8704 bytes. The
sentence: "A `breakout:` line names the breakout room the entry came from; answer it only with
`teamchat reply`, which posts there." About 100 bytes. Plan 00004's pending skill trim leaves 5
bytes, so this and that proposal together need about 100 bytes more than the cap holds. Proposed:
the build of whichever lands second trims prose of the section on verbs to make the room, named in
that build's review; if a trim loses a rule, the cap is the owner's to raise, and this proposal
does not assume it is.

## 11. One room-id predicate (finding P3)

One function in `proto`, `ValidRoomID(id, server string) bool`: the form `!<opaque>:<server>`
with a non-empty opaque part of the characters Matrix allows, and for this slice the server part
equal to the team's own. `Entry.Lines`, `Outgoing.AnsweringIn`, the store's validity check and
`BreakoutSpec` all call it; its cases live in one test, and each caller's test shows only that it
calls it (a bad id refused by each). `AnsweringIn` takes the server from the caller, not from the
id.

## 12. Who parses the envelope, and `say` (finding P4)

Read at build, before N: every parser of envelope lines, which this proposal names as the hook
that wraps deliveries, `teamchat verify` and the receipts, each with what it does with an unknown
line at N-1 (ignore it, or refuse the delivery) and at N. The rule proposed: a reader at N-1 that
refuses an unknown line is the reason N ships first and N+1 writes the line later, as with every
key here; a reader that ignores it needs nothing. The result goes into this document before
approval of the build, not before approval of the direction. `say --to` never targets a breakout
room: only `reply` names one, from the store's record; a test shows `say` has no room argument.
