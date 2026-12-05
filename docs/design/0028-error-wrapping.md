# 0028 — Error wrapping

Status: implemented (M27, 2026-11-16). Builds on 0005 (interfaces, borrowing assertions),
0008 (reference results of interface methods), 0014 (error identity,
`errors.Is`), 0015 (`os.PathError`).

## Motivation

Go code wraps errors with `fmt.Errorf("load %s: %w", name, err)` and
inspects chains with `errors.Is`, `errors.As` and `errors.Unwrap`. GBC has
error identity and `errors.Is` (0014) but no `%w`, no `Unwrap` and no
`errors.As`: 0014 noted that interface methods could not return borrows,
which M10 (0008) has since allowed.

## Decisions

1. **`%w` moves the wrapped error in.** `fmt.Errorf` accepts one `%w`
   verb whose operand is an owned `error`; the new error owns it, prints
   it as `%v` would, and has its own identity. The operand is moved (as
   any owned argument); a `ref[error]` operand is rejected (wrap a clone
   or move the error). A second `%w`, and `errors.Join`, are rejected:
   one error wraps at most one error.
2. **The `Unwrap` protocol** is a method `Unwrap() ref[error]` (shared
   receiver; the result borrows the receiver, 0008's elided rule). A type
   with nothing wrapped returns a reference to a nil error (its own nil
   field, or the static nil error the runtime provides). The error made by
   `fmt.Errorf` with `%w` implements it; `os.PathError` and
   `strconv.NumError` gain it (Go has both).
3. **`errors.Unwrap(err ref[error]) ref[error]`** calls the method, or
   returns a reference to the static nil error when the dynamic type has
   none. Never nil itself: test the result with `*r == nil`.
4. **`errors.Is` walks the chain**: at each error it checks identity
   (0014) and the `Is(target ref[error]) bool` method, then unwraps,
   stopping at nil. A cycle is impossible (each error owns the next).
5. **`errors.As[T](err ref[error]) (ref[T], bool)`** walks the chain like
   `Is` and returns a borrow of the first error whose dynamic type is `T`
   (a concrete type or an interface), with the rules of a borrowing
   comma-ok assertion (0005): on failure the reference points to a static
   zero `T`, so `T` must have a zero value. The result borrows `err`.
   There is no `As(any) bool` method protocol. Since M38,
   `errors.AsType[T](err ref[error]) (ref[T], bool)` is the same function
   under Go 1.26's name (0033 decision 4); the translator maps Go's
   `errors.AsType[*T](err)` to `errors.AsType[T](&err)`.
6. **Translator.** `errors.As(err, &target)` with `target` declared as
   `var target T` just before and used only afterwards is rewritten to
   `target, ok := errors.As[T](&err)` with the condition using `ok`;
   other shapes are rejected. `%w` and `errors.Unwrap` pass through
   (with the borrows above). *Extended by 0043 decision 5 (M61):* the
   call negated or as the first operand of a chain of `&&`/`||` in an
   `if` condition (also an `else if` or after an init statement) is
   hoisted to `target, ok := errors.As[T](&err)` before the `if` and
   replaced by `ok`; `target` may then be used after the `if` (a zero
   `T` when the call failed, like Go's `var target T`); a target with an
   initializer without effects (`pe := &T{}`) is accepted when it is used
   only where the call succeeded. A target of interface type (forwarding
   `target any`) is rejected with its own message.

## Accepted examples

Go (since M53):

```go
var ErrNotFound = errors.New("not found")

func load(name string) error {
	if _, err := os.ReadFile(name); err != nil {
		return fmt.Errorf("load %s: %w", name, err) // err moves into the new error
	}
	return fmt.Errorf("lookup %s: %w", name, ErrNotFound) // sentinel copy keeps its identity (0014)
}

type QueryError struct {
	Query string
	Err   error
}

func (e *QueryError) Error() string { return e.Query + ": " + e.Err.Error() }
func (e *QueryError) Unwrap() error { return e.Err }

func main() {
	err := load("x")
	fmt.Println(err)                            // load x: open x: no such file or directory
	fmt.Println(errors.Is(err, os.ErrNotExist)) // true, through the chain
	var pe *os.PathError
	if errors.As(err, &pe) {
		fmt.Println(pe.Path) // x
	}
	inner := errors.Unwrap(err)
	fmt.Println(inner == nil) // false
	var q error = &QueryError{"q", ErrNotFound}
	fmt.Println(q, errors.Is(q, ErrNotFound)) // q: not found true
}
```

`gbc run` prints what `go run` prints. `gbc translate -emit-gbc` prints
the GBC form this document's rules are stated in:

```go
func load(name ref[string]) error { ... }

func (e ref[QueryError]) Error() string      { return e.Query + ": " + e.Err.Error() }
func (e ref[QueryError]) Unwrap() ref[error] { return &e.Err }

func main() {
	err := load(&"x")
	fmt.Println(err)
	fmt.Println(errors.Is(&err, &os.ErrNotExist))
	if pe, _ok := errors.As[*os.PathError](&err); _ok { // pe: ref[*os.PathError], borrows err
		fmt.Println(pe.Path)
	}
	inner := errors.Unwrap(&err) // ref[error]
	fmt.Println((*inner) == nil)
	...
}
```

## Rejected examples

Go (`gbc check`):

```go
fmt.Println(fmt.Errorf("%w and %w", a, b))
// main.go:11:25: error[translate]: cannot translate: fmt.Errorf with more than one %w (multi-error wrapping is not supported)

fmt.Println(errors.Join(errors.New("a"), errors.New("b")))
// main.go:9:21: error[translate]: cannot translate: errors.Join is not supported (one error wraps at most one error, docs/design/0028-error-wrapping.md)
```

The others concern GBC's borrows and moves of errors, which Go input
does not write; in the escape-hatch dialect (a `//go:build gbc` file):

```go
//go:build gbc

fmt.Errorf("x: %w", &err)           // error[type]: %w needs an owned error (move it, or wrap clone(...))
use(err); fmt.Errorf("x: %w", err); use(err) // error[move]: use of moved value: err
pe, ok := errors.As[Res](&err)      // error[type]: errors.As: Res has no zero value
pe, _ := errors.As[*os.PathError](&err); err = nil; use(pe) // error[borrow]: cannot assign to err because it is borrowed
```

## Ownership invariants

* Every error in a chain has exactly one owner: the error wrapping it, or
  the variable holding the outermost error. Destroying the outermost
  error destroys the chain, innermost last (fields after the destructor,
  0001).
* `Unwrap`, `errors.Unwrap`, `errors.Is` and `errors.As` only borrow.

## Compatibility impact

Additive. Go code using single `%w`, `Is`, `Unwrap` and the common
`errors.As` shape compiles or translates. Differences from Go:
`errors.As`'s signature (translated), `errors.Unwrap` never returning nil
itself, no multi-error wrapping, no `As` method protocol.

## Implementation notes

* `fmt.Errorf` with `%w` formats the text (verb `w` prints like `v`; a
  nil operand prints `%!w(<nil>)`, as in Go), then calls the prelude
  constructor `__gbc_errorWrap(msg, err)`, which moves the operand into a
  `__gbc_wrapError{id, msg, err}` (printed by `%T` as `*fmt.wrapError`).
  Its identity is compared like `errors.New` values; a package-level
  `fmt.Errorf` with `%w` is a sentinel only when its operand is one, and
  copies of it copy the whole chain with its identities. A package-level
  error initialized with another sentinel (a re-export, `var ErrX =
  io.EOF`; user packages since M61, 0043 decision 8) is a sentinel with
  the source's identity, and may be wrapped with `%w` like any
  package-level error.
* `errors.Unwrap` and `errors.Is` are GBC code in the prelude
  (`runtime/prelude.go.txt`). `*r == nil` / `*r != nil` is the one
  dereference of an interface reference the checker accepts (the
  comparison reads only the interface, nothing moves).
* A type with an `Error` method whose `Unwrap` has another signature is
  rejected, so Go's `Unwrap() error` cannot silently drop out of chains.
  `os.PathError` and `strconv.NumError` replaced their `Is` methods with
  `Unwrap`.
* `v, ok := errors.As[T](x)` is rewritten by the checker
  (`internal/types/errors_as.go`) into `errors.__gbc_asWalk(x, matcher).(T)`:
  a prelude walk to the first error for which a type-switch matcher on
  `T` holds (or the static nil error), then a borrowing comma-ok
  assertion, which gives the zero-value rule and the borrow of `x`.
  `errors.As[T]` is accepted only as the value of a two-value assignment.
* `gbc translate` (0016 "Error wrapping"): `Unwrap() error` methods
  returning a receiver field, `errors.Unwrap` results as borrows, the
  two `errors.As` shapes; borrowed interface variables compared with nil
  become `(*x) == nil`.

## Tests

* `testdata/run/error_wrap.go` (`// gocompat`): `%w` text, `%T`, dynamic
  formats, sentinels wrapped at package level.
* `testdata/run/error_wrap_drop.go`: chains destroyed outermost first,
  innermost last, on return, reassignment, a recovered panic and an
  unwound frame.
* `testdata/run/error_chain.go` and `error_as.go`: Unwrap chains up to
  three levels, `errors.Is`/`errors.Unwrap`/`errors.As` against the
  equivalent Go programs recorded in the fixtures (identical output).
* `testdata/fail/error_wrap.go`, `error_wrap_move.go`, `error_chain.go`;
  in GBC syntax (M53 T6), `testdata/gbcsyntax/fail/error_chain_gbc.go`,
  `error_chain_types.go`, `error_as.go`, `error_as_borrow.go`.
* `TestStdDifferentialErrors`: strconv and os errors wrapped by a user
  type and `%w`, compared with Go.
* `testdata/translate/errwrap.go` and `testdata/translate/fail/errwrap.go`.

## Unresolved questions

* Multiple `%w` and `errors.Join` (`Unwrap() view[error]`).
* `As(any) bool` methods.
