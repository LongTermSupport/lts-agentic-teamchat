## 19:46 · decision · — — Task 3.3 unit 3b: the age and the words, made exact

Task 3.3 unit 3b, the decision of the entry before this one, made exact after review.

Heartbeat. The keeper stamps a fresh at_ms only from a poll whose evaluation succeeded; a failed or stuck evaluation rewrites nothing, so a heartbeat can never keep a stale ok alive.

Bound. The link counts a verdict as a reading when its at_ms is no older than proto.ModelVerdictFresh and no further in the future than a small slack (one poll period) by the link's wall clock; older or further ahead counts as no reading. The keeper and the link read one host clock; that is the premise tested in this unit, and a team that could split them must widen the margin to cover the skew.

Words. The model verdict's closed set of words is proto constants beside the keeper's: ok, unverified, below, and two the link says of its own sight, "unreadable" (the file is there and cannot be read) and "stale" (the file is older or further ahead than the bound). They are posted like any verdict word, under the period limit. A test fails for a word the keeper can write, or a word the link posts, that is neither in the host's known set nor in its problem set, so a new word can neither be ignored nor become a problem unseen.

Host. The host tick says a problem for "unreadable" and for "stale", naming the seat; a stopped keeper is therefore told to the team, not only to the log.

Demotion. For the demotion seam both of those words, an unknown word and a missing verdict are no reading: never below, so such a word can neither demote a seat nor hold a demotion.

Proof. The commit text names one planted fault seen red for each: the heartbeat removed (a steady ok must drop at the bound), the bound removed (a stopped keeper must not stay ok), the unreadable branch removed (the word must be posted), a failed evaluation that stamps (the stale ok must not stay fresh), and an unreadable word read as below (a seat must not be demoted by it).
