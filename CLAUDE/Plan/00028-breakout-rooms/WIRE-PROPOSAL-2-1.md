# Wire proposal for unit B of Plan 00028: the open, invite and close verbs

Status: proposal for review before any build. Unit B adds verbs to the link socket and a request
the admin acts on, which is a wire change, so it needs the reviewer's approval first, as
[WIRE-PROPOSAL-3-1.md](WIRE-PROPOSAL-3-1.md) had. Nothing here is built.

## 1. The precedent

`restart` (Plan 00013) is a coordinator's request, in the meta room, that the admin acts on. The
breakout request follows it: the member verb posts a request event; the admin, which alone may
create rooms, reads it, checks the sender, and acts. The member never creates a room.

## 2. What is proposed

| Surface           | Change                                                                 |
| ----------------- | ---------------------------------------------------------------------- |
| Link socket ops   | `OpBreakoutOpen`, `OpBreakoutInvite`, `OpBreakoutClose` in `wire`      |
| CLI verbs         | `teamchat breakout open\|invite\|close`, each reading its arguments    |
| The request event | one event type per verb in the meta room, strict decode, like restart  |
| The admin         | reads the three, creates the room from `BreakoutSpec`, invites, closes |

Who may use each (Task 2.1): the coordinator and a declared human open; the opener and the
coordinator invite; a human's request reaches the admin through the coordinator's relay as a
question does today. The admin re-checks the sender against the roster, never trusting the verb's
own check. A seat that may not is refused by name at the verb and again at the admin.

## 3. Not decided, and UNVERIFIED here

- The event type names, the exact decode, and where in `internal/admin` the three handlers sit:
  I have not read the restart handler's code for this, only its op name; the build reads it and
  this document is amended before approval of the build.
- The skill sentence for the three verbs and its bytes: the skill stands at 8700 of 8704, so the
  verbs need a trim, shown in bytes as the 3.1 proposal's condition (2) asks.
- A human's level in the room stays option (c), provisional; invitees of another team stay out
  (open question on the owner's list).

## 4. Tests, first, each seen red

Each verb refused for a seat that may not use it, by name; an open request from the coordinator
creating a room whose members are the coordinator and the invitees; an unknown invitee refused by
the issue 125 check; invite by a non-opener, non-coordinator refused; close by the opener; the
admin refusing a request whose sender the roster does not allow even when the verb let it through;
a strict-decode fixture per event.

## 5. Order

Unit B before the 3.1 delivery build, as its proposal says. The pin floor is not needed for the
verbs themselves, since they write no new key into the store; the room's `breakout` link purpose
is the part that waits for N to be every pin's floor (section 9 of the 3.1 proposal), so `open`
refuses until the roster says so.
