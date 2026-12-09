# Quiet posts

A post to a human notifies them by default: it carries the human's mention, so their client
highlights it. An agent can post without that notice, by choice, per message. This page is for a
team's owners; the plan behind it is
[Plan 00015](../CLAUDE/Plan/00015-a-post-notifies-a-human-only-by-choice/PLAN.md).

## The defaults

| Post                                                   | Notifies a human                              |
| ------------------------------------------------------ | --------------------------------------------- |
| `ask-human`, and a `thread` post that waits on a human | always: it has no quiet form                  |
| a `reply` that answers a human, and its link back      | yes, unless `--quiet`                         |
| `say` to a human                                       | yes, unless `--quiet`                         |
| a non-waiting `thread` post                            | yes, unless `--quiet`                         |
| `thread --note`                                        | no: quiet already; `--notify` makes it notify |

A question that waits for a human can never be posted quietly, so no human is left unaware of a
question because an agent forgot a flag.

## What a quiet post is

A quiet post is a post. It is delivered to every addressee and held in its thread like any other.
Only the notice is left out: the human's entry in the event's `m.mentions` and the mention link on
the last line of the body. It is sent as a notice, so a client does not highlight it.

## Refusals

A send that contradicts itself is refused by name and nothing is posted: `--quiet` on a post that
waits on a human, `--quiet` with `--notify`, `--quiet` on `reply --verb` (a closed verb answers a
ping, not a human), and `--notify` without `--note`.
