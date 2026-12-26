## 15:43 · decision · — — how the host reaches a seat's model verdict

How the host reaches a seat's model verdict (Task 3.3, unit 3a).

Found: the host reads no seat run directory. The view child reads presence and the kit announces of the meta room, and nothing else of a seat. The seat's report.json is read by no host code; unit 1 put the verdict in it for the seat's own state, not for the host.

Routes weighed, each with the trust edge it adds:
- Run directory: the host reads a file a seat's container writes. New edge: host code parses a file under a seat's control, with its path, size and link hazards, and the seat's directory has to be reachable from the host at all, which it is not today.
- A new meta-room event for the verdict. New edge: a second event kind the host decodes from the room, with its own freshness rules; the sender is the homeserver's authenticated user, as for the announce.
- The verdict as one optional key of the kit announce the host already reads. New edge: none beyond the announce's own (the sender the homeserver vouches for, the freshness window, the strict decoder); the key follows the upgrade-first rule, every decoder learning it before any writer writes it.

Chosen: the verdict rides the kit announce as one optional key, null or absent when no floor is declared or the keeper has not judged yet. The keeper reads it from the same source as the report's key. A seat can say only its own verdict, never another's, because the sender decides whose it is. An announce older than the freshness window decides nothing, so a stale announce cannot demote a seat: that fails closed on the side of leaving the seat as it is.

Costs of the chosen route, said plainly: the announce's decoder is strict today (it allows the version and the kit level and no other key), so the key is a wire change and the upgrade-first order binds every receiver, not only the host; the announce is posted at start and each ten minutes, so a verdict reaches the host up to one period late and is believed for three periods; and the host's read of announces is bounded to the declared standbys today, so it widens to every enrolled seat with its page bound kept.

Unit 3a therefore: the proto decoder learns the key first (a host that predates it refuses an announce that carries it, so hosts are updated before images); the keeper's announce carries the verdict; the view reads the announces of every enrolled seat, not only the declared standbys, and carries each seat's role and verdict. 3b and 3c follow as cut.
