# 0052 — Borrowing structs across functions, maybe-owned fields, definite initialization

Status: accepted (delegated by the human, 2026-12-05); decisions 1-6
implemented (M68 T1-T7); decision 7 (amendment, self-referential slice
fields) implemented (M68 T9). Plan:
M68-owning-struct-fields. Amends 0025 (translator lifetimes: decision 5's
rejections of functions, boxes, zero values, unset fields and fields that
both own and borrow), 0049 (per-field lifetimes: boxes hold positions) and
0008 (borrowing structs: where they may appear). Builds on 0003 (views),
0005 (interfaces), 0040 (Go-source mode, `//gbc:borrows` constructors).

## Motivation

The largest translator blocker of the standard-library survey and of the
ecosystem corpus is a Go struct whose slice or pointer field the
translator infers as a borrow (0025): ~650 diagnostics in 30+ standard
packages and 650 in 16 corpus packages (docs/ecosystem.md). The struct
then "cannot be passed to or returned from a function", "cannot be stored
in a box", "has a zero value", "leaves F unset" or "both owns and borrows"
its field. The human chose the Rust answer (plan M68, "Decided
(2026-12-05, human review)"): lifetime elision for functions taking or
returning borrowing structs, with boxes and interface values carrying the
lifetime; maybe-owned (`Cow`) fields; definite initialization.

Sites read before deciding (Go 1.26.2, `go list -tags purego` files,
`gbc check` first-gate diagnostics; the measurements per task are in
progress/M68-owning-struct-fields.md):

| Package | Borrowing-struct diagnostics | What the sites are |
|---|---|---|
| `encoding/binary` | 6 | `d := &decoder{order: order, buf: make([]byte, size)}` and `&decoder{..., buf: buf[:size]}` in one function each, never escaping: a box only used through methods, one owning and one borrowing construction |
| `compress/flate` | 14 | `decompressor` points into itself (`f.hl = &f.h1`, `f.toRead = f.dict.readFlush()`), plus `&fixedHuffmanDecoder` (a global) and `var f decompressor` returned as `&f` (an `io.ReadCloser`) |
| `compress/lzw` | 6 | `Reader.toRead` re-sliced from `r.output[:]`, its own array (self-reference); `NewReader` returns an interface |
| `encoding/csv` | 7 | `Reader.lastRecord = record` where `record` is returned too (Go aliasing), and `NewReader` leaves the other slice fields unset (nil) |
| `encoding/base32`, `encoding/ascii85` | 2 each | `d.out = d.outbuf[0:n]`: a slice into the struct's own array (self-reference), the decoder returned as an `io.Reader` |
| `image` | 76 | `NewRGBA` stores `make(...)` in `Pix` and `SubImage` stores `p.Pix[i:]`, returned as `&RGBA{...}` in an `Image` interface (12 image types × 6 sites) |
| corpus (`yaml.v3`, `x/mod/modfile`, `blackfriday`, `mapstructure`, `btree`, `logfmt`, `toml`, `md2man`) | 650 | 374 "literal leaves F unset" (nil slice fields in literals: `yaml_event_t`'s comments), 310 "passed to or returned from a function", 33+7 "both owns and borrows", 29 interfaces, 20 slices (linked nodes: M74) |

Three shapes are not this plan's: a field pointing into **its own
struct** (flate, lzw, base32, ascii85: no lifetime can name the struct
itself, in Rust either; Rust code keeps an index instead), linked nodes
(`blackfriday.Node`, `btree`: M74), and `math/big`'s and `go/types`'
classes (M73, M78; plan "Decided").

## Decisions

All rules are translator inference whose output is ordinary GBC that the
type and borrow checkers verify; a translation that does not check is
reported as the checker's error at the Go line (0025 invariant). No
existing rejection of the checker is weakened. Decisions 4b, 5 and 6 add
GBC forms (checked by the checker in GBC syntax first).

1. **Empty views (Rust's `&[]`).** A borrowing *view* field
   (`view[T, a]`, 0025) left unset in a literal, or in a `var s S`
   declaration, is the empty view: a view of a zero-length package-level
   array the translator declares (`var gbcNone_T [0]T`, one per element
   type, in first-use order), which borrows nothing and so is valid for
   every lifetime. Go's nil slice and the empty view agree on `len`,
   `cap`, indexing, ranging and slicing; the differences are already
   rejected (`s.f == nil`, 0025 decision 5) or make the field owning
   (`s.f = append(s.f, ...)`, decision 4). `mutview`, `ref` and `mut`
   fields have no empty value (a global cannot be lent mutably; a
   reference is never nil) and stay rejected when unset, unless decision 2
   applies.

2. **Definite initialization.** A borrowing struct declared empty, `var s
   S`, whose fields without an empty value (decision 1) are each assigned
   (`s.f = e`) in the statements that immediately follow the declaration,
   before any other use of `s` and with no `e` mentioning `s`, is built
   from those assignments: the run of field assignments becomes one
   literal `s := S{f: e, ...}` at the place of the run (the declaration
   goes; the `e` are evaluated in source order, as before). Fields not
   assigned in the run are zero (or empty views). Anything else (a use of
   `s`, a method call, a branch, before the last such field is set)
   keeps the rejection, now naming the field that is unset at the first
   use. Rust has no field-by-field initialization either; this is the
   translator's equivalent of `let s = S { ... }`.

3. **Borrowing structs across functions (lifetime elision).**
   * **Parameters.** A parameter of type `*S` (S a borrowing struct)
     becomes `ref[S]` or `mut[S]` by the mode inference receivers already
     use; a parameter of type `S` stays `S` (Copy when its borrowing
     fields are all shared, otherwise moved; Go's copies of a value with a
     `mut` field stay rejected, 0025). Lifetimes are elided: each is
     distinct (0008), so the callee may read, reborrow and write the
     struct's own data but not store another argument's data into it.
     The exception generalizes 0025 decision 2 from methods to
     functions: a slice or pointer parameter stored into a borrowing
     field of a `*S` parameter shares a named lifetime with it
     (`func reset[a lifetime](d mut[S[a]], b view[byte, a])`).
   * **Results.** A function whose result is `S`, or `*S` with every
     return an `&S{...}` literal or a local box `x := &S{...}`, returns `S` by value with elided lifetimes. 0008's elided
     result borrows from every reference-carrying argument: with one such
     argument, or for a method, that is Rust's elision rule 2/3 (the
     result borrows the one input, or the receiver, plus in GBC the other
     reference arguments, which only keeps more borrowed at the call
     site); with no such argument the result can hold only data that
     borrows nothing (empty views, globals), and anything else is the
     checker's "cannot return a value borrowing from local ..." at the Go
     line. Slice and pointer parameters stored into the result's
     borrowing fields become `view`/`mutview`/`ref`/`mut` (as for
     `//gbc:borrows` constructors, 0040).
   * **Callers of a `*S` result**, and **local boxes** `x := &S{...}`,
     hold a value in GBC where Go holds a pointer, so the value is kept
     in one variable used only as `x.f`, `x.M(...)`, passed to a `*S`
     parameter (lent: `&x`, `mut(x)`) or returned as the function's own
     `*S` result; any other use (a copy `y := x`, `*x`, storing it,
     comparing it) is rejected with the constructor message of 0040,
     because a GBC copy would not share Go's state.
   * Methods keep 0025 decision 2: a method result built from the
     receiver's borrowing fields only takes the struct's lifetime
     (`func (p ref[RGBA[a]]) Sub(...) RGBA[a]`), so it borrows the data,
     not the receiver.

4. **Maybe-owned fields (Rust's `Cow`).** A borrowing field stored both
   owned data (`make`, `append`, a literal, an owned variable that is
   dead afterwards) and borrowed data:
   * **a. Statically, first.** When every owning store is a construction
     (a literal, or decision 2's run) of a struct value that does not
     leave its function (a local or a decision-3 local box, not returned,
     stored or put in an interface), the owned value is hoisted into a
     local declared just before (`x_buf := make([]byte, n)`) and the
     field borrows it (`buf: mut(x_buf[:])`). No run-time state; the
     checker proves the local outlives the struct (it does: same scope,
     declared first).
   * **b. At run time otherwise.** The field becomes `maybe[T, a]` (read
     only) or `mutmaybe[T, a]` (written through), a new GBC slice type:
     owned (`[]T`, moved in) or borrowed (`view[T, a]` / `mutview[T,
     a]`), with the struct's lifetime `a` bounding the borrowed state.
     Representation: a slice header plus an ownership bit. Semantics:
     - converts from `[]T` (owned, moved in), from `view[T, a]` to
       `maybe`, from `mutview[T, a]` to `mutmaybe` (borrowed);
     - reads, `len`, indexing, ranging and re-slicing (`s.f = s.f[n:]`)
       work in both states; re-slicing keeps the state, and the owned
       state remembers its allocation so the destructor frees it;
     - **writes**: through `mutmaybe` only, in both states (the owned
       slice is the field's own; the borrowed one is an exclusive
       `mutview`, so a write never reaches shared data); `maybe` is
       read-only, a write through it is a type error;
     - **a value read from the field** (`v := s.f`, `s.f[i:j]`, an
       argument) is a reborrow of the field's place: it borrows `s` (the
       owned state lives there) as well as what lifetime `a` borrows, so
       the field cannot be reassigned or `s` moved while `v` lives;
     - **assignment** drops the old value (frees it only if owned);
     - **no move-out**: there is no operation taking the owned `[]T` out
       of a maybe field (Go has no such operation either; it copies the
       header). A Go `return s.f` with a `[]T` result is translated by
       the existing result rules (an elided view, or rejected);
     - **destruction** frees the storage only in the owned state;
     - not Copy (the owned state owns); Send and Sync as its borrowed view; a struct
       with such a field is move-only, and Go copies of it are rejected
       as for `mut` fields (0025).
   The translator never picks a maybe field when 4a applies, and never
   introduces a clone for it.

5. **Boxes carrying the lifetime (Rust's `Box<S<'a>>`).** `*S[a]`, a box
   of a borrowing struct, is allowed where `S[a]` is (locals, parameters,
   results, fields of borrowing structs naming the lifetime) and nowhere
   `S[a]` is not (slices, arrays, maps, channels, owned interfaces of
   decision 6's lifetime-free kind, globals, owning closures). A box holds
   its contents' loans, one set per lifetime position (0049); dropping it
   is a use of them when `S` has `Drop` (0008). The translator emits it
   where decision 3's by-value rules do not fit: an `&S{...}` stored into
   a `*S` field of another borrowing struct, or a `*S` result copied by
   callers (pointer moves are GBC moves).

6. **Interface values carrying the lifetime (Rust's `Box<dyn I + 'a>`).**
   `I[a]` for a non-generic interface `I` is an owned interface value
   whose dynamic value may borrow for `a`; it is made from a box of a
   borrowing struct (`var r io.Reader[a] = &decoder{...}`) or another
   `I[a]`, holds its value's loans, and is allowed where borrowing structs
   are (locals, parameters, results, fields of borrowing structs). A
   lifetime-free `I` never holds an `I[a]` ("cannot convert I[a] to I: its
   value borrows for a"). A type assertion `x.(*S)` on an `I[a]` lends
   `ref[S[a, ...]]` (every position of `S` is `a`, so `I[a]` accepts only
   values whose positions are all `a`). The translator emits `I[a]` for a
   function result or variable of interface type that receives a
   borrowing struct (`SubImage(r) Image` becomes `SubImage(r) Image[_]`,
   the elided form `I[_]` borrowing the receiver: the sub-image's pixels
   are a maybe field, T4 notes). Its destruction uses its loans (the
   dynamic type may have a `Drop`; T7 notes).

## Accepted examples

```go
// Go                                            // gbc translate (GBC)
type decoder struct{ order ByteOrder; buf []byte; offset int }

func Read(r io.Reader, order ByteOrder, size int) { // decision 4a, 3
	d := &decoder{order: order, buf: make([]byte, size)}
	io.ReadFull(r, d.buf)                        // d_buf := make([]byte, size)
	d.value()                                    // d := decoder{order: order, buf: mut(d_buf[:])}
}
func Decode(buf []byte, order ByteOrder) {
	d := &decoder{order: order, buf: buf[:4]}    // d := decoder{order: order, buf: buf[:4]}
	d.value()
}

type event struct{ anchor, tag, value []byte; kind int }
e := event{kind: 1, value: tok.value[2:]}       // decision 1: anchor: gbcNone_byte[:], tag: gbcNone_byte[:]

var c cursor                                     // decision 2
c.src = &cfg                                     // c := cursor{src: &cfg, pos: 0}
c.pos = 0
use(&c)

func newCursor(src []byte) *cursor { return &cursor{src: src[1:]} } // func newCursor(src view[byte]) cursor
func advance(c *cursor, n int) { c.pos += n }   // func advance(c mut[cursor], n int)
c := newCursor(buf); advance(c, 2)               // c := newCursor(buf[:]); advance(mut(c), 2)

func NewRGBA(n int) *RGBA { return &RGBA{Pix: make([]uint8, n)} } // decision 4b: Pix mutmaybe[uint8, a]
func (p *RGBA) Sub(i int) Image { return &RGBA{Pix: p.Pix[i:]} }  // decision 6: an interface result borrowing p (Pix may be owned by p, T4 notes)
```

## Rejected examples

```go
var c cursor
c.advance()            // CANNOT: cursor has no zero value: c.src is unset at its first use (set every borrowed field right after var c)

e := event{kind: 1}    // a mutview field left unset: CANNOT (no empty mutable view)
func bad() *cursor { b := []byte("x"); return &cursor{src: b[:]} } // error[lifetime] at the Go line: the result borrows local b

c := newCursor(buf)
d := c                  // CANNOT: newCursor returns a cursor by value in GBC: keep it in one variable
```

GBC syntax (decisions 4b, 5, 6):

```go
func (s mut[S[a]]) bad() { s.f[0] = 1 }         // f maybe[byte, a]: error[mutability]: cannot assign to s.f[_]: s.f is a read-only maybe[byte, a] (declare the field mutmaybe)
func (s ref[S[a]]) pix() view[byte, a] { return s.f[:] } // error[lifetime]: the view borrows s (the owned state lives there), not only a
v := s.f; s.f = make([]byte, 1); use(v)         // error[borrow]: cannot assign to s.f because it is borrowed
xs := []*S{}; xs = append(xs, &S{...})          // error: borrowing structs cannot be stored in a slice (boxes too)
var g io.Reader = r                              // r io.Reader[a]: error[type]: cannot convert io.Reader[a] to io.Reader: its value borrows for a
```

## Ownership invariants

* Every translation is checked GBC: inference never makes the checker
  accept more; where the translator's guess is wrong the program is
  rejected (by the checker at the Go line, or by a precise `CANNOT`).
* Empty views borrow nothing and are never written (a zero-length view
  has no element to write; `mutview` fields get no empty value).
* Decision 2 builds the struct once, with every borrowed field set; no
  uninitialized borrow is observable.
* A maybe field frees exactly its owned storage, once (moving in
  transfers ownership; assignment and destruction free only owned
  storage; there is no move-out, and the type is not Copy). Its borrowed
  state is bounded by the struct's lifetime; a value read from it borrows
  the field, so the owned state cannot be freed under a reader. Writes
  never reach data another reference can read (`mutmaybe`'s borrowed
  state is exclusive; `maybe` is read-only).
* A box or `I[a]` holding borrowed data holds its loans like the struct
  would, and can only be where the struct can be; no lifetime-free
  container (slice, map, global, owned interface, owning closure,
  channel) can hold it.

## Compatibility impact

* Language: new GBC types `maybe[T, a]`, `mutmaybe[T, a]` (decision 4b),
  `*S[a]` boxes (5) and `I[a]` interface values (6). Programs accepted
  before stay accepted; nothing is rejected that was accepted.
* Translator: programs rejected before translate; no clones or `rc` are
  introduced by these rules. A Go program that compares a borrowed view
  field with nil, or copies a struct returned by value, stays rejected.
* `gbc translate` output changes for structs that were rejected before
  only.

## Unresolved questions

* **Self-referential fields** (flate, lzw, base32, ascii85: a field
  pointing into the struct's own array or field). Not expressible with a
  lifetime; the Rust-style answer is an index rewrite (`out` becomes an
  offset range into `outbuf`): slice fields decided by the amendment
  below (decision 7); pointer fields to sibling fields still open (T11).
* Field-by-field initialization across branches (decision 2 needs a
  straight run).
* Narrowing an elided borrowing-struct result to the parameters its
  fields come from (as 0025 decision 3 does for references), if call
  sites need it.
* Aliasing stores (`csv`'s `r.lastRecord = record` with `record`
  returned too, `yaml`'s `anchor: token.value`): Go shares the array;
  GBC needs a clone (`//gbc:clone`) or a move where the source is dead.
  Unchanged here.

## Implementation notes (M68 T1)

* `internal/translate/zerofields.go`: `analyzeBorrowing` records unset
  fields and `var s S` declarations on the struct instead of rejecting;
  `planZeroFields` decides them once field modes are known (after
  `planFieldWrites`). The empty array is declared per field after the
  struct, `var gbcNone_S_f [0]T`; only for non-generic structs of the
  package the literal is in (the array is unexported).
* Decision 2's run: assignments `s.f = e` right after the declaration,
  one field each, no `e` mentioning `s`, until every field without an
  empty value is set; the declaration is deleted and the run is rewritten
  around the right-hand sides (`s := S{f: e, g: e2, ...}`), so their own
  edits are kept. A `var` with several names or at package level keeps
  the old rejection ("has a zero value here").
* A struct rejected for another reason still reports its unset and
  zero-value sites for the fields that were stored borrowed data.

## Implementation notes (M68 T2)

* `internal/translate/boxlocals.go`: `analyzeBorrowing` accepts a
  borrowing struct as a declared function's parameter, as its single `S`
  result, and as a `*S` result whose every return is `&S{...}` or a local
  box (`ptrResultOK`); `&S{...}` is accepted as `x := &S{...}` or such a
  return. `planValueVars` (after the borrowing structs are decided)
  records the value-result functions, the local boxes and the variables
  receiving value results, and checks each use: `x.f`, `x.M()`, `*x` (a
  copy, only for a Copy `S`), an argument for a `*S` parameter, or
  `return x` from a value-result function of the same `S`; a value
  result itself may be kept (`v := f()`), returned, selected from or
  discarded.
* A value-result function whose returns are all literals becomes an
  inferred constructor (`borrowCtor.inferred`): `func f[a lifetime](p
  view[T, a], ...) S[a]`, its parameters stored into the literals taking
  `a`, unless a parameter is named like the lifetime (then the result is
  elided). Other value-result functions return `S` with elided lifetimes.
  Inferred constructors do not decide whether the struct borrows (they
  are registered after the decision) and their callers are checked by
  `planValueVars`, not by 0040's constructor rule.
* Non-receiver parameters are written with elided lifetimes
  (`t.elideLifes` in `genFields`), except a `*S` parameter a slice or
  pointer parameter is stored into (`p.f = q`, `p.f = q[i:]`): the
  function declares `S`'s lifetime and both name it (`func reset[a
  lifetime](c mut[cursor[a]], src view[byte, a])`, `planLifeParams`).
* Found while measuring: a field of a borrowing struct that is only ever
  stored owned data stays owned (0025 decision 1 said so, but every slice
  and pointer field of the struct used to become a borrow, so `r.out =
  append(r.out, ...)` failed as "append to a view"); a struct declared
  from another struct type (`type decoder coder`) that stores borrowed
  data is rejected with its own message instead of crashing the
  translator ("is declared from another type ...; a borrowing struct
  needs its own field list").

## Implementation notes (M68 T3)

* `internal/translate/hoiststores.go`: an owning store (`make`, a
  literal, `new`, `&T{...}`) into a field of a borrowing struct is
  hoisted when it is an element of a literal that initializes a local
  (`x := S{...}`, `x := &S{...}`) whose every use is `x.f`, `x.M()` or a
  call argument outside closures, `go` and `defer`, the value calls
  nothing but `make`/`new`/`len`/`cap` and conversions, and the elements
  before it call nothing (hoisting evaluates the value first). It is
  hoisted only when the field also stores borrowed data; otherwise the
  field stays owned. The temporary is declared before the statement,
  in the same block as `x`: `_t1 := make([]byte, n); d := decoder{buf:
  mut(_t1[:])}`. The checker verifies that `x` does not outlive it.
* A parameter stored into a mutview or mut field of a literal is borrowed
  mutably (a field written through at one construction is a mutview at
  all of them): `func decode(buf mutview[byte], n int)`.
* `type S T`, T a non-generic struct of S's file without embedded fields,
  with no conversion between S and T (or their pointers) written in the
  package, is written with T's field list (`type encoder[a lifetime]
  struct { buf mutview[byte, a]; offset int }`); otherwise the T2
  rejection stands.

## Implementation notes (M68 T4)

* Types (`internal/types`): kinds `Maybe`, `MutMaybe` (`Elem`, `Life`),
  spelled `maybe[T, a]` / `mutmaybe[T, a]` and resolved only as the
  whole type of a field of a borrowing struct (`maybeType`, through
  `checker.maybeField`); the lifetime is required and the element type
  may neither hold references nor need destruction (the owned state
  frees its allocation, not its elements; a re-sliced owned state could
  not tell which elements are live). Borrows, needs drop, is zeroable
  (the zero value is the owned empty slice), not Copy, not cloneable.
* Conversions (`Coercible`): `[]T` and `mutview[T]` into either kind,
  `view[T]` into `maybe` only; out of a field, `maybe`/`mutmaybe` to
  `view[T]` and `mutmaybe` to `mutview[T]` (a reborrow of the field's
  place, `SliceRef` in the IR). A variable initialized from a maybe
  field (`v := s.f`) is a `view[T]`. `s.f[i]`, `s.f[i:j]`, `len`,
  `range` work as on a slice; `cap`, `append`, `&s.f`, `mut(s.f)` and
  calling `maybe(...)` are rejected. `s.f = s.f[lo:hi]` (the same path
  of variables, selectors and `*`, recorded in `Info.MaybeReslices`)
  is an in-place re-slice keeping the state; three-index slices are
  rejected.
* IR: the conversion into a field is `Builtin{Name: "maybe"}` (its
  operand moved for a slice, copied or moved for a view: the loans flow
  into the struct as for a view field); the re-slice is an `Assign` of
  `Builtin{Name: "reslice", Args: [read s.f, lo, hi?]}` to `s.f`, a
  write of the field for the borrow checker (rejected while a value
  read from it lives or through a shared reference).
* Borrow checker: a `maybe` field's elements are read-only
  (`checkMutable`: writes, mutable borrows and takes through a
  `ProjIndex` on a `maybe`, and mutable borrows of the field); no move
  or take out of a field of either kind (a temporary holding a converted
  value may move into its field). Everything else is the existing
  analysis: a view of the field is a loan on the field's place that
  also inherits the struct's loans (`rootLoans`), so the field cannot be
  reassigned, re-sliced or the struct moved while it lives, and a
  method's view of a field borrows the receiver, not only `a` (so
  decision 3's last bullet holds for view fields only: a method result
  built from a maybe field has an elided lifetime).
* Codegen: `struct { T *ptr; int64_t len; T *own; }`, `own` the
  allocation when owned and `NULL` when borrowed; the destructor frees
  `own`; re-slicing moves `ptr`/`len` with the slice bounds check.
* Fixtures: `gbcsyntax/run/maybe_fields.go` (both states, re-slicing,
  reassignment, early exit, panic, leak-checked, golden equal to the
  equivalent Go program's), `gbcsyntax/fail/maybe_fields.go` and
  `maybe_fields_types.go`, three cases in `adversarial_gbc.go`.

## Implementation notes (M68 T5)

* `internal/translate/maybefields.go`: after hoisting (4a), a slice
  field that still has owning stores and borrowed stores becomes a maybe
  field (`borrowStruct.maybe`) when `maybeFieldOK`: the struct has its
  own, non-generic field list, the field is declared alone, its
  elements are booleans or numbers (or arrays of them: nothing GBC
  destroys or borrows), and no owning store is an `append`. The field is
  `mutmaybe[T, a]` when written through (the existing field-write
  inference), else `maybe[T, a]`.
* Owning stores: `make`, literals, and, for a literal returned by its
  function, a local initialized by `make` or a literal whose last use
  is the store (`returnedFreshLocal`: such a local was a neutral store
  before, and borrowing it cannot outlive the function). They move in
  unchanged; borrowed stores become views as for view fields
  (`adaptMaybeStore`).
* A method result derived from a maybe field has an elided lifetime
  (`lifeResult.elided`): it borrows the receiver, where the owned state
  lives (T4 notes).
* A copy of a struct with a maybe field is rejected like one with a
  `mut` field ("may own the array of its field f ... and cannot be
  copied"); everything else is the checker's: a sub-image keeps its
  parent borrowed, a slice read from the field keeps the struct borrowed
  (`testdata/fail/struct_maybe.go`).
* Fixtures: `translate/struct_maybe.go` (output equals `go run`,
  leak-free), `translate/fail/struct_maybe.go`; `fail/borrowing.go` and
  `suggest/stored.go` now use `[]string` fields so they still show the
  "both owns and borrows" rejection and its `//gbc:clone` suggestion.

## Implementation notes (M68 T6)

* Types: `*S[a]` (S a non-generic borrowing struct) is allowed where
  `S[a]` is: locals, parameters, results and fields of borrowing structs
  (which must name its lifetimes, `*S[a]`). Slices, maps, channels,
  globals, type arguments and owning closures reject it as they reject
  `S`; converting it to a lifetime-free interface is rejected ("its value
  borrows, and an owned interface value cannot hold borrowed data", the
  `I[a]` values of decision 6 are T7). `types.Borrows` and
  `types.Lifetimes` look through boxes. Generic borrowing structs are not
  boxed yet.
* Borrow checker: a box holds **one** loan set, the union of its
  struct's positions (a box of `S[a, b]` is treated as borrowing from
  both a and b). This is sound and less precise than 0049's per-position
  sets: a function taking `*S[a, b]` cannot return data of `b` alone
  (rejected as borrowing from a). Per-position sets for boxes are left
  open.
* Translator (`internal/translate/boxfields.go`): a `*S` field of a
  non-generic struct P with its own field list, declared alone, that
  every literal of P sets to a new `&S{...}` and nothing assigns (no
  `p.f = ...`, `&p.f`, `var p P`), S non-generic with one lifetime,
  becomes `*S[a]` and P a borrowing struct `P[a]`, repeated until no
  change (a box of a promoted struct). Such P's constructors elide their
  lifetimes. A `*S` result copied by callers stays rejected (T2's
  "holds a S by value"); a method returning data of a box field's
  struct needs `//gbc:result`.
* Fixtures: `gbcsyntax/run/borrow_boxes.go` (local, moved, parameter,
  field, early exit, panic; equals Go), `gbcsyntax/fail/borrow_boxes.go`
  and `borrow_boxes_types.go`, two adversarial cases,
  `translate/struct_boxes.go`, `translate/fail/struct_boxes.go`,
  `fail/struct_boxes.go`.

## Implementation notes (M68 T7)

* Types: `I[a]` and `I[_]` (elided) for a named, non-generic,
  non-constraint interface `I` (`io.Reader[a]`, `any[a]`, `error[a]`):
  the interface type with `LifeIface` set and `Life` the lifetime
  (`types.IfaceLife`). It is not identical to `I` (`Identical` compares
  the mark, so `ref[I[a]]`, `mut[I[a]]` and `I` never unify), borrows,
  has one lifetime position, is not cloneable and is allowed where a
  borrowing struct is: locals, parameters, results, fields of
  borrowing structs (which must name the lifetime). Containers, globals,
  channels, type arguments and owning closures reject it through the
  existing `Borrows`/`containsRef` checks. Conversions into `I[a]`: a
  box of a borrowing struct (`*S[b]`, the dynamic value), a lifetime-free
  box or value, another `I[b]` or a lifetime-free `I`; out of it only to
  another interface carrying a lifetime. `I[a]` to `I` is "cannot convert
  r (type I[a]) to I in ...: its value borrows for a"; a box of a
  borrowing struct to `I` names the `I[a]` form. Lending it as `ref[J]` /
  `mut[J]` lends its dynamic value, as for any value (0051). Method calls
  are unchanged (interface methods cannot name lifetimes in parameters,
  so a call cannot store data into the value; results borrow the value).
* Type assertions and type switches on an `I[a]` lend `ref[S[a, ...,
  a]]` (`mut[...]` through a `mut[I[a]]`): every lifetime position of
  `S` is `a`. Sound because borrowing structs are covariant in their
  lifetimes (their reference fields point to data without references,
  0008), so the `S[b, ...]` converted into `I[a]` is an `S[a, ...]`; the
  lent reference borrows the interface value (it cannot be replaced or
  dropped while the reference lives).
* Borrow checker: no new rule beyond the type's loan set, except
  destruction. An `I[a]`'s destruction is a use of its loans
  (`HasUserDrop`): its dynamic type may have a `Drop` reading the
  borrowed data (Rust's drop check of `Box<dyn I + 'a>`), so the data
  stays borrowed to the end of the value's scope, not only to its last
  use. Found while writing the adversarial cases: a box `*S[a]` (T6) was
  not a use at its destruction either, although S's `Drop` reads its
  views (`HasUserDrop` did not look through boxes): a use after free
  (`boxDropUAF` in `adversarial_gbc.go`), fixed. The borrow note names
  the destruction ("borrow later used when r is destroyed here").
* Translator (`internal/translate/ifaceresults.go`): a declared
  function whose single result is a named interface and that returns
  `&S{...}` of a borrowing struct returns `I[_]` (the receiver and every
  reference argument stay borrowed, 0008); a local `var x I = &S{...}`
  is declared `I[_]`. Those boxes are no longer "stored in a box"; every
  other box of a borrowing struct in an interface (an argument, a
  later assignment, one of several results, a function literal's
  result) keeps its rejection, and whatever a caller does with an `I[_]`
  result is the checker's (a lifetime-free interface variable or
  parameter rejects it at the Go line). An unset maybe field in a
  literal is its zero value (owned, empty: `return &RGBA{}`).
* Not done: a value of a borrowing struct converted to `I[a]` without a
  box (rejected, as before); passing a borrowing struct held by value
  (decision 3) to a `ref[I]` parameter in translations; per-type drop
  information that would end an `I[a]`'s borrow at its last use when no
  dynamic type has a `Drop`.
* Fixtures: `gbcsyntax/run/iface_lifes.go` (made from boxes and from a
  lifetime-free value, method calls, lending, assertions and a type
  switch, a parameter, a field, early exit, panic; equals the Go
  program), `gbcsyntax/fail/iface_lifes.go` and `iface_lifes_types.go`,
  four `adversarial_gbc` cases (two drop uses, an assertion outliving
  the value, an escape through a parameter's field),
  `translate/struct_ifaces.go` (image's `SubImage` shape, a constructor
  returning an interface, a local), `translate/fail/struct_ifaces.go`,
  `fail/struct_ifaces.go`, `fail/struct_ifaces_borrow.go`.

## Amendment (2026-12-05, delegated): self-referential fields as offsets (decision 7)

Approved under the human's delegation from the plan change request of
M68 (progress, "Plan change requests"); tasks T9-T11. Status: accepted,
implemented (M68 T9; implementation notes below).

A field pointing into **its own struct** has no lifetime (Rust neither:
a struct cannot borrow itself; Rust code keeps an index). The surveyed
sites are all of one shape: `encoding/base32` and `encoding/ascii85`
`d.out = d.outbuf[0:n]`, then `d.out = d.out[k:]`, `len(d.out)`,
`copy(p, d.out)`; `compress/lzw` `r.toRead = r.output[:r.o]`, then
`r.toRead = r.toRead[n:]`; `compress/flate` `f.toRead =
f.dict.readFlush()` (a slice of a field's array, through a method) and
`f.hl = &f.h1` (a pointer to a sibling field; also assigned a global and
nil).

7. **Slice fields into the struct's own array become offsets.** A slice
   field `f` of a struct `S` whose every store is a sub-slice of an
   array field `g` of the same struct value (`s.f = s.g[lo:hi]`, `s.f =
   s.f[lo:hi]`, `s.f = nil` / unset: empty) and that is never appended
   to, stored elsewhere by itself (`x := s.f` kept beyond a statement,
   a field of another struct, a result) or compared with nil, is
   translated to two `int` fields (`f_lo`, `f_hi`, offsets into `g`):
   `len(s.f)` is `s.f_hi - s.f_lo`; `s.f[i]` is `s.g[s.f_lo:s.f_hi][i]`
   (the bounds check of the view keeps Go's panic); `s.f[i:j]` and an
   argument `s.f` are the view `s.g[s.f_lo:s.f_hi]` (re-sliced); `s.f =
   s.f[i:j]` updates the offsets after checking `i <= j <= len`;
   `range s.f` ranges over the view. The output is owned GBC without
   references: the type and borrow checkers verify it like any other
   code (the views are temporaries borrowing `s`), so the rule adds no
   ownership rule and cannot weaken a rejection; a translation whose
   behaviour could differ from Go's (an append, an escaping copy of the
   header, a three-index slice, a store from another struct's array)
   keeps the current rejection.

   Pointer fields to sibling fields (`f.hl = &f.h1` / `&f.h2`) as an
   index are left to T11, which decides them only if every store is a
   sibling field of the same struct (flate's also stores a global
   `&fixedHuffmanDecoder` and nil: then it stays rejected unless a
   sound form is designed; decision needed, recorded then).

Accepted (Go, base32's shape):

```go
type decoder struct { out []byte; outbuf [640]byte }
func (d *decoder) fill(n int) { d.out = d.outbuf[0:n] }      // d.out_lo, d.out_hi = 0, n (checked)
func (d *decoder) read(p []byte) int {
	n := copy(p, d.out)                                     // copy(p, d.outbuf[d.out_lo:d.out_hi])
	d.out = d.out[n:]                                       // d.out_lo += n (checked)
	return n
}
```

Rejected (keep the borrowing-struct diagnostics): `d.out =
append(d.out, b)`; `x := d.out` used after `d.out` or `d.outbuf`
changes; `d.out = other.outbuf[:n]`; `d.out = d.outbuf[0:n:n]`.

## Implementation notes (M68 T9)

* `internal/translate/offsetfields.go`: the rewrite is a **Go-to-Go**
  source rewrite done right after type checking, before anything is
  planned (and before `//gbc:unsupported` bodies are stripped, so every
  use is rewritten); the rewritten sources are parsed and type-checked
  again and translated as any Go input, so the rest of the translator
  and the GBC checkers never see the slice field. If the rewritten
  sources did not type-check (a translator bug), the original ones are
  translated. Line numbers are unchanged; diagnostics, the lowered
  files' position maps (`Lowered`, the lowering cache) and divergences
  are mapped back to the original sources (text inside a rewritten
  range maps to its start).
* A candidate is an unexported slice field (`[]T` written as a slice
  type, not a named slice type) declared alone and untagged in a
  non-generic struct with its own field list, where `f_lo`/`f_hi` are
  free. It is rewritten when every use `x.f` (`x` a variable, a field
  of one or a dereference: evaluated without effects, since the
  rewrite repeats it) is one of: `x.f = x.g[lo:hi]` (g an array field
  of the same struct, the same for every store, `x` the same value;
  `lo` without calls but `len`/`cap`/conversions, as it is evaluated
  twice), `x.f = x.f[i:]`, `x.f = nil`, `len(x.f)`, `x.f[i]` (read,
  written, `&`), `x.f[i:]`, an argument of a call (`copy` on either
  side, `append(dst, x.f...)`), or a `range` expression. Rewritten:
  `x.f_lo, x.f_hi = lo, lo+len(x.g[lo:hi])`; `x.f_lo = x.f_hi -
  len(x.g[x.f_lo:x.f_hi][i:])`; `x.f_lo, x.f_hi = 0, 0`; `(x.f_hi -
  x.f_lo)`; the view `x.g[x.f_lo:x.f_hi]`. Each slice expression keeps
  Go's bounds check and panic, raised before the offsets change.
* Kept a slice (its rejection unchanged): `append(x.f, ...)`, `cap`, a
  nil comparison, `x.f[i:j]` with a high bound (Go allows it up to the
  capacity, beyond the length the offsets keep), a three-index slice,
  the header assigned, returned or put in a literal (`y := x.f`), a
  store from another value's array or of anything else, a literal
  setting f, a positional literal of S, a promoted selection, and any
  copy of an S value (`*p` as a value, an S argument or result, a value
  receiver, S inside another type by value: Go's copy of f keeps
  pointing into the original's array).
* The views of the array borrow the struct for the expression: a call
  writing the struct while one is passed (`x.put(x.f)`) or ranged over
  (`for _, c := range x.f { x.fill() }`) is the checker's "cannot borrow
  *x as mutable" at the Go line (`translate/fail/struct_offsets_check.go`).
* Found on the way, general: a sub-slice written in place
  (`xs[a:b][i] = v`, `xs[a:b][i]++`, `&xs[a:b][i]`) was "cannot assign
  to temporary value: temporary value is a shared view"; it is now
  `mut(xs[a:b])` (`planWrittenSubs`, splits.go), which the views of
  written offset fields need.
* Fixtures: `translate/struct_offsets.go` (base32's and lzw's shapes,
  out-of-range stores, re-slices and indexes recovered as in Go, a
  sub-slice written in place; output equals `go run`, leak-free),
  `translate/fail/struct_offsets.go` (append, nil comparison),
  `struct_offsets_check.go` (a kept header, another value's array, a
  copy, a high bound, two aliasing calls),
  `struct_offsets_slice3.go` (three-index slice).

## Outcome of M68 T11 (pointer fields to sibling fields)

Not decided: no translator form is both clearly sound and useful for
`compress/flate`, the only surveyed site, so pointer fields keep their
borrowing-struct rejections. `decompressor.hl`/`hd` are assigned
`&f.h1`/`&f.h2`, a package-level table written once under a
`sync.Once`, and nil, and are used only as `f.huffSym(f.hl)`, where
`huffSym` writes `f` while reading the table: a selector tag for
sibling-only stores would be sound (a rewrite like decision 7's) but
does not cover flate, whose call aliases `*f` mutably with `f.h1` anyway
(Rust rejects it too); nil needs an option type or a behaviour change;
a global target needs a rule for globals frozen after initialization.
The options are recorded as "decision needed (soundness)" in
progress/M68-owning-struct-fields.md (Blockers); the recommendation is a
GBC port of flate in `stdlib/gosrc` (an enum, an immutable fixed table,
the bit reader split from the tables), with no translator rule.
