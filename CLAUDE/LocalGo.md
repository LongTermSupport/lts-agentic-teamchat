# A local Go toolchain

A container with no `go` on its PATH can still run this repository's tests and `gofmt` before a
push, instead of using CI as the compiler. The Go gate in [CLAUDE.md](../CLAUDE.md) stays the
authority; this is how to run it, or a part of it, when no toolchain is installed.

Run the gate on the Go that `go.mod`'s `toolchain` line pins, whatever Go is on the PATH:
`GOTOOLCHAIN=<that release> go -C qa tool go-qa --root .. run`. A newer Go runs the module
unchanged and is red on tests that are green in CI (Unicode tables, for one); the project rule
`TestTheGateRunsOnTheToolchainGoModPins` fails with that command when the Go running is another.

1. Pick the release: the `toolchain` line of `go.mod` names it (its `go` line is only the minimum). `https://go.dev/dl/?mode=json`
   lists the releases with their sha256; take the `linux-arm64` or `linux-amd64` archive for the
   machine (`uname -m`).
2. Download it with `curl -sS -L` into its own empty directory under the session's scratch
   directory. go.dev answers with a short redirect to the real archive, so without `-L` the
   checksum fails on a file of a few dozen bytes. Check `sha256sum -c` against the published value
   before extracting.
3. Extract with `tar -xzf` into a sub-directory (it takes a couple of minutes).
4. Run with `GOPATH` and `GOCACHE` under the scratch directory, `GOFLAGS=-buildvcs=false` and the
   extracted `go/bin` on `PATH`. Name the packages (`./proto ./internal/...`), not `./...`: the
   scratch directory is inside the module, and `./...` walks into it.

The race detector needs `gcc`; without it `go test -race` stops with "requires cgo". A test that
depends on timing may pass here and still fail under CI's load, so run it many times and at several
`-cpu` counts before calling a failure fixed.
