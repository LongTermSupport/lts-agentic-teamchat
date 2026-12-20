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
does in every other room. The reader and the sender are listed in the roster as members but are
**in no other room**: main, reports, questions and meta all leave them out (the reader is in
mail-in alone, the sender in mail-out alone), so the account that handles outside mail can never
write where the coordinator reads. The room seat is in main and meta and left out of reports,
questions and mail-out (the reasons are under "The room seat"). A test holds each of these against
the converge rule's output, and each was seen red first. An account outside main cannot read the
roster event; the **roster mirror** below is how the adapter learns the acting coordinator and the
listed humans. The coordinator is absent from mail-in **by membership**, which the
homeserver enforces and the converge rule can verify: a coordinator allowed to read what it then
acts on is the laundering path itself. It learns of mail only through the **count verb**: it
returns a number (and may return the age of the oldest item), never an excerpt, a sender or a
subject; only the coordinator seat may call it, read-only.

## Power levels

Matrix lets a user post when their level is at least the room's `events_default` (or a per-event
override). Stated so that it can hold:

- **mail-in**: messages need level 10; only the reader account is at 10; every other member,
  the room seat and the humans included, is at 0 and cannot post.
- **mail-out**: messages need level 50; the acting coordinator, the sender account and the
  declared humans are at 50; every other account is at 0 and cannot post. An approval is an
  ordinary `m.room.message` from a human, so it has no event type of its own and no level of its
  own; what separates a request from an approval is **who** posted it (the sender acts on a
  request only from the current coordinator, and counts an approval only from a listed human,
  both checked by the adapter and by verify), never a level.
- Every state-changing event (name, power levels, join rules, history visibility, invites,
  kicks, bans) is at 100 and held only by the admin, in both rooms.

Tests, per room and per account against the converge rule's output: each account posts what it
may and no more; **an unlisted account cannot post**; the coordinator is not in mail-in and the
reader is not in mail-out; nobody but the admin changes state.

## The room seat

`comms.room_seat` names the one seat that reads the proxy's short strings in mail-in. It is a
worker, not parked, not a failover seat and neither the reader nor the sender. Each room it is in
has a stated reason, and a test holds the set:

- **mail-in**: it reads the proxy's short strings there.
- **main**: every member is in main, and it is the room where the member's closed-form posts go.
- **meta**: a member posts its receipts to meta only once it has joined it, so without the seat
  there its deliveries could not be acknowledged. Receipts are the kit's closed-form content, built
  by the kit and not by the model, and meta's other keys (restart, kit announcement) are not the
  seat's to send. **The seat is therefore not unable to post in meta**: it posts receipts there,
  which is the only thing the kit's command rule may let it post there. A receipt is an
  `m.room.message` notice carrying the `teamchat.receipt` key, so the homeserver cannot tell it from
  free text by event type. Two controls, built in this order:
  1. **The minimum, first (Task 1.6):** the readers of meta drop any event from the seat that is
     not a well-formed receipt, and a test holds that a free-text post by the seat in meta is
     ignored and never reaches a model's context. The readers already decode with the meta keys
     (`proto.MetaKeys`), which is where the check lives; the test is what makes it a fact.
  2. **The homeserver's own check, second (Task 1.7):** a dedicated receipt event type, meta's
     `events_default` at 100 and the receipt type at a level the member accounts hold, so free text
     from the seat in meta is refused by the room. It changes the receipt wire format and must land
     before the room seat starts; the task writes the cost down first.
- left out of **reports** (the coordinator and the humans read it and the seat has no work there),
  **questions** (the coordinator reads it) and **mail-out**.

What it may say in the rooms it is in is not a room's membership but the member kit's command
rule: it posts only closed-form values, has no `say` or direct message to another seat, and its
tool list is named when the seat is built. That command rule is Task 1.6, not yet written.

## The declaration, and a refusal after approval

