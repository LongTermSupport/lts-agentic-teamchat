# Wire proposal for the delivery half of Task 3.1 of Plan 00028

Status: proposal for review before any build. The composing half (`Outgoing.Room`,
`AnsweringIn`) is built and landed; this is the part that changes the envelope and the store, and
so needs the reviewer's approval first, as Plans 00002 and 00004 had.

## 1. What changes on a wire or in a frozen format

| Surface                  | Change                                                             | Frozen today by                                     |
| ------------------------ | ------------------------------------------------------------------ | --------------------------------------------------- |
| The delivery envelope    | one new line, `breakout: <room id>`, written only for such an item | `proto/testdata/envelope/*.txt` and the deliver set |
| The store's pending item | one new optional key `breakout` (the room id)                      | `member/state` samples and the strict decode        |

Nothing else: no event type, no room state, no sync filter. A delivery that is not from a
breakout room is byte-identical to today, so no existing fixture changes.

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
