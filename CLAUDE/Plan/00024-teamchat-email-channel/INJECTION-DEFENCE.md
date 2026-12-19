# Prompt-injection defence for team and shared inboxes

Part of [Plan 00024](PLAN.md). Mail from outside is attacker-controlled text that an agent might
read as instructions. A shared inbox of the `hello@` kind takes mail from anyone, so it gets the
strictest treatment. This page says what the research supports, what it does not, and which
measures Phase 1 needs.

## The threat in one line

An agent that reads untrusted text, holds private data or tools, and can act outwards can be made
to leak or act by text it reads. Simon Willison names the combination the "lethal trifecta":
access to private data, exposure to untrusted content, and a way to communicate externally.
Remove one leg and the exfiltration path closes.
([The lethal trifecta](https://simonwillison.net/2025/jun/16/the-lethal-trifecta/))

## Patterns, with sources

- **Dual LLM / quarantined reader.** A privileged model that has tools never sees untrusted text;
  a quarantined model reads it, has no tools, and passes only constrained output through a
  non-model controller. Its output must not be fed back unfiltered into the privileged model, or
  the quarantine is void. ([Willison, 2023](https://simonwillison.net/2023/Apr/25/dual-llm-pattern/))
  Commentary notes that a "summary pasted back into the main context" does not meet the pattern;
  the output has to be a structured, bounded value.
- **Design patterns for agents.** Beurer-Kellner, Tramèr and others catalogue six patterns
  (action-selector, plan-then-execute, LLM map-reduce, dual LLM, code-then-execute, context
  minimisation) with one shared rule: once an agent has ingested untrusted input, it must be
  constrained so that input cannot trigger consequential side effects.
  ([arXiv 2506.08837](https://arxiv.org/abs/2506.08837))
- **Capability and data-flow control (CaMeL).** A privileged model writes the plan as code from the
  trusted request alone; a quarantined model parses untrusted data; an interpreter tracks the
  provenance of every value and enforces a policy before each tool call. The authors report
  provable security on 67 percent of AgentDojo tasks, and name the reliance on user-written
  policies as its main limit. ([arXiv 2503.18813](https://arxiv.org/abs/2503.18813),
  [Willison's summary](https://simonwillison.net/2025/apr/11/camel/))
- **Sender authentication.** For any channel whose content could be read as instructions, who sent
  it must be established by something the attacker cannot forge. For mail that is SPF (RFC 7208),
  DKIM (RFC 6376) and DMARC alignment (RFC 7489) checked by the operator's own server, and
  recorded in a verdict header the server sets and strips from outside mail. Even a passing
  verdict proves a domain, not a person's intent: a compromised or look-alike account passes.
- **Sanitising has limits.** Stripping HTML, markup, links and long text removes cheap vectors
  and hiding places; it cannot remove plain-sentence instructions, which are the attack. It is
  hygiene, never the defence.
- **Human approval for consequential actions.** The only control that does not depend on a model
  or a parser is a human's explicit approval of the action, on a channel the attacker cannot
  write to. Here that is a verified human word on the bus.

## What each measure means for teamchat

| Measure                                                                                                                      | Phase 1                   | Why                                                                                           |
| ---------------------------------------------------------------------------------------------------------------------------- | ------------------------- | --------------------------------------------------------------------------------------------- |
| Mail is data: the adapter's post is an ordinary worker message, authority "none"                                             | needed                    | the structural rule everything else rests on                                                  |
| Mail is never a human's verified word, even from a declared human's address                                                  | needed                    | no strong sender authentication exists for mail alone                                         |
| Every sender marked unverified (no trusted verdict header, DMARC not enforced); DKIM checked by the adapter is advisory only | needed                    | cheap, removes spoofing                                                                       |
| `text/plain` only, bounded size, links defanged, no attachments                                                              | needed                    | hygiene; reduces hiding places                                                                |
| Quarantined reader producing a bounded structured summary; raw text only to a human or a toolless reader                     | needed for shared inboxes | the coordinator is a tool-holding agent: it must not read raw public mail                     |
| Outbound only to a reply or an allow-list, human approval for a new recipient, secret scrub                                  | needed                    | removes the external-communication leg of the trifecta only while the pattern list is empty   |
| Per-sender and per-inbox rate limits, loop and auto-reply guards                                                             | needed                    | mail bombs and mail loops are a certain abuse                                                 |
| Human approval for any action a mail suggests                                                                                | needed                    | already the bus rule; stated, not new code                                                    |
| Provenance labels carried through the verbs (CaMeL-style)                                                                    | can wait                  | large change; Phase 1 never lets mail-derived text reach a consequential verb without a human |
| Attachment scanning, HTML rendering, search                                                                                  | can wait                  | Phase 1 refuses them                                                                          |
| Strong sender authentication of a human (signed mail)                                                                        | can wait                  | would at most raise a mail to "likely from person X", never to authority                      |

## Residual after review

- The untrusted-data proxy is a model: its output can be steered, so the summary is a closed
  schema, every field is marked as from outside, and no field is an approval.
- The coordinator holds shell, git and `say`, which teamchat cannot gate. Routing shared-inbox
  mail to a mail room or a seat without consequential tools is the stronger design.
- Replies are the attacker's address: a reply goes to the verified envelope sender only, and on a
  shared inbox is a human-approved draft or a fixed template. Pattern scrubbing is a backstop.
- Invisible text (Unicode tag characters, zero-width and bidi controls) is stripped from body and
  headers before any model sees it.

## Shared inboxes

Public mail is the worst case: any sender, any text, aimed at the coordinator. The rules are the
table above applied without exception. In addition: the coordinator sees the structured summary
and a "from outside, unverified" mark; a request in it is a question to put to the human, not a
job to run; a reply to the sender is a draft the coordinator may send only inside the outbound
rules.

## The reader is an untrusted-data proxy

The reader is the second of two tiers: the first is a separate adapter (no model, not on the bus
host, holding the credentials), which hands raw mail only to the proxy and posts the checked
summary to the bus as an ordinary message. The chat server holds no mail code (Q165).

The owner ruled (Q163) that the quarantined reader is no separate model or provider account: it
is a general untrusted-data proxy, a Claude Code session with no tools and its own
hooks-daemon configuration, an input firewall of which email is the first use and which each seat
may have, instructed by the coordinator. It runs as a fresh-context job, one per item, so no
injected text survives into the next job (with auto-memory, any Write tool and the persisted
transcript off); the job runner is the ccy repository's design. This
fits the patterns above: the proxy is the quarantined model of the dual-LLM pattern, kept away
from every consequential tool by having none, and its output is a closed-schema value
checked by the adapter's deterministic controller with a strict parser. The residual is unchanged: it is a model, so its output can be steered, and
its summary is never authority.

## Open points

- The host the adapter runs on and who owns its repository are provisional answers from the
  infrastructure side (Plan 00024); the credential split (Q164), the chat server holding no mail
  code or credential (Q165) and the outbound pattern list (Q162) are decided.
