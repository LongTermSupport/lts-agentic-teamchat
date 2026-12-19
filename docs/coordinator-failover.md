# Coordinator failover

A team may name one standby: a seat that stands in for the coordinator while the coordinator is
absent, and hands the role back when it returns. This page is for a team's owner. It says how to
declare a standby, where the homeserver must run for the standby to help, what to expect, how to
switch the feature on, and the contract for the tool that declares and launches seats. The design
and its reasons are in [Plan 00002](../CLAUDE/Plan/00002-seat-levels-and-coordinator-failover/DESIGN.md).

## Declaring a standby

A team's `standbys` key names the stand-in. It holds none or one agent handle, and it is read with
`coordinator`, so set `coordinator` first. Apply refuses a standby that:

- is the team's coordinator, or its liaison;
- is a host member (a host seat never stands in);
- is declared in a team with no `coordinator`.

The key is gated like `coordinator`: a team's approval records it, and an approval written before
the key existed approves no standby. The standby is a worker until it acts. It must keep `human_text`
on (the default), as the coordinator must, and its kit must be recent enough to announce itself: a
standby whose kit has posted no announce in the last 30 minutes is never promoted. While the host's
switch is on, the team's status record names a declared standby that has no fresh announce or is
not an enrolled seat as a problem, until it can be used.

With the host's switch off, declaring a standby makes no takeover, ever: the tick decides
nothing, and the two verbs that make a switch or set the returning marker refuse a request
that does not say the switch is on, and only the tick sends one that does. The announce and
absent-coordinator problems above are named only while the switch is on.

The roster carries the switch. The timer's run (`health --all`, with the unit's environment) records
the host's switch where every roster derivation reads it, and no other verb writes it, so run
`health --all` by hand only with the same environment as the unit. The roster names the declared
coordinator and standbys only while the switch is on. A member sees only the roster, so with the
switch off a declared standby arms neither the fence nor the replay of unanswered posts, and a
declaration changes nothing for the team. The marker follows the switch within one tick; the roster
follows the marker at the next apply or restore of each team. **After turning the switch off, apply
each team that declares a standby before relying on it:** until then the published roster still names
the standby and the members keep the fence armed. The status record names that team as drifted, with
`team apply` as the fix. A marker the admin cannot read, or cannot write because the status
directory is missing, is a refusal that fails the run, never "off".

## Where the homeserver must run

The decision is taken by the health tick on the homeserver's machine, which is the only writer of
who acts. If the homeserver is on the machine that goes away, there is no bus and no takeover. A
standby helps only when the homeserver is on a machine that stays up while the coordinator's seat is
away. Put the homeserver there before relying on a standby.

## What to expect

The tick takes one reading of each seat's presence a minute.

| Event                                                     | What happens                                                                                 |
| --------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| the coordinator is not online for 10 readings in a row    | the standby is made the acting coordinator, and the team's members are told by a role notice |
| the coordinator is online again for 3 readings            | a returning marker is set, and the stand-in is told the primary is returning                 |
| the coordinator drops out again before the wait ends      | the marker is withdrawn, and the stand-in keeps acting                                       |
| the coordinator has been present for 10 readings          | the role is handed back, the stand-in is a worker again                                      |
| the stand-in goes absent while the coordinator is present | the role is handed back at once                                                              |
| the coordinator keeps coming and going                    | after two hand-backs in a window the next needs 60 readings, and the status record warns     |
| both seats are absent, or the standby cannot be used      | nothing is switched, and the status record says the acting coordinator is absent             |
| the team is resting (a wind-down was the last real post)  | nothing is switched, and the readings start again after the rest                             |
| a restore, a carry or a drill import is recorded          | nothing is switched until it is finished or removed                                          |

A reading that fails, or cannot be taken, is not a reading: the runs start again and nothing is
switched on it. A switch is recorded before any of it is written, so a tick that stops half way is
finished by the next run with no new reading. The team may have no coordinator for a moment in
between; only the humans post then.

A stand-in is told who it stands in for, in its session frame and in the questions room topic. A
worker's session frame says the same of its coordinator ("coordinator: S, standing in for P"), read
at the frame's own verification of the roster. The
primary, when it returns after a takeover, learns it is no longer the coordinator the first time one
of its coordinator-only messages is dropped. A primary that is alive but cut off from the bus is
told by its link, after a bound well inside the takeover time, to treat itself as not the
coordinator until the roster is verified again. That is an instruction, not a lock: it narrows the
window of two seats acting and cannot close it. The same holds for a primary that is hung rather
than gone: its session on a live link still looks present, and no takeover is made for it.

A homeserver start time the tick cannot read is named as a problem and nothing is decided on it,
since a restart of the homeserver would not show against a stored zero.

## Declaration edits while a stand-in acts

- Making the acting stand-in the declared `coordinator` is allowed. It is the way out when the
  primary is gone.
- Removing the acting stand-in from `standbys` is refused, before anything is written, so the role is
  never handed to a coordinator that may be away. Keep it named until the coordinator has returned
  and the hand-back has happened.
- Naming a third seat the `coordinator` is allowed while the stand-in stays in `standbys`; the third
  seat becomes the primary through the hand-back.
- Removing or replacing a standby that is not acting is allowed.

## Switching it on

The switch is the host's, and it is off. The health tick decides and makes a switch only when the
environment of the admin binary sets `TEAMCHAT_FAILOVER=1`; when it is unset the tick decides
nothing, keeps no runs and writes nothing about it. The owner turns it on after the independent
security review of the feature has passed ([Plan 00002](../CLAUDE/Plan/00002-seat-levels-and-coordinator-failover/PLAN.md),
Task 4.1), and not before.

## Contract for the declaration and launch tool

The tool that writes a team declaration and starts seats is outside this repository. To support a
standby it must:

1. Write the standby's handle in `standbys` of a team that has a `coordinator`, and no other seat
   there; never write a host member, the coordinator or the liaison.
2. Roll a kit that knows the roster's `failover` key out to every seat before any team declares a
   standby. A kit that predates the key reads an ordinary team whose coordinator changed, and a
   standby on such a kit is never promoted.
3. Give the standby seat the checkouts and tools a coordinator needs, since it may be asked to act
   as one; the kit already carries the coordinator skill, which teaches standing in. Start the seat
   as an ordinary worker session otherwise.
4. Keep the standby seat's session running while the coordinator's may not: a standby that is not
   present is never a target, and a standby session that runs only on the machine that goes away
   does not help.
5. Not start a second session on the seat that is acting, or write the roster's acting coordinator,
   its `failover` key or the returning marker itself. Only the health tick's decision, through the
   admin child, writes them.
6. Pass `TEAMCHAT_FAILOVER=1` to the admin binary's environment only when the owner has said so, and
   to no other process.
