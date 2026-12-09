## 11:11 · decision · — — The gap class and its detector

What an LXC seat needs from its team, read across the paths:

- declare: read the team's local definition to place the member (the gap; fixed by a served-by team marking the member Remote).
- apply: needed the team's roster, approval, install stamp, bridge url and guest checks (a local team's facts). A remote seat is adopted from its own record instead.
- record, boot, reconcile: read only the seat's on-disk LXC record; no local team needed.
- unitfiles: place the unit from the record's handle and checkout.

The class: a host path that needs a locally run team where the seat's own record would do. A syntactic analyzer cannot tell which team reads are legitimate, so the detector is behavioural: the `farWorld` fixtures in `internal/host/lxc/remote_test.go` and `declare/servedmember_test.go` run decode, apply present, apply absent and the refusal with no local team at all, and fail when any path reaches for one. Any new host path over LXC members must add its case there. Said plainly: no analyzer can express this class; the fixture set is the detector, and it was red before the fix (readLXCMember refused the member).
