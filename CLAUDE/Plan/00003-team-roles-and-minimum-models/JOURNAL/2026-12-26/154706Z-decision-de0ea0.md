## 15:47 · decision · 15:45 — the proof and the settle of the verdict event

The 15:45 entry's route (an event of its own for the verdict) stands. This entry says how each claim is proved and fixes five points of the unit's design.

Why the verdict has its own event: the announce carries the standby facts and its decoder is strict, so a new key would change the announce for every receiver. The verdict has an event of its own so that the announce stays as it is.

Proof that a receiver which predates the kind drops that event alone: a test reads a meta room holding a verdict event between a restart and its receipt, and between two announces, with the previous set of meta keys, and gets the same restart, receipt and announce answers as without it. It covers every reader of the meta room, the restart and receipt matching as well as the view (`TestAVerdictEventBetweenOtherMetaEventsChangesNoAnswer`). It is seen red once with a reader planted to fail the page on an unknown kind, then reverted. The member's bounce path never answers in a meta room, which the test reads as well.

Where the settle lives: in the keeper, which judges the model every five seconds and writes a verdict on the first reading it judges, so a model shown for a moment at start could be read as below. The keeper's verdict file and report stay as they are, immediate. The event is posted by the keeper's link on its own rule: a verdict that is not below is posted at once, and `below` only after the same below has held for one minute (`TestABelowThatDoesNotHoldIsNotPosted`, with its fake clock: a below that returns to ok before the minute posts none, a below that holds posts one). So a transient never reaches the host.

Newest wins by the homeserver's timestamp of the event, never a value the seat writes and never the order read. At equal timestamps the seat's verdict decides nothing (a row of its own). A seat with a floor posts its first verdict at start, which is not below until it has held, so a relaunched seat's first event replaces an older below under newest-wins and the relaunch does not demote it.

The event's freshness window is its own constant, three announce periods, thirty minutes; a verdict older than that decides nothing.

Traffic: a seat posts at start, on a change and each announce period, and a change is posted at most once per period after the first, so a seat adds at most two verdict events and one announce per period. In the thirty-minute window that is at most nine events per seat, and the five pages of one hundred events the announce scan reads hold about fifty-five seats before the scan is capped; a capped read leaves a seat without a verdict, which decides nothing.

What is checked about who writes: the keeper writes the event, a hardening and not a limit on the control, since a model below its floor that could post as its seat could say ok, and could speak for itself only. A test names the route: the kit's tools and the seat's send path carry no meta-room event of this kind (`TestNoSeatSendPathCarriesAVerdictEvent`).
