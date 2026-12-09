## 18:03 · action · — — Task 2.3: the restart receipt in status and the delivery

Task 2.3, the receipt in the coordinator's view, built on branch ci/plan-13-receipt.

- The restart request is tracked in the sent list as a row for the seat it names (`state.Sent.Restart`), added when the request is posted to the meta room. `teamchat status '<id>'`, the STATUS section of a delivery and the receipt warning all read the sent list, so a restart's receipt reaches the coordinator through the same three paths as a send's.
- The host's receipt is read from the meta room by `restartHeardOf` (teamsync). The meta judge drops it (the host is no roster member), so it is read from the raw event, and only from a sender some member's roster entry names.
- D5: `RosterMember.ReceiptSender` (wire key `receipt_sender`, optional, written only when set, never a team member or a human) is the one field added to the team record; `Roster.RestartReceiptFrom(target, sender)` is the rule. The engine applies it per request, against the seat the row names, with the cached roster; with none cached no restart receipt counts and it is read again. A frozen fixture is `proto/testdata/roster-receipt-sender.json`.
- The bound is the roster limit `restart_receipt_s` (default 300, 60 to 3600). A restart with no receipt that long is a `no receipt: your restart request ...` fact in the next delivery, once.
- Outcomes show as `done`, `refused (<reason>)`, `already-running`, in the status record's state and in the delivery line `receipt: '<id>' to <seat>: restart done`.

Not done: nothing writes `receipt_sender` into a team record yet (admin and declaration side), and no host unit posts a receipt yet (D5 says none talks to the bus). The skill text is unchanged.
