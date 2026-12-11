## 17:56 · finding · — — Task 1.1 facts pinned, partly

Task 1.1 facts pinned from the tree (checked at origin/main 946f7cc):

- A verb is a row of `proto.Verbs` (`proto/verbs.go`, VerbRule with `SentBy` at line 55), a ping (`KeyPing`, `proto/content.go`); the typed keys are the list `typedKeys` (`proto/content.go:24`) and the strict-decode table at `proto/content.go:317`. `KeyReport` decodes to nothing (`content.go:320`). D1 holds: a new typed key is needed for a typed answer.
- A seat's site is `Handle.Site` (`proto/ids.go:116`); `RosterMember` (`proto/roster.go:67`) has `Parked` and no machine or running state. D5 and D7 hold as worded.
- `proto.SecretShape(text, token)` (`proto/secret.go`) covers twelve shapes: private key, provider keys (an `sk-` prefixed key, which a Claude OAuth token has), bearer header, JWT, URL credentials, credential assignment. It does not cover a bare opaque value or a credential file's path: Task 1.2 reuses it and adds those two.
- No package of this repository reads a credential for the token board; the existing readers of credential-like text (forge token, TLS unit, matrix client) are outside `internal/tokenboard`, so the detector of Task 1.3 is scoped to that tree and finds no instance to fix.

Not yet pinned, left for the phase that needs it: how a coordinator collects answers across teams (Task 3.1), which of `report.json` or `teamchat status` shows another seat's running state (D5), that a site names a machine (D7), and the log sites a new verb touches (Task 3.4). Task 1.1 is therefore not ticked.

Finding on main, not from this work: `TestEveryFileOfTheStartPathPackagesIsInOrOutOfScope` in `qa/rules` fails at origin/main because `internal/member/link/keptholds.go` is in neither start-path table.
