# 0043 — Translator gaps found by the ecosystem corpus

Status: implemented (M61, 2026-12-05; accepted under the human's delegation, 2026-12-05).
Builds on 0016 (translator), 0025 (translator lifetimes), 0040 (Go source
mode), 0005 (interfaces), 0019 (implicit boxing), 0013 (package
variables), 0010 (WaitGroup), 0014 and 0028 (sentinel errors).
Amends 0019 decision 4, 0014 "Re-exports" and 0028 decision 6.

## Motivation

The M50 corpus (`docs/ecosystem.md`, "Translator rejections") counts, after
missing standard-library packages and `reflect`, translator rejections of
ordinary Go as the largest blockers. Each class below was read site by
site in the 2026-12-05 run (`GBC_ECOSYSTEM_DIAGS=1`). This document
decides, per class, what GBC translates, what stays rejected and with
which reason. Two rules hold throughout:

* The translator never weakens GBC's checks (0016): everything it emits
  is checked again by `gbc check`, so a translation is at worst rejected
  later, never unsound.
* A rewrite must preserve Go's semantics for every program GBC accepts.
  Where it cannot (a data race, a borrow GBC cannot bound), the pattern
  stays rejected, and the choice of a new semantics is a soundness
  decision for the human (recorded in `progress/M61-translator-corpus-gaps.md`).

## Decisions

### 1. `not-addressable`: temporaries in conditions and initializers

A call or slice expression passed where GBC borrows (`strings.HasPrefix(
s[1:], p)`, `isX(strings.TrimPrefix(m[4], "."))`) is hoisted into a
temporary before its statement (0016). The corpus's 43 rejections are all
positions with no statement to hoist into: the right operand of `&&`/`||`,
an `else if` condition, an `if`/`switch` condition after an init
statement, a `for` condition or post statement, and a package-level
variable's initializer. The translator now makes one:

| Go | GBC |
|---|---|
| `if a && f(s[1:]) {` | `_c := a; if _c { _t := s[1:]; _c = f(_t) }; if _c {` |
| `if a \|\| f(s[1:]) {` | `_c := a; if !_c { _t := s[1:]; _c = f(_t) }; if _c {` |
| `} else if f(s[1:]) {` | `} else { _t := s[1:]; if f(_t) {` … `} }` |
| `if x++; f(s[1:]) {` | `{ x++; _t := s[1:]; if f(_t) {` … `} }` |
| `for f(s[i:]) {` | `for { _t := s[i:]; if !f(_t) { break }; …` |
| `for i := 0; f(s[i:]); i++ {` | `for i := 0; ; i++ { _t := …; if !f(_t) { break }; …` |
| `var ok = a && f(g())` | `var ok = func() bool { …hoisted…; return _c }()` |

Short-circuit evaluation is kept: the right operand is evaluated only when
Go evaluates it. Within the operand, hoisting evaluates the temporary
before the operands to its left, as statement-level hoisting already does
(0016). `break`/`continue` in a rewritten `for` still
target the loop (the inserted `if` is not a `switch`/`select`), and
`continue` still runs the post statement. A temporary that cannot be
placed (inside a `select` case's communication, a `case` expression of a
`switch`) stays rejected with today's message.

### 2. `fmt-interface`: interface values remember that Go stored a value

GBC boxes every interface value, and `fmt` prints a boxed struct as
`&{...}`, like the `*T` Go usually stores (0005). When Go stores the value
itself (`var s Shape = rect{3, 4}`, `[]any{p}`, `fmt.Errorf("%v", v)`
with `v` any), Go prints `{3 4}`. Since M37 the translator boxed such
values (`&rect{3, 4}`) and printed them through a generated `_show`
helper, rejecting what the helper could not cover: verbs other than `%v`,
`fmt.Print`/`Sprint`, values inside printed composites, `[]any` spreads,
unnamed types, types stored both as `T` and `*T` (121 errors in 17
corpus packages).

Decision: **implicit boxing covers every type** (0019 decision 4
extended). Converting a value of any non-interface, non-box type `T` to an
interface type moves it into a new box, exactly as for numbers and
strings, and the interface value records that its dynamic type is `T`,
not `*T`:

* `fmt` prints it as Go prints a `T` value (`{3 4}`, `[1 2]`,
  `map[a:1]`); `%T` prints `main.T`; `%#v` prints `main.T{...}`. Its
  `Error`/`String`/`GoString` methods are those of an interface's
  contents in GBC (0005: `ref` receivers included). The translator lowers
  a Go value receiver of a non-copyable type to a `ref` receiver, so GBC
  cannot tell it from a Go pointer receiver; the translator therefore
  rejects storing a `T` by value when Go's `String`, `Error` or
  `GoString` of `T` has a pointer receiver (Go would not call it, GBC
  would): "storing a T value in an interface is not supported: T has a
  pointer-receiver String method, which Go does not call on the stored
  value but GBC does (store a *T)" (implementation, M61 T2).
* A value passed for a `ref[I]` parameter (a Go `any`/interface
  parameter the translator borrows) is borrowed for the call with the
  same record (the borrowed value descriptor of 0032 decision 6), so
  `describe(point{1, 2})` prints `{1 2}` and `main.point`. The same
  holds for a struct, array, slice or map value passed for a `ref[I]`
  parameter of a standard library function (`slog.Any("xs", xs)` writes
  `xs="[1 2]"`; until a maintenance fix of 2026-12-10 the translator
  passed `&xs` there, printed `&[1 2]`). That
  descriptor keeps 0032's direct-operand method rule (a `ref` `String`
  is not called), except for a Go value receiver: since M42 (coordinator's
  decision, 2026-12-05) the translator marks the `ref` receiver it lowers
  from a Go value receiver (`func (p ref[T] /*gbc:value*/) String()`,
  `types.Func.GoValue`), and fmt calls such a `String`/`Error`/`GoString`
  on direct operands, borrowed values and through `fmt` function values,
  as Go does (`testdata/run/fmt_value_string`).
