# 0072 — Translator corpus gaps, round 4

Status: implemented (M94, 2026-12-11; accepted under the human's delegation, 2026-12-09). The human decided the three
soundness questions on 2026-12-09: 1 (C), once-guarded fields written
only in `Do` or construction, zero-initialized fields readable before
`Do`; 5 (B), `sync.Map` values as thread-safe shared handles (arc), (A)
as the fallback for values that cannot be shared; 12 (B), in-place
delete, insert and truncate idioms on a slice the function owns, for
any element type, removed elements freed exactly once, growing past the
length still rejected; and, for sumdb's `SetTileHeight`, (d): a write
to a once-guarded field through an exclusive (`mut`) borrow of its owner
is allowed before or after `Do` (see "1d" below); and, for errgroup's
`return g.err`, (e): a `Peek` read returned as a borrow of the group
(see "1e" below). Decided under the delegation: 9 (B), a
`zeroable` constraint; 10 (A), generic forwarders; 13 (A), indexes
instead of pointers in dirhash's map; every "no decision needed" item
as written. Plan: M94-translator-corpus-gaps-4. Builds on 0004
(closures), 0005 (interfaces), 0007 (maps), 0011 (sync), 0013
(package-level variables), 0016 (translator), 0023 (generics), 0028
(error wrapping), 0039 (cloneable interfaces), 0047 (held guards and
`//gbc:locked`), 0052 (borrowing structs, `maybe` slices), 0055
(set-once globals), 0063 and 0066 (rounds 2 and 3), 0067 (linked
containers), 0068 (os/runtime extras), 0070 (math/big).

Items marked **decision needed (soundness, the human)** would make GBC
accept something it rejects today on ownership, aliasing or
concurrency grounds; they list options and a recommendation, and are not
decided here. Every other item adds no new checker rule: what the
translator emits is checked again by GBC's checkers, as in 0043, 0063
and 0066.

## Motivation

M96 triaged the 51 blocked corpus packages (docs/ecosystem.md "M96
re-run"). 23 are blocked first by a translator or library gap owned by
M94, and five more by causes no plan owned (folded into M94,
2026-12-09; repros N1-N7 in progress/M96-corpus-triage.md "T2
findings"). This round fixes them in the order of packages unblocked.

Every diagnostic below was re-checked for this proposal on main
87bdfef3 (`gbc check`, built from that commit) against a scratch repro
or a scratch copy of the corpus package; each repro also ran under `go
run` with the output given in its comment.

## Decisions

### 1. `sync.Once`

Reaches: x/mod internal/lazyregexp, x/mod/module and x/mod/sumdb
(through lazyregexp; sumdb's `Client.initOnce` too), x/sync/errgroup;
later cenkalti/backoff (`ticker.go:20`).

```go
type Regexp struct {
	str  string
	once sync.Once
	rx   *regexp.Regexp
}

func (r *Regexp) re() *regexp.Regexp {
	r.once.Do(r.build)
	return r.rx
}

func (r *Regexp) build() {
	r.rx = regexp.MustCompile(r.str)
	r.str = ""
}

var digits = New(`^[0-9]+$`) // New returns &Regexp{str: str}
```

Today:

```
lazyre.go:20:7: error[translate]: cannot translate: sync.Once is not supported (package sync provides WaitGroup and CountingWaitGroup; use mutex[T]/rwmutex[T] for locks)
lazyre.go:25:12: error[translate]: cannot translate: cannot use mutating method lazyregexp.Regexp.build as a value through a shared reference r
errgroup.go:32:10: error[translate]: cannot translate: sync.Once is not supported (...)
```

0055 rewrote package-level `sync.Once` into initializers and left
`sync.Once` *fields* (decision 6) for a set-once cell. The corpus uses
three shapes:

* **(a) a local `Once`**, or a `Once` whose `Do` functions write no
  field (backoff: `t.stopOnce.Do(func() { close(t.stop) })`): only
  "at most once" is needed.
* **(b) lazy fields** (lazyregexp, sumdb's `initOnce.Do(c.initWork)`):
  the `Do` function writes fields of the struct that holds the `Once`,
  through a shared receiver, and every read of them comes after a `Do`
  on the same receiver.
* **(c) a first-error slot** (errgroup): goroutines call
  `g.errOnce.Do(func() { g.err = err })`; `Wait` reads `g.err` after
  `g.wg.Wait()`, not after a `Do`.

**1a (no decision needed).** `sync.Once` becomes a library type
(`sync.Once`: a mutex and a done word, Go's algorithm). `Do(f)` takes a
borrowed closure (`func()`), runs it at most once, and every return of
`Do` happens after `f` returned (release/acquire on the done word). A
local `Once`, or one whose `Do` functions write nothing through the
receiver, needs nothing else: the closures' captures are checked as
for any borrowed closure (a local `n++` in the closure is a `mut`
capture; a goroutine sharing the `Once` needs it `Sync`, which it is).
`sync.OnceFunc`, `OnceValue` and `OnceValues` on locals follow
(0055 decision 3 covers package level).

**1b, 1c: decision needed (soundness, the human).** Writing fields
through a shared receiver inside `Do` is interior mutability, which GBC
rejects today ("cannot use mutating method ... through a shared
reference"). It is sound only if the fields are written nowhere else
after construction, the writes happen once, and every read happens
after the write (or reads a value no write can change concurrently).
Options:

* **(A) Keep rejecting.** lazyregexp, module, sumdb, errgroup stay
  blocked; 0055 decision 6's cell waits for a language plan.
* **(B) Once-guarded fields (Rust's `OnceLock` used as a guard).** The
  fields written in the `Do` functions of a `Once` field `o` (directly,
  or in methods on the same receiver called only from them, as
  `r.build` is) form `o`'s guarded group, as 0047 forms a mutex's
  group. The struct is lowered as for a mutex: the group lives in a
  `once[G]` cell (a mutex, a done word, `G`).
  * **Writes** of the group: only inside `o.Do`'s function (it runs
    under the cell's lock, at most once, with a `mut[G]`), or while the
    struct is owned and unshared (its composite literal, a constructor
    before the value is returned or stored).
  * **Reads** outside the `Do` function: only where *dominated* by
    `x.o.Do(...)` on the same receiver variable, with 0055 rule D's
    dominance (a statement before, in an enclosing block) extended to
    methods: a method whose every path starts with such a `Do` (sumdb's
    `c.init()`) counts as a `Do` for its callers on the same receiver.
    `Do` returns a `ref[G]` after the done word's acquire, and dominated
    reads go through it: the group is immutable from then on, so any
    number of goroutines may read it.
  * The `Do` function is a closure literal or a method value on the
    same receiver (`r.build`); it may not start goroutines or call
    `o.Do` again (Go deadlocks; GBC: compile-time error).
* **(C) = (B), plus first-error slots.** A read of a group field that
  is *not* dominated by `Do` is accepted when the field's value before
  `Do` is its zero value (never set by the literal or the constructor)
  and the field is read, not borrowed past the statement: it reads the
  done word (acquire) and yields the zero value while `Do` has not
  finished. errgroup's `Wait` reads `g.err` after `g.wg.Wait()`; every
  `Do` has finished by then, so the program prints what Go prints. A
  program that reads before `Do` finished sees the zero value, where Go
  has a data race.

**Recommendation: (C).** The cell is sound by construction (one
writer, under a lock, before the done word is published; readers see
either the zero state or the finished group, never a partial write);
the translator only decides where reads go through the cell, and the
checker verifies the `mut[G]`/`ref[G]` borrows. (B) alone leaves
errgroup blocked. Rejected under every option: a write of a group field
outside the `Do` function after construction (`r.rx = nil` in another
method), a borrow of a group field held across a `Do` call, a `Do`
function that writes fields of another struct, a `Once` copied after
first use (Go vet's copylocks), a non-dominated read of a field the
constructor set (lazyregexp's `r.str` outside `build`).

Accepted (under (C)), rejected under every option:

```go
func (r *Regexp) MatchString(s string) bool { return r.re().MatchString(s) } // ok: re() reads rx after Do
func (g *Group) Wait() error { g.wg.Wait(); return g.err }                    // ok under (C): zero before Do
func (r *Regexp) Reset() { r.rx = nil }                                       // rejected: write outside Do
func (r *Regexp) Pattern() string { return r.str }                            // rejected: str set by New, read without Do
```

**Ownership invariants.** The group is written by exactly one call of
the `Do` function, holding the cell's lock and a `mut[G]`; the done
word is stored (release) after it returns; every reader holds a
`ref[G]` obtained after an acquire of the done word, or (C) reads the
zero value without touching `G`. No `mut[G]` exists after `Do`
returned, so no reference can see a later write. A panic in `f` leaves
the `Once` done, as in Go (later `Do`s return; the group keeps what `f`
wrote, which `f`'s own drops left consistent).

**Compatibility.** Programs Go runs without a data race behave as in
Go. Class 2 difference (listed by `gbc build -explain`): under (C) a
racy read before `Do` finished sees the zero value. `errgroup.Group`'s
`var g Group` zero value and `WithContext` are unchanged.

**Unresolved.** A `Once` inside a struct that is copied (Go forbids it
by convention only); `sync.Once` in a generic struct; sumdb's
`initWork` writing several groups (one `Once`, several fields: one
group).

**Implementation (M94 T1: 1a, 1b).** The cell is a new GBC type,
`once[T]` (constructor `once(v)`, zero value: `T`'s), and `sync.Once`
is `once[struct{}]`. Layout: a mutex, a done word and `T`. `o.Do(f)`
takes a borrowed `func()` (always for `sync.Once`, and for a `once[T]`
literal without parameters) or `func(mut[T])`; it is Go's algorithm
(an acquire load of the done word, then the lock, `f`, a release store
of the done word, the unlock), with the lock taken as `LockChecked`
does, so a `Do` from `f`'s own call on the same goroutine panics
(`sync: Once.Do called again from its own function`) where Go
deadlocks. `f` panicking still sets the done word (Go's `defer`), and
a nil `f` panics as Go's call does. Instead of `Do` returning the
`ref[G]` (as proposed above), the reads use a second method,
`o.Get()`: a `ref[T]` borrowing the cell, after an acquire load of the
done word, which panics (`sync: once value read before Do finished`)
when the word is not set. The translator calls `Get` only where a `Do`
on the same variable dominates the read, so the check never fails in
translated code; it makes `once[T]` sound in GBC syntax without that
analysis. Both methods need only a shared borrow of the cell; `once[T]`
is Send and Sync when `T` is both, holds no references, is not
copyable or cloneable. Checker, IR (`once.do`, `onceget`), codegen and
`gbcsyntax/{run,fail}/once_cell*` fixtures.

The translator (`internal/translate/oncefields.go`) keeps `sync.Once`
where no `Do` function writes a field of the struct holding the Once
(1a: locals, backoff's `close(t.stop)`). Otherwise the fields the `Do`
functions write through the site's variable (a literal's, or the
receiver of a method passed as a value on the same variable) form the
group, `S<Once>` (`RegexpOnce`), declared after the struct; the Once
field becomes `once[S<Once>]`; keyed composite literals move the group's
elements into `once: once(S<Once>{...})`. A `Do` literal gets the
parameter `_g mut[S<Once>]`, a method value becomes
`func(_g mut[G]) { r.build(_g) }` and the method gets `_g` as its first
parameter; inside them the group is reached through `_g`. A read
elsewhere becomes `x.o.Get().f` when dominated: a statement before it in
an enclosing block, an enclosing `if`/`switch`/`for` initializer (or an
`if` condition) calls `x.o.Do(...)` or a method whose first statement is
that `Do` on its receiver (`c.init()`), outside a function literal and
the right operand of `&&`/`||`; `x` is a variable the function never
reassigns, and the function has no `goto`. A method whose pointer and
slice results all return data of a group field of its receiver
(`return r.rx`) borrows the receiver, as with `//gbc:result borrows(r)`.
Group fields are reads for the mode inference (the receiver of `re()`
and `build()` is `ref`). Diagnostics: `x.f is set once by x.o.Do: it
cannot be changed outside the function passed to Do (or the composite
literal that builds the value)`; `... read it only after x.o.Do(...)
(or a method that starts with it) on the same variable`; `x.f is used
before x.o.Do, which sets it, and held across it: read it after the
Do` (a non-dominated read with a later `Do` on the same variable in
the function: 1b's "borrow held across Do"); `x.o.Do called from the
function passed to x.o.Do` and `x.m calls x.o.Do, from the function
passed to x.o.Do: ... (Go deadlocks)`; `a goroutine started in the
function passed to x.o.Do`; a method used as a `Do` function used any
other way; a `Do` on something other than a variable.

Not done in T1 (stricter than the decision, never more permissive):
writes in a constructor after the literal (only the literal is
construction); methods called from a `Do` function that read or write
the group on the same receiver (the decision's "methods called only
from them"; sumdb's `mergeLatest` is also called after `Do`, so it
would need the group passed both ways); 1c's zero-value reads (T2);
local `sync.OnceFunc`, `OnceValue` and `OnceValues` (1a's last item:
Go re-panics with the first call's panic value on every later call,
which needs that `any` value kept and cloned; no T1 package uses them;
progress M94 records the request); a struct whose literal sets both a
mutex's guarded fields and a group (rejected as unsupported).

**Implementation (M94 T2: 1c).** `once[T]` gains `o.Peek()`: a
`ref[T]` borrowing the cell like `Get`'s, to the cell's value when the
done word is set and to a static zero `T` otherwise. The
synchronization: Peek loads the done word with acquire ordering; only
when it reads 1 does it hand out `&o.v`, and `Do` stores 1 with release
ordering after its function returned (under the cell's lock), so every
write of `f` happens before the read, and no write follows it (`mut[T]`
exists only inside that one call of `f`). When it reads 0, the
reference is to a process-wide static zero value of `T` (the static map
lookups of missing keys already use), never to `o.v`, so a reader racing
with a running `Do` touches none of the memory `f` writes: it sees the
zero value or the finished value, never a partial write (ThreadSanitizer
run of `once_zero_reads` and `once_cell`, whose readers race with
`Do`; with the zero-value branch replaced by `&o.v`, it reports a data
race in `once_cell`'s readers). The static zero must stay zero: `Peek` is defined only when `T`
has a zero value (`Zeroable`) and holds no mutex, rwmutex, once cell,
cell, atomic or WaitGroup by value (a shared reference could change
those; a type parameter counts as one); otherwise it is a type error. Before the done word is set, a
`Peek` from the goroutine running `f` (the owner of the cell's checked
lock, read with a relaxed atomic as `LockChecked` does) panics (`sync:
once value read from its own Do function before it returned`): Go reads
what `f` wrote so far there, not a zero value. `Peek` on `sync.Once` is
undefined, as `Get` is. Checker, IR (`oncepeek`), codegen.

The translator reads a group field through `x.o.Peek().f` where no `Do`
dominates the read (any receiver expression, also `r.c.f`) when (1) no
composite literal of the struct sets the field (so it is its zero value
until `Do`; T1 already rejects every other write before `Do`), (2) the
read is used in its statement: not addressed (`&x.f`, slicing an array
field, a method value of it), and returned, bound, stored, sent or
passed to a `go` or `defer` call only as a boolean, number or string:
GBC may keep anything else read through a reference as a borrow of what
`Peek` returned (`e := g.err` becomes `&g.errOnce.Peek().err`), which
would outlive the statement (projections, method calls and calls with
other arguments are followed to the value that leaves the expression; a
comparison, arithmetic, or a boolean, number or string argument ends
it); a borrow held across a
later `Do` on the same variable keeps T1's "held across it" message,
other borrows get `x.f is set once by x.o.Do and read before it: it is
its zero value until Do finishes, so it cannot be borrowed past this
statement`; (3) the enclosing function is not one a `Do` function of
the group calls, transitively (`x.f is set once by x.o.Do and read in
m, which the function passed to Do calls`): those run before `Do`
returns, where Go reads the partial value (the run-time panic above
covers calls the translator cannot see, through interfaces or func
values). A read of a field the literal sets keeps T1's "read it only
after" error. Each `Peek` read is a class 2 difference listed by `gbc
build -explain` (a read racing with `Do` sees the zero value or `Do`'s
whole result, where Go races). Not changed: calling a func field inside
`Do` still makes it a group field (errgroup's `cancel`, set by
`WithContext`'s literal, so `Wait`'s `g.cancel(g.err)` stays rejected);
helpers called both from a `Do` function and after `Do` (sumdb's
`mergeLatest`) are not passed the group (M94 T24 passes it, below); errgroup's
`return g.err` is a borrow past the statement (and an owned copy would
need a clone of `error`, which is not cloneable; the human allowed it
as a borrow of the group on 2026-12-09: "1e" below).

Also in T2 (errgroup's `SetLimit`): `nil` is assignable to a channel
type (`g.sem = nil`, `(chan T)(nil)`), the nil channel that is already
the zero value (0010).


**1d (the human, 2026-12-09): writes through an exclusive borrow.**
sumdb's `SetTileHeight` writes `c.tileHeight`, a field `initWork`
(its `Do` function) also writes, from a method with an exclusive
borrow of the `Client`. While a `mut` borrow of the owner exists no
other reference to it does, so no `Do` can be running and no reader
holds the field: the write cannot race. Rule: a write to a field of a
once group through a `mut` borrow of the struct that owns the `once`
cell is accepted whether or not `Do` has run, and stores into the cell's
value directly (a later `Do` sees it; after `Do`, readers see it from
their next read, as in Go). This is Rust's `OnceLock::get_mut(&mut
self)`. Still rejected: a write through a shared borrow (where `Do`'s
callers are), a write from a goroutine while the owner is shared, and a
borrow of a group field held across a call that may run `Do`. Go code
that guards the setter itself (sumdb's `didLookup` check) keeps its
panic. Task: M94 T22.

**Implementation (M94 T22: 1d).** `once[T]` gains `o.GetMut()`, a
`mut[T]` to the cell's value through an exclusive loan on the cell
(the IR takes `&mut o`, as `BorrowMut` takes a shared one), before or
after `Do`, with no synchronization: the checker allows the loan only
through a `mut` borrow of the cell's owner, which excludes a running
`Do` (it holds a shared loan) and every `Get`/`Peek` reference
(checker, IR `oncegetmut`, codegen; `gbcsyntax/{run,fail}/once_getmut`).
The translator (oncefields.go `planOnceMuts`) takes a write `x.f = ...`
of a group field in a declared function, outside the `Do` functions,
the functions they call and function literals, with `x` a variable, as
1d's: every access of the group through `x` in that function becomes
`x.o.GetMut().f`, and counts as a write of `x` for the mode inference
(the receiver of `SetTileHeight` is `mut`). Such a field is no longer
zero until `Do` (a value set before `Do` is what `Do` and later readers
see), so it is never read through `Peek`: a non-dominated read of it
gets the message of a field a literal sets ("read it only after
x.o.Do(...)"; sumdb's `tileReader.Height`, `return r.c.tileHeight`, is
rejected since). Writes from a goroutine literal or from a function the
`Do` function calls keep T1's message; a goroutine calling the setter
while the owner is used elsewhere, and a borrow of the field held
across a call that runs `Do`, are the checker's errors. Decision 1's
example `func (r *Regexp) Reset() { r.rx = nil }` (in "Still
rejected" above and in Examples) is accepted since: it is a write
through `r`'s exclusive borrow (`fail/once_fields` updated).

**1e (the human, 2026-12-09): a `Peek` read returned as a borrow of the
group.** errgroup's `Wait` ends `g.wg.Wait(); return g.err`. Under 1c's
wording the read of `g.err` may not be borrowed past its statement, and
`error` has no owned copy, so T2 rejects `return g.err`. The value such
a read refers to cannot change once it is readable: before `Do` it is
the static zero value, which nothing writes; after `Do` it is the
group, which no later `Do` writes, and which 1d's writes reach only
through a `mut` borrow of the owner, excluded while a shared borrow of
it lives. Rule: a `Peek` read of a group field may be returned from a
method as a borrow of its receiver (as T1 does for `Get` reads, the
result is `//gbc:result borrows(r)`), so the caller keeps the group
borrowed for as long as it holds the result.

```go
func (g *Group) Wait() error {
	g.wg.Wait()
	return g.err // ok under 1e: a borrow of g (errgroup's cancel call left out)
}

func use(g *Group) {
	err := g.Wait()
	g.SetLimit(2) // rejected: SetLimit needs g exclusively while err borrows it
	fmt.Println(err)
}
```

Still rejected: a `Peek` read bound, stored, sent, or passed to `go`
or `defer` past its statement other than as the method's result (1c's
message); a returned borrow held across a `mut` use of the owner (1d's
writes, the ordinary "cannot borrow ... as mutable" error); a `Peek`
read in a function a `Do` function calls (1c, unchanged). `-explain`
lists the read as 1c's other reads. Task: M94 T23.

**Implementation (M94 T23: 1e).** `internal/translate/onceresults.go`:
a method with a pointer receiver every return of whose interface
result is a group field of the receiver (`return g.err`, a direct
selector; read through `Peek`, or `Get` after a dominating `Do`; not a
field the method writes through `GetMut`) gets the result type
`ref[I]` (`ref[error]`) and returns `&g.errOnce.Peek().err`; GBC's
elided method lifetime makes the result borrow the receiver. This is
apart from T1's pointer and slice results (`//gbc:result borrows(r)`,
which covers only those), as `Unwrap() ref[error]` is (0028). Callers:
a variable holding the result must be declared with `:=` and assigned
only such results (it is a borrowed variable: `err == nil` tests
`*err`); `g.Wait() == nil` compares `(*g.Wait())`; passing it on
(`fmt.Println`, `errors.Is`, `errors.As`) needs nothing. Stricter than
1e (defaults taken under the human's delegation of 2026-12-10, pending
review): a method whose interface result also returns another value
(`return nil` on one path, `if g.err == nil { return nil }`) is not a
borrow of the group, so its `return g.err` keeps 1c's message; a
variable declared with `var`, a parameter or a named result assigned
the result is rejected (`held holds a result of g.Wait, a borrow of a
field set once by Do in GBC (0072 decision 1e): declare it with := and
assign it only such results`), as is one also assigned another value;
returning the borrowed result from a function whose result is an owned
`error` is the checker's "an owned interface value cannot be made from
a reference". Fixtures: `run/once_result_borrow` (gocompat),
`fail/once_result_borrow` (held across `SetLimit` and a 1d setter),
`fail/once_result_reads` (1c's messages, the variable rules);
`fail/once_zero_reads`'s `Err()` is accepted since.

**Implementation (M94 T24: helpers of a `Do` function).**
`internal/translate/oncehelpers.go`: a method with a pointer receiver of
the struct holding the `Once`, called (transitively) from a function
passed to `Do`, that uses group fields on its receiver or calls another
such method on it (sumdb's `mergeLatest`, `mergeLatestMem`,
`checkTrees`), gets the group as a first parameter `_g ref[G]`; its
group accesses on the receiver go through `_g`. Each call `x.h(...)`
passes the group: the `Do` function's own (`_g mut[G]`, lent shared)
or the calling helper's when `x` is that function's variable, and
`x.o.Get()` where a `Do` on `x` dominates the call (the rule for reads,
"1" above); a call anywhere else is rejected (`x.h uses x.f, which
x.o.Do sets, and is called from the function passed to Do: call it
only there or after x.o.Do(...) ...`), as is a method value of a helper.
A helper's write of a group field keeps T1's message (it has only the
shared group). No new checker rule; nothing differs from Go (inside
`Do` the helper reads what `Do`'s function wrote so far, after it the
finished group), so `-explain` lists nothing for them. Methods that
start `Do` on the receiver are not helpers (calling one from `Do`
keeps the deadlock error); functions that are not methods of the
struct, and reads through other variables, keep 1c's "read in m,
which the function passed to Do calls" error (`fail/once_zero_reads`'
and `fail/once_result_reads`' `size` became such functions).
Defaults taken under the human's delegation of 2026-12-10 (pending
review): sumdb's `tileReader.Height` (`return r.c.tileHeight`, plan
change 2026-12-11) cannot be passed the group: it implements
`tlog.TileReader`, whose `Height() int` is called through the
interface (from `checkTrees` inside `Do` too), and `r.c` is the pointer
back to the client that `initWork`'s `c.tileReader.c = c` sets (the
self-reference no plan covers); its read stays rejected with T22's
message, part of that blocker. `checkRecord`, which reads
`&c.tileReader` but is only called after `Do` (from `Lookup`'s
closure), is not a helper (no `Do` function calls it): its read stays
1c's error. Fixtures: `run/once_helpers` (gocompat),
`fail/once_helpers`, `translate/once_helpers`.

### 2. Package-level `*big.Int` values built by receiver-returning methods

Reaches: dustin/go-humanize, go-humanize/english.

```go
var (
	BigByte   = big.NewInt(1)
	BigKiByte = (&big.Int{}).Mul(BigByte, bigIECExp)
	BigMiByte = (&big.Int{}).Mul(BigKiByte, bigIECExp)
)

var bigBytesSizeTable = map[string]*big.Int{"kib": BigKiByte, "ki": BigKiByte}
```

Today (package mode, `bigbytes.go`):

```
bigbytes.go:16:2: error[translate]: cannot translate: package-level variable BigKiByte cannot hold a borrow (type mut[big.Int]): globals cannot borrow other values; Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
bigbytes.go:100:8: error[translate]: cannot translate: cannot use BigZByte (type mut[big.Int]) as type *big.Int in map literal; ...
```

(in a main package the first is worded "cannot use (&big.Int{...}).Mul(...)
(type mut[big.Int]) as type *big.Int in return statement; the method
returns its receiver, a temporary here (bind (&big.Int{}) to a variable
first)", the initializer being lowered to a function).

**Rule (no decision needed).** 0070 decision 2 binds a temporary
receiver of a receiver-returning method to a variable in statements;
at package level the initializer becomes an initializer function doing
the same: `var BigKiByte = func() *big.Int { r := &big.Int{}; r.Mul(BigByte,
bigIECExp); return r }()` (chains bind the innermost temporary). The
global then holds an owned box, not a borrow; it is read-only (0013),
and the arguments borrow other read-only globals only during
initialization (0059 order).

A package-level initializer that names another package-level pointer
variable where an owned value is needed (the map values above; today
"cannot move out of package-level variable BigByte (//gbc:clone on the
statement copies it)") clones it, without a directive, when the type's
clone is exact (`big.Int`: a sign and a `nat`). This changes no
observable behaviour: both globals are read-only after initialization
(0013) and GBC has no pointer identity comparison ("GBC has no pointer
identity comparison"), so no program can tell the copy from the
original. Types whose clone is not exact, or that are not read-only
(atomic, guarded, flag handles), keep the error.

*Not proposed:* letting a global hold a `'static` borrow of another
global (`map[string]ref[big.Int]`); that relaxes "globals cannot borrow
other values" and would need the human's decision.

**Implementation (M94 T3).** The initializer function is the literal
the translator already wraps package-level initializers in when they
need temporaries (`var v = func() T { ...; return E }()`), with the
call as a statement: `var BigKiByte = func() *big.Int { gbcRecv1 :=
&big.Int{}; gbcRecv1.Mul(BigByte, bigIECExp); return gbcRecv1 }()`;
only a whole initializer that is such a call (or chain) is rewritten.
The clone is written `clone(G)` (a deep copy of the box) where the
other global `G` is a map or slice literal's element or value, or the
whole initializer, never a call argument; it needs both globals to be
plain read-only globals (no write, address or mutating method call
anywhere, no atomic, registry, guard, flag handle or init-function
fill) and the pointed-to type to be cloneable (numbers, strings,
slices, arrays, structs and boxes of them, no destructor: a channel or
mutex keeps the error). `clone` of a box is a deep copy, so a
pointer-typed field's referent is copied too; both copies are
read-only, so this is still not observable.

### 3. gorilla/mux: an inferred `//gbc:result` that its own check rejects

```go
func (r *Route) Name(name string) *Route {
	if r.err == nil {
		r.name = name
		r.namedRoutes[name] = r
	}
	return r
}
```

```
main.go:11:1: error[translate]: //gbc:result r: r is also stored or reassigned in Name: it cannot be borrowed by the result
```

(corpus: `route.go:149`, the package's only error.) A bug, no new
semantics: 0070's receiver-returning inference (every `return` returns
the receiver) does not exclude a method that also stores the receiver.
The fix: a method that stores or reassigns its receiver is not
receiver-returning; the store is then reported by the checker or the
borrowing-struct rules in its own words (expected: a pointer to the
receiver stored in a map it reaches, M97's or 0040's shared-handle
territory). No rejection is removed; mux stays blocked and the task
records the errors behind it (the M91 run saw 42).

**Implementation (M94 T4).** The receiver-returning inference
(`planRecvReturns`) now leaves out a method whose receiver is stored,
appended, sent, given to a goroutine or reassigned anywhere but its
returns: the same test (`escapesOtherwise`) the `//gbc:result` check
applies, so an inferred directive can no longer fail it. An explicit
`//gbc:result r` on such a method keeps its error. mux's `Name` is now
reported as "cannot use r (type mut[Route]) as type *Route in
assignment" and "... in return statement"; the package reports 35
errors, the first `middleware.go:25` (an owning `MiddlewareFunc` copied
out of a slice by `range`).

### 4. x/sync/semaphore: a guarded field in a `//gbc:locked` helper

With `//gbc:locked mu` on `notifyWaiters` (the directive both errors
suggest):

```
semaphore.go:153:8: error[translate]: cannot translate: s.waiters undefined (type ref[semaphore.Weighted] has no field or method waiters); Go pointers into a value's storage cannot outlive a borrow in GBC (return an index or a copy instead)
```

at `w := next.Value.(waiter)` with `next := s.waiters.Front()`. A bug:
0067 lowers `*list.Element` to a handle and `next.Value` to an access
through its list, written as `s.waiters`; inside a `//gbc:locked`
helper the guarded field lives in the guard (0047 decision 5, `_g`),
so the access must name `_g.waiters`. No new semantics: the helper
already holds the caller's guard. semaphore is `needs-hints` today; the
fix lets it reach `ok` with the directive.

**Implementation (M94 T5).** The list a lowered element access names
(`L.Value(e)`, `L.SetValue(e, x)`, `L.Next(e)`) is inserted as text, so
it missed the AST rewrite of guarded fields; it is now named through
the guard when it is a receiver field its mutex guards and the access
is in a lock region of that receiver or in a `//gbc:locked` helper
(`_g.waiters.Value(next)`), in ordinary lock regions too. Outside a
region the text is unchanged and GBC's error stands. With `//gbc:locked
mu` on `notifyWaiters`, x/sync v0.25.0's semaphore checks with no
error; the corpus status stays `needs-hints` (the run applies no
directives).

### 5. `sync.Map`

Reaches: x/sync/syncmap (with decision 6's alias); x/mod/sumdb later
(`cache.go:17`, a `parCache` of `*cacheEntry` values with a mutex and an
atomic each).

```go
var cache sync.Map // sync.Map is not supported (package sync provides WaitGroup and CountingWaitGroup; use mutex[T]/rwmutex[T] for locks)
cache.Store("a", 1)
v, ok := cache.Load("a")
```

**Decision needed (soundness, the human): what `Load` hands back.**
A `sync.Map` is shared by goroutines; a value loaded by one may be
deleted or replaced by another. Options:

* **(A) Immutable values only.** `Store`/`LoadOrStore` accept values
  whose copy is exact and that own nothing mutable (numbers, strings,
  structs and arrays of them); `Load` returns a copy. Sound with no new
  rule; syncmap translates (it has no code of its own); sumdb's
  `*cacheEntry` values stay rejected.
* **(B) Shared handles.** The map stores each value as a shared,
  reference-counted handle (0012 `arc`); `Store` requires the value's
  static type to be `Sync` (a mutex, atomics, immutable data);
  `Load`/`Range` return another handle, so a value outlives its
  deletion while a loader holds it; a type assertion
  (`entryIface.(*cacheEntry)`) yields a shared reference. Covers
  sumdb's cache (its fields are a mutex and an atomic; `e.result` is
  written under the mutex, read after an atomic load: sumdb's later
  blockers, M98-like). Every rule is the checker's existing `arc`/Sync
  rule; it is a decision because it is the first library container
  whose values are shared between goroutines by handle.
* **(C) Clone on `Load`.** Values must be cloneable (0039); `Load`
  returns a clone. Breaks Go's sharing for pointer values (a write
  through a loaded `*T` is not seen by the next `Load`): a class 2
  difference, and wrong for sumdb's cache.

**Recommendation: (B)**, with (A)'s value rule as the fallback if the
human prefers no shared containers yet. `Range(f)` takes a borrowed
closure and iterates a snapshot of the keys (Go allows concurrent
modification during `Range`).

**Implementation (M94 T7, (B) with (A) as the fallback).** `sync.Map`
is a type of the GBC prelude (GBC source, `runtime/prelude_syncmap.go.txt`,
a second prelude file compiled only into programs that name `sync.Map`),
named `sync.Map` by the checker: one `mutex` over a Go map of hash
buckets whose entries hold the key and the value in `arc[any]`
handles. `Store(k, v any)`, `LoadOrStore`, `Swap` take the key and value
(moved in, so their dynamic types are Send and Sync, as for every owned
interface value since 0039: the (B) rule needs no new check; an `rc`
handle is rejected where it is converted); `Load`, `LoadAndDelete`,
`Delete`, `CompareAndDelete` and `CompareAndSwap` borrow the key and the
old value (`ref[any]`); the four loads return `(arc[any], bool)`, a
miss a handle to a shared nil `any`. `Range(f func(ref[any], ref[any])
bool)` calls `f` without the lock on handles cloned under it. Keys hash
by dynamic type and, for integers and strings, value; they compare with
the type descriptors' `==` (basic types, empty structs, and, in programs
that name `sync.Map`, structs and arrays of comparable fields, as
text/template's); a key type without one panics as Go's unhashable keys
do. The (A) fallback is how loaded values are read: the translator makes
a variable holding a load's result a borrow of a hidden handle (`_h, ok
:= m.Load(k); v := &*_h`, `v = &*_h` after a later load), so type
assertions borrow the shared value and a plain value (a number, a
string) is copied out of it; the checker rejects writes through it
other than through a mutex or atomics in it, and returning or storing
it as an owned value. A package-level `sync.Map` is not "a global
holding interface values" (its interfaces are behind arc handles).
The borrow-past-`Delete` fail fixture of (A)/(C) does not apply: a
deleted value lives while a handle does (the run fixture reads a
counter after deleting it).

### 6. Type aliases, `uintptr`, interfaces in constraint unions

Reaches: x/sync/syncmap (`type Map = sync.Map`), samber/lo/internal/constraints.

```
main.go:8:6: error[translate]: cannot translate: type alias is not supported by GBC (see docs/design/0001-ownership-model.md)
main.go:7:50: error[translate]: cannot translate: undefined type: uintptr
main.go:13:20: error[translate]: cannot translate: cannot clone value of interface type Signed: its dynamic types may not be cloneable (an interface that embeds cloneable can be cloned)
main.go:19:27: error[translate]: cannot translate: int does not satisfy Integer (type argument for T of Sum): int is not in the type set
```

(repros N3, N4; in lo itself "interfaces in type unions are not
supported".) No ownership content:

* **Aliases.** `type A = T` (also generic aliases, Go 1.24) names `T`:
  the translator resolves every use to `T` (`types.Unalias`) and emits
  no declaration; an exported alias in a library is recorded in the
  package summary so importers resolve it. Methods, modes and
  directives belong to `T`.
* **`uintptr`** is an unsigned integer type of pointer size (Copy,
  comparable, in `~uintptr` type sets). Conversions between `uintptr`
  and pointers stay rejected (`unsafe`, out of scope, 0064).
* **Constraint interfaces in unions** (`Signed | Unsigned`) flatten to
  the union of their type sets, as Go does; the body is checked per
  class of underlying type (0023).

**Implementation (M94 T6).** Aliases are rewritten away in the Go
source before anything else is planned, by the pre-pass that rewrites
self-referential slice fields (offsetfields.go; aliases.go): each use
(`A`, `pkg.A`, `A[args]`) becomes its target as go/types instantiates
it, with the aliases of translated packages removed at any depth; the
declarations (and a `type ( ... )` group of only aliases) are removed;
an import only removed code used is removed and one a target needs is
added. The rest of the translator and GBC's checkers never see an
alias. No summary entry is needed: an importer is type-checked with the
alias's package from source, so it resolves the alias as Go does
(`kv.Celsius` -> `units.Temp`). Not rewritten (GBC then rejects the
declaration as before): an alias embedded as a struct field (the field
name would change), an alias whose target names an unexported type or
field of another package, and the standard library's own aliases
(`os.FileMode`, declared by GBC's library) or any alias while lowering
the library. GBC syntax itself still has no alias declaration. `uintptr`
is a new basic kind (C `uint64_t`, `reflect.Uintptr`, `%T` `uintptr`),
in GBC syntax too. A union term that is a constraint interface with a
type set and no methods contributes its terms (checker `terms`, and the
translator's `typeSetAll`); an interface with methods, `comparable`,
`copyable` or no type set in a union stays rejected.

### 7. One-package fixes (no new semantics)

Each is a bug or a missing library member; none removes a checker
rejection. Each says why no soundness decision is needed.

* **a. `flag.Usage` and `FlagSet.Usage`** (x/mod/gosumcheck):
  `flag.Usage is not provided by GBC's package flag`. Provided as a
  mutex-guarded package variable of plain function-pointer type, as
  0047 guards a package variable written after initialization; the
  values stored are named functions or capture-free literals (the
  human's 2026-12-06 rule for function values in globals); `Parse`
  and callers read the pointer under the lock and call it after
  unlocking (so `Usage` may call `flag` functions). No borrow can
  dangle (no captures) and every access is synchronized.
* **b. `io.LimitReader`/`io.LimitedReader`** (gosumcheck): `io.LimitReader
  is not provided by GBC's package io`. A borrowing struct (0052): `R`
  borrows the reader (`mut[Reader]`), `N` counts down; the result is
  used where a `Reader` is borrowed (`io.ReadAll(io.LimitReader(r, n))`).
  The borrow is the checker's.
* **c. `nil` for a function parameter** (oklog/ulid/cmd/ulid calling
  getopt's `Getopt(args, nil)`): `cannot use nil (untyped nil) as
  func(getopt.Option) bool value` (repro: "invalid operation:
  mismatched types func(string) bool and untyped nil" in the callee).
  A function parameter that the callee compares with `nil` (or that a
  caller passes `nil`) is an owning, nil-able closure (`*func`, 0004),
  as fields already are; calling a nil one panics with Go's nil
  dereference message (the call is checked). No new rule: `*func` and
  its nil exist.
* **d. A function parameter stored in a field** (pmezard/go-difflib):
  `cannot use isJunk (type func(string) bool) as type *func(string)
  bool in struct literal`. The parameter becomes owning (`*func`), as
  0066 decision 7 made goroutine-captured parameters owning; callers
  pass owning closures (a named function becomes one, 0063).
* **e. Generic defined function types** (cenkalti/backoff): `reference
  types (ref/mut/view/mutview/func) and borrowing structs cannot be
  stored in a type definition` at `type OperationWithData[T any] func()
  (T, error)`. 0063 decision 7 applies to generic defined function types
  (`type OperationWithData[T any] *func() (T, error)`), with inference
  through it (`cannot infer T` today at `RetryWithData(func() (int,
  error) {...})`).
* **f. Functions with pointer parameters as a defined function type**
  (Masterminds/semver): `cannot use constraintTildeOrEqual (type
  func(*semver.Version, ...)) as type semver.cfunc in map literal`. The
  parameter modes of `cfunc` are inferred from the functions assigned to
  it (`ref[Version]` for a parameter none of them writes or keeps), as
  0048 lets a directive set them; a function whose modes differ is
  wrapped or rejected by the checker.
* **g. Unnamed array to a defined array type** (x/mod/sumdb/tlog):
  `cannot use sha256.Sum256(...) (type [32]uint8) as type tlog.Hash in
  return statement`. Go's assignability (identical underlying types,
  one side unnamed) for arrays, as GBC has it for `*func` (0063).
* **h. Conversion between pointers to defined struct types**
  (google/shlex): `cannot convert NewTokenizer(...) (type
  *shlex.Tokenizer) to type *shlex.Lexer`. `(*Lexer)(p)` with identical
  underlying struct types moves the box and retypes it (Go's
  conversion); `ref`/`mut` likewise keep their mode.
* **i. `Unwrap` returning a value derived from a field**
  (x/sync/singleflight): `Unwrap must return a field of its receiver`.
  `err, ok := p.value.(error); if !ok { return nil }; return err`
  becomes a borrowing assertion on the field (0005), returning the
  borrow or the static nil error (0028 decision 2). The result still
  borrows the receiver, checked by the checker.
* **j. A type assertion on an owned call result**
  (BurntSushi/toml/internal/tag): `cannot use expression (type
  ref[map[string]any]) as type map[string]any in assignment` at
  `typed[i] = Add("", v).(map[string]any)`. The asserted value is an
  owned temporary, so the assertion moves out of it (panicking on
  failure, as Go does) instead of borrowing it.
* **k. A multi-value call returned into an interface result**
  (x/mod/sumdb/dirhash): `cannot use *os.File value as io.ReadCloser in
  return statement` at `return os.Open(name)`; the same code with
  `f, err := os.Open(name); ...; return f, nil` is accepted today. The
  translator spills the call's results to temporaries before converting.
* **l. A borrowed writer as `exec.Cmd.Stdout`** (mitchellh/go-homedir):
  `cannot use &stdout (type ref[bytes.Buffer]) as io.Writer value in
  assignment: an owned interface value cannot be made from a
  reference`. `Cmd.Stdout`/`Stderr`/`Stdin` become maybe-owned fields
  (0052 decision 4): owned when given an owned writer, borrowed (with
  the `Cmd`'s lifetime) when given `&buf`; the checker keeps `buf`
  borrowed until the `Cmd` is dead.
* **m. `copy([]byte, string)`** (julienschmidt/httprouter): `invalid
  argument: copy source (*s)[:w] (type string) is not a slice, array or
  view`. Go's special case of `copy`: bytes of a string into a
  `mutview[byte]`.
* **n. A value with a pointer-receiver `String` in an interface**
  (spf13/pflag): `storing a IPNet value in an interface is not
  supported: IPNet has a pointer-receiver String method, which Go does
  not call on the stored value but GBC does (store a *IPNet)`. The
  stored value's dynamic method set is Go's (value-receiver methods
  only), so `fmt` prints it as Go does (fields, not `String()`); a
  gocompat fixture fixes the output.
* **o. Lending a closure to a callee that only calls it**
  (bmatcuk/doublestar): `globwalk.go:118:13: owning closure cannot
  capture g (type ref[doublestar.glob])`; the closure is passed as a
  `GlobWalkFunc` parameter that `doGlobWalk` only calls or passes on to
  parameters that are only called. Such a parameter of a named function
  type is given the borrowed underlying type `func(...)` (an owning
  `*func` value still coerces to it, 0004), so the literal can borrow.
  The callee cannot keep it: the checker rejects a store of a borrowed
  closure. Methods called on the parameter keep it owning.

**Implementation (M94 T9: a, b, k).**

* a: `flag.Usage` is `mutex[*func()]` in GBC's flag (usage_gbc.go), and
  `FlagSet.Usage` a field of the same type (the translator's table of
  lock-guarded closures, as 0069 decision 7's hooks: `*flag.Usage.Lock()
  = f`, `(*flag.Usage.Lock())()`, `(*fs.Usage.Lock()) == nil`). The
  translator rejects any other value than a named function or a
  capture-free literal for both (a package-level variable of another
  package is not a capture). The checker gives an exported
  standard-library global `mutex[F]` (`F` a function type) the flag
  `LockedFn`: its initializer is `mutex(f)` with `f` a code pointer,
  and other packages may use it only in those three forms, with a code
  pointer assigned, so GBC syntax cannot store a closure with captures
  or keep a guard either; function values behind a lock in other
  standard-library globals (the command line's `FlagSet`) are not
  function-pointer globals. `Parse` calls `flag.Usage` after releasing
  the command line's lock (the parse records that usage is due); the
  call holds `Usage`'s own lock, so a `Usage` that uses `flag.Usage`
  panics (checked lock) rather than reading the pointer and unlocking
  first, which a `*func` (not copyable) does not allow. `NewFlagSet`
  leaves `Usage` nil (Go: its default-usage method value), which prints
  the same default message.
* b: `LimitReader` returns the `LimitedReader` (a `//gbc:borrows`
  struct; `R` is a `ref[Reader]`, as `io.Reader`'s `Read` takes a
  shared receiver in GBC, and `N` is behind a lock), not an `io.Reader`:
  an owned interface value cannot hold a borrowed interface (0051), and
  Go code that passes the result on (`io.ReadAll(io.LimitReader(r, n))`)
  needs no interface.
* k: a pre-pass on the Go source (returnspill.go, beside aliases.go)
  rewrites `return f()` whose result types differ from the function's
  into `{ _r1, _r2 := f(); return _r1, _r2 }`, function literals
  included.

**Implementation (M94 T10: c, d).** A function-typed parameter of a
declared function is owning (`*func(...)`, the set 0066 decision 7
started with goroutine-captured parameters) when its function compares
it with `nil`, a caller passes `nil` for it, or its function stores it:
as an element or field of a composite literal, or by assignment to a
field, index, dereference or package-level variable
(`planNilableFuncParams`, generate.go). Callers pass `&func` literals
and named functions as owning closures; an owning parameter stored by
assignment makes the literal it is given escaping. Calling a nil one is
the checked nil dereference (Go's panic message and exit status 2). A
literal passed for such a parameter cannot capture a borrowed variable
(`owning closure cannot capture`), as before for fields.

**Implementation (M94 T11: e, f).** A generic defined function type is
an owning closure type like any other (`type OperationWithData[T any]
*func() (T, error)`); the checker infers a type argument through it
from a function literal, an `&func` literal or a named function (the
declaration's `func(...)` is unified with the argument's signature). A
method of a defined function type whose owning closure result captures
the receiver (backoff's `withEmptyData`) takes the receiver owned
(consumed), not borrowed. Named functions of the program used as values
only where Go converts them to one defined function type (semver's
`map[string]cfunc{"=": constraintEqual, ...}`) get their pointer
parameters inferred from their bodies instead of Go's modes (0029); the
type's spec then lends such a parameter shared (`ref[T]`) when every one
of the functions only reads it, and keeps `mut[T]` otherwise (a type
also given function literals keeps `mut[T]`). A function whose modes
then differ from the spec's (one writes what the others read, or keeps
it) is rejected by the checker (`cannot use f (...) as type cfunc`); no
adapter is generated.

**Implementation (M94 T12: g, h, i, j).**

* g: the checker's assignability between an unnamed and a defined type
  with identical underlying types (0063's rule for `*func`) covers
  arrays: the value is copied as any array.
* h: `(*L)(p)` between boxes whose element types have identical
  underlying types moves the box and retypes it (the IR lowers it as an
  ownership transfer, as conversions between identical underlying
  types already were). Of a borrowed pointer parameter or receiver
  (shlex's `(*Tokenizer)(l).Next()`), the translator writes the borrow
  conversion `mut[Tokenizer](l)` or `ref[Tokenizer](l)` (0044), and the
  conversion's uses are the parameter's (lendconv.go).
* i: an `Unwrap` method may return the result `v` of the one statement
  `v, ok := recv.F.(error)` (a borrowing comma-ok assertion on a field
  of the receiver; `v`, `ok` not assigned again), and `return nil` as
  the only statement of `if !ok { ... }`, which returns `v` (it refers
  to a nil error when the assertion fails, 0005). `x.Unwrap() == nil` on
  such a method compares what the borrow designates, as
  `errors.Unwrap(x) == nil` does.
* j: a pre-pass on the Go source (asserttake.go) spills `f()` of
  `lhs = f().(T)`, `v := f().(T)` and `return f().(T)` (one value, `T`
  neither an interface, a pointer nor implicitly copyable, nothing else
  in the statement calling a function) to a variable `_gbctakeN`, and
  the assertion on it is written `take(*mut(_gbctakeN).(T))`: checked
  (Go's panic), the value moved out, the zero `T` left in the interface
  dropped with it. GBC syntax gains nothing new. A failed assertion
  names the asserted type as written (`x.(T)` fails with "not T", Go's
  message; `x.(*T)` with "not *T"); before, every non-interface target
  was named `*T`.

**Implementation (M94 T13: l, m, n).**

* l: `exec.Cmd` is a borrowing struct `Cmd[a]` whose `Stdin`, `Stdout`
  and `Stderr` are interface values carrying the lifetime (`io.Reader[a]`,
  `io.Writer[a]`, 0052 decision 6) rather than maybe-owned fields
  (decision 4b covers slices only): an owned reader or writer moves in
  as before, and `exec.Lend(&buf)` (GBC only; a `bytes.Buffer`, whose
  `Write` takes a shared receiver) is a writer borrowing `buf` for `a`.
  The translator writes `cmd.Stdout = exec.Lend(&buf)` for Go's
  `cmd.Stdout = &buf` (and `Stderr`, and the fields of a `Cmd` literal);
  the checker keeps `buf` borrowed while the `Cmd` is used, and, as the
  `Cmd` has a destructor, until it is destroyed, so `buf` must be
  declared before the `Cmd` (homedir's order). Other borrowed writers
  (a `*strings.Builder`, a borrowed `io.Writer`) are still rejected:
  an interface value cannot hold a borrowed interface (it may be sent
  to another goroutine), and a generic lending box is not supported yet.
  (Default taken under the human's delegation of 2026-12-10;
  accepted by the human 2026-12-11: lifetime-carrying interface fields
  instead of a new maybe
  interface type.)
* m: the translator writes Go's `copy(dst, s)` of a string as
  `copy(dst, []byte(s))` (one more copy, into a temporary); GBC syntax
  is unchanged.
* n: the translator no longer rejects a value whose type has its own
  pointer-receiver `String`, `Error` or `GoString` stored in an
  interface: a value Go stored (0043 decision 2's value descriptor) has
  Go's value method set, in which only value receivers and
  `/*gbc:value*/` methods are. Its formatter calls only those, so `fmt`
  prints its fields as Go does, and conversions to an interface
  (assertions, type switches, comma-ok) fail for it where Go's fail. A
  pointer-receiver method promoted from an embedded field is still
  rejected (the value descriptor does not follow embedding).

**Implementation (M94 T14: o).**

* The translator (lentfuncs.go) gives a parameter of a local defined
  function type without methods or type parameters the borrowed type
  `func(...)` (with the defined type's parameter modes) when its function
  is a declared function or method only called directly (not a function
  value; a method whose name no interface of the program has), and each
  use of the parameter is a call of it or an argument to another such
  parameter, possibly inside function literals that borrow (not
  escaping, not run by `go`). A literal passed to it borrows. The
  checker lends a value of a defined owning closure type to a `func(...)`
  of the same signature (the IR borrows it, as `*func` to `func`). A
  parameter stored, compared with nil, captured by a goroutine or with a
  method of its type called keeps the owning type, and a literal passed
  to it the "owning closure cannot capture" error.

**Implementation (M94 T21, a plan change from T1: x/mod/module's
deferred closure).** `defer func() { if err != nil { err = &E{Err:
err} } }()` moves the captured named result out of a borrowing closure
("cannot move captured variable err out of a borrowing closure (it may
be called again)"). The statement assigns `err` again, so the move is
written `take(err)` (puttake.go, a repair of that diagnostic): the
value moves into the new one and the variable is zero only until the
same assignment stores it back, so any later call and the function's
return see a value, as in Go. Only `x = E` with `x` the captured
variable itself, used exactly once in `E` and not inside a function
literal in `E`, qualifies; any other move out of a captured variable
keeps the error. If `E` panics after the take, `x` is left zero where
Go keeps the old value (limitations.md).

### 8. A variable that is owned and then a re-slice of itself

Reaches: agnivade/levenshtein (N2), later samber/lo/it (`seq.go:688`),
x/mod/sumdb/tlog (`tlog.go:262`, after 7g).

```go
var x []int
if n > 4 {
	x = make([]int, n)
} else {
	x = make([]int, 4)
	x = x[:n]
}
```

```
main.go:8:7: error[translate]: cannot translate: x is assigned a borrow (x[:n], line 11) and an owned value here: a variable declared without a value is a reference only when every assignment borrows (use two variables)
tlog.go:262:8: error[translate]: cannot translate: cannot assign view[tlog.Hash] to []tlog.Hash   (hash, hashes := subTreeHash(0, n, hashes))
levenshtein.go:46:2: error[translate]: cannot translate: cannot assign view[int32] to []int32   (s1, s2 = trimLongestCommonSuffix(s1, s2), after N2)
```

**Rule (no decision needed).** An assignment `x = x[i:j]`, or `x, ... =
f(..., x, ...)` whose result borrows `x`, to a variable that is
otherwise owned:

* `x = x[:hi]` (or `x[0:hi]`) with elements that own nothing is 0066
  decision 1's in-place resize (the human's rule): `x` stays owned.
* Otherwise the translator splits the variable: the owned value keeps
  a hidden name (`x_own`) that lives to the end of `x`'s scope, and `x`
  becomes a view of it from that assignment on (a `mutview` when
  written through). This applies only when `x_own` is not used after
  the split except through `x` and `x` is not moved, returned or stored
  as owned afterwards; the checker verifies the borrow.

Still rejected: a variable that is a new slice on one path and a
re-slice of *another* variable on the other (x/text's
`resizeRange`: `b = s.b[:n]` or `b = make(...)`, then `s.b = b`): it
needs a maybe-owned local (0052's `maybe` type for locals), an
unresolved question here.

**Implementation (M94 T8).** `x = x[:hi]` (or `x[0:hi]`) no longer
counts as a borrow among the assignments of a variable declared without
a value, so N2's `x` is owned and resized. For a `[]T` of a type
parameter the resize needs `T` to own nothing: `T` is inferred
`copyable` (the truncation of owning elements is decision 12, T18). A
slice parameter whose every reassignment is a view of itself (`p =
p[a:b]`, or a call result borrowing the parameter it is passed for,
recursion included) stays a view, and a function returning it, or a
local assigned such a call's borrowing result (`th, hashes :=
subTreeHash(lo, hi, hashes)` in a nested block), borrows it (tlog's
`leafProof` and `treeProof`); a parameter only ever resized (`r =
r[:w]`) is not narrowed and stays owned with its result (regexp/syntax's
`cleanClass`; fixed 2026-12-10, progress/maintenance.md). The split is a repair: when
GBC rejects a view assigned to an owned local (`cannot assign view[T]
to []T`, or a self re-slice whose copy is not exact), the variable is
renamed `_x` in its declaration, its uses before the assignment and the
assignment's right-hand side, and the assignment declares the view
(`x, y := f(_x, _y)`); only for an assignment in the declaring block
whose other targets are blank or declared in that block, with no
function literal using `x` and no `&x`. The existing exact copy of
`x = x[a:b]` (`clone`) is kept where it applies.

### 9. Zero values and copies of a type parameter

Reaches: samber/lo/parallel (N5).

```go
func Map[T any, R any](xs []T, f func(T, int) R) []R {
	out := make([]R, len(xs))
	for i, x := range xs {
		out[i] = f(x, i)
	}
	return out
}
```

```
main.go:6:9: error[translate]: cannot translate: make([]R, n) needs zero values but element type R has none; start empty and append
main.go:7:9: error[translate]: cannot translate: cannot copy element of non-copyable type T out of xs; use `for i := range xs` and borrow &xs[i]
```

**Decision needed (language, not soundness).** Instantiation is
checked at the call, so no option weakens a rejection:

* **(A)** infer `copyable` for both (0023 already infers it from
  copies): accepted, but `Map[string, string]` is then rejected at the
  call (strings are not Copy).
* **(B)** add a predeclared constraint `zeroable` (every owned type
  with a zero value: numbers, strings, slices, maps, nil-able boxes and
  closures, structs and arrays of them) inferred for `make([]R, n)` and
  `var z R`; infer `copyable` for a range copy only when the element is
  copied, and otherwise rewrite the copy to a borrow when the value is
  only passed to a `ref`/view parameter.

**Recommendation: (B)**: `zeroable` keeps strings usable as `R`; `T`
in lo/parallel's `Map` is passed by value to `f`, so `T` is inferred
`copyable` there (callers with string elements are rejected at the
call, with 0023's message).

**Implementation (M94 T15).** Decision: (B), recorded in planning
(2026-12-09) and confirmed as the default taken under the human's
delegation of 2026-12-10 (pending review). `zeroable` is a predeclared
constraint (`types.Zeroable`: no destructor, no reference); its
archetype keeps the opaque destructor (values move, no `clone`) but has
a zero value, so `var z T`, `make([]T, n)`, `take` and `new(T)` check in
the body. Instantiation reports `X does not satisfy zeroable (type
argument for T of F): X has no zero value`. The translator constrains
an `any` type parameter with `zeroable` on GBC's `make([]T, n) needs
zero values`, `use of possibly uninitialized z (type parameter T ...)`
and `does not satisfy zeroable` (in a generic caller), and with
`copyable` on `cannot copy element of non-copyable type T out of xs` (a
range copy) as on other copies; `copyable` wins when both apply (its
archetype already has a zero value). Not done: rewriting a range copy
to a borrow when the element is only passed to a `ref`/view parameter
(no corpus package needs it; the copy still infers `copyable`).
lo/parallel's `Map` writes `result[_i]` from goroutines, a borrow error
(its next blocker, no plan).

### 10. `errors.As` with an `interface{}` target

Reaches: pkg/errors (N1).

```go
func As(err error, target interface{}) bool { return errors.As(err, target) }
```

```
main.go:9:54: error[translate]: cannot translate: errors.As with a target of interface type interface{} is not supported: GBC's errors.As[T] needs the target's type T when it is compiled (call errors.As with &target of a concrete type)
```

**Decision needed (design; not soundness under the recommendation).**

* **(A) Generic forwarders.** A function whose `interface{}` parameter
  is used only as `errors.As`'s target becomes a generic forwarder:
  `func As[T any](err ref[error]) (ref[T], bool)`, recorded in the
  package summary; callers' `pkgerrors.As(err, &target)` are rewritten
  as 0028 decision 6 rewrites `errors.As`. No new checker rule
  (`errors.As[T]` is unchanged).
* **(B) Run-time target.** `errors.As(err, target any)` finds the
  dynamic type through type descriptors (0038) and writes into
  `*target`: a write through a pointer held in an interface (0057's
  reflect-setter question) and, for a borrowed chain element, a borrow
  stored in the caller's variable. **That option would need the
  human's soundness decision**; not recommended.
* **(C) A `//gbc:unsupported` suggestion** in the error (the function
  is a pure forwarder): the package then counts as `needs-hints`.

**Recommendation: (A), with (C)'s suggestion added to the message for
forwarders (A) cannot handle.** Measured: with the forwarder marked
`//gbc:unsupported` (scratch copy), pkg/errors' next errors are
`errors.go:127:30: qualified type fmt.State is not supported by GBC`
(its `Format(s fmt.State, verb rune)` methods; `fmt.Formatter`, 0070
unresolved, no plan): pkg/errors stays blocked after this item.

**Implementation (M94 T16).** Decision: (A) with (C)'s suggestion,
recorded in planning (2026-12-09) and confirmed as the default taken
under the human's delegation of 2026-12-10 (pending review). A function
`F(err error, target interface{}) bool` whose whole body is `return
errors.As(err, target)` is written `func F[T interface{ zeroable;
Error() string }](err ref[error]) (ref[T], bool) { r, ok :=
errors.As[T](err); return r, ok }` (asforward.go); `zeroable` (decision
9) gives `errors.As[T]` its static zero, `Error()` makes the type
switch on `T` possible. Callers' `F(err, &target)`, in its package or an
importer (the decision reads only `F`'s own declaration, M49), are
rewritten as `errors.As` calls are (0028 decision 6, same placement
rules); a pointer target's type argument is the pointed-to type (`x.(*T)`
is `x.(T)` in GBC), so a pointer-receiver `Error` satisfies the
constraint. Any other `interface{}` target keeps the error, now naming
the forwarder form and suggesting `//gbc:unsupported "uses errors.As
with an interface target"` above the function (not in `main`/`init`).
Not covered: interface-typed targets of a forwarder that do not embed
`error`, and a target compared with nil after a failed match (as for
`errors.As`).

### 11. `runtime.Caller` and `runtime.FuncForPC`

Reaches: pborman/getopt (behind oklog/ulid/cmd/ulid, after 7c), N7.

```
main.go:9:26: error[translate]: cannot translate: runtime.Caller is not provided by GBC's package runtime (docs/design/0014-stdlib.md); reached (main → where)
main.go:13:17: error[translate]: cannot translate: runtime.FuncForPC is not provided by GBC's package runtime (...)
```

**Rule (library, no ownership content).** GBC records no call frames
(0068). `runtime.Caller(0)` is resolved at compile time: the pc is an
index into a per-program table of call sites (function name in Go's
`path/pkg.Func` form, file, line); `FuncForPC(pc)` returns a `*Func`
whose `Name`, `FileLine` and `Entry` read the table, nil for an unknown
pc. `runtime.Caller(skip)` for `skip > 0` returns `ok == false` (Go
allows it), so getopt's `init` takes its `!ok` path for callers.
**Compatibility:** class 2 (listed by `-explain`): `Caller(n)` with
`n > 0` reports no caller; `Callers` and stack traces stay unsupported.

**Implementation (M94 T17).** No decision. `runtime.Caller(0)` with a
constant 0 becomes `runtime.CallerSite(name, file, line)` (callers.go;
a GBC-only function of package runtime, stdlib/gosrc/runtime/caller.go)
with Go's function name (`path/pkg.F`, `main.F` in package main,
`pkg.(*T).M`, `pkg.T.M`, `pkg.init.N`, closures `pkg.F.funcN` numbered
in source order over the declaration and `pkg.<enclosing closure's
name>.funcN` inside another closure, Go 1.26's names), the file's
absolute path and the line. `CallerSite` registers the site in a table
behind a mutex; the pc is its index plus one, the same for every call
of one site. `FuncForPC` reads the table (nil for 0 or an unknown pc);
`FileLine` and `Entry` report the `Caller(0)` site (GBC knows no other
pc of a function). Any other `Caller(skip)` stays `runtime.Caller`,
which returns `0, "", 0, false`, and is listed by `gbc build -explain`
("reports no caller ..."). Not provided: `Callers`, `CallersFrames`,
`Stack`; names of generic functions and of closures in package-level
initializers may differ from Go's.

### 12. go-diff: changing a slice through a window of itself

Reaches: sergi/go-diff/diffmatchpatch (`diff.go:852`, `1050`,
`patch.go:460`, `548`).

```go
diffs = append(diffs[:pointer+1], diffs[pointer+2:]...)          // delete one element
diffs = append(diffs[:pointer], diffs[pointer+1:]...)            // delete one element
patches = append(patches[:x], append([]Patch{patch}, patches[x:]...)...) // insert
return slice[:end]                                               // splice's truncation (diff.go:65)
```

```
diff.go:852:21: error[translate]: cannot translate: cannot append to a view: diffs[:pointer + 1] borrows a fixed window of a slice; append to the owning slice, or copy it first (//gbc:clone on the statement that makes it)
patch.go:548:22: error[translate]: cannot translate: cannot append to a view: patches[:x] borrows a fixed window of a slice; append to the owning slice, or copy it first (...)
patch.go:548:58: error[translate]: cannot translate: append(dst, patches[x:]...) copies the elements, but diffmatchpatch.Patch is not copyable; append them one at a time (moving or cloning each)
diff.go:65:10: error[translate]: cannot translate: cannot use slice[:end] (type view[diffmatchpatch.Diff]) as type []diffmatchpatch.Diff in return statement; a sub-slice borrows its slice in GBC (add //gbc:clone above line 65 ...)
```

(`Diff` holds a string, `Patch` a `[]Diff`: both element types own
memory.)

**Decision needed (soundness, the human).** These idioms change an
owned slice through a window of itself. The human's 2026-12-06 rule
(0066 decision 1) allowed in-place re-slicing only for elements that
own nothing and kept the rejection for owning elements; accepting these
forms for `Diff` and `Patch` goes beyond it. Options:

* **(A) Keep rejecting.** go-diff stays blocked (no directive fixes
  `append` to a view).
* **(B) In-place operations on an owned slice.** The translator
  recognizes, on an owned slice `s` (the same place on both sides, no
  live view of it):
  * `s = append(s[:i], s[j:]...)` with `j >= i` evident (`j` is `i`
    plus a non-negative constant, or the same expression) is a
    *delete*: the elements `[i, j)` are dropped, the tail moves down,
    the length is `len - (j-i)`, the capacity stays (Go's
    `slices.Delete`);
  * `s = append(s[:i], append([]T{v...}, s[i:]...)...)` is an
    *insert*: the `v` are moved in at `i` (Go's `slices.Insert`);
  * `s = s[:hi]` / `return s[:hi]` with `hi <= len(s)` on owning
    elements is a *truncation*: the elements `[hi, len)` are dropped.
  Bounds are checked with Go's messages. Slots past the length are
  never exposed for owning elements: growing up to the capacity stays
  rejected for them (0066 decision 1), so the dropped elements can never
  be read.
* **(C) Copy instead.** Rewrite to fresh slices (`clone(s[:i])` plus
  clones of `s[j:]`), dropping the old: needs exact clones (`Diff` yes,
  `Patch` no), costs an allocation per delete, still rejects
  `patch.go:548`.

**Recommendation: (B).** It is sound by construction: `s` is owned and
exclusively borrowed for the statement, each element is dropped or
moved exactly once, and nothing beyond the length is readable. **What
differs from Go** (class 2, `-explain`): Go leaves the removed or
duplicated elements in the backing array, visible through another slice
header of the same array; GBC has no second header (a live view makes
the statement a borrow error), so only a program that re-slices past
the length could notice, and that stays rejected for owning elements.
For `j < i` in the delete form (Go duplicates elements), the statement
keeps today's error.

**Implementation (M94 T18).** (B), the human's decision of 2026-12-09.
GBC syntax gains two in-place statements, provided by the compiler in
package `slices` (Go's names and argument order):
`s = slices.Delete(s, i, j)` destroys the elements `[i, j)` once and
moves the tail down; `s = slices.Insert(s, i, v...)` makes room at `i`
and moves the values in (a spread `v...` copies, so its elements must
be Copy). `s` is an owned slice (`[]T`, any element type) and the same
variable or field path on both sides (as `s = append(s, x)`); either
call anywhere else, or on a view, is a type error ("slices.Delete
changes a slice in place in GBC: ..."). The statement writes `s`
exclusively, so a live view or element borrow of `s` is a borrow error;
the length shrinks or grows, the slots past it are zeroed, and nothing
past the length is ever readable. The bounds are checked first, in the
order and with the messages of Go's `append(s[:i], s[j:]...)` and
`append(s[:i], append([]T{v...}, s[i:]...)...)` (`s[:i]` against the
capacity, then `s[j:]`/`s[i:]` against the length; `Delete` also needs
`i <= j`); a failed check destroys the values not yet moved in. For a
direct call Go's own `slices.Delete` words a `j` past the length as
`[:j] with capacity len` where GBC says `[j:len]` (limitations.md).
There is no truncation syntax: GBC's `s = s[:hi]` on owning elements
stays a view (a type error when assigned to `s`), and a truncation is
`s = slices.Delete(s, hi, len(s))`. The translator (sliceops.go) writes
Go's delete and insert forms as these calls when `s` is a variable or
field path (no index or call) the same on both sides and, for the
delete, `j >= i` is evident (the same expression, or the same base plus
a constant at least `i`'s); elements of `[]T{...}` written with their
type elided get it. A truncation is a repair of GBC's "cannot use s[:hi]
(type view[T]) as type []T": `s = s[:hi]` of an owned slice whose
elements own memory and are not exactly cloneable, and `return s[:hi]`
of an owned local (not defined as a sub-slice) or a parameter inferred
owned, become `s = slices.Delete(s, hi, len(s))` (and `return s`). Exact
clones keep today's `s = clone(s[:hi])`: code that reuses a buffer up to
its capacity (`s = s[:0]; if cap(s) < n { s = make(...) }; s = s[:n]`,
encoding/csv) relies on the copy dropping the capacity to take its
`make` path, which an in-place truncation would not. A bound that
evidently grows (`s[:cap(s)]`, `s[:len(s)+1]`) is never truncated: Go
grows into the capacity there, which GBC never does for owning elements
(the statement keeps its earlier translation or error). Other bounds
between the length and the capacity panic at run time
(`slice bounds out of range [hi:len]`) where Go grows the slice, a
class 2 difference. `v := s[i]` followed by the delete of exactly
`[i, i+1)` moves the element out with `take` (go-diff's `bigpatch :=
patches[x]`), so the delete destroys its zero value. The stdlib lowering
now truncates regexp/syntax's parser stack and text/tabwriter's lines
in place (they were deep copies). Not done: deletes and inserts on an
element path (`a[k].s = append(a[k].s[:i], ...)`), the two-statement
`copy(s[i:], s[j:])` shift (go-diff's splice; a borrow error, see
progress/M94).

### 13. dirhash: borrowed pointers kept in a map

Reaches: x/mod/sumdb/dirhash (after 7k), `hash.go:123`:

```go
z, err := zip.OpenReader(zipfile)
defer z.Close()
zfiles := make(map[string]*zip.File)
for _, file := range z.File {
	files = append(files, file.Name)
	zfiles[file.Name] = file
}
zipOpen := func(name string) (io.ReadCloser, error) {
	f := zfiles[name]
	if f == nil {
		return nil, fmt.Errorf("file %q not found in zip", name)
	}
	return f.Open()
}
return hash(files, zipOpen) // hash Hash: func(files []string, open func(string) (io.ReadCloser, error)) (string, error)
```

```
hash.go:123:9: error[translate]: cannot translate: cannot copy element of non-copyable type *zip.File out of z.Reader.File; use `for i := range z.Reader.File` and borrow &z.Reader.File[i]
hash.go:76:32: error[translate]: cannot translate: owning closure cannot capture dir (type ref[string]): the closure may outlive the borrowed data; ...
```

Two parts: the map of pointers into `z.File`, and the closures
(`zipOpen`, `osOpen` capturing `dir`/`prefix`) passed as the `open`
parameter of the `Hash` function type.

**Decision needed (design; soundness only under option (B)).**

* **(A) Index map.** A local `map[K]*T` whose values are only elements
  of one slice (a range by value over it, or `&s[i]`), which the
  function does not change while the map lives, becomes `map[K]int`
  (the index); each read `m[k]` becomes `&s[m[k]]` (a missing key
  yields nil as before: the map stores `index+1`, 0 meaning absent). No
  new type: the map owns ints, the borrow of `s` at each use is the
  checker's. Plus 7o for the closures: the `open` parameter of `Hash`
  (a function type inside a named function type) is borrowed when
  every function of type `Hash` in the package only calls it (0048 may
  state it with a directive for exported types other packages
  implement).
* **(B) Borrowing maps.** A new map type whose values are references
  (`map[K]ref[T]` with a lifetime), Rust's `HashMap<K, &T>`: general,
  but a new lifetime-carrying container type in the checker, so **a
  soundness review by the human**.
* **(C) Keep rejecting** (dirhash stays blocked).

**Recommendation: (A)**: sound by construction, translator-only; (B)
left for a plan that needs borrowing containers more broadly.

**Implementation (M94 T19).** Decision: (A), recorded in planning
(2026-12-09) and confirmed as the default taken under the human's
delegation of 2026-12-10 (pending review).

* The index map is a Go-source pre-pass (indexmaps.go, beside
  offsetfields.go's rewrites). A local `m := make(map[K]*T)` (or
  `map[K]*T{}`) qualifies when every use of `m` is a store `m[k] = v`
  with `v` the value variable of a `for _, v := range S` around it (`S`
  a `[]*T`, the same `S` for every store, neither `v` nor a named index
  written in the body) or a read `f := m[k]` directly followed by `if f
  == nil { ... }` (no init, no else, ending in a return or a panic, `f`
  not used inside it nor written later). `S` is a path of fields from a
  local variable or parameter `r` that every read sees as itself, and
  `r` is used, outside deferred calls, only to read: no assignment of
  `r`, of a field or an element on its path, no `&`, no method call, no
  call argument, no copy of a slice header. Then
  `map[K]*T` becomes `map[K]int`, the store `m[k] = i + 1` (`i` the
  range's index, a fresh `_gbcixN` for `_`), and the read
  `_gbcixN := m[k]; if _gbcixN == 0 || S[_gbcixN-1] == nil { ... };
  f := S[_gbcixN-1]`: a nil element of `S` takes the nil branch as in
  Go, and a later store of the same key wins as in Go. Any other shape
  keeps the map of pointers and its error.
* 7o for the closures: an argument of unnamed function type is lent
  (not moved, so a local variable holding a literal stays a borrowing
  closure) when the parameter it is passed to has the borrowed type
  `func(...)`: a `func(...)` parameter of a declared function that does
  not own it (not stored, nil-compared or captured by a goroutine, 0066
  decision 7, 0072 7c, d), a lent parameter (7o), or a `func(...)`
  parameter of the signature of a local variable or parameter whose
  type is a defined function type of the program or an unnamed function
  type (`hash(files, osOpen)` with `hash Hash`). `Hash`'s `open` was
  already the borrowed `func(...)` (a parameter inside a function type);
  a function of type `Hash` that keeps `open` takes an owning `*func`
  and cannot be converted to `Hash` (the existing "cannot use ... as
  type" error), so no check of the type's functions is needed.

## Examples

Accepted after M94 (subject to the decisions above):

```go
var once sync.Once
once.Do(func() { n++ })                              // 1a

func (r *Regexp) re() *regexp.Regexp { r.once.Do(r.build); return r.rx } // 1b

var BigKiByte = (&big.Int{}).Mul(BigByte, bigIECExp) // 2: owned initializer
var table = map[string]*big.Int{"ki": BigKiByte}     // 2: exact clone of a read-only global

type Map = sync.Map                                  // 6
type Unsigned interface{ ~uint | ~uintptr }          // 6

flag.Usage = usage                                   // 7a
data, err := io.ReadAll(io.LimitReader(body, 1<<20)) // 7b
fs.Getopt(os.Args, nil)                              // 7c
type OperationWithData[T any] func() (T, error)      // 7e
return sha256.Sum256(buf[:])                         // 7g: [32]byte as Hash
return (*Lexer)(NewTokenizer(r))                     // 7h
cmd.Stdout = &stdout                                 // 7l
copy(*buf, s[:w])                                    // 7m

x = make([]T, 32); x = x[:n]                         // 8 (plain elements: resize)
hash, hashes := subTreeHash(0, n, hashes)            // 8 (split: hashes is a view from here)

diffs = append(diffs[:p], diffs[p+1:]...)            // 12 under (B)
```

Still rejected:

```go
func (r *Regexp) Reset() { r.rx = nil }             // 1: write of a once-guarded field outside Do
var p = &BigByte                                    // 2: a global borrowing a global
func run(f func()) { stored = f }                   // 7o: a borrowed closure parameter kept
b = s.b[:n] /* or */ b = make([]byte, n)            // 8: owned or a view of another variable
diffs = append(diffs[:i+1], diffs[i:]...)           // 12: j < i (Go duplicates elements)
patches = patches[:cap(patches)]                    // 12: owning elements never grow past len
errors.As(err, target) // target interface{} not a pure forwarder parameter (10)
```

## Ownership invariants

* 1: one write of the guarded group, under the cell's lock, before the
  done word is published; readers hold `ref[G]` after an acquire, or
  (C) read a zero value without touching `G`; no `mut[G]` after `Do`.
* 2: globals hold owned boxes and are read-only after initialization;
  clones in initializers are exact copies of read-only values.
* 5 (B): shared handles of `Sync` values; a deleted value lives while a
  loader holds a handle.
* 7, 8, 10 (A), 11, 13 (A): rewrites into forms the checker already
  verifies (borrowing structs, `*func`, views, maybe fields, index maps).
* 12 (B): the slice is owned and exclusively borrowed by the statement;
  each removed element is dropped once, each inserted element moved
  once; no slot past the length is readable for owning elements.

## Compatibility impact

More Go programs translate; nothing accepted before is rejected. Class
2 differences, each listed by `gbc build -explain` and in
docs/limitations.md: 1 (C) a racy read before `Do` finished sees the
zero value; 5 (C) only, if chosen; 11 `Caller(n > 0)` reports no
caller; 12 (B) removed elements are not left in the backing array. GBC
syntax gains `sync.Once`, `sync.Map`, `uintptr`, type aliases (as names
only) and `zeroable` (9 (B)).

## Unresolved questions

* A maybe-owned local slice (8, x/text's `resizeRange`), reusing 0052's
  `maybe` type.
* Borrowing containers (13 (B)); `'static` borrows between globals (2).
* `fmt.Formatter`/`fmt.State` (pkg/errors' next blocker; no plan).
* sumdb's double-checked `cacheEntry.result` (written under a mutex,
  read after an atomic load) after 5 (B): a guarded-field question for
  M98.
* gorilla/mux's routes stored in a map they reach (3): M97 or shared
  handles.
* Known bugs no corpus package reaches first (M74, M75, M84 lists in
  the plan) stay out of this round.
