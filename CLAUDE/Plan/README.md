# Plans Index

Structured plan-based development tracking. Each plan lives in a numbered
folder (e.g. `00001-feature-name/`) with a `PLAN.md` file.

## Plan Numbering

- Plans use 5-digit zero-padded sequential numbers: `00001-`, `00002-`, etc.
- Use kebab-case for folder names: `00001-add-authentication/`

## Active Plans

- [00045-Check-the-signer-of-a-release-tag](00045-Check-the-signer-of-a-release-tag/PLAN.md) — Not Started: a release is cut only from a tag signed by a listed key

- [00044-one-number-across-thread-kinds-and-plain-references-become-links](00044-one-number-across-thread-kinds-and-plain-references-become-links/PLAN.md) — In Progress: one number sequence across question and tracker threads, a scalable number form, and a plain reference to a thread is refused in a text a person reads

- [00040-move-a-seat-between-teams](00040-move-a-seat-between-teams/PLAN.md) — In Progress: one command to add or remove a seat, then one to move it between teams, with a dry run

- [00001-teamchat-extraction](00001-teamchat-extraction/PLAN.md) — In Progress: receive teamchat from fedora-desktop, gates, v0.1.0 release, consumers

- [00002-seat-levels-and-coordinator-failover](00002-seat-levels-and-coordinator-failover/PLAN.md) — In Progress: seat levels and coordinator failover (issue 18)

- [00003-team-roles-and-minimum-models](00003-team-roles-and-minimum-models/PLAN.md) — Not Started: roles with contracts and minimum models (issue 91)

- [00004-team-liaison-role](00004-team-liaison-role/PLAN.md) — In Progress: a liaison seat for the human interface (issue 92)

- [00006-bus-retention](00006-bus-retention/PLAN.md) — Not Started: bounded storage, a per-team retention (issue 94)

- [00007-runtime-ad-hoc-teams](00007-runtime-ad-hoc-teams/PLAN.md) — Not Started: runtime ad hoc teams on a bus guest (issue 95)

- [00008-turn-economy](00008-turn-economy/PLAN.md) — In Progress: typing-aware hold and windows as limits built; batch verb and measure to do (issues 42, 33, 15)

- [00009-coordinator-migration](00009-coordinator-migration/PLAN.md) — Not Started: planned handover of the coordinator role (issue 102)

- [00010-coordinator-assist-review](00010-coordinator-assist-review/PLAN.md) — Not Started: review and propose improvements that assist the coordinator (issue 103)

- [00011-lxc-seats-of-a-team-served-on-another-machine](00011-lxc-seats-of-a-team-served-on-another-machine/PLAN.md) — In Progress: restore LXC seats of a team served elsewhere after a boot (issue 70)

- [00013-coordinator-asks-for-a-stopped-seat-of-its-team-to-be-restarted](00013-coordinator-asks-for-a-stopped-seat-of-its-team-to-be-restarted/PLAN.md) — In Progress: a coordinator asks for a stopped seat of its team to be restarted (issue 113)

- [00014-skill-repository-with-signed-stable-tags](00014-skill-repository-with-signed-stable-tags/PLAN.md) — Not Started: the skills move to their own repository with signed stable tags that teamchat verifies, fetches and rolls out (issue 116)

- [00016-idle-seats-go-on-standby-and-wake-on-message](00016-idle-seats-go-on-standby-and-wake-on-message/PLAN.md) — Not Started: idle seats are compacted and exit, a message wakes them; design only (issue 119)

- [00017-per-seat-token-board](00017-per-seat-token-board/PLAN.md) — Not Started: a coordinator command gathers every seat's token name and usage windows, never a value (issue 120)

- [00019-host-side-notice-verb](00019-host-side-notice-verb/PLAN.md) — Not Started: design note for a host-only `teamchat notice` verb: a fact from a host process, never an instruction (issue 132)

- [00022-a-queued-post-is-not-a-settled-one](00022-a-queued-post-is-not-a-settled-one/PLAN.md) — In Progress: a retry of a close or reopen whose post is still queued answers queued, never settled (issue 98)

- [00024-teamchat-email-channel](00024-teamchat-email-channel/PLAN.md) — In Progress: design draft for a team address and shared inboxes, mail as data never instruction, with a sourced prompt-injection defence and the questions for the mail side

- [00025-second-claude-loud](00025-second-claude-loud/PLAN.md) — Not Started: a refused second Claude Code is recorded in the run, logged once, shown in status and the status line, and named in the delivery the first conversation receives (issue 183)

- [00026-liveness-alarm](00026-liveness-alarm/PLAN.md) — Not Started: a seat that is live with a delivery unacknowledged, or every hook refused, for 15 minutes is reported to its coordinator once per episode (issue 186)

