# testdata — fixture rules

Applies to everything under `testdata/`. The root AGENTS.md still applies.
The harness doc comments are the reference for directives:
`internal/driver/fixture_test.go` (run, fail, pkgs) and
`internal/translate/translate_test.go` (translate).

- `run/NAME.go` must compile, runs with the leak check, and its stdout must equal `run/NAME.out`. Regenerate goldens only with `go test ./internal/driver -run TestRunFixtures/NAME -update`, then read the diff: a golden is evidence, not output to accept blindly.
- `fail/NAME.go`: every rejected line carries `// ERROR category "message substring"`, and every diagnostic must be expected. Annotate the line the diagnostic points at; never loosen a substring to make a test pass.
- A program that Go also accepts starts with `// gocompat` and must print exactly what `go run` prints (`TestGoCompat`). Mark every new Go-compatible fixture.
- Each ownership feature gets a run fixture with destructor/allocation counters (normal return, early exit, panic) and a fail fixture for the unsafe variants. Soundness regressions go into `fail/adversarial.go`.
- Concurrent fixtures run on both goroutine runtimes; use `// sched: user` only when the program needs the user-space scheduler.
- `pkgs/run/NAME/` and `pkgs/fail/NAME/` are modules with their own `go.mod`.
- `translate/NAME.go` has a golden `NAME.gbc.golden`; rejected programs live in `translate/fail/` with `// CANNOT "message"` at Go positions.
- When fixture counts change, update [docs/testing.md](../docs/testing.md).
