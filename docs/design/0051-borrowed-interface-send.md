# 0051 — Send and Sync for borrowed interfaces

Status: accepted (delegated by the human, 2026-12-05). Plan:
M44-borrowed-interface-send. Builds on 0005 (interfaces), 0010
(concurrency), 0011 (Send and Sync), 0012 (shared ownership, `cell`, `rc`),
0006 (method values), 0023 (generics). Amends the 2026-11-22 rule of 0011
("a value is lent as `ref[I]` only if it is Sync, as `mut[I]` only if it is
Send").

## Motivation

Since the 2026-11-22 maintenance fixes, a value is lent as a borrowed
interface only if it is thread-safe: `ref[I]` needs a Sync value and
`mut[I]` a Send one, because borrowed interfaces counted as Send and Sync
and could be captured by a `wg.Go` goroutine. That rejects ordinary
one-goroutine code. In Go input, a reader whose position is shared state:

```go
//gbc:shared
type state struct{ pos int }

type chunky struct {
	data string
	st   *state // rc[cell[state]]
	step int
}

func (c chunky) Read(p []byte) (int, error) { ...; c.st.pos += n; ... }

sc := bufio.NewScanner(c) // rejected today:
// cannot use &c (type ref[chunky]) as ref[io.Reader, a] value in argument to
// bufio.NewScanner: a borrowed interface may be shared between goroutines,
// and rc handles are not thread-safe (their counts are not atomic); use arc[T]
```

Rust accepts the equivalent: `&dyn Read` is simply not `Send` unless the
trait object is `dyn Read + Sync`; only the borrow that would cross
threads is rejected.

The same review found that the 2026-11-22 rule had a hole: the check is
skipped when the source is already a borrowed interface, so a `mut[I]`
lent from a `cell` holder (Send, not Sync) converts to `ref[I]` without a
check, and a `wg.Go` goroutine could then call it while the spawner did
(reproduced with ThreadSanitizer on 2026-12-05):

```go
var m mut[getter] = mut(v) // v holds a cell: Send, accepted
var r ref[getter] = m      // mut[I] -> ref[I]: not checked
wg.Go(func() { _ = r.Get() })
_ = r.Get()                // data race on the cell
```

## Decisions

1. **A borrowed interface is neither Send nor Sync.** `ref[I]` and
   `mut[I]` for an interface `I` (and every type containing one: a
   borrowing struct with such a field, a guard or mutex holding one, a
   tuple) are not thread-safe, whatever value they were made from. This
   is Rust's `&dyn Tr` / `&mut dyn Tr` without `+ Sync` / `+ Send`: the
   type does not say what the dynamic value is, so it cannot promise
   anything about it. (An *owned* interface value `I` stays Send and
   Sync: its dynamic value is checked when it is made, 0011.)
2. **Any value may be lent as a borrowed interface.** The 2026-11-22
   Sync/Send requirement on lending is removed (`ifaceAssignable`,
   `IfaceCoercible`): it protected nothing that decision 1 does not.
3. **No per-borrow bit, no signature syntax, no signature inference
   (now).** We considered (a) a hidden "thread-safe" bit on the borrowed
   interface type, set when the lent value is Sync, and (b) inferring for
   each function whether a `ref[I]` parameter must be thread-safe. (a)
   only helps local variables whose type is inferred: every declared
   type (parameters, results, fields, interface methods, `func` types)
   would have to default to "not thread-safe" anyway (Rust's default),
   and the bit would have to be kept through every assignment and
   conversion, each a place where a not-thread-safe value could be
   stored into a thread-safe slot. (b) cannot be sound for interface
   methods and `func` values, whose bodies the caller does not know. A
   function that needs a thread-safe borrowed interface parameter (Rust
   `&(dyn Read + Sync)`) is left to M58's thread-safety directive, which
   marks parameters thread-safe for `func` types; the same marker can
   later mark a borrowed-interface parameter, checked at the lending
   site (Sync for `ref`, Send for `mut`). Until then such a function
   takes the concrete type, an owned interface, or an `arc`.
4. **Raw references stay as they are.** The compiler's internal
   references to an interface *variable* (closure-capture parameters,
   map element temporaries: `Raw`, never written by users) point at an
   owned interface value, which is Send and Sync, and keep their
   structural rule.

## Every path by which a borrow reaches another goroutine

Decision 1 makes the property structural (`sendSync`), so every check
that already rejects `ref[T]` of a non-Sync `T` (a `cell` holder) now
rejects a borrowed interface the same way. The paths, and the fixture
that shows each is closed (all in
`testdata/fail/iface_borrow_send.go`, Go input, or
`testdata/gbcsyntax/fail/iface_borrow_send.go` where only GBC syntax can
write the case):

| Path | Check | Rejects a borrowed interface because |
|---|---|---|
| `go f(r)` argument | Send (no borrow, 0010) | it borrows |
| `go func(){ ... r ... }()` capture | owning closures cannot capture borrows | it borrows |
| channel element / send | Send (no borrow) | it borrows |
| `wg.Go` literal capture (`r`, or a struct `h` holding `r`) | ThreadSafe (0011) | decision 1 (structural, through fields) |
| `wg.Go` calling a local closure that captures `r` | borrow checker walk over the closure's places, ThreadSafe | decision 1 |
| `wg.Go` calling a method value `f := r.Get` | the walk checks the receiver place `*r`; the place is reached through `r`, whose type is checked too (new: a dereference of a borrowed interface is checked against the reference's type, not the interface type) | decision 1 |
| `wg.Go` capturing a `mutex`/guard/tuple holding `r` | ThreadSafe, structural | decision 1 |
| owned interface made from a value holding `r` (`I(h)`), then shared | owned interfaces need Send and Sync dynamic values (and own no borrows) | decision 1 / it borrows |
| `arc`/`rc`/`mutex` holding `r` | references cannot be stored in them | it borrows |
| package-level variable | cannot hold a borrow | it borrows |
| generic code: `wg.Go` capturing `x ref[T]`, instantiated with `T = I` | each instance is type-checked again with its type arguments (0023) | decision 1 in the instance |
| owning closure converted to a thread-safe `func` type | not yet in the language (M58) | M58 must check its captures with the same ThreadSafe predicate |

## Accepted examples

```go
// Go input: a reader with rc-shared state lent to bufio in one goroutine
sc := bufio.NewScanner(c) // ok: the scanner borrows c as io.Reader
for sc.Scan() { fmt.Println(sc.Text()) }

// GBC: a cell holder lent as ref[I] and mut[I]
v := cellGetter{cell(0)}
var r ref[getter] = &v // ok (rejected 2026-11-22 .. 2026-12-05)
_ = r.Get()
var m mut[getter] = mut(v) // ok

// wg.Go may still use the concrete value when it is thread-safe
w := syncGetter{}
wg.Go(func() { _ = w.Get() }) // ok: w is captured, not an interface
```

## Rejected examples

```go
var r ref[getter] = &v
wg.Go(func() { _ = r.Get() })
// error[send]: wg.Go: the goroutine cannot use r (type ref[getter]): it is a
// borrowed interface, whose value may not be safe to share between goroutines
// (its type is not known here)

func each(r ref[getter]) { wg.Go(func() { _ = r.Get() }) } // same error

f := r.Get
wg.Go(func() { f() })
// error[send]: wg.Go: the goroutine cannot call f, which captures r (type
// ref[getter]): it is a borrowed interface, ...
```

The wording names the type the user sees in diagnostics already (`ref[I]`
for a Go parameter of interface type, as in today's messages), says
"borrowed interface", not IR words.

## Ownership invariants

* A value that is not Sync is reachable from two goroutines only through
  types the checker sees as not Sync; a borrowed interface hides its
  dynamic type, so it is never Send or Sync (decision 1). The only
  places that inspect the dynamic type are the lending conversion (now
  unchecked) and owned-interface creation (checked, unchanged).
* Every thread crossing already checks Send, ThreadSafe or "holds no
  borrow" (0010, 0011); this design adds no new crossing and removes no
  check.

## Compatibility impact

* Accepts more: lending any value as `ref[I]` / `mut[I]`. `run/std_bufio`
  (GBC syntax) and `TestStdDifferentialIO`'s `chunky` reader go back to a
  `cell` counter.
* Rejects more: a `wg.Go` goroutine can no longer use a borrowed
  interface (or a struct holding one), even one made from a thread-safe
  value, e.g. a `ref[io.Writer]` parameter captured to write from
  several goroutines. No fixture, stdlib package or translate test did
  this (measured 2026-12-05). Workarounds: capture the concrete value,
  an owned interface, or an `arc`; M58's directive will allow marking
  the parameter.
* Go input: no translator change. The translator already maps interface
  parameters that are only read to `ref[I]`; Go code that captured such
  a parameter in `wg.Go` is now rejected with the diagnostic above
  (`error[translate]`).

## Unresolved questions

* M58: the directive marking a parameter or `func` type thread-safe, and
  whether it also marks borrowed-interface parameters (decision 3).
* Rust distinguishes `&mut dyn Tr: Send` (needs `dyn Tr: Send`) from
  `&dyn Tr: Send` (needs `Sync`); GBC treats both as not thread-safe.
  Finer rules need the per-type bit of decision 3 (a).
