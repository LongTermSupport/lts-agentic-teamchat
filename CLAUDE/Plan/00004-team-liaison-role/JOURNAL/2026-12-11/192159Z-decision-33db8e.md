## 19:21 · decision · T1.5 — review of the quiet note, taken

Review of the quiet-note commit, three mediums, all taken.

- M1: the liaison exclusion in `Judge.questionIndex` keyed on the roster now, so a liaison parked, removed
  or re-roled after posting, or a replay under a newer roster, came back as another class and its note was
  folded as an agent thread post. A shape test cannot tell it from a coordinator's own `--note`. The note now
  carries its own mark, `teamchat.thread.liaison: true`, set by `Composer.Thread` for a liaison and decoded
  only on a plain note (a mark with close, reopen, wait, link or no number does not decode). Any post bearing
  the mark feeds no index, under any roster; the roster test stays for a liaison's question. Tested with a
  parked, a removed, a re-roled and a seated liaison.
- M2, decision: a human replying to a liaison note, which no index holds. In the thread (a client's thread
  reply names the question's root) the post attaches to its question and stays unanswered, as any human post
  there; at the top level, replying to the note alone, it is an unattached human post, listed, which the
  coordinator's `reply` answers. Neither answers the question, neither is lost. Pinned in
  `TestAHumanRepliesToALiaisonNote`.
- M3: refusal tests added for `questions`, `close`, `reopen` and `reply` from a liaison, beside `thread` and
  `ask-human`; the task text no longer names the unchanged wire request. The engine's refusal of a non-note
  liaison thread is now a role error, as in proto, and the sender's recheck of a queued liaison send also
  requires the mark, a question number and the thread relation.
