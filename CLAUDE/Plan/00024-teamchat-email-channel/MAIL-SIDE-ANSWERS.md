# Mail-side answers

Part of [Plan 00024](PLAN.md); the questions are in [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md).
The mail side answered the questions; what follows is what the answers ask of the design.

## What this changes in the design

- **No trusted verdict.** Every mail is "sender unverified" in the envelope. A verdict header is
  shown only as the sender's claim. DKIM checked by the parser on the raw message is an advisory
  mark, never a gate and never authority.
- **One credential.** The design does not count on a separate read-only credential. Whether one
  bridge process holds a credential that also sends is an owner decision.
- **Bus host reachability.** Giving the bus host a way to the mail server is an owner decision.
- **No aliases, no runtime allocation.** The team file only maps a mailbox that already exists to
  a team; a new address is an infrastructure change, not an apply.
- **Plus-tag threading.** Phase 1 does not rely on it; it stays display only.
- **Mail size and retention.** The parser enforces its own size bound; the design does not rely
  on deleting mail from the bridge.
