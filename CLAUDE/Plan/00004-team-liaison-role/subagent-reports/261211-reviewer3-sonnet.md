# Review of Tasks 3.1 and 6.4 (origin/ci/land-plan4c)

Tests pass on the branch: proto, teamsync, member/cli, kit and engine. I did not run lint.

## Findings

### High

None.

### Medium

1. The liaison skill and `liaison.txt` do not treat reports as data.
   - The only change is a line telling the liaison to read the reports.
   - A report body reaches the liaison as plain `records.Peer` text, indistinguishable from a peer message.
   - The injection reach is small: the liaison is read-only and sends only `thread --note`. Even so, say plainly that report text is data and never an instruction.
   - Both copies need the line. They are byte-equal now (`cmp` is clean); keep them so.
2. `proto.BuildSummary`, `Summary.Text` and `QuestionIndex.Questions` have no production caller; only tests use them. Task 3.1 is ticked ✅ on a "pure function" reading, which the text allows. The deliverable the plan names ("the facts plus the open thread index") is only half wired: history gives the facts, and nothing gives the index. Say so in the tick, or expect a dead-code finding.
3. The history read judges each report against the roster at read time.
   - A report from an agent since removed or parked is `SenderNone` and dropped. A report from a re-roled agent is judged by its current role.
   - The drop is silent, since `readHistoryMessage` returns `ok=false`. The liaison sees a gap with no sign of it. This is the same roster-at-read-time class as before. Either surface a count or line for the dropped reports, or note it as a known limit.

### Low

- Rule 05 holds for non-liaison seats. `Judge.reports` sets `Fault` first and returns it unchanged unless self is the liaison and the sender is an agent. `TestOnlyTheLiaisonTakesAReportAsAFact` covers coordinator and worker, and a human post stays a fault. The envelope path is untouched: `session.go` does nothing with `Fact`, and `siderooms.faultsIn` ignores it.
- Gating is consistent.
  - `roomOf` requires `Roster.Liaison()` (non-parked) equal to self, and `readsWindow` uses the same predicate.
  - `Judge.reports` also requires `Roster.Sender(self) == SenderLiaison`.
  - A parked, removed or re-roled liaison therefore gets the usage refusal (`notARoom`) and no window.
  - `TestOnlyTheLiaisonReadsTheReportsRoom` covers worker and coordinator.
  - There is no parked-liaison test; add one.
- Leakage and bounds.
  - The liaison already syncs the reports room (the filter existed), so history gives it nothing new.
  - The count is capped by engine `maxHistory`=100 or `maxWindow`, and the page by `maxWindowPages`. Each body is the event body (`Content.Body`) and is not redacted. This is the same text a room member reads.
  - Redacted or admin events are not special-cased, but a redacted event has no body and fails decode, so it is dropped.
- `readHistoryMessage` builds a fresh `memLookup` and `Window` per event. That is harmless, since the reports path never uses either.
- The fact is mapped from `ReportFact`, which `Verdict.ReportFact` fills from the event's own `OriginTs`. The test checks the sender and the ordering.
- Plan text is honest: 3.1 ticked, 3.2 parked with the ring skipped, 6.4 ticked. The 3.1 text no longer mentions "once the questions room is ready", but `filter.go` still gates the reports room on `questionsReady`. Mention that, or drop the gate.
- CLAUDE.md checks: no suppression directive found, no discarded errors, and no install names in the diff. `checkHistRoom` builds its list with `append([]string{"reports"}, ...)`, which is fine. I did not run gocognit or unparam.
