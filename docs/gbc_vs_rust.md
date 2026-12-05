# GBC compared with Rust

GBC uses the same core model as Rust (one owner per value, shared or
exclusive borrows, deterministic destruction, no garbage collector), but
you write Go: gbc infers owners and borrows from ordinary Go code, and
`//gbc:` directive comments state what it cannot infer
(`docs/directives.md`). Under the Go surface is a much smaller type
system than Rust's. Most of the differences come from that trade.

The GBC types named below (`ref[T]`, `mut[T]`, `view[T]`, `rc[T]`, ...)
are what gbc infers, as `gbc translate` and `-explain` print them. They
are written by hand only in the escape-hatch dialect (`docs/gbc-syntax.md`).
Both layers are mapped to Rust below: "Directives in Rust terms" and
"The escape-hatch dialect in Rust terms".

## Where it matches Rust

| Concept | Rust | GBC (Go source) |
|---|---|---|
| Moves | non-`Copy` values move | slices, maps and pointers move on assignment and argument passing; strings and structs of plain values are copied where Go copies them (`//gbc:move` makes a statement move them) |
| Shared / exclusive borrows | `&T` / `&mut T` | pointer parameters, receivers and `&x`: inferred shared (`ref[T]`) when only read, exclusive (`mut[T]`) when written |
| Borrow checking | non-lexical lifetimes (NLL) | NLL-style checker on a control-flow IR, including two-phase borrows for arguments |
| Lifetime annotations | `'a`, `&'a T`, structs holding borrows | inferred; `//gbc:borrows` makes a struct a borrowing struct, `//gbc:result borrows(x)` says which arguments a result borrows (`0008-lifetimes.md`, `0025-translator-lifetimes.md`) |
| Slices | `&[T]` / `&mut [T]` | sub-slices and slice parameters are views, `view[T]` / `mutview[T]` (`0003-slice-views.md`) |
| Destruction | `Drop`, reverse declaration order | a `Drop` method marked `//gbc:drop` (or `Close` marked `//gbc:closer`), run on every exit path |
| Panics | unwind or abort | unwind (with `recover`) or `-panic=abort` (`0009-panics.md`) |
| Shared ownership | `Rc` / `Arc` / `Weak` / `RefCell` | `//gbc:shared` (`rc[cell[T]]`), `//gbc:shared sync` (`arc[mutex[T]]`), `//gbc:weak`; the borrow flag is checked at run time (`0012-shared-ownership.md`) |
| Locks | `Mutex<T>` owns its data | a `sync.Mutex` or `sync.RWMutex` field owns the fields it guards (inferred from the lock regions, or `//gbc:guards`); the guard unlocks when dropped (`0011-sync.md`) |
| Thread safety | `Send` / `Sync` | the same idea, inferred from types (not user-declared traits) |
| Scoped threads | `thread::scope` | goroutines scoped by a `sync.WaitGroup` (`wg.Go`, or `wg.Add`/`go`/`wg.Done`) may borrow until `wg.Wait()` (`0010-concurrency.md`) |

## Directives in Rust terms

Where Rust writes an ownership decision in the type or the expression,
Go code states it with a `//gbc:` comment, and only where gbc cannot
infer it (`docs/directives.md`):

