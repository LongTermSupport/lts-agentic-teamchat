## 15:48 · action · — — Task 4.3: the receipt_sender writer

Task 4.3, the `receipt_sender` writer, built test first.

- The declaration key is `receipt_senders` on the team (handle to the localpart of an account of the team's server), read strictly in `declare`, carried in `team.json` and written only when declared, so a team that names none keeps its bytes.
- `apply.DeriveRoster` writes the member's `receipt_sender` as `@<localpart>:<server>`; the roster's own check refuses a sender that is a member or a human of the team. A sender for an absent seat writes nothing.
- No frozen fixture changed. Tests: `declare/receiptsenders_test.go`, `internal/apply/receiptsender_roster_test.go`; the three touched packages pass.
