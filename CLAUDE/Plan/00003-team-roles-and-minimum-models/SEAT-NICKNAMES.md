# Seat nicknames

A friendly label for a seat (`devops`, `production`, `research`) shown beside its seat ID, like a
Matrix display name. Decided by the owner on 13 Dec 2026 (N1 to N4 below); not built.

## The rule

A nickname is a label and carries no function. Nothing relies on it: no lookup, no addressing, no
check, no log key. Anything that formally refers to a seat uses the seat ID (the handle,
`repo.N+host.podman`) without exception; a nickname may be shown alongside it, never in its
place and never first. One clear audit trail, simple code, and no dependence on a name that may
not last.

## Where it is stored

An optional `nick` key on the member record in the roster (`proto.RosterMember`,
`proto/roster.go`, which today holds `Role`, `HumanText`, `Parked`, `ReceiptSender`). The roster is
the team's one verified record, so every seat reads the same label and no seat writes its own.

Upgrade first, for a different reason than roles: `DecodeRoster` ignores an unknown key, so an
old reader does not refuse a roster carrying `nick`; it drops it. An old admin that decodes and
re-encodes the roster would silently strip every nickname. So decoders and encoders learn `nick`
in one release, and writers write it only in a later one. This rides Plan 00003 Task 4.2, which
already changes the roster decoder; that task's text gains `nick` when this is built.

## Who sets it (N1)

The coordinator, directly; the owner may ask it to. A seat never sets its own: a nickname is text
that lands in other agents' prompts, and the shape below is closed so that even a coordinator
cannot put anything but a short label there. The coordinator sets it with a closed
coordinator-only verb that the admin applies to the roster, like the other roster edits.

## Shape (N2)

1-24 characters of `a-z`, `0-9` and `-`, starting with a letter, checked by a closed function in
`proto` (like `ValidDisplayName`, `proto/ids.go`, which is Unicode and stricter here). The
check validates the label's own text only: the coordinator's set verb also refuses a label equal
to a handle, a role name or `admin`, or one already in use, so two labels never look alike in a
display. That is a courtesy at write time, not an invariant: nothing relies on uniqueness, and an
old or concurrent writer may break it without harm. Anything else is refused by name when set
and at roster decode.

## How it shows (N3, N4)

- The seat ID is always shown, and first. The nickname follows as a label, for example
  `repo.3+host.podman (devops)`.
- `teamchat status`: the handle column as today and a `nick` column after it.
- Deliveries: the receiving member adds a `nick:` line after `from:`, taken from the roster and
  never from the message, so a sender cannot claim one. `from:` stays the handle, so the envelope
  grammar and its verified lines are untouched.
- Matrix: the admin sets the account's profile display name to the nickname (N3, yes). It is
  cosmetic; nothing trusts it.
- Frames and skills may tell a seat its own and its team's labels, as labelled data, with the
  line that a label is shown and never used as an address or an identity.
- The delivery `nick:` line is display only. It is not an audit field and nothing is keyed on it.

## What it never does (N4)

No `--to <nickname>`, no lookup by nickname in any verb, resolver, filter, log or config. A
nickname given where a seat ID is expected is refused as an unknown seat, by name.

## Defence before build

Both before the code (Defence Before Fix):

- A `go/analysis` analyzer through the project driver: reading the roster's `Nick` is allowed only
  in the rendering functions (status, delivery lines, the Matrix profile set); anywhere else,
  above all in `proto` verdicts, `engine` judges, `deliver` filters and every `--to` resolver, it
  is a finding.
- A spoof test: a seat whose nickname equals another seat's handle still resolves, sends and is
  judged as its own handle; a nickname used as an address is refused.

## Cost

One roster key (decode, encode, validate, frozen old-decoder fixture), one coordinator verb, a
status column, one delivery line, the Matrix profile set and the analyzer. It rides Plan 00003
Phase 4; no wire major changes.