- [00027-kit-pruning](00027-kit-pruning/PLAN.md) — In Progress: a verb lists the kits of a kit root with a verdict each and, only on an explicit apply, removes the unused ones that are not current; a kit a live seat runs from always survives (issue 192)

- [00028-breakout-rooms](00028-breakout-rooms/PLAN.md) — Not Started: a topic room for a human, the coordinator and chosen seats, opened, invited and closed by verb, permanent or temporary (issue 195)

- [00031-one-canonical-list-of-clearly-fake-placeholder-values](00031-one-canonical-list-of-clearly-fake-placeholder-values/PLAN.md) — Not Started: one list of clearly fake token, address and host shapes that the safety scans always allow and every fixture uses, with a QA check that holds fixtures to it (issue 199)

- [00032-the-full-QA-gate-gives-one-result-in-every-checkout](00032-the-full-QA-gate-gives-one-result-in-every-checkout/PLAN.md) — Not Started: the full gate gives the same result from a checkout and a worktree of the same commit, the cause found and named, with a detector that compares the file lists (issue 200)

- [00034-coverage-follow-ups](00034-coverage-follow-ups/PLAN.md) — In Progress: the test-only follow-ups to the coverage units, and the notes on checks kept as they are

- [00035-teamsync-clock-waits-by-event](00035-teamsync-clock-waits-by-event/PLAN.md) — Not Started: a member sync test that waits on a clock timer can miss it; find the cause and make the test wait on an event

- [00037-lock-held-across-a-wait-in-tests](00037-lock-held-across-a-wait-in-tests/PLAN.md) — In Progress: a test that holds a lock across a wait is a QA failure, with the rule, its two fixes and the one hang left open

## Completed Plans

- [00043-a-send-refused-as-a-secret-names-the-rule-and-line](Completed/00043-a-send-refused-as-a-secret-names-the-rule-and-line/PLAN.md) — Complete: a send refused as a secret says which rule and line, and a reference or placeholder is not refused (issue 66)

- [00021-landing-command](Completed/00021-landing-command/PLAN.md) — Complete: one Go command in the qa module that reads a landing's checks by the merge's own sha and refuses a reused branch name (issue 139)

- [00042-a-receipt-posted-before-its-send-is-recorded-is-read](Completed/00042-a-receipt-posted-before-its-send-is-recorded-is-read/PLAN.md) — Complete: a send's receipts are read from a margin before its record (issue 83)

- [00041-tell-a-recipient-of-a-message-it-was-not-given](Completed/00041-tell-a-recipient-of-a-message-it-was-not-given/PLAN.md) — Complete: a delivery names a message the session was not given (issue 41)

- [00005-subagents-cannot-speak-for-their-seat](Completed/00005-subagents-cannot-speak-for-their-seat/PLAN.md) — Complete: a sub-agent cannot speak for its parent's seat (issue 93)

- [00012-start-up-steps-are-retried-or-surfaced](Completed/00012-start-up-steps-are-retried-or-surfaced/PLAN.md) — Complete: a start-up step that fails is shown as a seat hold or ends the link, never only logged (issue 112)

- [00015-a-post-notifies-a-human-only-by-choice](Completed/00015-a-post-notifies-a-human-only-by-choice/PLAN.md) — Complete: whether a post notifies a human is chosen per message, `--quiet` (issue 117)

- [00023-seat-nicknames](Completed/00023-seat-nicknames/PLAN.md) — Complete: a team declares a short label for a seat, shown wherever a human sees it; the handle stays the identity (issue 160)

- [00030-a-list-in-one-line-is-banned-in-a-post-for-a-human](Completed/00030-a-list-in-one-line-is-banned-in-a-post-for-a-human/PLAN.md) — Complete: the coordinator skill bans a list of items run together in one line in a post for a human, and the check a question passes before it is sent refuses it (issue 198)

- [00033-a-test-waits-on-an-event-and-never-on-a-count-of-yields](Completed/00033-a-test-waits-on-an-event-and-never-on-a-count-of-yields/PLAN.md) — Complete: a test waits on an event or a real deadline and never on a count of scheduler yields, with a detector for the class and one counted-signal helper (issue 201)

- [00018-failed-delivery-record](Completed/00018-failed-delivery-record/PLAN.md) — Complete: one record per bounced or no-receipt delivery, read through a `teamchat failures` verb (issue 131)

- [00038-ctl-peer-check-without-the-host](Completed/00038-ctl-peer-check-without-the-host/PLAN.md) — Complete: the test of the default peer check runs on a table the test writes, not the host's, and the cap path has a test by name

## Cancelled Plans

- [00020-ad-hoc-rooms](Cancelled/00020-ad-hoc-rooms/PLAN.md) — Cancelled: superseded by Plan 00028 (issue 125)

## Statistics

- **Total**: 42
- **Active**: 29
- **Completed**: 12
- **Cancelled**: 1
