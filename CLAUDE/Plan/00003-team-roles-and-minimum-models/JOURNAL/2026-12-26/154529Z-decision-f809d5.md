## 15:45 · decision · 15:43 — the host reads the verdict from an event of its own

The route for the host's read of a seat's model verdict is changed from a key of the kit announce to an event of its own. This replaces the choice of the 15:43 entry.

Why the announce key fails: the announce decoder is strict, and a receiver that predates a new key drops the whole announce as a schema fault, not only the key. The announce also carries what the coordinator switch reads of a standby, so an image updated before its host, or a host left behind or rolled back, would lose the standby facts with the verdict, and the failover would be off for that host without a word. Hosts before images would have been kept by a rule alone.

Chosen: a new meta-room event kind, `teamchat.model_verdict`, with its own decoder and its own freshness window. A receiver that predates it drops that event alone, so the upgrade-first order protects the verdict only and the announce and the failover facts are untouched. The edge it adds is one more event kind the host decodes, from the meta room, from a sender the homeserver vouches for. The key is optional in the decoder's sense that a verdict word it does not know decodes as a verdict it does not know: the event stays valid and decides nothing, which the pure decision already does for any word, so a defect in a verdict can never refuse a seat's other events. The word is a bounded string.

The event carries one verdict word and is posted at the link's start, on a change, and each announce period. A seat with no floor or no verdict posts none; it is never null.

Newest wins per seat: the view keeps the newest verdict event of each seat and an older one never replaces it, so a seat restarted onto a good model, whose first event says so, is not demoted by its older `below`. Tested both ways: older `below` then newer ok decides nothing; older ok then newer `below` is below.

What the control is: a safeguard against drift. The sender is vouched for and the word is not: a seat can speak only for itself, so it cannot demote another seat, and a seat below its floor that says ok stays. The keeper writes the event, not the model, and the unit checks that the model has no route to post a meta event as its seat. A stale verdict decides nothing, so a seat that stops posting is left as it is. The success text of Task 3.3 says this and is corrected with the unit that lands the tick step.

One fresh `below` is enough to demote: the pure decision keeps no history, a reading is at most one period late and believed for three, and the demotion is undone by hand (Task 2.1), so the host adds no count of its own.

The widening: the host's read of the meta room is a bounded page scan filtered by sender in code, so reading every enrolled seat changes who is picked out and not how many pages are read; the cap stays, and a capped read leaves a seat without a verdict, which decides nothing. The doc comments that state the declared-seats rule are changed in the same unit.

Unit 3a: the decoder of the event first (hosts before images), the keeper's link posts it, and the view carries each enrolled seat's role and newest fresh verdict, and says as a problem when the room holds verdict events of a seat that it refuses.