`comms` is an approved field: adding it, changing any one handle and removing it are each a
difference the owner approves, by the exact value. It is checked before approval is asked for for
what the declaration alone shows (three distinct agent handles, none the coordinator, a standby or
the liaison). That each account is an enrolled worker, not parked and not a failover seat is the
roster's rule, which only `apply` can meet, since only it reads the team's members. So a
declaration can be valid, be approved, and then be refused at apply, on every run, naming the
account and the reason and writing no roster. That is a wasted approval and not a hole: the owner
approved a value that was valid, and what must change is the account (enrol it, unpark it, or name
another), not the approval. The test of it reaches the roster derivation, which comes before any
room is made in `apply`; the refusal leaving no earlier write at all (no human created before it)
is not shown by a run-level test yet, and is not claimed.

## The mail rooms in the records that list rooms

Four records listed the rooms of a team by purpose and read back only the four every team has: the
rooms record apply keeps, the status file's memberships, the carry tail's rooms and the traffic
answer's rooms. The first wrote the mail rooms it then refused to read, so a team with the channel
could not be applied a second time; the others refused a row for a mail room. All four now accept
`proto.AllPurposes`, and a test per record holds each to it. A fifth place did not refuse but
omitted: a restore's retire step kicked a retired account out of the four rooms only, so a retired
mail account would have stayed in a mail room; it now kicks from every room that exists, and a test
puts a retired member in a mail room. What is left on the narrower lists is `proto`'s own definitions
and `member/state`'s store, which keeps a sync floor, pending sends and receipts per human room
only. Whether the room seat, which reads mail-in through the member kit, needs a floor and
records for mail-in is Task 1.6's, proposed below ("Delivering mail-in to the room seat") and not
claimed closed until ruled. One consequence reaches outside this repository: a status
file that carries a `mail-in` or `mail-out` membership is refused by a reader built before this, so
a program that reads the status file (the ccy team board does) must be upgraded before a team
declares the channel, as for the nickname. A team that declares none writes no such row.

## The roster mirror

Neither mail account is in main, so neither can read the roster event. The admin writes the fields
the adapter needs, **the acting coordinator and the declared humans** and nothing else, as a state
event in mail-in and in mail-out each time it writes the roster. Only the admin changes state
(`state_default` at 100), so the copy is as trusted as the roster, and the check that the mirror's
sender is the admin is a code check as well as that power level, as the approval check is. The
account reads the mirror in its own room and never joins main. No other path is opened to the admin.

The adapter cannot see the roster, so it cannot tell a stale mirror by comparing; it uses time the
homeserver stamps instead:

- The admin rewrites the mirror on every roster write **and on a heartbeat**; it carries the
  roster's revision and the time it was written.
- The adapter reads the mirror on every decision (each request and each approval check) and keeps
  nothing past one operation. A missing, unreadable or unparsable mirror, or one whose homeserver
  `origin_server_ts` is older than the bound, means **refuse**, never a fallback to a stored value.
  A time in the event's content is never trusted.
- **The heartbeat is the health tick**: `teamchat-health.timer` fires every 60 seconds
  (`OnUnitActiveSec=60s`) and the tick already runs with the admin's rights, so no new process is
  needed; it rewrites the mirror when the roster has changed since the last write and otherwise
  every tick.
- **The bound is 150 seconds**: one tick, one missed tick and 30 seconds of slack. It is the
  longest a replaced coordinator can go unnoticed, and a request from one is not acted on past it.
  It is a number the owner can change; it is not read from anywhere the sender could write. If the
  health timer stops, every mail decision refuses within the bound, which is the safe failure.
- **What writes the mirror at once and what waits.** A roster write writes the mirror in the same
  operation. A coordinator failover is decided and made in the health tick, so the mirror is
  written in that same tick, after the switch is made; a test holds that a switch leaves the
  mirror showing the new coordinator. The bound therefore limits only how long an adapter keeps
  acting on a mirror once the admin side has stopped writing it, unless a change of the acting
  coordinator can happen without either of those two writes, in which case the bound is that
  change's real worst case, which the test for it must find rather than assume.
