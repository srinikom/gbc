# 0025 — Translator lifetime inference

Status: implemented (M23, 2026-11-16). Builds on 0008 (lifetimes, borrowing structs), 0016
(translator), 0003 (views).

## Motivation

`gbc translate` rejects Go code whose pointers or sub-slices into storage
outlive a borrow, although GBC can express most of it with lifetime
annotations (0008). The `tokenize` benchmark twin is rejected five times,
and so is this everyday shape:

```go
type Server struct{ cfg *Config; hits int }
s := Server{cfg: &cfg}        // cannot translate: … pointers into a value's storage cannot outlive a borrow

func find(xs []int, v int) *int { …; return &xs[i] …; return nil }
```

## Decisions

1. **Borrowing structs.** A Go struct type `S` with slice or pointer
   fields becomes `S[a lifetime]` when every value stored into those
   fields borrows storage owned outside `S`: `x[i:j]`, `x[:]`, `&x`,
   `&x[i]`, `&x.f`, or a parameter, field or result that already borrows.
   All borrowing fields share the **one lifetime** `a`. A field becomes
   `view[T, a]` / `ref[T, a]`, or `mutview[T, a]` / `mut[T, a]` when the
   program writes through it. Fields that own their data (`make`,
   `append`, literals, `&T{…}`, `new`) keep today's translation.
2. **Methods of borrowing structs** keep the receiver modes the
   translator infers today (`mut[S[a]]`, `ref[S[a]]`). A result derived
   from a borrowing field gets the named lifetime (`view[byte, a]`,
   `ref[int, a]`), so it borrows the data, not the struct, and the struct
   can be advanced while the result is in use (0008).
   As implemented (M23 T1): a result a caller writes through
   (`*c.at(i) += 1`) is `mut[T]` / `mutview[T]` with the receiver's
   elided lifetime instead: `mut[T, a]` from a `mut[S[a]]` receiver would
   let two calls hold exclusive references to one element, and GBC
   rejects it. A slice parameter stored into a borrowing field
   (`l.src = src`) takes the struct's lifetime (`src view[byte, a]`).
3. **Functions returning pointers or sub-slices into reference
   parameters** get elided signatures (`func f(xs view[int]) ref[int]`):
   the result borrows every reference argument, which is always sound.
   When that makes a call site fail to check, the repair loop narrows the
   signature by naming a lifetime on exactly the parameters the returned
   values come from.
   As implemented (M23 T4): this applies to functions (not methods) every
   return of whose slice or pointer result derives from slice or pointer
   parameters, at least one through a sub-slice or an address (a function
   returning only its parameter keeps passing ownership), and whose
   source parameters are not otherwise stored. The repair loop narrows a
   function when a borrow diagnostic's "borrowed here" note falls on an
   argument for a parameter the results do not come from. The lifetime is
   the first of `a`, `b`, … that is not a parameter name
   (`func pick[c lifetime](a view[int, c], b view[int], …) view[int, c]`).
4. **Nil-able results: index rewrite.** A function whose pointer result
   is either `&p[i]` for one slice parameter `p` or `nil` returns
   `(int, bool)` instead: `return &p[i]` becomes `return i, true`,
   `return nil` becomes `return 0, false`. A call site of the forms
   `if r := f(xs, …); r != nil { … }`, `r := f(xs, …); if r == nil { … }`
   becomes `i, ok := f(xs[:], …)` with `*r` / `r.f` rewritten to
   `xs[i]` / `xs[i].f` (borrowed mutably where written). The argument
   `xs` must be a place that is not reassigned while the result is used.
   Any other use of the result (stored, passed on, compared with another
   pointer) is rejected.
   As implemented (M23 T5): the function must have one unnamed result and
   must not reassign `p`; the call must be `r := f(…)` with the slice
   argument a variable or field (`f(xs[1:])` is rejected: the index would
   be relative to the sub-slice); uses of `r` are `r == nil`, `r != nil`,
   `*r` and `r.f` / `r.M()` only (not in closures); assigning the
   argument or any prefix of it between the call and the last use of `r`
   is rejected. The index and flag are named `i`, `ok` (`i2`, `ok2`, … when
   taken in the function). A caller's parameter written through `r`
   becomes a `mutview`.
5. **Reject, don't approximate.** The translator rejects, with a
   `CANNOT` diagnostic at the Go position, a struct type that:
   is stored both owning and borrowing data in one field; has a slice
   field compared with `nil` (since M61 a pointer field's comparison is
   a constant: only `&x`, `&x.f` and `&x[i]` are ever stored in it, so it
   is never nil; 0043 decision 4); has a field left unset in a literal,
   or is used through a zero value (`var s S`); is stored in slices, maps, boxes,
   interfaces, owning closures, channels or goroutines (0008, 0010);
   is generic (0023 has no lifetimes on generic types, until M24: since
   M24 a generic struct borrows like any other, `Iter[T any, a lifetime]`); or
   has a borrowing field pointing to a type that itself borrows (0008's
   one level). Diagnostics name the reason and mention `-rc` or `-clone`
   where those apply. No `rc` is introduced without `-rc`.

## Accepted examples

