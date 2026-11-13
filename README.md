# GBC — Go syntax, borrow-checked, no GC

GBC is an experimental compiler for a subset of Go with Rust-style ownership:
every value has one owner, assignment moves, borrows are checked at compile
time with non-lexical lifetimes, and values are destroyed deterministically
when their owner goes out of scope. Programs compile to C and link only a
small runtime on top of libc — no garbage collector.

**Not a drop-in Go compiler.** See
[`docs/design/0001-ownership-model.md`](docs/design/0001-ownership-model.md)
for the exact semantics and divergences.

```go
package main

import "fmt"

type Account struct {
	Owner   string
	History []int
}

func (a mut[Account]) Deposit(n int) { a.History = append(a.History, n) }

func (a ref[Account]) Count() int { return len(a.History) }

func main() {
	acct := Account{Owner: "ada"}
	acct.Deposit(10)          // auto-borrows mut(acct)
	r := &acct                // shared borrow
	fmt.Println(r.Count())
	acct.Deposit(5)           // ok: r is no longer used (NLL)
	other := acct             // move
	fmt.Println(other.Owner)  // acct is unusable now; other is freed at the end
}
```

```console
$ go build -o gbc ./cmd/gbc
$ ./gbc run examples.go
$ ./gbc check prog.go       # diagnostics only
$ ./gbc build -o prog prog.go -leakcheck
$ ./gbc emit-c prog.go      # inspect generated C
```

Diagnostics look like:

```
prog.go:12:14: error[move]: use of moved value: acct
	prog.go:11:11: note: value moved here
```

## Layout

```
cmd/gbc/            CLI
internal/frontend/  parsing (go/parser) with source spans
internal/types/     type checker, ownership properties
internal/ir/        CFG IR and lowering (moves, borrows, drops explicit)
internal/borrow/    init/move analysis, NLL borrow checker, return checks
internal/codegen/   C generation
internal/driver/    pipeline, C compiler invocation, fixture tests
runtime/            C runtime (allocator counters, strings, fmt, panics)
testdata/run/       programs that must compile and run (golden output)
testdata/fail/      programs that must be rejected (annotated diagnostics)
bench/              benchmarks vs the Go toolchain
docs/design/        semantics and architecture
```

## Testing

```console
$ go test ./...                                   # all tests (needs a C compiler)
$ go test ./internal/driver -run TestRunFixtures -update   # refresh goldens
$ GBC_SANITIZE=1 go test ./internal/driver -run TestRunFixtures
$ go test ./internal/driver -fuzz FuzzCompile
$ bench/run.sh
```

Requirements: Go ≥ 1.22 to build the compiler; gcc or clang (GNU C
statement expressions) for generated code.
