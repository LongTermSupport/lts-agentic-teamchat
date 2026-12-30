# Seat nicknames

A seat is named by its handle, which ends in a number, so a person reading chat cannot tell seats
apart without a table. A team may declare a short label for a seat, its nickname. This page is for a
team's owners; the plan behind it is
[Plan 00023](../CLAUDE/Plan/Completed/00023-seat-nicknames/PLAN.md).

## Declaring one

A team's entry takes an optional `nicknames` map, handle to label, beside `duties` and `models`:

```json
"nicknames": { "<handle>": "Scribe" }
```

A label is 1 to 24 characters: letters, digits, spaces, hyphens and underscores, with no space at
either end and none doubled. It never has a handle's shape (a handle has a dot and a plus), and no
two seats of a team wear labels that differ only by case. A breach is refused when the declaration
is read, naming the handle. A seat with no label shows as it did before. It is not an approved
field: a label decides no authority and no routing, so changing one needs no approval.

## What a person sees

- In chat, the seat's account display name is its nickname. `team apply` sets it when the team is
  applied and again when the label changes, and a seat's account is created with it.
- `teamchat status` carries the label as the `nickname` of the seat's member record, beside the
  handle; a seat with none has no such key.
- Every other record and message still names the seat by its handle.

The handle stays the identity. A nickname is a label, never an address: nothing routes, addresses or
authorises by it, and an agent that is told a nickname still replies to the handle.

## Limits

- Removing a label from the declaration does not take it back off the account: the account keeps the
  last label it was given until another is declared.
- A label for a seat the team does not hold yet, or whose account is gone, is kept and waits for
  its seat.
