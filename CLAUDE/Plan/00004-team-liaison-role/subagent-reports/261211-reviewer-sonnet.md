# Independent review: Plan 00004 Phase 6 (tip b2b306a), reviewer sonnet

Read-only. `go vet ./proto ./internal/member/teamsync` clean; `go test -run Liaison` on both packages passes. I could not run
mutations (the hooks daemon blocks writes to the throwaway worktree), so point 5 is by reading, not by running.

## Findings

### Medium

M1. Stale questions store is never dropped for a seat that becomes liaison across a restart.
`qstart` (questions.go ~232) sets `dropOwed = holdsQuestions(store)` only when `wantedRoom(...).room == ""`. A liaison now
has a room, so a store left by an earlier coordinator tenure (questions key, reminded, handover, uncounted, pending
questions-sync items) is neither dropped nor read. Within a session, coordinator to liaison is handled (`qdemote(wasReader=false)`
writes DropQuestions). Across a restart, `t.q.s` starts empty, so `setQRole` reports promoted with no demotion and nothing is dropped.
The pending items may still be delivered to the liaison. No test covers it. Fix: in `qstart`, when the held room is a reader's,
set `dropOwed` from `holdsQuestions(store)`, test first.

M2. A redaction met during the liaison's build is not rebuilt, so a redacted human body can stay in its in-memory index.
`buildPage`'s readOnly branch returns before `r.redactions(...)`, `owedKey` and `rebegin` (QX7). The coordinator's build begins
again on a redaction met mid-build; the liaison's does not. In `qtake`, `idx.Attach` keeps the body from an earlier page. The proto
index does not clear a human attachment on a Redact verdict (only question slots are redacted in `questions_fold.go`), so it relies
on that rebuild. The sync-path rebuild is tested (`TestALiaisonRebuildsInMemoryAfterARedaction`); the build-path one is not.
Fix: run `r.redactions` in the readOnly branch and restart the run in memory, with a test using a redaction inside the history read.

### Low

L1. Human-post body divergence from the coordinator's index (point 4). `Judge.readOnly` keeps a body only when `human()` returns
Deliver. The coordinator's `qtake` attaches any non-empty `v.Human.Body` whatever the verdict, and `human()` sets `v.Human` before
`drop(ReasonEdit)`. So an edit whose original is unknown is attached for the coordinator and not for the liaison, and the two
indexes differ. This does not change a coordinator verdict: `questions()` takes the same branches for the coordinator, and
`TestTheLiaisonKeepsNoBodyOfAPostTheCoordinatorWouldDrop` pins the choice. If "folds as the coordinator folds" is the intent,
decide it explicitly in the plan. No redaction leak beyond M2: redacted events carry no content when read.

L2. The team layer no longer refuses a liaison by room alone. `QuestionsPostable` and `qcompose` gate on `q.ready()`, and
`FetchEvent` on `q.room == ""`, and a liaison now passes all three. Posting is still refused at `engine/questionsverbs.go:60`
(coordinator only) and nothing in this diff adds a send path, so authority is none today. This is defence in depth lost: add a
team-level `reader` refusal in `QuestionsPostable` and `qcompose`, with a test.

L3. The liaison still makes the Matrix join of the questions room (a membership event in the room). That is by the ruling and is
not a store or index write. The judged batch can still carry drop counts from `j.drop` for the liaison's own answer, the same as
any room; none of it is the index.

L4. Test strength (point 5), by reading. The no-write guard is real: it asserts `store.Questions == nil` and that no engine batch
holds `Questions`, `QuestionsFolded`, `DropQuestions`, `Handover` or questions items. Reverting the `sink` override or the
`f.reader` skip in `qkey` would put `QuestionsFolded` or a key into a persisted batch, so a revert should fail it. This matches
the reported two failures; I did not rerun it. `questionsWrites` drains the channel once at the end; the join test asserts no
writes at all, and a no-write assertion in `TestALiaisonJoinsTheQuestionsRoomAndBuildsItReadOnly` is missing.

## Checks passed

1. Write paths: the build skips `Persist`, `commitJudged`, `rebegin` and the floor. Sync: sink `&judged{}`, `owes=false`, no relays, `qkey` and `qcommit` skip the key and floor. No other writer found (`Handover`, `QuestionsUnechoed`, `RemindedMS`, `own` are all outside the liaison path). Only M1 leaves store state.
2. Coordinator byte-identical, by inspection: `questions()` falls through to the old branches, `wantedRoom` and `setQRole` compare equal for `reader=false`, `qdemote(false)` is the old body, and `sink, owes` for non-readers equals the old values. Every reader branch is guarded by `reader` or `readOnly`. No changed branch found.
3. A liaison cannot post, send or answer through this diff (see L2 for the weaker layer).
4. Plan ticks 6.1 to 6.3 match what is built; 6.4 correctly open. Task order note in Phase 6 is honest. The M1 and M2 gaps are not mentioned in 6.2 or 6.3, so "writes nothing" and "folds and rebuilds" overclaim slightly until fixed.
5. CLAUDE.md: no suppression directive, no discarded error, new `if` chains small (no gocognit risk seen, not measured), no `unparam` candidate seen (`pagedReadOnly` uses all its parameters), no install names. No new start-path file: only existing `internal/` files and a test file changed.
