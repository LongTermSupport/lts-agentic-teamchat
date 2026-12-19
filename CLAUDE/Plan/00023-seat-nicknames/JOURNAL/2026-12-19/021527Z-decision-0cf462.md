## 02:15 · decision · — — Independent review of the whole diff: findings and what was done

The independent review of the whole diff found no blocking defect and seven minor points; the report is in this plan's subagent-reports folder. Disposition:

- Fixed: one bad label failed the whole roster, which made a nickname a reason to refuse. A reader now drops a label that breaks the limits or repeats an earlier seat's (by user id) and keeps the roster; a writer still refuses before writing. Tests first, seen red.
- Fixed: case folding was a lowercase in two copies. One function, proto.NicknameKey, now uses the full Unicode case fold from x/text (already a dependency), so "Straße" and "STRASSE" are one label. My first attempt, upper then lower case, was wrong (Go does not fold the sharp s) and a test caught it.
- Not changed, with reason: look-alike letters from other scripts, right-to-left letters, non-ASCII digits and a label equal to a role word or a human's name. A label is written only by whoever writes the team's declaration, who already decides the team; an agent cannot choose its own. The limits already refuse format, combining and bidi-override characters. The plan keeps this as a recorded limit.
- Left, minor: a removed label stays on the account (documented on the owners' page); an adopted account gets its label at the next team apply, not at adoption.
