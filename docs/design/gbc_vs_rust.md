# GBC compared with Rust

GBC uses the same core model as Rust (one owner per value, shared or
exclusive borrows, deterministic destruction, no garbage collector) but
with Go's syntax and a much smaller type system. Most of the differences
come from that trade.

## Where it matches Rust

| Concept | Rust | GBC |
|---|---|---|
| Moves | non-`Copy` values move | same: assignment and argument passing move |
| Shared / exclusive borrows | `&T` / `&mut T` | `ref[T]` / `mut[T]`, created with `&x` / `mut(x)` |
| Borrow checking | non-lexical lifetimes (NLL) | NLL-style checker on a control-flow IR, including two-phase borrows for arguments |
| Lifetime annotations | `'a`, `&'a T`, structs holding borrows | `[a lifetime]`, `ref[T, a]`, borrowing structs (M10, `docs/design/0008-lifetimes.md`) |
| Slices | `&[T]` / `&mut [T]` | `view[T]` / `mutview[T]`; `s[a:b]` borrows (`0003-slice-views.md`) |
| Destruction | `Drop`, reverse declaration order | `Drop`, cleanup inserted on every exit path |
| Panics | unwind or abort | unwind (with `recover`) or `-panic=abort` (`0009-panics.md`) |
| Shared ownership | `Rc` / `Arc` / `Weak` / `RefCell` | `rc` / `arc` / `weak` / `cell`, borrow flag checked at run time (`0012-shared-ownership.md`) |
| Locks | `Mutex<T>` owns its data | `mutex[T]` / `rwmutex[T]` own their data; the guard unlocks when dropped (`0011-sync.md`) |
| Thread safety | `Send` / `Sync` | the same idea, inferred from types (not user-declared traits) |
| Scoped threads | `thread::scope` | `wg.Go(func(){...})` (`0010-concurrency.md`) |

## Where it differs

### Syntax and familiarity

* GBC is Go: packages, `func`, methods, interfaces, `defer`, `go`,
  channels, `select`, `fmt`.
* Rust code doesn't carry over at all, but Go code can be ported
  mechanically with `gbc translate` (`0016-translator.md`). That is the
  main point of the language.

### Type system (the biggest gap)

* **Generics without traits.** Since M21, GBC has Go's type parameters
  (`0023-generics.md`), monomorphized like Rust's. Bounds are Go
  constraints (`any`, `comparable`, a new `copyable` close to Rust's
  `Copy` bound, type sets, method sets) rather than traits. As in Rust, a
  generic body is checked once at its definition, and an unbounded `T`
  is treated as possibly owning resources (no copies, no zero value).
  Since M24 a declaration may have both (lifetimes after the type
  parameters, `Iter[T any, a lifetime]`, like Rust's `Iter<'a, T>`), and
  constraints may refer to type parameters (`[T Lesser[T]]`, like
  `T: Lesser<T>`). Unlike Rust, type arguments must be owned types (no
  `Vec<&'a T>` equivalent), and there are no associated types, generic methods or
  trait objects built from bounds. `sort` and `slices` remain compiler
  built-ins.
* **No traits.** Go interfaces with dynamic dispatch only, like Rust's
  `dyn Trait` but never static dispatch. An owned interface value has to
  hold a heap box. A method that mutates is marked in the interface
  (`Scale(mut, f float64)`).
* **No enums with data, `Option` or `Result`.** Errors are Go-style
  `error` values; absence is a `nil` box or zero value. A borrowed
  reference can never be nil, so a nil-able reference is awkward to
  express.
* **No macros, no pattern matching** beyond Go's `switch` and type
  switches.

### References are second-class

`ref`, `mut`, views and borrowing closures can be locals, parameters and
results, but not struct fields, elements or box contents, except through
the lifetime-annotated borrowing structs. Rust lets `&'a T` appear
anywhere a lifetime allows.

### Closures

* Rust has three closure traits (`Fn`, `FnMut`, `FnOnce`) and the `move`
  keyword.
* GBC has two forms: a borrowing `func(...)` and an owning `*func(...)`
  written `&func{...}` (`0004-closures.md`). Calling either needs
  exclusive access, roughly like `FnMut` everywhere.

### Maps, strings, channels

* Built-in owned maps with insertion-order iteration, where Rust uses a
  library `HashMap`.
* Strings are owned values that move. Taking a substring copies; it
  doesn't borrow, unlike `&str`.
* Channels are owned handles; another handle is made with an explicit
  `clone(ch)`.

### Implicit behavior

* Rust auto-borrows method receivers; GBC does too. GBC also coerces a
  `mut` reference to a shared one, reborrows views implicitly when
  they're passed, and dereferences through `ref[*T]` automatically.
* Explicit dereferences like `(*s)` are still needed in more places than
  in Rust.

### Escape hatches

* Rust has `unsafe` and FFI.
* GBC rejects `unsafe`, cgo, reflection and finalizers with a
  diagnostic. The C runtime is the only trusted code.

### Implementation and runtime

* **Compilation:** GBC compiles through generated C (gcc/clang) into a
  single C file. Rust goes through LLVM, with separate crate compilation.
  Both monomorphize generics.
* **Goroutines:** since M15 they run on a cooperative user-space M:N
  scheduler (`0017-scheduler.md`), so channel ping-pong is faster than
  Go's. Rust's threads are OS threads; GBC has no async/await, which is
  what Rust offers instead of green threads.
* **Leak checking:** a built-in `-leakcheck` counts heap allocations and
  open files. Rust has nothing comparable built in.

### Maturity and ecosystem

* GBC is experimental: a subset of Go's standard library, Linux only, no
  third-party modules, and builds dominated by recompiling the runtime
  and standard library as C every time (0.2–1 s per program; see
  docs/limitations.md, "Compile time"). Borrow checking itself is fast
  (0.07–0.26 s for a 5000-line function).
* Rust has a mature compiler, crates.io and a full standard library.

## In short

GBC is close to Rust's ownership semantics but closer to Go's language
surface. It has Go-style generics (with lifetimes on generic
declarations since M24), but gives up traits, references as type
arguments, algebraic types and `unsafe` in exchange for Go syntax and
mechanical porting of Go code. Things Rust handles with the type system
(nullable values, error variants, generic code over borrowed data) are
where GBC is weaker.
