# The two comms rooms: membership, power levels, reading (Plan 00024 Task 1.2)

The shape of mail-in and mail-out as the roster declares them. A reviewer read the design as
first stated and corrected the power levels and two reading rules; this is the corrected form.
Every rule below is a test against the converge rule's output (or the reader's code), not
a convention.

## Membership

| Room     | Members                                                                            | Not members                                           |
| -------- | ---------------------------------------------------------------------------------- | ----------------------------------------------------- |
| mail-in  | the reader account (posts), the mail-room seat (reads), the declared humans (read) | the coordinator, the sender account, every other seat |
| mail-out | the coordinator, the sender account, the declared humans (they approve)            | the reader account, every other seat                  |

Join rule `invite`; the converge rule invites exactly these and kicks anyone else joined, as it
does in every other room. The coordinator is absent from mail-in **by membership**, which the
homeserver enforces and the converge rule can verify: a coordinator allowed to read what it then
acts on is the laundering path itself. It learns of mail only through the **count verb**: it
returns a number (and may return the age of the oldest item), never an excerpt, a sender or a
subject; only the coordinator seat may call it, read-only.

## Power levels

Matrix lets a user post when their level is at least the room's `events_default` (or a per-event
override). Stated so that it can hold:

- **mail-in**: `events_default` is N and only the reader account is at N. Every other member sits
  below N. No human posts there.
- **mail-out**: `events_default` N; the coordinator and the sender account are at N; the humans
  sit below N for ordinary events, and the approval event type has its own override at 50 with
  every human at 50 (a human is trusted to approve, not to send a request). Any other account is
  below N and cannot post.
- Every state-changing event (name, power levels, join rules, history visibility, invites,
  kicks, bans) is at 100 and held only by the admin, in both rooms.

Tests, per room and per role against the converge rule's output: each role posts what it may and
no more; **an unlisted account cannot post**; a human cannot send a request; the coordinator
cannot post in mail-in or be in it; nobody but the admin changes state.

## Reading

The homeserver cannot deny a member's read, and `joined` history visibility shows a member the
posts made after it joined. So:

- The reader's code **drops every event whose sender is not the reader account or a listed human,
  before it parses anything in it**, so a post by a wrongly-invited account cannot reach a
  parser. The skill text says the same in words.
- `teamchat verify --room mail-out` (and the adapter's approval check) trusts a decision event
  **only from a listed human account at level 50 or more**; a seat's message there never counts
  as a human's word.
- In mail-out, verify reads by event id with no join: the sender account is put in by the
  converge rule. An account that is not in the room gets the homeserver's refusal, and the verb
  names it ("not a member of the room") and never reports an absent event.

## What the engine has to carry

`proto.RoomIDs` and `proto.Desired` carry the two rooms and make them only when the roster
declares them; today `Desired` rebuilds the roster's rooms from the four it knows, so a re-encode
would drop the mail rooms silently. That drop has its own test first. A team that declares none
has the same rooms, the same roster bytes and the same behaviour as before.
