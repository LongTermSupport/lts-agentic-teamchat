# Fact check: plan 00015, Task 2.2 edit

Diff checked: the Task 2.2 parenthetical added to PLAN.md. The status line and the other ticked tasks were not in scope.

| #   | Claim                                                         | Verdict  | Evidence                                                                                                                                                                                                       |
| --- | ------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1a  | Both copies say a `say` or `reply` to a human notifies        | VERIFIED | `internal/member/kit/coordinator.txt:140-141`: "A `say` or `reply` to a human also notifies them". The plugin copy is byte-identical (claim 2).                                                                |
| 1b  | Both copies say `--quiet` is for information nothing waits on | VERIFIED | `coordinator.txt:141-142`: "add `--quiet` when it is only information and nothing waits on them".                                                                                                              |
| 1c  | Both copies say a waiting post cannot be quiet                | VERIFIED | `coordinator.txt:142`: "A post that waits on a human cannot be quiet". The verbs behave this way, see below.                                                                                                   |
| 2   | The two copies are identical                                  | VERIFIED | `cmp internal/member/kit/coordinator.txt plugin/plugin/teamchat/skills/coordinator/SKILL.md` exited 0. `internal/member/kit/text_test.go:778` pairs these two files, and `kit.go:58` embeds `coordinator.txt`. |
| 3   | The coordinator skill lives in this repository now            | VERIFIED | Both files are tracked in this checkout (`ls` shows `SKILL.md` and `coordinator.txt`).                                                                                                                         |

## Real verb behaviour behind 1a-1c

- `say`: `member/cli/verbs.go:285-286` gives it `quietFlag`. Its help reads "a say to a human notifies them unless --quiet".
- `reply`: `member/cli/verbs.go:276` gives it `quietFlag`. I did not read the help text of this verb.
- `thread`: `verbs.go:314-315` gives it `--note`, `--notify` and `quietFlag`. Its help reads "--quiet is refused on a post that waits (use --note)".
  - The engine refuses it with `msgThreadQuietWaits` (`internal/member/engine/questionsverbs.go:28,470`).
- `ask-human`: `verbs.go:311` says it always notifies and has no `--quiet`.
- `reply --verb` with `--quiet` is refused (`internal/member/engine/reply.go:137-138`). This refusal is not mentioned in the skill text, which does not contradict it.
- Composer-level `Quiet` refusals: I checked the engine and verb layers only, not the composer code.

## REFUTED claims

None.

## Minor notes (not refutations)

- The skill's "a `say` or `reply` to a human also notifies them" matches the `say` help. I did not verify the `reply` default by test.
- The Task 3.2 text in the plan says a quiet non-waiting `thread` post is refused. The code supports that:
  - `--quiet` on `thread` is refused only when the post waits.
  - A non-waiting `thread` post is `--note`.
  - I did not check the "non-waiting post exists only inside `reply`" wording. It was outside the three claims.

3 claims: 5 verified (counting 1a-1c separately), 0 refuted, 0 unverifiable
