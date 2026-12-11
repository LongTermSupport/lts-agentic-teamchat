# Review of 239df87 (Task 1.5, liaison quiet note), reviewer 2

Ran: go vet and go test on proto, engine, teamsync, kit, member/cli at the tip: all pass, vet clean.

## Medium
1. Roster-lag hole in proto/verdict.go questionIndex. The liaison exclusion keys on the judge's CURRENT roster. A liaison who was parked or removed after posting a note (or a judge on replay with a newer roster) classifies as SenderNone, so the note falls through to the old path and is fed to the index as an agent thread post (moves Latest, can renumber nothing but does fold). The test only covers a rostered liaison. Either test and accept it, or key on the note shape not the roster.
2. A human replying directly to the liaison's note relates to an event id no index knows (the note is folded nowhere). No test shows how the coordinator's fold/human judge treats a human post whose reply target is a liaison note (answered state, attach). Needs a test that it neither answers the question nor is lost.
3. Plan tick: Task 1.5 text still names internal/member/wire/request.go and "one refusal test per verb"; wire is unchanged and the engine tests refuse only thread (waits, notify), ask-human and note-in-no-question. reply, questions and close have no liaison refusal test (they route through questionsTeam, so CodeRole by code reading, unproven). Tick is mostly honest but "one refusal test per verb" is not met for the questions verbs.

## Low
4. Refusal codes differ: a liaison's non-note thread post is CodeUsage in the engine (msgThreadLiaisonNote) but ReasonRole in proto and CodeRole for the other verbs. Brief asked for role.
5. recheckQuestions does not check n>0 or the relation; defence in depth only, the composer enforces it.

## Checked and fine
- (1) liaisonThread refuses wait, notify, close, reopen, answers, to, root, no-N with ReasonRole; question, link-back, retitle refused with ReasonSender; the engine rechecks at send time.
- (2) Note is MsgNotice, no mention (pilled with none), no wait; qpost places nothing for a liaison, no QuestionsUnechoed set, qreadCompose drops placements; test asserts store untouched.
- (3) verdict.go: the new branch fires only when Roster.Sender is SenderLiaison; coordinator, worker, admin and human senders take the identical old path (Sender is a pure map lookup). Coordinator drops a liaison note with ReasonSender (tested).
- (4) Body is plain notice text, no pills; coordinator never delivers a liaison post, so no agent obeys it. c.screen still applies.
- (6) Both skill copies have identical blob (c42a9b4), byte-equal. The claims (quiet, no authority, no one reads it as a human answer) match the code.
- (7) No suppressions, no discarded errors; recordPosted's new bool param varies (no unparam); no G101 names seen; no install names.