- **The window.** After a coordinator change and before the mirror is rewritten the old
  coordinator's pending request is still actionable. That is by design, bounded by the 150
  seconds above, and not a gap: the test covers both the window (actionable) and after the rewrite
  (not). A tick that slips under load makes mail decisions refuse, which is the safe failure; a
  person who sees mail stall looks at `teamchat-health.timer` first.

Tests: the mirror follows a roster change; a state event of that type from anyone but the admin is
ignored; a mirror older than the bound refuses even when its content looks right; content claiming
a fresh time over an old homeserver timestamp refuses; a coordinator change followed by the
heartbeat makes the old coordinator's pending request unactionable.

## Reading

The homeserver cannot deny a member's read. History visibility is `shared`, as in every room of
the team: a member sees what was posted before it joined as well as after, which is what lets an
account put in by the converge rule later (a replacement sender, say) verify an earlier event by
its id. The cost is that a wrongly-invited account reads the whole room, so the membership above is
the control, and the reading rules below do not rely on visibility. So:

- The reader's code **drops every event whose sender is not the reader account or a listed human,
  before it parses anything in it**, so a post by a wrongly-invited account cannot reach a
  parser. The skill text says the same in words.
- `teamchat verify --room mail-out` (and the adapter's approval check) trusts a decision event
  **only from a listed human account**; a seat's message there never counts as a human's word.
  In mail-out the humans, the sender account and the acting coordinator all post at one level, so
  that an approval is a human's is **only** because verify and the adapter check the event's
  sender: the homeserver does not enforce it, and those are two code paths. They judge the event
  id they are given and its original sender, so an edit (`m.replace`) or a reply that quotes a
  human's approval changes nothing, and a message from the sender account or the coordinator that
  reads exactly like an approval does not count. A test holds each.
- In mail-out, verify reads by event id with no join: the sender account is put in by the
  converge rule. An account that is not in the room gets the homeserver's refusal, and the verb
  names it ("not a member of the room") and never reports an absent event.

## What the engine has to carry

`proto.RoomIDs` and `proto.Desired` carry the two rooms and make them only when the roster
declares them; `Desired` rebuilds the roster's rooms from the ids, so a re-encode that did not
carry the mail rooms would drop them silently, and that has its own test, written first. A team that declares none
has the same rooms, the same roster bytes and the same behaviour as before.

## Delivering mail-in to the room seat

A proposal, an internal format, for the coordinator's ruling; nothing is built on it before then.
What is built: `proto.ReadPurposes` gives the room seat mail-in and meta, and the judge refuses a
room a seat does not read. What is not: the mail-in event itself, its floor and its records.

- **The event.** The reader's post in mail-in is an ordinary `m.room.message` text from the
  reader account whose body is the adapter's checked short string. The judge, for a seat that
  reads mail-in, drops an event whose sender is not the declared reader before it parses anything
  (`sender`), drops one carrying any typed key (`schema`), and delivers the rest as a new item
  kind `mail`: the text as data, shown to the model as outside text, never a ping, a verb or an
  address, whatever the body says. The body is held to the store's existing text cap.
- **A floor, yes.** History is `shared`, so a seat started later could read every mail ever
  posted. Mail-in gets a sync floor like main's: the time the seat first reads the room, kept per
  room in the store's floor map (a new key, `mail-in`), so a replaced seat does not re-read old
  mail, and a mail posted before the seat existed is not delivered by it.
- **Records.** A pending and a ledger row per delivered mail, keyed by event id with room
  `mail-in`, so recv, inbox and wait serve it and it is delivered once; the store's room fields
  accept `mail-in` for those two lists and no other. No receipt is owed: the reader is in no meta
  room and expects none, and the seat's answer to a mail is its notice in main. The one-notice-
  per-mail memory stays in memory.
- **Cost.** A member built before this refuses a store row for room `mail-in`, which is the safe
  direction; only the member binary reads that file.
