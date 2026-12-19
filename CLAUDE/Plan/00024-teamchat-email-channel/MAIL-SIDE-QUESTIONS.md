# Questions for the mail side

Part of [Plan 00024](PLAN.md). Placeholders only: the answers are recorded in the plan, not here.

## Addresses and mailboxes

1. Which domain carries team and shared addresses, and who may create a mailbox or alias there?
2. Can a mailbox or alias be created, listed and removed by an API (so the bus can allocate a
   shared inbox to a team and take it back), or only by hand?
3. Plus-addressing: which delimiter, and is `<team>+<tag>@<domain>` delivered to `<team>@<domain>`
   with the tag kept in the envelope recipient?
4. Is there a catch-all, and what happens to mail for an address that has no mailbox: reject at
   the server or deliver somewhere?

## Reading mail

5. Which protocol may the bridge use (IMAP with IDLE, JMAP with push, or a server-side hook), and
   what is its address and TLS requirement as seen from the bus host?
6. What credential kind does a read-only mailbox login take (per-mailbox app password, token), and
   can it be scoped to one mailbox, read-only, and revoked alone?

## Trust in the verdict

7. Does the server set a verdict header for SPF, DKIM and DMARC on inbound mail (which name and
   format), and does it remove any such header already present on mail from outside?
8. Is DMARC enforced as reject or quarantine for the domain's own outbound policy, and is mail
   that fails DMARC refused or delivered with a failing verdict?
9. Does the server expose a spam score or class in a header, and is it stable enough to read?

## Sending mail

10. Which submission service may the bridge use, with what credential scope, and can it be limited
    to named sender addresses?
11. Does the server DKIM-sign outbound mail for the domain and set SPF alignment? Is outside
    delivery live, and when?
12. What are the outbound rate limits, and how are bounces and complaints reported back?

## Limits and operations

13. Size limits per message, mailbox quota, and retention: can mail be removed after the bridge
    has taken it?
14. Which events or logs does the mail side keep that the bus side may need for an incident
    (rejects, auth failures, abuse reports)?
15. What outage behaviour is promised, and how does the bridge learn that the server is down as
    opposed to quiet?
