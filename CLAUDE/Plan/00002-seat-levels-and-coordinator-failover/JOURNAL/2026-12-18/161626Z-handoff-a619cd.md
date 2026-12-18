## 16:16 · handoff · — — Wound down: 4.8 part and the issue 159 stack pushed, not landed

Wound down before landing. Committed, pushed to topic branches, not landed, gate not yet passed on any of them (the shared machine's load kept the member/state package past its 10 minute test timeout twice; no timeout was raised):

- ci/plan-2-4-10 (74a3da1): Task 4.8 first part, an unreadable homeserver start is a problem and decides nothing.
- ci/plan-q-threads (e3befb9): stacked on the hooks-daemon 3.80.4 upgrade (ci/daemon-3-80-4, f077636); issue 159 (top-level human post answered by question numbers only, link message written by teamchat, fold clears an unattached post a link answers, kit text) and a test pinning the production failover switch off.

Left to do: gate each at calm load from the gate worktree, land 4.8 first, then the stacked branch in one merge, push to main, tag a release only when the release conditions hold (reviewed, failover-off test, notes stating the failover ships switched off and unreviewed). Task 4.8's open item (RunReturning checks the primary is back) and the repeated Task 4.1 review remain.
