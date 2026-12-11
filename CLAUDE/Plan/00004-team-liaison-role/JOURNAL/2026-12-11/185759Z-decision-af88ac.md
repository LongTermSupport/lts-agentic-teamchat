## 18:57 · decision · T1.5 — the liaison quiet note is built

Task 1.5 built as the coordinator ruled: the liaison's one post in the questions room is a quiet note in a
question's thread, `teamchat thread Q<n> --note`, authority none.

- `Composer.Thread` takes the liaison for a bare note only (a question named, `Note`, nothing else); every
  other shape is refused `role`. The sender's recheck of a queued questions send takes the same shape.
- A defect found on the way, fixed as a class at its one site: `Judge.questionIndex` fed any agent's
  question or thread post to the index, whoever the sender. A liaison's note replying to a human post would
  have marked that post answered in the coordinator's index, and a liaison's question would have taken a
  number. A liaison-class sender now feeds no index; the coordinator drops it `sender`, the liaison ignores
  its own. The coordinator's behaviour with no liaison is untouched.
- The note touches no index: the engine returns no placement for a liaison, `teamsync.qreadCompose` places
  nothing and waits for no echo, and `recordPosted` leaves `questions_unechoed` unset (a mark the reader's
  fold never clears would stall its next compose after a restart).
- Skill (both copies) and the thread help name the one verb.

Not built: Tasks 3.1 (rest) and 3.2, which are larger than this slice; the coordinator's rulings for them
(report facts for the liaison only, a bounded ring rebuilt from history, `history --room reports`, the
update as a field of the hand-off, a plain human post waking the liaison) stand and are unstarted.
