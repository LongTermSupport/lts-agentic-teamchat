# Plan 00023 Task 3.2: independent review (a178a33..b453210), read only

## Blocking
None found. No nickname reaches routing, addressing, roles or a refusal: `Nickname` is read only in
internal/member/engine/status.go:549 (a status field), internal/apply/apply.go:538 (roster copy),
apply.go:295-311 and member.go:603 (account display name).

## Minor (ranked)
1. Impersonation by label, proto/nickname.go:19-31 and declare/nicknames.go:49. The checks admit
   (a) look-alike letters from other scripts (Cyrillic "с" for Latin "c"), so two seats can wear labels
   that read the same and pass uniqueness; (b) a label equal to a human's display name or to a role
   word ("coordinator", "admin"): nothing compares a nickname to the team's humans or role names;
   (c) right-to-left letters (Hebrew, Arabic are unicode.IsLetter) which reorder in a bidi display;
   (d) any Nd digit, not only ASCII. Format (Cf) characters and combining marks (Mn, Mc) are NOT
   admitted, so bidi overrides, zero-width joiners and combining stacks are refused: that held.
   The owners declare the labels, so this is a trust-in-owners question; the page should say so, or
   the rule should be ASCII/one-script plus a reserved-word and human-name check.
2. Uniqueness test, declare/nicknames.go:48 and proto/nickname.go:43. strings.ToLower is not full
   case folding: "Strasse" vs "Straße" and final sigma pairs compare unequal. Use a simple-fold
   canonical form (e.g. unicode.SimpleFold loop or cases.Fold) in one shared function; the two copies
   of the fold (declare and proto.validNicknames) can also drift, export one helper from proto.
3. Roster refusal on a bad nickname, proto/roster.go:333. Validate now fails the WHOLE roster
   (rule "nickname") if any member label breaks the limits or collides. A reader on this version
   refusing a roster written by a future relaxed rule is a roster-wide outage for a cosmetic field;
   the plan says a nickname decides no refusal, yet this makes one. Prefer dropping the bad label.
4. Removal not undone, apply.go:302-309 (documented in docs/seat-nicknames.md Limits). A removed
   declaration leaves the old label on the account while the roster and status stop showing it, so
   chat and status disagree. Honest in the docs, but it is a divergence the apply could close.
5. A claimed/adopted account (member.go:599-601) is not given its nickname at adoption; the nicknames
   step skips members not Enrolled or Parked, so it waits for a later apply. Check this is the
   intended order against the member lifecycle (run order: humans, nicknames, rooms ... , member add
   happens in a separate op).
6. Tests: status_nickname_test.go picks `named` as "any record with a nickname", so a swapped
   assignment would still pass only if both fields mismatch; it does assert Role, so it holds.
   The "no key" assertions (proto test, status test) are real. No test covers a bidi, look-alike or
   Unicode-folding case, and no test decodes a roster member with a non-string `nickname` (decode
   fails the roster with rule "shape": acceptable, untested). declare/nicknames_test.go not read in
   depth.
7. docs/seat-nicknames.md says "no space ... doubled" and "never has a handle's shape (a dot and a
   plus)": true only because '.' and '+' are not in the allowed set; fine. It claims `team apply`
   sets it "and again when the label changes": held (apply.go:304 compares DisplayName). The doc
   says a label for a seat "whose account is gone" waits: true for found=false or Deactivated.
   docs/quiet-posts.md edit is a link fix only.

## Checked and held
- No-nickname team: roster Encode writes the key only if non-empty (roster.go:431); records.Member
  uses omitempty; declare/input.go:150 writes `nicknames` only if non-empty; DeriveRoster gives ""
  from a nil map; CreateAccount gets "" as before (admin.go:88 omits displayname when empty). No
  new write for that case; nicknames step loops zero times.
- Idempotence: apply.go:304 skips equal names; SetDisplayName only on drift; deactivated and
  absent accounts skipped; errors returned by name (failed(StepNames, err)), no swallow.
- Account targeting: id from the handle and r.team.ServerName, so the label cannot land on another
  seat; map keys are validHandle-checked.
- Mixed versions: older decoders ignore unknown member keys (documented at DecodeRoster); the only
  strict JSON decode of records is in a test (records_test.go:131), so an older status client
  tolerates the new field unless it is a strict third party. A new reader of an old roster sees
  "" and behaves as before.
- Unique check is case-insensitive at both declaration and roster; declare caps entries at 256.