```go
// Go                                     // gbc translate
type Tokenizer struct {                   type Tokenizer[a lifetime] struct {
	src []byte                            	src view[byte, a]
	pos int                               	pos int
}                                         }
func (t *Tokenizer) Next() ([]byte, bool) func (t mut[Tokenizer[a]]) Next() (view[byte, a], bool)
t := Tokenizer{src: buf}                  t := Tokenizer{src: buf[:]}

type Server struct{ cfg *Config }         type Server[a lifetime] struct{ cfg ref[Config, a] }
s := Server{cfg: &cfg}                    s := Server{cfg: &cfg}

func last(xs []int) *int {                func last(xs mutview[int]) mut[int] {
	return &xs[len(xs)-1] }               	return mut(xs[len(xs)-1]) }

func find(xs []int, v int) *int           func find(xs view[int], v int) (int, bool)
if p := find(xs, 2); p != nil { *p = 20 } if i, ok := find(xs[:], 2); ok { xs[i] = 20 }
```

## Rejected examples

```go
type Buf struct{ data []byte }
a := Buf{data: make([]byte, 10)} // owning here …
b := Buf{data: src[2:]}          // CANNOT: Buf.data both owns and borrows its slice (add //gbc:clone above the line to copy src[2:])

type Node struct{ cfg []int }
if n.cfg == nil { … }            // CANNOT: Node.cfg is compared with nil; GBC references are never nil
type Cur struct{ cfg *Config }
if c.cfg == nil { … }            // ok (M61): false, c.cfg is a ref[Config]

items := []Server{s}             // CANNOT: Server borrows (cfg) and cannot be stored in a slice
func head(l *List) *int { if l.n == nil { return nil }; return &l.n.v } // CANNOT: nil-able pointer not into a slice parameter
```

## Ownership invariants

* Translation only adds borrows GBC checks; every translated program goes
  through `gbc check` (the repair loop) and is rejected if it does not
  check. Lifetime inference can make the translator reject less, never
  make GBC accept something unsound.
* The index rewrite preserves Go's aliasing: writes through the pointer
  become writes to `xs[i]`, the same element.

## Compatibility impact

None on the language. More Go programs translate; translated programs
behave as Go's do (no clones are introduced by these rules).

## Tests

* `testdata/translate/lexer.go`: a lexer over a `[]byte` (peek, sub-slice
  results, a `reset` storing a parameter) and a cursor writing through
  its slice field and handing out element pointers (decisions 1, 2).
* `testdata/translate/server.go`: `ref[Config, a]` and `mut[Stats, a]`
  pointer fields (decision 1).
* `testdata/translate/refs.go` and `TestNarrow`: elided reference
  results, narrowing to exactly the source parameters (decision 3).
* `testdata/translate/search.go`: index results (decision 4).
* `testdata/translate/fail/borrowing.go`, `fail/mutfield_copy.go`,
  `fail/search.go`: every rejection of decisions 1, 4 and 5.
* `TestTranslateCorpus`: `bench/go/tokenize.go` translates to the
  hand-written `bench/tokenize.go` and runs as fast
  (docs/performance.md). Every translated fixture is translated twice and
  compared (`TestTranslateRun`).

## Unresolved questions

* Nil-able pointer fields and nil-able results not into a slice need an
  option type (not planned).
* Per-field lifetimes: 0008 tracks each lifetime of a struct separately
  since 0049 (M55), and `//gbc:borrows k v` with `//gbc:lifetime k`
  names them (amendment below). Inferred structs keep one lifetime, so
  any use of such a struct (even of a plain field) keeps all its loans
  alive: `fmt.Println(a.label, st.total)` is rejected while `a` holds
  `mut(st)` (the only such case met in M23).

* Functions taking or returning borrowing structs (rejected; they would
  need a named lifetime on the function).
* Borrowing generic structs: translated since M24 (0026), as
  `type Iter[T any, a lifetime]`.

## Amendment (2026-12-05, delegated): named lifetimes (M55, 0049)

Decision 1's "one lifetime `a`" stays the inferred default. A struct
marked `//gbc:borrows k v` gets the lifetimes it names, `type Pair[k, v
lifetime]`, and each borrowing field names its own with `//gbc:lifetime
k` (required for every borrowing field). A constructor parameter stored
into a field, and a slice parameter of a method stored into one (decision
2), take that field's lifetime; a method result that is data of fields
with one lifetime gets it (`view[byte, k]`), and one that is data of
fields with different lifetimes keeps the elided result (it borrows the
receiver). The borrow checker tracks the lifetimes separately (0049), so
a key read from a `Pair` does not keep the value's buffer borrowed.
Fixtures: `testdata/translate/borrows_named.go`,
`testdata/run/borrows_named.go`, `testdata/gosrc/borrows_named.go`
(`TestBorrowsNamed`), `testdata/fail/borrows_named.go`,
`testdata/translate/fail/borrows_named_{args,bad}.go`.

## Amendment (2026-12-05, delegated): borrowing structs across functions (M68, 0052)

Decision 5's rejections of a borrowing struct that is passed to or
returned from a function, kept in a box, declared with a zero value,
left with a field unset, or stored both owned and borrowed data are
replaced, where the program allows, by 0052: empty views for unset view
fields (0052 decision 1), definite initialization of `var s S` (2),
elided lifetimes for parameters and results and value locals for boxes
that stay in their function (3), and maybe-owned fields (4). What 0052
cannot translate keeps decision 5's diagnostics.
