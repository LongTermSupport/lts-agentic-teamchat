# Review of Plan 00004 (liaison seat), Task 5.4

Branch ci/plan-4-review at 9087f16. Read: the plan, proto/handoff.go, roster.go, filter.go, send.go,
verdict.go, rooms.go, internal/member/toolguard/guard.go, link/hooks.go, hook/pretooluse.go,
engine/questionsverbs.go (askHuman, handoffRoute), roles/roles.go, declare/duties.go,
apply.go (DeriveRoster), qa/rules/rolebranch.go, docs/liaison.md, hooks.json. I ran one `git diff --no-index` probe (below) and no test. Everything else is by reading.

## (a) BLOCKING

A1. The tool guard fails open on every path where the link does not answer, and the plan says otherwise.

- hook/pretooluse.go:32-34 and 75-79: no runtime, or a link that does not answer, gives `{}` (allow).
  link/hooks.go:64-67: a failing `HookView` returns `hookReply{err}` with no answer, which is also allow.
  link/hooks.go:77-79: a team whose role is not yet known is skipped, so a liaison is unguarded until its
  roster is verified (session start, link restart or crash).
- Plan Risks line 276-277 says "A tool guard that fails open would leave AskUserQuestion usable.
  Mitigation: default deny and a guard that cannot reach a verdict is a failure". Success Criteria
  line 258 says "an unclassified tool is denied". Both hold only while the link answers. With the link
  down a liaison may run Bash, Write, Edit and git writes. Task 4.1's note states the open path, so the
  task is honest, but the Risks mitigation and the Success Criteria are false on this path. Fail Fast says
  a check that cannot reach a verdict is a failure. The wall then is only Task 4.4, which is open (A2).
