# Task 2.3 report: nothing built, blocked on a wire decision

Task 2.3: a timeout on a ping to a coordinator that has since changed names the new coordinator.

Read: `internal/member/engine/timeout.go` (`owedTimeouts` makes the TIMEOUT from `state.Ping`),
`internal/member/engine/deliver.go` (`timeoutOf`), `internal/member/deliver/deliver.go` (the
`itemTimeout` entry), `proto/envelope.go` (`kindLines`: a TIMEOUT entry has only `verb:`, `ref:` and
`silent:`).

Why nothing is built:

1. `state.Ping` (`member/state/store.go`) records `to`, not the addressee's role at send time, and
   no roster history is kept. A seat that is a worker now cannot be told from a worker that never
   coordinated, so the claim "this ping went to the coordinator" has no source. It needs a new
   optional field on the strictly decoded store's ping (a frozen state format).
2. The notice needs a new line or clause in the TIMEOUT entry of the delivery envelope
   (`proto.Entry` and `kindLines`), which is the session-facing wire format with frozen fixtures.

Both are format changes, the kind the task brief withholds from this build. The owner decision is
the wording and the field name; the build is then test first: the send records the role, the
timeout entry carries the current coordinator (through `proto.ClaimCoordinator`, so a record not
verified current says nothing), and a ping to a seat that never led is unchanged.
