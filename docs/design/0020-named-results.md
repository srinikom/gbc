# 0020 — Named results

Status: implemented (M18). Builds on 0001 (cleanup), 0004 (deferred
literals), 0009 (panics and `recover`).

## Motivation

Named results are common in Go: documentation (`(n int, err error)`),
bare returns, and above all deferred functions that inspect or replace a
result after `return` (`defer func() { if err != nil { err = wrap(err) }
}()`), which is also how a recovering function reports an error.

## Semantics

* Named results are variables of the function body, declared in its
  outermost scope like parameters (duplicates with parameters are
  rejected). A result whose type has a zero value starts as that value;
  one whose type has no zero value (a type with `Drop`) starts
  uninitialized and must be assigned on every path to a return:
  `error[init]: named result t may be unassigned at this return`.
* `return` with no operands returns the current values. A result shadowed
  at a bare return is an error (Go: `result parameter err not in scope at
  return`).
* `return a, b` evaluates the operands, then assigns them to the named
  results (destroying their previous values, as any assignment does).
* Then the deferred calls run; they may read and change the named
  results (a deferred literal borrows them while it runs, 0004).
* Then the named results move into the function's result, and the other
  locals are destroyed. The named results are never destroyed by the
  callee: their values are returned.
* When a deferred call recovers a panic, the function returns the named
  results' current values (Go). Without named results the behavior is
  unchanged (results set by a `return` before the panic, else zero
  values). The rule that `recover` needs results with zero values is
  kept: a named result of a type without one may be unassigned when the
  panic happened.

```go
func parse(s string) (n int, err error) { // GBC: s ref[string]
	defer func() {
		if err != nil {
			err = fmt.Errorf("parse %q: %v", s, err)
		}
	}()
	n, err = strconv.Atoi(s)
	return
}

func counter() (n int) {
	defer func() { n *= 2 }()
	return 4 // returns 8
}
```

(Go, since M53; `fmt.Println(parse("x"))` prints `0 parse "x":
strconv.Atoi: parsing "x": invalid syntax`, as `go run` does.)

### Borrows

The return sequence is visible to the borrow checker: the assignment of
`return 5` to `n` conflicts with a borrow of `n` that a pending deferred
call still holds:

```go
func show(r *int) { fmt.Println(*r) }

func borrowed() (n int) {
	r := &n
	defer show(r)
	return 5
}
// main.go:10:2: error[translate]: cannot translate: cannot assign to n because it is borrowed; a view or borrow of n is still used later (Go shares the data; reorder so the borrow ends first, or copy the data explicitly in Go)
```

## Implementation

* Types: `Func.ResultVars` (variables with `Result` set), entered into
  the body scope; bare-return scope check.
* IR: named results are locals of the outermost scope (marked `Named`),
  zero-initialized when zeroable. `return x, y` assigns them through a
  temporary; `exit` and the panic landing blocks move them into the
  result local after running the deferred calls (`storeNamed`). A panic
  escaping a `Drop` aborts, so nothing unwinds after the result is set.
* The translator passes named results through unchanged.

## Tests

* `testdata/run/named_results.go`: bare returns, deferred rewriting of an
  error, `recover` setting results, a deferred multiplication after
  `return`, swaps, shadowing in an inner block, a result with `Drop`
  (replaced values destroyed, the returned one not), a slice result
  built by `append`.
* `testdata/gbcsyntax/fail/named_results_types.go`, `testdata/fail/named_results.go`.
* `testdata/translate/named.go`.

## Unresolved questions

None. (Passing a multi-value call directly as the arguments of another
call, `fmt.Println(f())`, is independent of named results; it is
supported since M22, docs/design/0024-go-compat-gaps.md.)
