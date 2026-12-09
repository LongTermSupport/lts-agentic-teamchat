## 10:54 · decision · — — A remote team's LXC seat is adopted, not enrolled

What an LXC seat needs from its team, read from the code:

- `declare.readLXCMember` refuses a member whose team is not declared present, and a team
  with `served_by` is never present, so the declaration is refused before anything runs.
- The record and boot verbs (`RecordRunning`, `StartRecorded`) read only the containers and the
  LXC record on disk. `Reconcile` finds its teams from the records (`recordTeams`), not from the
  declaration. So the restore half already works for a seat whose record exists.
- `lxc apply` is the half tied to a local team: it enrols the seat on the team's own roster
  (`Roster.Join`), reaches the team's homeserver for the guest check, and writes the record.

Decision (default, owner may change): a member of a served-elsewhere team is adopted, not
enrolled. Apply requires the seat's bundle already placed in the guest (the seat's own record
names its homeserver), places the session unit and the LXC record entry, and makes no roster
join and no reach check. A member whose bundle is not placed is held back by name.

The class to detect: a host path that reads a locally run team where the seat's own record would
do. Its first detector is the declaration test of a member of a served-elsewhere team.