* A value whose type holds borrowed references (a borrowing struct) is
  rejected: the interface value owns it and may outlive the borrow
  ("an interface value owns its value, and T holds borrowed
  references"). A type parameter's value still needs an explicit box.
* Converting such an interface value to another interface type
  (`error` to `any`, an `any` element of `[]any` spread into `fmt`)
  keeps the record.
* An explicit box (`&T{...}`, a `*T` variable) converts as before: `fmt`
  prints `&{...}` and `%T` `*main.T`.
* Type assertions and switches are unchanged: `x.(T)` gives a `ref[T]`
  for both records (GBC's assertion syntax has one form), so a Go
  assertion `x.(*T)` on an interface holding a `T` succeeds in GBC where
  Go's fails. This deviation was already there and stays in
  docs/limitations.md.

The translator stops inserting `&` for value conversions to interfaces
and drops the `_show` helpers; the M37 rejections are removed.

Ownership: the conversion moves the value into the box, which the
interface value owns (one allocation, as Go's). Nothing else changes:
the record is a property of the type descriptor (a value descriptor with
the same type id, drop function and method table as the box descriptor,
and its own formatter and name), so destruction, method calls, clones of
cloneable interfaces (0039) and equality are those of the box.

Rationale for reversing "other values still need an explicit box, so
struct allocations stay visible" (0019): GBC source is an escape hatch
since M53 and the Go input never shows the allocation either; the
explicit `&T{...}` form loses information Go programs depend on.

### 3. `global-mutation`: variables written only by an `init` function

0013 keeps globals read-only after initialization: a write after `main`
starts may race with any goroutine. M14 already turns an `init` that
fills one variable into its initializer function. The corpus's common
case is one `init` writing several variables (Masterminds/semver's five
regexps and an operator map; yaml's two tag maps). Decision: an `init`
function that writes package-level variables `v1 … vn` of its package,
where

* every write to each `vi` (assignment, element or field store,
  `append`, address taken) is inside this `init` (not in a function
  literal it creates),
* each `vi` is declared in the same file, alone in its `var` spec,
* no other package-level variable's initializer refers to a `vi`,
  directly or through the package's functions it calls (Go would show it
  the value before `init` ran), and
* the `init` body does not call, directly or through the package's
  functions, a function that refers to a `vi`, nor use a package
  function or method as a value (it would see the variable before the
  `init` finished in GBC, after in Go),

(Amendment, 2026-12-05, delegated, M86: 0055 decision 4 adds that the
`init` starts no goroutine, lets a package function that does not reach
the variables be used as a value, applies the same conditions to the
one-variable form, and gives helpers the `init` calls a twin with
pointer parameters instead of rejecting them.)

becomes one initializer: `var v1, …, vn = _initV1()` with
`func _initV1() (T1, …, Tn) { var v1 T1 = <its initializer>; …; <the
init body>; return v1, …, vn }` (a bare `return` in the body returns the
variables). Integer and boolean variables are included (rather than
becoming atomics) when all their writes are in that `init`. The `init`'s
other effects then happen while variables are initialized, in GBC's
dependency order, rather than after all of them (unobservable unless the
`init` prints or reads the clock; recorded in the limitations).

**Stays rejected** (a soundness decision, recorded as "decision needed
(soundness)" in progress): writes after initialization outside a mutex
pattern (`SetClock(c) { clock = c }`, test setup assigning globals,
`clockSeq++` of a struct, `flag.BoolVar(&global, ...)` storing a mutable
borrow of a global in another global). Accepting them as written is a data
race GBC cannot check. The options (an automatic guard mutex taken by
every access, which changes blocking behaviour and can deadlock on
re-entry; a `//gbc:` directive asserting single-threaded use, which is
unchecked; keeping the rejection) are for the human.

### 4. `nil-reference`: comparisons of references that cannot be nil

A Go pointer the translator infers to be a borrow becomes `ref[T]` or
`mut[T]`, which is never nil (0001). Go code still compares it with nil:
a receiver or parameter (`func (a *Token) Equal(b *Token) bool { if a ==
nil || b == nil ...`), or a borrowing struct's field (`node.Parent !=
nil`). Decision: **such a comparison is a constant**: `p == nil` becomes
`false` and `p != nil` becomes `true`, for a `ref`/`mut` parameter,
receiver, local or field of a borrowing struct.

Why this keeps Go's semantics for every accepted program: GBC rejects
every way a nil could reach such a reference: `nil` passed for a borrowed
parameter, a borrowing field left unset in a literal, a borrowing struct's
zero value, `nil` stored into a borrowing field. So when the program is
accepted, the Go comparison was constant too. When nil does reach the
reference, the program is rejected where the nil enters, with that
site's message, rather than at the comparison.

**Stays rejected**: a view (`[]T` inferred `view[T]`) compared with nil
(Go distinguishes a nil slice from an empty one; a view has no nil), and
results that may be nil outside 0025's index rewrite. A real nil-able
reference (`Option<&T>`) is a new type that GBC does not have; it is not
part of M61 (0016 "Unresolved questions"). The corpus's pointer-linked
trees (blackfriday's `Parent`/`Prev`, btree's copy-on-write nodes) need
shared ownership, not nil-able borrows: after the fold they stop at their
next blocker.

### 5. `errors-as`: more `errors.As` shapes

0028 translates `errors.As(err, &target)` only as a whole `if` condition
or `ok := errors.As(...)`. Added shapes, with `var target T` (or
`target := <expr>`, below) as the statement just before:

* the call negated (`if !errors.As(err, &t) { … }`), or as the leftmost
  operand of a chain of `&&`/`||` in the condition (`if errors.As(err,
  &t) && t.Path == p {`), possibly negated: the call is hoisted to
  `t, ok := errors.As[T](&err)` before the `if` and replaced by `ok`. It
  is the first thing the condition evaluates, so the order is Go's.
* `target` may be used anywhere after the `if`: on failure GBC's target
  refers to a static zero `T` (0028 decision 5), which is what Go's
  `var target T` holds.
* `target := &T{}` (or any initializer) instead of `var target T` is
  accepted only when every other use of `target` is where the call
  succeeded (the `&&` operands after it and the `if` body), since on
  failure Go's target keeps its initial value and GBC's is the zero value.
* `err` must be a variable or a field path (evaluating it twice is not
  observable).

**Stays rejected**: a target that is not `&variable`, a call nested in
other expressions, and forwarding a target of interface type
(`func As(err error, target any) bool { return errors.As(err, target) }`,
pkg/errors): GBC's `errors.As[T]` needs `T` at compile time. The message
for the last one says so.

### 6. `string-bytes`: rune conversions

GBC supports `string([]byte)` and `[]byte(string)` but not runes. Added
to the language (Go's conversions, both copy):

* `[]rune(s)` for a `string`, `ref[string]` or string-typed view, decoding
  UTF-8 as Go does (an invalid byte becomes `U+FFFD`);
* `string(r)` for `[]rune`, `view[rune]` or `mutview[rune]` (an invalid
  code point becomes `U+FFFD`);
* `[]byte(x)` and `string(x)` where `x` is a borrow of a string or of a
  byte slice (`ref[string]`, `ref[[]byte]`): the conversion reads through
  the borrow.

Ownership: the result is a new owned value; the operand is only read.

### 7. `waitgroup`: `Add`/`Done` shapes that are `wg.Go`

GBC's `sync.WaitGroup` is scoped: `wg.Go(func() { ... })` ties the
goroutine's borrows to `wg` (0010). `Add`/`Done` are not provided; the
translator rewrites `wg.Add(1); go func() { defer wg.Done(); ... }()` to
`wg.Go`. Added shapes (`wg` a local `var wg sync.WaitGroup`):

* `wg.Done()` as the **last** statement of the goroutine's literal (no
  `return` in the literal outside nested literals, so every run reaches
  it), or inside a deferred literal (`defer func() { <-limit; wg.Done()
  }()`: the `Done` is dropped, the rest stays deferred);
* `wg.Add(1)` as the statement just before the `go` statement (also
  inside a loop body);
* `wg.Add(n)` as the statement just before a loop that starts exactly `n`
  goroutines: `for … range x` with `n` being `len(x)`, `for … range n`,
  or `for i := 0; i < n; i++` with `i` not assigned in the body; the
  `go` statement is a top-level statement of the body and the body has
  no `break`, `continue`, `return` or `goto` outside nested literals.

The rewritten literal is then checked like any `wg.Go` literal: a
goroutine writing a slice element another goroutine writes is rejected by
the borrow checker (lo's `parallel.Map`), which is a correct rejection,
not a translation gap.

**Stays rejected** (decision needed (soundness), progress): a WaitGroup
stored in a struct or passed by pointer and shared with goroutines
(`errgroup.Group`, `singleflight`'s `call`). Its goroutines are not
scoped by any variable GBC can see, so their borrows cannot be bounded;
accepting `Add`/`Done` there needs a new type (for example an
`arc`-shared counting WaitGroup whose goroutines may not borrow), which
is a language decision.

**Amendment (2026-12-05, delegated): decided.** The human chose the
counting WaitGroup shared through `arc` (M63); design
[0060](0060-shared-waitgroup.md) translates these shapes. The local
shapes above are unchanged.

### 8. Sentinel re-exports in user packages (was M45)

M40 let the standard library declare `var ErrNotExist = fs.ErrNotExist`,
a copy with the same identity (0014). Decision: user packages may too.
A package-level variable of type `error` may be initialized with:

* `errors.New(...)`, `fmt.Errorf(...)` (0028's `%w` rule), as before;
* another package-level sentinel, of this package or an imported one
  (`var ErrX = io.EOF`, `var ErrShort = ErrX`), which keeps its identity:
  `ErrX == io.EOF` and `errors.Is(ErrX, io.EOF)` are true, as in Go.

Not any `error`-typed expression: a call returning `error` (a
constructor, `fmt.Errorf` of a non-sentinel `%w` operand) still needs
0013's concrete initializer, since its dynamic type is not known to be
Sync. Initialization order is 0013's: a re-export refers to its source,
so the source is initialized first (an imported package before the
importer); a cycle (`var A = B; var B = A`) is 0013's initialization
cycle error. Whether a re-export's source is a sentinel is decided after
the source's own initializer is checked, so declaration order does not
matter.

## Examples

Accepted (Go, translated):

```go
if len(p) > 0 && strings.HasPrefix(p[1:], "x") { … }   // decision 1
var s fmt.Stringer = point{1, 2}; fmt.Printf("%+v %T\n", s, s) // {X:1 Y:2} main.point
func init() { re1 = regexp.MustCompile(a); re2 = regexp.MustCompile(b) }
func (a *Token) Equal(b *Token) bool { if a == nil || b == nil { return false }; … }
var pErr *os.PathError
if !errors.As(err, &pErr) { return err }
fmt.Println(pErr.Path)
rs := []rune(s); fmt.Println(string(rs[1:]))
wg.Add(len(xs)); for _, x := range xs { go func(x int) { work(x); wg.Done() }(x) }; wg.Wait()
var ErrClosed = io.ErrClosedPipe
```

Rejected:

```go
func SetClock(c Clock) { clock = c }       // package-level variable clock is modified after initialization …
flag.BoolVar(&verbose, "v", false, "")     // the address of package-level variable verbose is taken …
type Group struct{ wg sync.WaitGroup }     // g.wg.Add: GBC WaitGroups only run goroutines with wg.Go …
func As(err error, target any) bool { return errors.As(err, target) } // errors.As with a target of interface type …
if dec.key == nil { … }                    // Decoder.key is compared with nil; a GBC view is never nil …
var ErrX = newErr()                        // package-level variable ErrX of interface type error must be initialized from a concrete value …
```

## Ownership invariants

* No rewrite introduces a borrow GBC does not check: hoisted temporaries,
  combined initializers and `wg.Go` literals are ordinary GBC code.
* Implicit boxing moves the value; the interface value owns the box; the
  value descriptor shares the box descriptor's drop and methods.
* A folded nil comparison is only emitted for references GBC guarantees
  non-nil; every nil source is rejected at its own site.
* Globals stay read-only after initialization; a combined initializer
  runs once, before `main`, in 0013's order.
* Rune conversions copy; the operand is read, not moved.
* A sentinel re-export is a copy with the source's identity (0014).

## Compatibility impact

* GBC syntax: composites now box implicitly into interfaces (0019); a
  program that relied on `any(v)` being rejected only gets more
  accepted programs. Programs printing explicitly boxed values are
  unchanged.
* Translated programs: values stored in interfaces print and `%T` like Go
  (fewer deviations). Combined `init` initializers change when `init`'s
  side effects happen relative to other variables' initializers.
* Rune conversions and sentinel re-exports are additions.

## Unresolved questions

* Mutable package variables outside `init` (decision 3) and shared
  WaitGroups (decision 7): soundness decisions for the human.
* Nil-able references (`Option<&T>`), for pointer fields that may be nil.
* `x.(*T)` on an interface holding a `T` (decision 2) still succeeds.

## Amendment (2026-12-05, delegated): nil receivers (M87)

Decision 4's rejection of a pointer receiver compared with nil is
replaced by a nil-able receiver (`ref[T, nil]`, design 0058, decided by
the human 2026-12-05): the method runs on a nil pointer as in Go, and
GBC checks that a nil test dominates every use through it. M37's
nil-able parameters (`ref[*T]`) compared with nil themselves become
`ref[T, nil]` too, so callers may pass `&x` and `nil`.
