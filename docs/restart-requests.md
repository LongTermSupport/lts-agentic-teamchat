# Restart requests

A team's coordinator can ask for one stopped seat of its own team to be started again. This page is
for a team's owner and for the administrators of a host that runs seats. The plan behind it is
[Plan 00013](../CLAUDE/Plan/00013-coordinator-asks-for-a-stopped-seat-of-its-team-to-be-restarted/PLAN.md).

## What a coordinator does

```text
teamchat restart <name>
```

`<name>` is a seat of the coordinator's own team, by its full handle or its short name. The verb
posts one typed event to the team's meta room and answers `sent`. It reads no text. It refuses, by
name and before posting anything, a request from a worker, a sub-agent, a parked coordinator, a
target that is the coordinator itself, another coordinator, a parked seat, a name that is no member
and a team with no meta room.

## The events

Both are Matrix events in the meta room. Neither carries a command, a path or an environment, so
there is nothing for a host to run from the request itself.

| Event type                 | From            | Fields                                                              |
| -------------------------- | --------------- | ------------------------------------------------------------------- |
| `teamchat.restart`         | the coordinator | `target`: the seat's user ID                                        |
| `teamchat.restart_receipt` | the host        | `of`: the request's event ID; `outcome`; `reason` on a refusal only |

A second field is refused. `outcome` is one of `done`, `refused` and `already-running`. A `reason` is
a short name of the failed check, lower-case words joined by hyphens, never prose.

## What the host checks

This repository holds the shared judgement, the verb and the coordinator's half (the receipt and
the unanswered note). The host's reader of the meta room and its receipt writer are built by the
host's administrators, outside this repository, and a request goes unanswered until they land;
the coordinator is then told, after the bound, that it had no receipt. What follows is what that
host half must do.

The host reads the meta room with its own identity and judges each request against its own copy of
the team's verified roster, so it trusts neither the sender's verb nor the roster the sender saw.
`proto.JudgeRestart` is the shared judgement: the sender is the roster's coordinator and not parked;
the target is a well-formed member of the roster that is not the sender, not a coordinator and not
parked. The host then checks what only it knows: that the seat is declared on this host, that it is
not running, and that it is within the host's rate window. It starts the one seat through the
host's own start path, and posts a receipt. A request the host does not act on is answered with a
refusal and its reason, so the coordinator is never left guessing.

## The receipt and who may send it

A receipt counts only when it comes from the sender the team record names for that host
(`receipt_sender` on the host's member entries). A receipt from anyone else is ignored, so a member
cannot forge one. The coordinator sees the receipt in `teamchat status '<id>'` and in the next
delivery's receipt section. When no receipt arrives within the team's `restart_receipt_s` limit
(default 300 seconds, bounded 60 to 3600) the coordinator is told once, as a fact, that the request
has had none.

## Starting a seat with no conversation

A seat on an LXC host that finds no conversation to resume is not started fresh, unless its
declaration says `fresh_if_no_conversation`. The host records the mark when it applies the team's
declaration, and every start of a marked seat tells the seat so through its session environment
file. A seat that is not marked refuses to start without a conversation and says so by name.

## What a refusal says

| Reason                   | Means                                      |
| ------------------------ | ------------------------------------------ |
| `sender-not-coordinator` | the sender is not the roster's coordinator |
| `sender-parked`          | the coordinator is parked                  |
| `target-malformed`       | the target is not a seat's user ID         |
| `target-not-member`      | the target is not on the roster            |
| `target-is-sender`       | the coordinator named itself               |
| `target-coordinator`     | the target is a coordinator                |
| `target-parked`          | the target is parked                       |

The host's own refusals (an undeclared seat, a rate window) are named the same way.
