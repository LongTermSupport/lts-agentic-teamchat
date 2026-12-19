# Mail-side answers

Part of [Plan 00024](PLAN.md). The answers to [MAIL-SIDE-QUESTIONS.md](MAIL-SIDE-QUESTIONS.md),
relayed by the coordinator from the mail side's operator. Each fact keeps the mark they gave it:
**live** (seen on the running system), **config** (from the declared configuration, not seen
running), **unchecked**, or **no answer**. Read anything not marked live as design, not fact.

Overall: the mail server runs and holds its mailboxes, but part of its declared configuration is
not applied yet, and no inbound mail has come through the upstream route yet.

| #   | Answer                                                                                                                                                                                                                                                                                                                                     | Mark                              |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------- |
| 1   | Team addresses sit on the operator's own domain, no subdomain. A hosted provider stays MX and a routing rule passes only declared addresses to the agent mail server. A mailbox is added by a reviewed infrastructure change plus two owner steps. No aliases: one address is one mailbox.                                                 | config; the mailboxes exist: live |
| 2   | No runtime API to create, list or remove mailboxes. Removing an address withdraws its credential, and its mail is kept until an explicit delete. Their suggestion: plus tags on one shared address, not a mailbox per team. A bus that allocates mailboxes would need a new design and an owner decision.                                  | config                            |
| 3   | The plus delimiter is `+`, but it is not live end to end: the upstream pattern is not updated, the server change is pending and its records disagree. Whether IMAP shows the tag (for example in a delivery header) is not known.                                                                                                          | config; unchecked                 |
| 4   | No catch-all. An unknown address is refused at RCPT with 550 5.1.1. What the upstream provider does with one is not known.                                                                                                                                                                                                                 | live; unchecked                   |
| 5   | IMAP only, over implicit TLS; no JMAP, push or server hook. The certificate is publicly trusted, so verify the host name. IMAP and submission are internal-only, reachable only by declared credential-holder hosts. The bus host is not a declared holder and has no network path: making it one is an owner decision. IDLE is not known. | config; unchecked                 |
| 6   | One password per mailbox, scoped to that mailbox, not read-only: the same credential can also send as that address. Revocable by design, not proven live. Whether the bus needs a read-only credential is an owner decision.                                                                                                               | config                            |
| 7   | No verdict header the bridge can trust. Treat every authentication or verdict header as untrusted until the mail side names one it guarantees.                                                                                                                                                                                             | no answer                         |
| 8   | DMARC is published with reporting, but enforcement is not guaranteed: never assume a delivered message passed DMARC.                                                                                                                                                                                                                       | live                              |
| 9   | A spam filter runs; its header name and format are not known.                                                                                                                                                                                                                                                                              | config; unchecked                 |
| 10  | Authenticated submission over implicit TLS; a credential sends only as its own address.                                                                                                                                                                                                                                                    | live; config                      |
| 11  | Outbound is DKIM-signed. One test path passed SPF, DKIM and DMARC aligned; through this server itself it is not known. When outside delivery goes live: no answer yet (a held deploy).                                                                                                                                                     | live; unchecked; no answer        |
| 12  | Rate limits and bounce shape are not known; there is no complaint feed to the bus.                                                                                                                                                                                                                                                         | unchecked                         |
| 13  | 100 MiB submission size limit; the inbound limit is not known. No quota or expiry. Whether the bridge can delete mail is untested. Deleted mail survives in backups for months.                                                                                                                                                            | live; unchecked                   |
| 14  | Logs and health checks go to the infrastructure owner only; nothing feeds the bus.                                                                                                                                                                                                                                                         | config                            |
| 15  | A single instance, backed up nightly, with no availability promise. Down is told from quiet only through the bridge's own IMAP session.                                                                                                                                                                                                    | config                            |

## What this changes in the design

- **No trusted verdict.** The plan assumed the operator's server sets a verdict the bridge can
  read. It does not, and DMARC is not enforced. Every mail is therefore "sender unverified" in
  the envelope; a verdict header is shown only as the sender's claim; DKIM verified by the
  parser on the raw message is an advisory mark, never a gate and never authority.
- **Read-and-send credential.** One mailbox password reads and sends. The plan's send-only
  parser and separate sender cannot both be honoured with one credential: either the mail side
  splits it, or the owner accepts one credential held by a single bridge process (owner decision).
- **Bus host reachability.** The bus host has no network path to the mail server; making it a
  credential holder is an owner decision.
- **No aliases, no runtime allocation.** The team file can only map a mailbox that already
  exists to a team; a new address is an infrastructure change, not an apply.
- **Plus-tag threading is not live.** Phase 1 does not rely on it; it stays display only.
- **Mail size and retention.** Inbound size limit unknown, so the parser enforces its own bound;
  deleting mail from the bridge is untested.
