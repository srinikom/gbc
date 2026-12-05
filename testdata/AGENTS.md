# testdata — fixture rules

Applies to everything under `testdata/`. The root AGENTS.md still applies.
The harness doc comments are the reference for directives:
`internal/driver/fixture_test.go` (run, fail, pkgs, gbcsyntax; package
`driver_test`) and
`internal/translate/translate_test.go` (translate).

- `run/NAME.go` must compile, runs with the leak check, and its stdout must equal `run/NAME.out`. Regenerate goldens only with `go test ./internal/driver -run TestRunFixtures/NAME -update`, then read the diff: a golden is evidence, not output to accept blindly.
- `fail/NAME.go`: every rejected line carries `// ERROR category "message substring"`, and every diagnostic must be expected. Annotate the line the diagnostic points at; never loosen a substring to make a test pass.
- Fixtures compile as `gbc run`/`gbc check` compile them: a fixture in Go syntax is lowered and its `// ERROR` lines are at Go lines; an annotation names the checker's category (`move`, `borrow`, ...) even though Go input shows `error[translate]`; translator-only errors are `translate`, go/types' errors `type` in go/types' words. Mark a move Go would copy with `//gbc:move` rather than dropping the expectation. A Go-syntax fixture that fails Go's type check is not compiled as GBC.
- `gbcsyntax/{run,fail,pkgs/fail}` holds the checker's tests of GBC syntax (M53 P7): rules only GBC syntax or GBC library signatures have, type rules Go enforces itself, the GBC loader. Every file starts with `//go:build gbc`; no user-style programs there.
- A program that Go also accepts starts with `// gocompat` and must print exactly what `go run` prints (`TestGoCompat`). Mark every new Go-compatible fixture.
- A fixture whose GBC syntax is not Go (borrows, `ref`/`mut` receivers, new forms) records the equivalent Go program in a comment at its end, and its golden must equal that program's `go run` output (checked when the fixture is written). Plans ask for this, not `// gocompat`, for such fixtures.
- Each ownership feature gets a run fixture with destructor/allocation counters (normal return, early exit, panic) and a fail fixture for the unsafe variants. Soundness regressions go into `fail/adversarial.go`.
- Concurrent fixtures run on both goroutine runtimes; use `// sched: user` only when the program needs the user-space scheduler.
- `pkgs/run/NAME/` and `pkgs/fail/NAME/` are modules with their own `go.mod`.
- `translate/NAME.go` has a golden `NAME.gbc.golden`; rejected programs live in `translate/fail/` with `// CANNOT "message"` at Go positions.
- When fixture counts change, update [docs/testing.md](../docs/testing.md).
