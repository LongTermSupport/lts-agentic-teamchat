## 01:07 · action · — — v0.1.0 released

v0.1.0 was cut and published from main 9ee0686 under the owner's Q67 ruling (this seat tags its
own release). The gates this plan set were met: CI passed on the tagged commit, and one
independent agent read the release path and found nothing blocking (three minor notes; the tag
parse in the keeper was tightened afterwards). The release run held the tests and the binaries
on amd64 and arm64 before signing; the downloaded assets pass sha256sum -c and the arm64 binary
printed the tag and the tree digest.

Two test flakes surfaced on the way and were logged, not re-run away: issue 83 (an end-to-end
delivery wait of 30 s) and issue 84 (a status read ahead of a hook's count). Task 4.1's signing
method is still an open question for the owner; the release used the key the environment holds.
