# 0055 — Checked one-time initialization of package-level variables

Status: implemented (M86, 2026-12-05; accepted under the human's
delegation, 2026-12-05). Plan: M86-set-once-globals. The human decided (2026-12-05, progress
M61-translator-corpus-gaps "Decisions"): package-level variables
written after initialization stay rejected, as in safe Rust (0043
decision 3, option (a)); a checked one-time initialization, in the
spirit of Rust's `OnceLock`, is added. Builds on 0013 (package-level
variables, read-only), 0016 (translator), 0037 (flag handles), 0043
decision 3 (an `init` becomes an initializer), 0046 and 0047 (atomic
globals and guards).

## Motivation

Go builds many package-level tables once: under a `sync.Once`
(`hash/crc32`'s Castagnoli tables, `x/text/unicode/norm`'s `recompMap`,
`html`'s entity maps), through `sync.OnceValue` (`internal/godebug`),
in `func init()` through helper functions (`gopkg.in/yaml.v3`'s
`longTags`, filled by an `init` that calls `longTag`, which reads the
map), by registration functions called from `init`
(`crypto.RegisterHash`, `image.RegisterFormat`), and by
`flag.BoolVar(&global, ...)`. GBC globals are read-only after their
initializer (0013), so the translator rejects every one of them with
"package-level variable X is modified after initialization".

The obstacle is not the write itself: it is that a write after
initialization may race with a reader in another goroutine, and that a
'static borrow of a global taken before a write would dangle after it
(0013 "Read-only"). A one-time initialization has neither problem *if*
the write provably happens before every read and only once.

## Decisions

1. **No new GBC rule: the translator rewrites one-time initialization
   into initializers.** GBC keeps 0013's rule unchanged: a global is
   assigned once, by its initializer, and is read-only afterwards. The
   translator recognizes Go shapes that are provably one-time
   initialization and rewrites them, in the Go source and before
   anything else is planned (as 0052 decision 7 does for offsets), into
   ordinary Go whose variables get their value from an initializer
   function. The rest of the translator and the GBC checkers then see
   plain read-only globals, so the rule adds no ownership rule and no
   run-time mechanism: memory safety rests on GBC's existing checks.
   Anything the translator cannot prove keeps the rejection, with a
   message that names the rule that failed (decision 7).

   *Rejected alternatives.* A GBC set-once cell type (`once[T]`, a
   `OnceLock` with a run-time state word and `Get() ref[T]`) is sound
   by construction and would also cover lazy fields and `main`'s
   prefix, but it is a new type in the checker, the IR, codegen and the
   runtime (decision 6 records it for a later plan). Run-time-checked
   writes ("panic if a goroutine was started") would still need the
   checker to prove that no 'static borrow taken before a write outlives
   it, across calls, which GBC's per-function checker cannot do.

2. **`sync.Once`: the once function becomes the initializer of the
   variables it writes.** For a package-level `var o sync.Once`
   (declared alone, not exported, used only as `o.Do(f)` statements)
   and the package-level variables W written in `f`:

   * **f**: every `o.Do` call passes the same package-level function
     (no receiver, parameters or results, used only as `o.Do`'s
     argument), or `o.Do` is called once, with a function literal that
     uses no local variable of the function around it.
   * **Writes (W)**: every write of each `w` in W (assignment, element
     or field store, `append`, `++`, a pointer-receiver method call, a
     slice of an array variable) is in `f`'s body, not in a function
     literal inside it; `&w` is not taken anywhere; `w` is declared
     alone (`var w T`, an explicit type, no initial value), is not
     exported, and no other once function writes it; `f`'s body
     declares no name of W at its top level.
   * **Purity (P)**: `f` runs at package initialization instead of at
     its first `Do`, so it must not be observably different there.
     `f`, and the package functions and methods it calls directly
     (transitively), contain no `go` statement, channel operation or
     `select`, call no function value and no method through an
     interface, call `print`/`println` or a function of another
     package only if that package is in a fixed list of packages
     without effects (`strings`, `strconv`, `bytes`, `unicode`,
     `unicode/utf8`, `unicode/utf16`, `math`, `math/bits`, `sort`,
     `slices`, `maps`, `cmp`, `errors`, `encoding/binary`,
     `encoding/hex`, `encoding/base64`, `regexp`, `path`, `html`, and
     `fmt`'s `Sprint`, `Sprintf`, `Sprintln`, `Errorf`), and read no
     package-level variable the program writes after initialization (an
     atomic global, a guarded one, a flag handle); the functions `f`
     calls do not refer to W (in Go they would see the partly built
     value, after the rewrite the variable before its initializer). A
     `panic` in `f`
     happens at start-up instead of at the first `Do` (only in a
     program whose table builder fails; recorded in
     docs/limitations.md).
   * **Reads (D)**: every read of each `w` outside `f` happens after
     `o.Do` returned: the read is *dominated* by an `o.Do(...)`
     statement (the statement precedes, in a block that encloses the
     read, the statement containing the read; a function literal
     created after it counts; a function containing `goto` has no
     dominated read), or the read is in an unexported package-level
     function (no receiver, no type parameters) that is used only by
     direct calls, each of which is dominated by `o.Do` or is itself in
     such a function (a greatest fixed point: recursion is allowed).
     This covers the getter (`o.Do(f); return w[k]`) and norm's
     "the caller is responsible for calling `o.Do` first" helpers.

   The rewrite: `var o sync.Once` and every `o.Do(f)` statement go; the
   first variable's spec becomes `w1, …, wn = f()`, the others' specs
   go; `f` becomes `func f() (w1 T1, …, wn Tn) { body; return }` (a
   literal becomes such a function after the function containing it).
   Go's guarantee for `Do` (the first call runs `f`, every return of
   `Do` happens after `f` finished) holds because `f` finished before
   `main`; the values every dominated read sees are the same.

   ```go
   var tableOnce sync.Once
   var table *[256]uint32 // written only in buildTable

   func buildTable() { table = new([256]uint32); /* fill */ }

   func Checksum(p []byte) uint32 {
   	tableOnce.Do(buildTable)
   	return update(table, p) // dominated by tableOnce.Do
   }
   ```

   becomes `var table = buildTable()` with `func buildTable() (table
   *[256]uint32) { …; return }`, and `Checksum` without the `Do`.

   Rejected (each keeps "package-level variable X is modified after
   initialization; GBC globals are read-only" plus the rule):

   ```go
   func Peek() int { return len(table) }            // read not after tableOnce.Do
   func reset() { table = nil }                     // a write outside the once function
   func other() { otherOnce.Do(buildTable) }        // the function given to a second Once
   func buildTable() { go fill(); table = ... }     // a goroutine in the once function
   func buildTable() { table = load(os.Args[1]) }   // a call with effects (os)
   func buildTable() { tablePtr = &table }          // the address escapes
   var fn = buildTable; tableOnce.Do(fn)            // a function value given to Do
   ```

3. **`sync.OnceFunc`, `sync.OnceValue`, `sync.OnceValues`** at package
   level (`var g = sync.OnceValue(f)`, `g` not exported and used only
   as `g()`; `f` a package function used only there or a function
   literal using no local variable) follow decision 2: `OnceFunc`'s
   calls are `o.Do`'s statements (the variables `f` writes, same rules);
   for `OnceValue(s)`, `f` writes no package-level variable and passes
   rule P, `g`'s spec becomes `g = f()` (`g_0, g_1 = f()` for
   `OnceValues`) and every call `g()` becomes `g` (`g_0, g_1`). No
   dominance is needed: calling `g` is what initializes.

4. **`init` functions (0043 decision 3, tightened and extended).**
   * An `init` that becomes an initializer (one variable, M37, or
     several, M61) must not contain a `go` statement, and the
     one-variable form gets the several-variable form's conditions
     (no other initializer reads the variable; the body does not call a
     package function that reads it, nor use one as a value). Before
     this, `func init() { m = build(); go watch() }` became an
     initializer that started `watch` while later variables were still
     being initialized, and an init calling a helper that read the
     variable made the helper see the zero value instead of the
     partly filled one. "Other initializer" means an initializer of
     the variable's own package (0074 decision 7, M98 T6: an importing
     package's initializers run after this package is initialized).
   * **Helpers.** A package function called from such an `init` that
     reads or writes the init's variables (yaml's `longTag`, a
     `register(name, v)` filling a registry) is given a twin for the
     initializer: `func _init_register(registry *map[string]T, name
     string, v T)` with every use of the variable `(*registry)`, called
     from the init as `_init_register(&registry, …)`. The helper must be
     a package-level function (no receiver, no type parameters) whose
     every use inside the init is a direct call, and whose calls of
     other such helpers are twinned the same way; the original stays
     for the program's other callers (it reads the then read-only
     global). A helper that is also called outside the init and writes
     the variable keeps the rejection (a write after initialization).
   * **Registries across packages** (`crypto.RegisterHash` called by
     `crypto/sha256`'s `init`) stay rejected: the registry's package is
     initialized before its importers, so its variable cannot be given
     its value by an initializer. *Decision needed (soundness), recorded
     in progress M86 Blockers.*

5. **Flag variables at package level.** A package-level variable bound
   by `flag.XxxVar(&v, …)` becomes a package-level flag handle
   (`var v = flag.NewPtr[T](initial)`, 0037 amendment decision 4), as a
   local already does, when its only writes are the `&v` of `XxxVar`
   calls: reads become `v.Get()`, `&v` becomes `v.Share()`. The handle
   (`arc(mutex(T))`) is Sync, so the global is read-only in GBC's sense
   and the flag set's writes (`Parse`, `Set`) are synchronized. A
   global that the program also assigns keeps the rejection (a plain
   write, decision of 2026-12-05).

6. **Not accepted (left for a set-once cell).** Writes in `main` before
   its first `go` statement (other than flag handles), lazy
   initialization of struct fields under a `sync.Once` field
   (`x/mod`'s `lazyregexp`, `backoff`'s ticker), and a once function
   with effects need a value set at run time: a GBC set-once cell
   (`once[T]`, Rust's `OnceLock`), a new type with run-time state. Its
   design and the language decision are deferred (progress M86 Blockers
   lists it as a decision for the human; it is not a soundness risk).

7. **Diagnostics.** A rejected shape keeps the classifiable prefix and
   names the rule:

   * `package-level variable table is modified after initialization; GBC globals are read-only, and its sync.Once initialization cannot be proved: <reason>`

   with `<reason>` one of: `the read at LINE:COL is not after tableOnce.Do`,
   `it is also written outside the function given to tableOnce.Do (at
   LINE:COL)`, `its address is taken`, `the function given to
   tableOnce.Do starts a goroutine` / `communicates on a channel` /
   `calls a function value` / `calls a method through an interface` /
   `calls os.Getenv, which may have effects` / `reads package-level
   variable n, which the program writes`, `tableOnce.Do is called with
   different functions`, `it is written by the functions of two Once
   values`, `declare it on its own with its type and no initial value`,
   `it is exported`.

## Ownership invariants

* After the rewrite every accepted variable is an ordinary GBC global:
  assigned once by its initializer, read-only, destroyed at exit in
  reverse initialization order (0013). No borrow of it can be taken
  before its value is set (initializers run in dependency order and the
  once function's own writes are to local named results), and nothing
  writes it afterwards, so 'static borrows stay valid and no read can
  race with a write.
* The rewrite never adds a write: it removes `o.Do` statements and
  moves the once function's body into an initializer. A program the
  rules cannot prove is not rewritten, so its writes keep 0013's
  rejection.
* Every rewritten program is checked by GBC's checkers like any other:
  a rewrite bug can make a program fail to translate, not run unsafely.

## Pre-existing hole found while designing (not fixed here)

A goroutine started during package initialization runs while later
initializers are still writing their variables: `var a = start(R{})`
with `start` doing `go func() { r.Run() }()` (a call through an
interface, which 0013's dependency order does not follow) and `R.Run`
reading `var b = build()` declared after `a`. ThreadSanitizer reports
the race on `b`'s slice header (2026-12-05, main 81c8336). A torn slice
header can be read as a pointer and a length that do not belong
together. This is independent of M86 (decision 4 only stops the
translator from adding such initializers); the fix is a run-time or
checker decision (progress M86 Blockers: decision needed (soundness)).

## Compatibility impact

* Accepted programs run their once functions during package
  initialization, before `main`, not at the first `Do`: the same values,
  computed earlier (start-up time and memory for tables a run never
  uses; a panicking builder fails at start-up).
* `init` functions with helpers behave as before M86 for the programs
  M61 accepted; the one-variable form now rejects an `init` that starts
  a goroutine or calls a helper reading its variable (previously
  translated: the first was a data race, the second a different value).

## Unresolved questions

* The set-once cell (decision 6) for lazy fields and `main`'s prefix.
* Cross-package registries (decision 4).
* Goroutines started during initialization (the pre-existing hole).
* Returning a pointer to a once-built global from a getter (`func
  MakeTable() *Table { o.Do(f); return t }`) fails for a separate
  reason: the translator does not infer a `ref` result for a returned
  global (0013 "a translator gap", docs/limitations.md).

## Amendment (2026-12-05, delegated): goroutines and registries (M90)

Design 0059 (plan M90-package-init-order) closes the two decisions this
document left open:

* **The pre-existing hole** (goroutines started during initialization):
  the runtime holds them until `main` starts (0059 decision 1), so
  initialization is single-threaded. Decision 4's first bullet is
  relaxed accordingly (0059 decision 3): an `init` that starts
  goroutines may become an initializer, and get helper twins, when no
  `go` statement in it refers to the variables it initializes; the
  function a `go` statement starts is not a helper (it runs after
  initialization and reads the finished variables). Such `go`
  statements at the top level of the init (a package function or a
  literal using no local variable, constant arguments) move into an
  `init` after the initializer, so a goroutine function reading the
  variables does not make an initialization cycle. Rule P (decision 2:
  a once function starts no goroutine) is unchanged.
* **Cross-package registries** (decision 4's last bullet): a
  `//gbc:registry` global, written only during initialization by its
  package's registration functions and read only after `main` starts
  (0059 decision 4); the translator infers it for Go input (0059
  decision 6).
