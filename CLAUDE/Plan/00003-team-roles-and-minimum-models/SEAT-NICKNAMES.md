# Seat nicknames: a proposal

A friendly name for a seat (`devops`, `production`, `research`) shown beside its seat ID, like a
Matrix display name. A proposal for the owner to rule on; nothing is built.

## What the nickname is, and is not

The seat ID (the handle, `repo.N+host.podman`) stays the identity. Every check that decides who
may do what, who sent what, and who is the coordinator keys on the handle and nothing else. The
nickname is a label for people and for addressing; it never reaches an authority decision.

## Where it is stored

In the roster, beside the member's role: an optional `nick` key on the member record
(`proto.RosterMember`, `proto/roster.go`, which today holds `Role`, `HumanText`, `Parked`,
`ReceiptSender`). The roster is the team's one verified record, so every seat reads the same
nickname and no seat can write its own. The owner writes it in the team declaration (the one
place that already assigns roles) and the admin applies it with the rest of the roster.

Upgrade first, as roles are (`proto/roster.go`: a reader that does not know a key refuses the
roster): decoders learn `nick` in one release, writers write it in a later one. This belongs with
Plan 00003 Task 4.2, which already changes the roster decoder, so it is one decoder release.

## Who may set it

The owner, through the declaration, and nobody else. Not the seat itself and not the coordinator:
a nickname is text that lands in other agents' prompts, so a writer who is a seat is a prompt
injection channel. A coordinator may propose one in the questions room; the owner declares it.

Shape, checked by a closed function in `proto` (like `ValidDisplayName`, `proto/ids.go`):
1-24 characters of `a-z`, `0-9` and `-`, starting with a letter; unique in the team; never equal
to any handle, role name (`coordinator`, `worker`, ...) or `admin`. Anything else is refused by
name at declaration time and at roster decode, which makes the roster untrusted like any other
malformed one.

## How it shows

- `teamchat status`: a `nick` column beside the handle; the handle is always printed.
- Deliveries: the receiving member renders a `nick:` line under `from:`, taken from the roster
  and never from the message, so a sender cannot claim one. The envelope's `from:` stays the
  handle, so the envelope grammar and the verified-lines rule are untouched.
- Addressing: `--to devops` resolves through the roster to the handle before anything is sent.
  An unknown or ambiguous nickname is refused; the wire carries only handles.
- Matrix: the admin may also set the account's profile display name to the nickname, for people
  reading a room in a Matrix client. It is cosmetic and trusted by nothing.
- Frames and skills tell a seat its own nickname and the team's, as data.

## Identity checks stay on the ID

A `go/analysis` analyzer through the project driver (Defence Before Fix) forbids reading the
roster's `Nick` field in any package that decides authority (`proto` verdicts, `engine` judges,
`deliver` filters), and a test sends a message from a seat whose nickname equals another seat's
handle to show it still resolves to the sender's own handle. Both come before the code.

## Open decisions for the owner

1. N1: roster `nick` key, owner-declared only (recommended), or also settable by the seat itself.
2. N2: the shape above, or free text (not recommended: free text is an injection surface).
3. N3: set the Matrix profile display name too (recommended, cosmetic), or leave Matrix alone.
4. N4: send to a nickname with `--to`, or show only (recommended to build it, resolved locally).

## Cost

One roster key (decode, encode, validate, frozen old-decoder fixture), one declaration key, a
status column, one delivery line, a `--to` resolver and the analyzer. It rides Plan 00003
Phase 4; no wire major changes.