- Fix direction (the owner's call): a liaison seat should deny when it cannot ask. The hook cannot know
  its role without the link, so this needs a role marker the hook can read locally, or the plan must
  say the guard is advisory without the mount and drop the Risks claim.

A2. Read-only and no-credential is unproven and its only wall is outside this repository.

- The guard allows `Read`, `Grep` and `Glob` on any path (guard.go:37, 89), so a credential file the seat
  can reach is readable. Task 4.2 says so. I confirmed that `git diff --no-index /dev/null <any readable file>` prints that file. guard.go:121-122 allows `git diff` unless an arg starts with
  `--output`, `--ext-diff`, `--open-files-in-pager` or `--exec`. `--no-index` is not listed, and `/` is
  not in `shellMeta`, so absolute paths pass. `ls <dir>` also takes any path. The Bash form is a second
  way to read what Read already reads, not a new class, but "anything that needs a credential" (Task
  4.2 title) is not what the guard does.
- The statement that the mount and credential half is the launcher's contract is honest. Nothing in this
  repository mounts a checkout (the plan says so; I did not search host/lxc myself beyond the plan's
  citation). docs/liaison.md item 6 is honest: it names the guard's limit and says the launcher must
  show a write failing and no credential present. It is not enough alone. It has no verifier here and
  nothing refuses to start a liaison seat without it. Item 3's "refuse a second session" has the same
  gap. The plan keeps 4.4 open (`[ ]`, 🟨), correctly.
- The guard's allowlist is otherwise default deny: an unknown tool is `RuleUnclassifiedTool`
  (guard.go:96), Bash has an empty-command error (guard.go:101-104), and a command over
  `MaxHookCommand` arrives as no command and so is denied as unjudgeable (pretooluse.go:57-59 with
  guard.go:102). That part is sound.

A3. Task 3.1 is ticked `[x]` but the production path is not built.

- The plan says plainly that `proto.BuildSummary`, `Summary.Text` and `QuestionIndex.Questions`
  (proto/liaison_summary.go) have no production caller and are tested on fixtures only. The task text
  asks for "a liaison read of the reports room and the open thread index ... a pure function builds the
  skeleton". The read is built (history --room reports); the index and the update path are not. A
  tick with an unused function in a published package is generous. I would leave it `🟨` with the
  half-wired note, as 4.4 is. The note is honest; the tick is not.

A4. Success Criteria contradict the plan's own tasks, and all are unticked.

- Line 261 "An older kit still trusts a roster that names a liaison" is the opposite of Task 1.2 and
  docs/liaison.md item 4: `validMembers` has `default: return false` (roster.go:545-546), so an old kit
  distrusts the whole roster, coordinator and workers included, not only the liaison. Nothing in this
  repository stops a team declaring a liaison before kits are rolled out; the plan relies on release
  order (Risks 266-267, which also cites a "frozen decoder fixture" that Task 1.2 does not claim to have
  built; I did not look for it). Fix the criterion or build the fixture.

## (b) NOTES

Authority (checked, holds):

- N1. A liaison post cannot become an answer. `questionIndex` returns false for a SenderLiaison sender or
  a `thread.liaison` mark (verdict.go:361-366). In the questions room the coordinator judges a
  non-human sender by `drop(ReasonSender)` (verdict.go:430); the main room drops it (451); the
  reports, meta and restart paths do not take its class (verdict.go:269, 296, 305; restart.go:123 and
  136). A worker marking its own post `liaison` only keeps it out of the index.
- N2. A liaison cannot send an agent verb: `Composer.Thread` takes only a quiet note, refusing notify,
  close, reopen, answers, to and root (send.go:379-386). Question and the other verbs were not read by
  me for the liaison branch (send.go:558 lists SenderLiaison with the non-agents; I did not read the
  context).
- N3. The liaison is at the human power level (50) in the questions room (rooms.go:216-230, via
  `powerLevels(sortedUnion(r.Humans, posters), humanMainLevel, ...)`). I did not check what else level 50
  allows in that room (mention, redaction, state) beyond "everything closed at 100" (rooms.go:67 comment).
  A liaison note and a human post differ only by sender and the `liaison` mark in a client that shows
  neither; the topic names the liaison (rooms.go:226). A human reading the room could take a liaison
  note for a human colleague's. Not unproven for the coordinator, which drops it; for a human it is a
  display matter.
- N4. `recv` is allowed to a liaison (guard.go:40). recv acks and writes receipt rows (engine.go:160). I did
  not check that a liaison's recv sends nothing; the plan says a liaison delivers nothing.

Role branches:

- N5. `project_role_branch` is registered (qa/rules/table.go:44), has a scope entry (scopes_test.go:106),
  and bad and good fixtures. It skips proto and internal/roles, test files, local constants and call
  arguments (its Doc says so). It does not cover role string literals (`roleliteral.go` is a separate
  rule I did not read). Inside proto, role branches that leave out the liaison remain:
  membership.go:214 and 239 (`roleLine`/`coordinatorLine` refuse a liaison with a SlotError, which
  is fail-fast, not a worker fall-through, but a liaison seat that is given a membership line now
  errors; I did not check whether the engine ever asks), envelope.go:122 (AgentAuthority gives a
  non-coordinator PEER, harmless), envelope.go:242 (entry roles are coordinator and worker only,
  fine, since a liaison sends no entry), roster.go:464 (`AddressableAgent` excludes the liaison, correct),
  member/cli/verbs.go:165 (`--role` for pick takes coordinator or worker, correct).
  I found no path that puts a liaison in a worker branch. The sweep inside proto is by hand, not by
  the analyzer.
- N6. Roster: one live liaison and `human_text` required are in `validMembers` (roster.go:537-541, 549).
  `declare/duties.go:54-60, 62-76` refuse a host liaison, a second one and one with no coordinator.
  `DeriveRoster` validates the roster (apply.go:451-457), so a liaison with `human_text` off is refused
  there, as a roster error. `refuseState` (apply/member.go:362) refuses `member set --human-text=false`
  for a coordinator only. For a liaison the set is accepted and the failure comes later at
  DeriveRoster. Check that nothing is committed to the roster file before that fails. I did not.
  apply_test.go tests the role written (524-540), not the human_text refusal at apply.
- N7. A liaison whose coordinator is removed later: `questionsSpec` adds posters only inside the
  coordinator branch (rooms.go:216), so the liaison drops to the closed topic. That matches D2.

Hand-off timing (proto/handoff.go):

- N8. `HandoffWait` takes the oldest question still open, whatever route it took (handoff.go:29-36). A
  question asked `--direct` while the liaison was parked, and still open once the liaison returns, has
  already outwaited the limit, so `--direct` is allowed at once for every later question. The timeout
  is bypassed by any stale open question, not tied to the question being handed over. Plan D3 reads
  "until a question has waited", which this satisfies literally; it is probably not what a reader of
  D3 expects. A test for this was not looked for.
- N9. No trap found for the coordinator: with no open question `DirectAllowed` returns the whole timeout
  and false (handoff.go:14-15), and `ask-human` itself hands over (questionsverbs.go:328-329), so
  the first question starts the clock. An answered question stops counting (state is not open,
  handoff.go:31). A parked liaison gives (0, true) (handoff.go:8-10). The one trap is by design: the
  coordinator waits the full limit (default 1800 s) for a liaison that is dead but not parked.
- N10. D10 says "non-parked and present, by the same presence reading the coordinator uses".
  `Roster.Liaison()` reads parked only (roster.go:484-491). No presence is read anywhere I looked, so a
  crashed liaison counts as active until the limit passes. Task 5.1 says only that "a parked liaison is
  inactive today"; D10 is not amended and the unused `liaison_offline_s` is the gap. Task 2.2's tick
  holds for the parked case only.
- N11. An unechoed question is not counted (handoff.go:24-25). If its echo never folds (questions-room
  sync broken) `--direct` stays refused with the whole timeout, and the hand-off sits unseen. Coordinator
  trapped for as long as that sync is down. The coordinator also cannot reach a human by
  `AskUserQuestion` (denied while a liaison is active, guard.go:81). Low likelihood; not tested by me.
- N12. Limits: bounds 60 to 86400 for the hand-off (limits.go:67-69). `DirectAllowed` reads
  `r.Limits.LiaisonHandoffS` with no zero guard; a Roster built without `DefaultLimits()` would
  allow `--direct` at once. `DeriveRoster` sets defaults (apply.go:433). I did not check the decode
  path's default for a roster that omits the key.

Plan honesty:

- N13. Open tasks 2.3, 2.4, 3.2, 4.4 and the unused limits are described as the code is: 2.3's authority half
  is met by the drop (N1), the stale flag has no carrier; no `thread --ask` was found by the plan's
  claim and I did not search the binary for it; `liaison_offline_s` and `liaison_relay_s` have no
  consumer (I grepped `LiaisonOfflineS`: defined in limits.go:38 and in tests only is what I saw
  in the grep of non-test files for the three names; I did not grep for them separately).
- N14. docs/liaison.md "What the liaison may do" says "It posts in the questions room; a human's answer is
  confirmed there" and "sends no agent verb". The code allows one quiet thread note (send.go:379).
  The last paragraph ("The relay ... is not in this page's contract yet") is stale: Phases 2 and 3
  are built. The page says nothing of the hand-off, `--direct` or the timeout.
- N15. Task 1.0 is ticked "met by the exact-text tests already in the tree, no second layer written".
  Success Criteria line 251 ("identical envelopes, wakes, ... frame text") rests on those tests and
  on none specific to a no-liaison roster in `proto`. I did not run them.
- N16. Task 5.3 is an engine test over an in-memory fake with a fake clock; the plan says so. The task
  text asked for the fake homeserver; the plan states the difference. Fine.

## (c) NOT CHECKED

- No test, vet or QA run. The tests named in the plan were not read or run (guard_test.go table seen
  by grep only).
- The launcher, host/lxc and internal/apply/files.go (the claim that nothing mounts a checkout).
- engine/hookview.go (LiaisonActive source), teamsync liaison runtime (Phase 6), the wake rule,
  `Judge.human` beyond its signature, `kit` skill placement and size cap, the shipped liaison skill text,
  hooktext frames, statusline, guest, loadgen, the fixture for old kits.
- Whether `thread.liaison` and `handoff` are rejected by old-kit decoders, and whether a `handoff`
  field is checked on receipt against the roster's liaison.
- Room power levels beyond `users` at 50, and the room-mention level.
