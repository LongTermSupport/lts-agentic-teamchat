## 15:24 · finding · — — Third review: fixes, and why holds stay in memory

Third review (reviewer 3), each finding checked in the code.

Fixed, test first (each red seen): an ErrStopped refresh at shutdown ends the loop and is not a failure (any other refresh error still fails); a stale signal no longer releases the signal hold; the keeper is told a bad signal is taken once (holdSignalErr no longer sends it; its callers do); an identical hold is logged once (holds.set returns whether it is new); the scope guard now lists every non-test .go file of the link and engine packages and fails on one in neither startPathFiles nor startPathOutOfScopeFiles (with a reason), and a detector test shows an unlisted file found.

Tests of the SlotError (SendSignal) and Render-error (owedSignalLines) paths: no signal the file's rules accept can reach them (notice always yields a valid kind and minutes), so a noticeHook seam on the link returns an unrenderable notice. The SlotError held path already passed before any change.

Not reproduced: the guard keying on function name alone. funcName includes the receiver (Engine.Add, link.send), so same-named methods on different receivers are distinct. key() was dead weight and is removed.

Holds in memory, per kind, what a restart does:

- told (the record of the membership told): session.json stays behind, so the next start computes the change again and re-attempts the write. No persistence needed.
- render (the render count): written again at the next render. No persistence needed.
- signal: the file is bad input that every restart would meet again; it is taken on purpose so the link does not end. After a restart the seat reads healthy though the session was not warned. Accepted: the cause is on stderr and in link.log, and persisting a hold would make bad input a standing fault until someone clears it. Said here rather than built.
- membership: a notice that cannot render is recorded as told for the same reason, with the same consequence.
  So the status claim "never healthy while held" holds for the life of the link, and for the signal and membership kinds only that long.