| Directive | Rust equivalent |
|---|---|
| `//gbc:param x=ref\|mut\|own`, `//gbc:recv ref\|mut` | choosing `&T`, `&mut T` or `T` in a signature (`&self`, `&mut self`) |
| `//gbc:result borrows(x)` | a lifetime tying the result to one argument: `fn f<'a>(x: &'a T, y: &U) -> &'a V` |
| `//gbc:borrows` on a struct | a struct with a lifetime: `struct Tok<'a> { rest: &'a [u8] }` |
| `//gbc:mut` on an interface method | a trait method taking `&mut self` |
| `//gbc:clone` on a statement | `.clone()` |
| `//gbc:take` on a statement | `std::mem::take` |
| `//gbc:move` on a statement | a move (Rust's default for non-`Copy` values) |
| `//gbc:shared` on a type | `Rc<RefCell<T>>` |
| `//gbc:shared sync` on a type | `Arc<Mutex<T>>` |
| `//gbc:weak` on a field | `Weak<RefCell<T>>` |
| `//gbc:guards f g` on a `sync.Mutex` field | `Mutex<struct { f, g }>`: the lock owns the data |
| `//gbc:drop`, `//gbc:closer` | `impl Drop` |
| `//gbc:unsupported "why"` | no equivalent: the function is not compiled, and reaching it is an error with the reason |

## The escape-hatch dialect in Rust terms

What no directive expresses is written in GBC syntax in a
`//go:build gbc` file beside a `//go:build !gbc` Go twin (format under
"Escape hatches" below; reference `docs/gbc-syntax.md`). Its forms are
close to Rust's:

| GBC syntax | Rust |
|---|---|
| `ref[T]`, `mut[T]` | `&T`, `&mut T` |
| `view[T]`, `mutview[T]` | `&[T]`, `&mut [T]` |
| `*T` (owning, nil-able box) | `Option<Box<T>>` |
| `ref[T, a]`, `func F[a lifetime](...)`, `type S[a lifetime] struct{...}` | `&'a T`, `fn f<'a>(...)`, `struct S<'a>` |
| `&x`, `mut(x)`, `s[a:b]`, `mut(s[a:b])` | `&x`, `&mut x`, `&s[a..b]`, `&mut s[a..b]` |
| `split(v, i)` | `split_at_mut(i)` |
| `clone(x)`, `take(x)` | `x.clone()`, `std::mem::take(&mut x)` |
| `func(P) R` (borrowing closure), `*func(P) R` made with `&func(...) {...}` (owning) | `&mut dyn FnMut(P) -> R`, `Box<dyn FnMut(P) -> R>` |
| `rc[T]`, `cell[T]`, `weak[T]`, `arc[T]` | `Rc<T>`, `RefCell<T>`, `Weak<T>`, `Arc<T>` |
| `mutex[T]`, `rwmutex[T]`, `g := m.Lock()` | `Mutex<T>`, `RwLock<T>`, a guard |
| `func (r ref[T]) M()`, `func (r mut[T]) M()`, `func (v T) M()` | `&self`, `&mut self`, `self` |
| `func (x mut[T]) Drop()` | `impl Drop for T` |
| `[T copyable]`, `[T any]` | `T: Copy`, an unbounded `T` (may own resources, moves) |
| `cloneable` (in an interface) | a `Clone` bound on a trait object |

Unlike Rust, there are no references as type arguments (`Vec<&'a T>`),
no `Option`/`Result` enums and no traits; a borrowing struct has one
lifetime unless `//gbc:borrows k v` names several (M55).

## Where it differs

### Syntax and familiarity

* GBC is Go: packages, `func`, methods, interfaces, `defer`, `go`,
  channels, `select`, `fmt`. Go code compiles as it is wherever single
  ownership can express it; directives cover the rest, and the files
  still build with `go`.
* Rust code doesn't carry over at all. That trade is the main point of
  the project: Rust's guarantees for Go code, without rewriting it.

### Type system (the biggest gap)

* **Generics without traits.** GBC has Go's type parameters
  (`0023-generics.md`), monomorphized like Rust's. Bounds are Go
  constraints (`any`, `comparable`, type sets, method sets) rather than
  traits, and gbc infers a `copyable` bound, close to Rust's `Copy`,
  for a type parameter whose values are copied. As in Rust, a generic
  body is checked once at its definition, and an unbounded `T` is
  treated as possibly owning resources (no implicit copies). Unlike
  Rust, type arguments must be owned types (no `Vec<&'a T>`
  equivalent), there are no associated types, generic methods or trait
  objects built from bounds, and generic code that borrows (lifetimes
  after the type parameters, `Iter[T any, a lifetime]`, like Rust's
  `Iter<'a, T>`; `0026-borrowing-generics.md`) can only be written in
  the escape-hatch dialect.
* **No traits.** Go interfaces with dynamic dispatch only, like Rust's
  `dyn Trait` but never static dispatch. An owned interface value holds
  a heap box. A method that mutates its receiver is a `mut` method of
  the interface (inferred, or `//gbc:mut` when the implementations are
  in other packages).
* **No enums with data, `Option` or `Result`.** Errors are Go-style
  `error` values; absence is a `nil` pointer or zero value. A borrowed
  reference can never be nil, so a nil-able borrow is awkward to
  express (a function returning `&xs[i]` or `nil` is lowered to an index
  and a `bool`).
* **No macros, no pattern matching** beyond Go's `switch` and type
  switches.

### References are second-class

Borrows (`&x`, sub-slices, borrowing closures) can be locals,
parameters and results, and fields of borrowing structs
(`//gbc:borrows`), but not slice or map elements or box contents. A
borrowing struct has one lifetime, or several named ones (Rust's
`struct S<'a, 'b>`: `//gbc:borrows a b` with `//gbc:lifetime` on each
field, M55), each tracked separately; there are no outlives bounds
(`'b: 'a`). Rust lets `&'a T` appear anywhere a lifetime allows.


### Closures

* Rust has three closure traits (`Fn`, `FnMut`, `FnOnce`) and the `move`
  keyword.
* GBC has two kinds, which gbc picks for a Go function literal: a
  borrowing closure, when it does not outlive its function, and an
  owning one (`*func`, with a heap environment), when it escapes
  (`0004-closures.md`). Calling either needs exclusive access, roughly
  like `FnMut` everywhere, except that closures that only read their
  captures can be shared (`0032-shared-closures.md`). Function types
  with borrowed parameters or results (callbacks over borrowed
  elements) exist only in the escape-hatch dialect.

### Maps, strings, channels

* Built-in owned maps with insertion-order iteration, where Rust uses a
  library `HashMap`.
* Strings are owned values. Taking a substring copies; it doesn't
  borrow, unlike `&str`.
* Channels are owned handles, counted: each copy of a channel, and each
  goroutine's, is another handle, and the channel is freed with the
  last one.

### Implicit behavior

* Rust auto-borrows method receivers and writes every other borrow
  explicitly. gbc infers every borrow and every dereference from the
  Go code; the borrow checker then verifies them as Rust's does.
* What the inference cannot decide is never guessed: the program is
  rejected with the directive that would decide it, and a directive
  that changes behaviour from Go is listed by `gbc build -explain`.

### Escape hatches

* Rust has `unsafe` and FFI.
* GBC rejects `unsafe`, cgo, reflection and finalizers with a
  diagnostic; the C runtime is the only trusted code (`//gbc:unsupported`
  marks a function that uses them, so it is not compiled).
* Its escape hatch is the GBC-syntax dialect, for what no directive
  expresses. That dialect is still fully checked: it is a way to write
  more borrows, not fewer checks. The format is a pair of files in one
  package: the GBC version, tagged `//go:build gbc`, which gbc compiles,
  and a Go twin tagged `//go:build !gbc`, which `go` compiles:

  ```go
  //go:build gbc

  package main

  func each(items mutview[Item], f func(it mut[Item])) { // like &mut [Item], &mut dyn FnMut(&mut Item)
  	for i := range items {
  		f(mut(items[i]))
  	}
  }
  ```

  ```go
  //go:build !gbc

  package main

  func forEach(items []Item, f func(it *Item)) {
  	for i := range items {
  		f(&items[i])
  	}
  }
  ```

  A function declared in both files must declare, in the gbc file, the
  signature its Go twin lowers to; `gbc vet` checks that each pair
  exports the same API. GBC syntax outside such a file warns
  (`-strict`: an error). The full example is `docs/gbc_vs_go.md`
  section 11 and `docs/gbc-syntax.md` "A twin pair".

### Implementation and runtime

* **Compilation:** gbc lowers Go to GBC in memory and compiles it to C
  (gcc/clang), one C file per Go file with an object cache, or the
  whole program as one C file with `-release`. Rust goes through LLVM,
  with separate crate compilation. Both monomorphize generics.
* **Goroutines:** they run on a cooperative user-space M:N scheduler
  (`0017-scheduler.md`), so channel ping-pong is faster than Go's.
  Rust's threads are OS threads; GBC has no async/await, which is what
  Rust offers instead of green threads.
* **Leak checking:** a built-in `-leakcheck` counts heap allocations and
  open files. Rust has nothing comparable built in.

### Maturity and ecosystem

* GBC is experimental: a subset of Go's standard library (52 of 176
  packages, `docs/stdlib-coverage.md`), Linux only. Modules are compiled
  from source with their dependencies, but of the 57 packages of a
  28-module corpus only 3 compile today (`docs/ecosystem.md`, M42
  re-run): translator rejections, `reflect` setters and a few missing
  standard-library packages (`math/big`, `archive/zip`, ...) block the
  rest. A rebuild after an edit
  takes ~0.1 s for a small program, with the runtime and standard
  library cached (docs/limitations.md, "Compile time"). Borrow
  checking itself is fast (0.07–0.26 s for a 5000-line function).
* Rust has a mature compiler, crates.io and a full standard library.

## In short

GBC is close to Rust's ownership semantics but keeps Go's language
surface, and infers what Rust makes you write. It has Go-style
generics, but gives up traits, references as type arguments, algebraic
types and `unsafe` in exchange for compiling Go code as it is. Things
Rust handles with the type system (nullable values, error variants,
generic code over borrowed data, structs with several lifetimes) are
where GBC is weaker, and in Go source some of them need the
escape-hatch dialect.
