## 01:39 · decision · — — The umask test class has no detector yet

Class: a test whose result depends on the ambient umask. The first import run failed about 400
assertions because lock directories made under t.TempDir() took the runner's umask mode where the
code under test requires 0700; the fixtures were fixed (three test files), not the code.

Detector, not yet written. Two routes, both needing the Go toolchain this image lacks (ccy issue
121), so neither can be proven red here:

1. A go/analysis analyzer in qa/rules: a test that passes a path under t.TempDir() to a function
   whose contract is a mode (a lock or state directory) without an explicit os.Chmod or a mode
   argument. This is a heuristic: it names the call sites by a list, so it catches the known
   family, not every case.
2. A run of the whole suite under a second umask (0077 and 0000) in CI, so any assertion that
   reads a mode fails whichever umask it was written under. This expresses the class completely,
   but it is a workflow change in go-qa-ci, upstream.

Until one exists the class is held by the fixtures' explicit 0700 and by review. Route 2 is the
one to ask for upstream once Go is available to prove it.
