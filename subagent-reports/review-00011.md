# Review of Plan 00011 (issue 70), both halves

Scope read: commits a5d3068, 7f63d84, cc5d6b0, 74c44c2 (non-test diffs in full; tests by name only), the play at
fedora-desktop 758295daa (full file plus the jinja test diff). Nothing was run: no go test, no ansible, no systemd.

## BLOCKING

None found.

## NOTE

N1. D3 holds by construction, but only the imports prove it. internal/host/lxc/boot.go and reconcile.go do not import
`declare` (only absent.go, apply.go, lxc.go do). TestBootRestoresAnAdoptedSeatWithNoLocalTeam (remote_test.go:188)
goes through RecordStarted and Reconcile. Not verified: a real boot, the seat's session unit text for a remote seat,
that the unit/record carry the homeserver address from the seat's own record (the Plan's Risks item).

N2. Keys agree. The play sends `tc_declared_teams` whole (play-teamchat.yml:174, `tc_lxc_declaration`), so a served
entry's `team`, `state`, `served_by`, `coordinator`, `duties` all reach `declare.readServed` (servedKeys, cc5d6b0).
The play does not restrict served-entry keys, so nothing is written that the Go side ignores. Units: the play enables
`teamchat-lxc-record.service` and `teamchat-lxc-boot.service` on `tc_lxc_present_members | length > 0` (lines 907-918),
independent of any local team; matches D3. The template-unit stat (659, 671) uses the same condition.

N3. Stale comment in the play, header line 55: "An entry with served_by (team, state and the ssh host alias only...)".
Go now also accepts `coordinator` and `duties` on it (Task 5.2). The play's own inputs doc does not mention them.

N4. Silent non-action, a Fail Fast gap in the play. A remote member declared `state: absent` is excluded from
`tc_lxc_present_members`, and its team is not in `tc_lxc_absent_teams` (local teams only) nor `tc_lxc_remote_teams`
(needs a present member). `lxc apply` is then never called for it and `refuseRemoteAbsent` (apply.go, 74c44c2)
never sees it, so the declaration is neither refused nor honoured when it is the team's only member. The Go refusal
applies only when another present member of the team makes the run reach it. The plan's stated LIMIT says every run
that reaches it refuses; the play makes a run not reach it. Suggest a play assertion refusing an absent member of a
served team (the jinja test `remote-absent-team` covers only an absent team, not an absent member).

N5. `r.check` returns early for a remote seat (apply.go:1101, "its reach is the remote team's"). The play's
`failed_when` on `offline: guest check reach` therefore can never fire for a remote seat: a guest that cannot reach
its remote homeserver is not detected at apply. This is a stated decision (no certificate held), not a swallowed
error, but the reach check is the only fault detector for that path. The Plan's goal text does not list it as a
limit; it should.

N6. Source check for a remote seat runs only `guestfacts.Bridged` (link is the bridge, has an address); the
address-in-the-team's-networks half is skipped (Task 5.6, stated in a comment and the plan). Accepted, recorded.

N7. A scoped play run (`teamchat_only_teams` set) leaves served teams out (`tc_lxc_remote_teams` is `[]`), tested as
`good-remote-scoped`. Consistent with `--only-teams` semantics in Go; but a scoped run never places a remote seat.

N8. Secrets: no credential on a command line or log found. The bundle is read from the guest with `ReadFile` and
never printed; the error text names the path only (apply.go `bundlePlaced`). `lxc apply` receives the declaration on
stdin (`stdin: tc_lxc_declaration`); it carries `served_by` aliases, not credentials. No file mode changed in these
commits. Not verified: modes of files the unchanged downstream steps write.

N9. Plan bookkeeping: Tasks 3.1, 3.2, 4.1 and the Success Criteria boxes are unticked, which is correct until the
play is landed and a host run is made. The `Input.Encode`/`DecodeInput` path (input.go) decodes with no served set, so
a Remote member would fail a decode through that route; RemoteInputs is only used in-process in apply (members get
`remote` from the team path, not `m.Remote`), so it is not reachable today. Flag if a future caller encodes
RemoteInputs.

## Answers

(1) Goals met in code: declare accepts (a5d3068; servedmember_test), apply adopts from the seat's record
(`adopt`, needsReissue check, `bundlePlaced`, held back by name via `r.refuse(m, "bundle", ...)`), duties from the
served entry, absent refused, boot path independent of the declaration. D1 no new key: yes. D2: yes. D3: yes.
The detector goal is the fixture set, stated in the plan as the class statement. Phase 3 is met in the play diff.
(2) Agree, see N2, N3.
(3) Fail Fast: no swallowed error and no half-made start found in `adopt`/`bundlePlaced` (a read error returns, a
missing bundle refuses by name). Gaps are N4 and N5.
(4) See N8.
(5) No defect found that stops a reboot restoring the seat; depends on the unverified items in N1.
(6) Phase 5 tasks 5.1 to 5.6 are each reflected in the code read; their one stated limit (a remote seat cannot be
removed on purpose) stands and is made worse by N4.
