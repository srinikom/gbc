# 0074 — Package-level variables written after start-up

Status: implemented (M98, 2026-12-11; accepted, delegated, 2026-12-09). The human decided the
soundness questions on 2026-12-09: decision 3 (B), owned interface values
anywhere in a package-level variable's type (inside `mutex[T]`, slices,
maps, structs) are accepted in user packages (the human confirmed the
broader wording the same day); decision 4
(B), an unexported hook variable replaced without a lock gets its own
lock, held for each access (`-explain` lists the serialization and
deadlock difference); decision 6, command-line program state written
from `main` is out of M98 and goes to its own plan (M105). Decided
under the delegation: 1, 2, 5 (a), 7 as written. Plan:
M98-globals-written-after-start. Builds on 0013
(package-level variables: read-only, mutex-guarded and atomic globals,
the 2026-12-06 function-pointer amendment), 0047 (held guards,
`//gbc:locked`, decisions 5-7), 0055 (set-once globals; decision 6
leaves "writes in `main` before its first `go`" open), 0059 (M90:
goroutines held until `main`, `//gbc:registry`), 0039 (owned interface
values are Send and Sync), 0072 (M94: `once[T]`).

Items marked **Decided (the human, 2026-12-09)** would make GBC accept
code it rejects today on concurrency grounds; their options are kept as
the record of the decision. The human's earlier
decisions stand: package-level variables written after initialization
stay rejected as in safe Rust unless a rule makes them sound (2026-12-05,
0055); a package-level function value holds only code pointers and a
capturing literal such as getopt's `CommandLine` stays rejected
(2026-12-06, 0013 amendment, option (b)).

Every diagnostic below was produced on main 2bb1eb02 with `gbc check` /
`gbc run` against a scratch copy of the corpus package or a scratch
repro; every repro was also run under `go run` (output in its comment).

## Motivation

The M96 triage (docs/ecosystem.md "M96 re-run") puts four packages on
M98: `samber/lo`, `lo/internal/xtime`, `lo/it` (all three stop at
`internal/xtime/time.go:9`) and `google/uuid` (`node.go:12`). This
document lists every package-level variable of those modules that is
written after initialization, by whom, and how Go synchronizes it, and
proposes rules for each shape.

### Census (module cache, lo v1.53.0, uuid v1.6.0)

| Variable | Declared | Written by (after init) | Read by | Go's synchronization |
|---|---|---|---|---|
| `xtime.clock Clock` = `&RealClock{}` | `internal/xtime/time.go:6` | `SetClock(c)` (exported; no caller anywhere in the module, tests included) | `Now`, `Since`, `Until`, `Sleep`, called by `lo.Attempt*` (`retry.go:177-245`) from any goroutine | none |
| `lo.MustChecker`, `lo.Assert`, `lo.Assertf` (exported function variables, capture-free literals) | `errors.go:34, 359, 373` | nobody in the module (user hooks: a user program may assign them) | `Must*`, `Assert*` | none |
| `uuid.ifname string`, `uuid.nodeID [6]byte` | `node.go:13-14` (in `var ( nodeMu sync.Mutex; ifname; nodeID; zeroID )`) | `SetNodeID` directly; `setNodeInterface` (helper) called from `SetNodeInterface`, `NodeID`, `NewUUID` (`version1.go:36`), `NewV6` (`version6.go:48`) | same, plus `NodeInterface` | `nodeMu`, held by every caller of the helper; three functions use `defer nodeMu.Unlock(); nodeMu.Lock()` (defer first) |
| `uuid.zeroID [6]byte` | `node.go:15` | never written | `NodeID`, `NewUUID`, `NewV6` | (read-only) |
| `uuid.interfaces []net.Interface` | `node_net.go:11` | `getHardwareInterface` (lazy cache), called only from `setNodeInterface` | `getHardwareInterface` | `nodeMu`, transitively (two calls deep) |
| `uuid.lasttime uint64`, `uuid.clockSeq uint16` | `time.go:27-28` (after `timeMu sync.Mutex`) | helpers `getTime`, `setClockSequence`, `clockSequence` called from `GetTime`, `ClockSequence`, `SetClockSequence` | same | `timeMu` (defer-first order) |
| `uuid.lastV7time int64` | `version7.go:81` (another file than `timeMu`) | `getV7Time` | `getV7Time` | `timeMu` (`Lock(); defer Unlock()`) |
| `uuid.timeNow func() time.Time` = `time.Now` | `time.go:30` | only tests (`uuid_test.go:230-232`, a literal and a deferred restore) | `getTime`, `getV7Time` | none (tests are sequential) |
| `uuid.rander io.Reader` = `rand.Reader` | `uuid.go:40` | `SetRand(r)` (exported; `SetRand(nil)` restores `rand.Reader`) | `NewRandom` (no lock), `randomBits` (under `nodeMu` or `timeMu`), `newRandomFromPool` (under `poolMu`) | none: a concurrent `SetRand` races in Go |
| `uuid.poolEnabled bool` | `uuid.go:41` | `EnableRandPool`, `DisableRandPool` (documented "not thread-safe") | `NewRandom` | none; GBC already lowers it to `atomic.Bool` |
| `uuid.poolPos int`, `uuid.pool [256]byte` | `uuid.go:43-44` (after `poolMu`) | `newRandomFromPool`, `DisableRandPool` | same | `poolMu` (works today, repro r5) |

Three shapes follow:

* **S1, replaceable hooks**: a variable that an exported setter replaces
  without any lock (`clock`, `rander`; test-only `timeNow`). Go code is
  racy if a setter runs concurrently with a reader; in practice setters
  run in set-up code.
* **S2, mutex-guarded state written in helpers**: Go code is correctly
  synchronized, but the writes are in functions called with the lock
  held, and three lock regions are written `defer mu.Unlock();
  mu.Lock()`. GBC's translator does not see them as lock regions.
* **S3, command-line program state** (not in lo or uuid; found while
  drafting M100 in `github.com/jaypipes/ghw/cmd/ghwc`, the
  typical cobra program): flag variables bound by
  `rootCmd.PersistentFlags().BoolVar(&debug, ...)` in `init`, `version =
  v` written by `Execute` called from `main`, and the `*cobra.Command`
  tree mutated in `init` (`AddCommand`) and executed from `main`.

What GBC reports today:

```
lo/internal/xtime/time.go:9:2: error[translate]: cannot translate: package-level variable clock is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)
```

With `SetClock`'s write removed, `xtime` still fails, because
`FakeClock.Sleep` mutates its receiver, so `Clock.Sleep` needs a
mutable borrow:

```
internal/xtime/time.go:25:2: error[translate]: cannot translate: cannot borrow clock as mutable: package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T] for shared mutable state
```

And with an explicit `var clockMu sync.Mutex` declared before `clock`
and every access locked (repro r1, Go prints `100` and `8`):

```
r1/main.go:25:5: error[translate]: cannot translate: package-level variable clock of type mutex[Clock] holds interface values, whose dynamic types might not be safe to share between goroutines
```

uuid (first errors of 23):

```
node.go:12:2: error[translate]: cannot translate: cannot tell what nodeMu protects: no variable is written while it is locked
node.go:22:2: error[translate]: cannot translate: Unlock without a Lock earlier in the same block
node.go:23:2: error[translate]: cannot translate: nodeMu.Lock() without a matching Unlock in the same block: GBC unlocks when the guard returned by Lock goes out of scope
node.go:42:3: error[translate]: cannot translate: package-level variable ifname is modified after initialization; GBC globals are read-only (guard it with a sync.Mutex declared just before it, or compute it in its initializer)
node_net.go:22:3: error[translate]: cannot translate: package-level variable interfaces is modified after initialization; ...
time.go:63:3: error[translate]: cannot translate: package-level variable clockSeq is modified after initialization; ...
uuid.go:321:3: error[translate]: cannot translate: package-level variable rander is modified after initialization; ...
```

With the defer-first pairs swapped by hand, the rest is the helpers
(the same message at `node.go:36`, `node.go:64`, `version1.go:38`,
`version6.go:50`) plus `interfaces`, `clockSeq` and `rander`:

```
node.go:36:9: error[translate]: cannot translate: nodeMu is locked here and this call may lock it again (GBC locks each access to ifname, nodeID outside a lock region; Go does not lock there): read or write ifname, nodeID in the locked statements instead
```

`//gbc:locked nodeMu` on the helper is refused (repro r3c):
`//gbc:locked: applies to a method`.

`uuid.rander` also fails for a second reason, independent of the write
(repro r7):

```
r7/main.go:9:14: error[translate]: cannot translate: package-level variable rander of interface type io.Reader must be initialized from a concrete value (or errors.New/fmt.Errorf), so that it is known to be safe to share between goroutines
```

## Decisions

### 1. `defer mu.Unlock()` written before `mu.Lock()` — Decided (delegated, 2026-12-09)

Go shape (uuid, 6 functions):

```go
func NodeInterface() string {
	defer nodeMu.Unlock()
	nodeMu.Lock()
	return ifname
}
```

Today: "Unlock without a Lock earlier in the same block" and "Lock()
without a matching Unlock". **Rule:** a `defer m.Unlock()` statement
*immediately* followed, in the same block, by `m.Lock()` on the same
mutex (a package-level variable, or the same field path on a receiver
or variable the function never reassigns) is treated as `m.Lock();
defer m.Unlock()`; likewise `defer m.RUnlock(); m.RLock()`. In Go the
two orders behave the same: `Lock` cannot fail, and the deferred
`Unlock` runs after the lock was taken on every path that reaches it.
0047 decision 7 still applies (only at the function's top level).
No checker change: the lowering is today's guard, so no new ownership
rule.

Accepted: the shape above; `defer s.mu.RUnlock(); s.mu.RLock()`.
Rejected (unchanged messages):

```go
defer nodeMu.Unlock()
x := compute()      // a statement between them: Go would Unlock an unlocked mutex on a panic in compute
nodeMu.Lock()

defer nodeMu.Unlock()
nodeMu.RLock()      // mismatched pair (Go: fatal error)
```

### 2. Lock-holding helpers that are package functions — Decided (delegated, 2026-12-09)

0047 decision 5 lets a *method* run under its caller's lock of a mutex
field (`//gbc:locked mu`, a hidden guard parameter). uuid's helpers are
package functions under a package-level mutex. **Rule:**

* `//gbc:locked mu` is accepted on a package-level function (no
  receiver, no type parameters) when `mu` is a package-level mutex of
  the same package. The function gets the guard as a hidden first
  parameter (`_g mut[G]`, `ref[G]` if it only reads), exactly as 0047
  decision 5's methods do, and its accesses to `mu`'s variables go
  through it.
* **Inference.** An unexported package function is a locked helper of
  `mu` without a directive when every use of it is a direct call inside
  a lock region of `mu` or inside another locked helper of `mu` (a
  greatest fixed point, as 0055 rule D: recursion allowed), and it
  reads or writes a variable `mu` guards (directly or through further
  such helpers). The 0047 decision 5 restrictions hold: not used as a
  value, not in `go` or `defer`, never locks `mu` itself, a write from
  an `RLock` region is an error. Exported functions are never inferred
  (callers in other packages cannot pass the guard).
* **Writes in helpers join the guarded set.** The variables a locked
  helper writes (directly or through its own helpers) count as written
  in a lock region of `mu` for 0013's inference of what `mu` guards. So
  `interfaces` (written in `getHardwareInterface`, called only from
  `setNodeInterface`) and `clockSeq`, `lasttime`, `lastV7time` join
  their mutexes; `zeroID`, never written, stays an ordinary read-only
  global.
* A variable that a helper writes and that is also written or read
  outside every lock region of `mu` is locked implicitly there, as
  today (0047 decision 6 still rejects a call that would lock twice).

Accepted (uuid, reduced; Go prints `[1 0 0 0 0 0] random` then
`[1 2 3 4 5 6] user`):

```go
var (
	nodeMu sync.Mutex
	ifname string
	nodeID [6]byte
	zeroID [6]byte
)

func setNodeInterface(name string) bool { ifname = "random"; nodeID[0] = 1; return true } // inferred locked helper

func NodeID() []byte {
	nodeMu.Lock()
	defer nodeMu.Unlock()
	if nodeID == zeroID {
		setNodeInterface("")
	}
	nid := nodeID
	return nid[:]
}
```

Rejected:

```go
func Reset() { setNodeInterface("") }          // a call outside a lock region: "setNodeInterface writes ifname, which nodeMu guards, and is called here without nodeMu held: lock nodeMu around the call"
var pick = setNodeInterface                    // used as a value: not a locked helper (the original error)
func Async() { nodeMu.Lock(); defer nodeMu.Unlock(); go setNodeInterface("") } // go: runs without the lock
//gbc:locked nodeMu
func Exported() {}                             // "//gbc:locked: an exported function cannot be called with the guard from another package"
func helper() { nodeMu.Lock(); ... }           // a locked helper that locks its own mutex (Go deadlocks): compile-time error
```

**Ownership invariants.** Unchanged from 0047: the helper's accesses
use the caller's guard, which the borrow checker sees as an ordinary
`mut[G]`/`ref[G]` parameter; no access to the guarded data exists
without a live guard. Nothing is accepted that the checker cannot
verify, so this is not a soundness decision.

### 3. Interface values in a mutex-guarded global — **Decided (the human, 2026-12-09): (B)**

**Decided (the human, 2026-12-09): (B) — owned interface values nested
in a package-level variable's type (inside `mutex[T]`, `rwmutex[T]`,
slices, maps, structs) are accepted in every package; borrowed
interfaces stay rejected.**

`internal/types/pkg.go` rejects, outside the standard library, any
package-level variable whose type *contains* an interface (`mutex[Clock]`,
`[]error`), because "dynamic types might not be safe to share between
goroutines". Since M39 (0039) every *owned* interface value's dynamic
value is Send and Sync, checked where the interface value is created
(a value becomes an owned interface only if it is Send and Sync; a
borrowed interface `ref[I]`/`mut[I]` is neither, 0051). The standard
library already keeps interface values in globals on that basis
(`os/signal`'s registry). Options:

* **(A) Keep rejecting.** xtime stays blocked even when written with an
  explicit mutex; decision 4 cannot apply to interface-typed variables
  (clock, rander).
* **(B) Accept owned interface types nested in a global's type
  (`mutex[I]`, `rwmutex[I]`, `[]I`, `map[K]I`, structs of them) in every
  package, as in the standard library.** Borrowed interfaces stay
  rejected (a global cannot hold a borrow). A *bare* interface-typed
  global keeps its initializer rule (decision 5).

Recommendation (taken): **(B).** It applies an invariant the checker already
enforces at every interface creation; the user-package restriction
predates M39. Accepted under (B):

```go
var clockMu sync.Mutex
var clock Clock = &RealClock{}  // GBC: var clock = mutex[Clock](&RealClock{})
func SetClock(c Clock) { clockMu.Lock(); defer clockMu.Unlock(); clock = c }
func Now() time.Time   { clockMu.Lock(); defer clockMu.Unlock(); return clock.Now() }
```

Rejected under both:

```go
var hooks []io.Reader          // GBC syntax: var cur mutex[ref[io.Reader]] — a borrow in a global
```

### 4. Replaceable hooks written without a lock (S1) — **Decided (the human, 2026-12-09): (B)**

**Decided (the human, 2026-12-09): (B) — an unexported hook variable
written after initialization only by its own package, without a lock,
gets its own lock (`mutex[T]`, `rwmutex[T]` when every non-write use is
shared), held for each access; `gbc build -explain` and
docs/limitations.md list the serialization and the deadlock shape.**

Go shape: an unexported variable that functions of its own package
replace after start-up, with no synchronization (`xtime.clock` by
`SetClock`, `uuid.rander` by `SetRand`, `uuid.timeNow` by tests). Go
runs it; a setter running concurrently with a reader is a data race
(on an interface, a torn two-word value). Options:

* **(A) Keep rejecting** (0013). xtime, lo, lo/it and uuid stay
  `blocked:global-mutation`; the user adds a mutex by hand (and needs
  decision 3 (B) for interface types).
* **(B) An implicit lock per variable.** The translator treats such a
  variable as if a `sync.Mutex` (or `sync.RWMutex`, when every use but
  the writes is shared) were declared just before it: it becomes
  `mutex[T]` (`rwmutex[T]`), and every access outside a lock region
  locks for the statement, as accesses to a guarded global outside a
  lock region are locked today (0047 decision 6). Conditions: the
  variable is unexported, written only by functions of its package,
  its type is Send (with decision 3 (B), interfaces included), `&v` is
  not taken except as a method receiver within the statement, and no
  borrow of it outlives the statement (`return clock` of a non-Copy
  value is rejected; a Copy or exactly cloneable value is copied out).
  Consequences: a method call through the variable holds the lock for
  the whole call, so `xtime.Sleep(d)` in two goroutines sleeps one
  after the other (Go sleeps in parallel); a call through it that
  reaches the same variable again is a compile-time error (0047
  decision 6's call graph, interface methods included); a hook that
  blocks waiting for another goroutine that needs the same variable
  deadlocks where Go would not (for example a fake clock whose `Sleep`
  waits for a test goroutine that calls `xtime.Now()`). The last two
  are listed by `gbc build -explain` (class 2) and docs/limitations.md.
* **(C) A swappable shared handle.** The variable holds
  `rwmutex[arc[T]]`: a reader takes the read lock only to clone the
  `arc`, then calls through the handle without the variable's lock; a
  setter replaces the `arc`. Calls do not serialize on the variable,
  and a `SetClock` during a `Sleep` does not wait, as in Go. But the
  handle is shared, so a mutating method (`Clock.Sleep`,
  `io.Reader.Read`: both targets) needs `arc[mutex[T]]`, a per-value
  lock held for the call: the same serialization and the same
  deadlock shape as (B) for these targets, with a new run-time
  representation (an `arc` per hook value) and more translator work.
* **(D) Writes only before any goroutine starts.** Accept a write when
  the program is still single-threaded: a run-time check (panic
  "package-level variable clock written after a goroutine started")
  plus a checker rule that no borrow of the variable is live across a
  call that may write it (whole-program, which GBC's per-function
  checker cannot prove; 0055 decision 1 rejected it for this reason).
  uuid's own tests call `SetRand` inside test functions, which `gbc
  test` runs on goroutines, so they would panic.

Recommendation (taken): **(B)**, with a read-write lock when every non-write use
is shared. It is sound by construction (GBC's checker verifies every
guard; the variable is never accessed without one), reuses the
translator's guarded-global lowering, and is exact for the targets'
real use (setters in set-up code, hooks that do not call back). Under
(B) the program removes Go's data race rather than reproducing it.
(C) costs more and gains nothing for these targets. (D) changes
behaviour for correct Go programs. Accepted under (B) (repro r2; Go
prints `100` then `8`):

```go
var clock Clock = &RealClock{}

func SetClock(c Clock)      { clock = c }        // *clock.Lock() = c
func Now() time.Time        { return clock.Now() } // (*clock.Lock()).Now()
func Sleep(d time.Duration) { clock.Sleep(d) }    // the lock is held while Sleep runs
```

Rejected under every option:

```go
var Clock_ Clock = &RealClock{}      // exported: other packages may write it (stays "modified after initialization")
func Get() Clock { return clock }   // the value would leave the lock (owned interface, not cloneable)
func Ptr() *Clock { return &clock } // the address escapes
func (c *loopClock) Now() time.Time { return xtime.Now() } // a hook that reaches clock again: "clock is locked here and this call may lock it again"
```

**Ownership invariants (B).** The variable is a `mutex[T]`/`rwmutex[T]`
global (Sync since `T` is Send); every read and write holds its guard;
the guard is a statement-scoped local, so no borrow of the value
outlives the statement; the old value is dropped under the lock when a
setter replaces it (exactly once, by the assignment through the guard).
Nothing is shared without the lock, so no data race and no dangling
borrow is possible.

**Compatibility (B).** Same output as Go for programs without a data
race. Different: calls through the variable are serialized (timing),
and a hook that blocks on another goroutine needing the same variable
deadlocks (class 2, `-explain`, docs/limitations.md).

**Implementation (M98 T4, 2026-12-11; internal/translate/hooks.go).**
Defaults taken under the human's delegation of 2026-12-10;
accepted by the human 2026-12-11: hooks are inferred only outside
package `main` (a command's
state written from `main` is decision 6's S3, M105; 0055 decision 6
keeps `main`'s writes rejected), not for variables written in `init`
functions (0055's rules), and always as `mutex[T]`: the implicit
statement guard only takes `Lock`, so `rwmutex[T]` would add nothing
(every reader is exclusive: sound, more serialization than the
decision allows). A call in a statement that locks the hook which may
reach the hook again (0047 decision 6's call graph, interface methods
and function values included) is an error; `gbc build -explain` adds
one class 2 note per hook.

Function-typed hooks (uuid's `timeNow`; plan change of 2026-12-11,
approved by the coordinator under the human's delegation, restrictive
option): the variable must have a function type as its whole type and
becomes `mutex[*func(...)]`, an owning closure behind its lock as
`flag.Usage` (0072 decision 7a). Its initializer and every value
assigned to it must be a named function or a function literal that
captures nothing (the human's 2026-12-06 rule for function values in
globals), and it can only be assigned, called or compared with nil,
each use locking it for its statement:

```go
var timeNow = time.Now                 // var timeNow mutex[*func() time.Time] = mutex(time.Now)
func Stamp() int64 { return timeNow().Unix() }  // (*timeNow.Lock())().Unix()
func Fake() { timeNow = func() time.Time { return time.Unix(5, 0) } } // (*timeNow.Lock()) = &func() ...
func Set(sec int64) { timeNow = func() time.Time { return time.Unix(sec, 0) } } // rejected: captures sec
func Get() func() time.Time { return timeNow }   // rejected: a copy out of the lock
func Restore(f func() time.Time) { timeNow = f } // rejected: f may be a closure with captures
```

The checker enforces the same forms for every user-package global
`mutex[F]` of a function type, in its own package too
(`checkLockedFnUses`), so such a global only ever holds plain code
pointers. A hook given a closure with captures (uuid_test's
`timeNow = func() time.Time { monTime = ...; return monTime }`) is a
follow-up: it needs the human's decision on capturing closures in
globals.

### 5. An interface global initialized from another package's interface global — Decided (delegated, 2026-12-09): (a)

`var rander = rand.Reader` and `rander = rand.Reader` (uuid's
`SetRand(nil)`) copy another package's read-only interface global. A
GBC global cannot move out of another global, and an owned interface
value is not cloneable in general. Options: (a) a short list of
standard-library singletons whose dynamic value holds no state is read
as a fresh value where an owned one is needed: `crypto/rand.Reader`
becomes a new `&reader{}` (an empty struct; reads go to the OS), so
`rander = rand.Reader` stores an equivalent, independent value; (b)
keep rejecting (uuid stays blocked on `uuid.go:40` whatever decision 4
says). Recommendation (taken): **(a)**, for `crypto/rand.Reader` only, with a
library annotation so further singletons are added by name. Only
`r == rand.Reader` identity differs (two distinct boxes of a zero-size
type; Go does not promise pointer identity for zero-size values
either); `-explain` lists it. No borrow or aliasing is introduced: the
copy is a new owned value.

### 6. Command-line program state written from `main` (S3) — **Decided (the human, 2026-12-09): not in M98**

**Decided (the human, 2026-12-09): out of M98.** Cobra's flag
variables, a `version` set from `main` and command trees go to a plan
of their own, M105 (queued), which chooses among the options below
after M100 has measured a cobra program. Nothing here is accepted.

ghwc (cobra), every one of these is rejected today
(`cmd/ghwc/commands/root.go`):

```
root.go:73:4: error[translate]: cannot translate: the address of package-level variable debug is taken; GBC globals are read-only, and debug becomes atomic.Bool
root.go:76:4: error[translate]: cannot translate: package-level variable outputFormat is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: the initializer of acceleratorCmd (at 18:22) reads it (docs/design/0055-set-once-globals.md)
root.go:137:2: error[translate]: cannot translate: package-level variable version is modified after initialization; ...
```

and behind them `var rootCmd = &cobra.Command{...}` mutated in `init`
(`AddCommand`, `PersistentFlags().XxxVar`) and by `rootCmd.Execute()`
from `main` (a reduced cobra-like repro r8 stops at `version` first;
with it removed, r9 shows the command-tree errors). Options for a
later plan:

* **(A) Keep rejecting.** Every cobra program stays blocked.
* **(B) Decision 4's implicit lock.** Fails for the command tree:
  `rootCmd.Execute()` would hold the lock for the whole run, and the
  `RunE` functions it calls reach `rootCmd` again (a compile-time
  error under 0047 decision 6).
* **(C) Main-goroutine variables.** A variable that no goroutine other
  than `main`'s can reach (0042's call graph: no `go` statement and no
  goroutine-started callback reaches a function using it) becomes a
  main-only cell with run-time borrow flags (Rust's `thread_local!` +
  `RefCell`): a conflicting borrow panics where Go would alias.
* **(D) Flag handles for pflag.** Extend 0055 decision 5 (std `flag`'s
  `XxxVar(&v)` become `flag.NewPtr` handles) to pflag/cobra; it needs
  pflag's own `XxxVar(p *T)` (a stored pointer to the caller's
  variable) to take a handle, i.e. a design for translating pflag
  itself.

Recommendation (taken): keep S3 out of M98 and plan it after M100 has
measured a whole cobra program (C for the command tree and plain
variables, D for flags, as a pair); record it in M98's close-out. It
needs pflag's translation, the call-graph proof and a new run-time
cell: a plan of its own.

### 7. 0055's "an initializer of another package reads it" — Decided (delegated, 2026-12-09, bug)

With ghwc, yaml.v3's `init` that fills `resolveTable`, `longTags` and
`shortTags` (accepted by 0055 decision 4 when yaml.v3 is checked
alone) is rejected because a global initializer *in an importing
package* reaches the variables:

```
gopkg.in/yaml.v3@v3.0.1/resolve.go:36:7: error[translate]: cannot translate: package-level variable resolveTable is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: the initializer of acceleratorCmd (at 18:22) reads it
```

An importing package's initializers run after every `init` of the
imported package (Go spec), so they cannot see a partial value. **Rule:**
0055 decision 4's "no other initializer reads the variable" counts only
initializers of the variable's own package. This is stricter than
needed today, never unsafe, so it is a bug fix.

### 8. Not in scope

* `lo.MustChecker`, `lo.Assert`, `lo.Assertf`: exported hook function
  variables; the module never writes them, so they are accepted
  function-pointer globals (0013 amendment). A user program assigning
  `lo.Assert = f` is a write from another package: rejected as today.
* `golang.org/x/text/language` (`match.go:713-733`): an `init` that
  appends to `notEquivalent` and edits elements of the initialized
  `paradigmLocales`. These are initialization-time writes (0055
  territory), reached by lo through `x/text/cases`; x/text has many
  other blockers and no plan (below).
* uuid's test-only writes (`timeNow`, `SetRand`, `EnableRandPool` in
  tests): `timeNow` under decision 4 (B) would be a `mutex[*func]`
  holding capture-free literals; the tests column is re-measured, not
  targeted.

## What the targets need after M98 (measured on scratch copies)

* `lo/internal/xtime`: decisions 3 and 4 (B). Then nothing else was
  seen: expected `ok`.
* `samber/lo`: with xtime's write removed by hand, its own code
  reports nothing; all 33 remaining errors are in `golang.org/x/text`
  v0.22.0 (`cases`: Transformer modes that need `gbc.hints` entries;
  `internal/language/parse.go:88` "gbc.hints cannot address a
  statement", `parse.go:138` owner/view split (M94 T8's shape),
  `bytesSort borrows and cannot be stored in an interface`;
  `unicode/norm` borrowing structs (M97)). No plan owns x/text.
* `samber/lo/it`: `it/seq.go:688` (M94 T8), `//gbc:param` suggestions,
  then the same x/text errors.
* `google/uuid`: decisions 1, 2, 4, 5; then `net.Interfaces` is missing
  (`net.Interfaces is not provided by GBC's package net`, repro r6),
  which belongs to M99 (os/net coverage).

So M98 is expected to move one package to `ok` (xtime) and three to
better-understood blockers; the corpus status counts move less than
the plan's title suggests.

## Ownership invariants (summary)

Decisions 1, 2, 5 and 7 add no checker rule: what the translator emits
is checked by GBC's checkers. Decision 3 (B) relaxes a checker rule to
the invariant 0039 already guarantees for owned interfaces. Decision 4
(B) makes the variable a lock-guarded global; every access is through
a statement-scoped guard the borrow checker verifies.

## Compatibility impact

* Decision 1, 2, 5, 7: same behaviour as Go.
* Decision 4 (B): serialization of calls through the variable, and the
  deadlock shape described there (class 2: `gbc build -explain`,
  docs/limitations.md).
* Decision 5: `rander == rand.Reader` is false after `SetRand(nil)`.

## Unresolved questions

* S3 (decision 6): M105, after M100.
* Handed over from M97 (0073 decision 7, sumdb/storage's B6): Go's
  "the caller holds the lock", where a callback reads fields a mutex
  guards through a stored pointer while its caller holds that mutex.
  M98's decision 2 covers helpers called directly inside a lock
  region, not this shape; M97 leaves it rejected and records it as
  sumdb/storage's next blocker. A run-time "lock is held" check would
  be a soundness question for the human; no task yet.
* Exported hook variables written from other packages (`lo.Assert = f`).
* Function hooks that store closures with captures (uuid_test's
  `timeNow`): M98 T4 accepts only named functions and capture-free
  literals; a follow-up needs the human's decision (2026-12-06 rule).
* A lock-order inversion between an implicit lock (decision 4) and a
  user mutex is a deadlock GBC does not detect (as for user mutexes
  today); not a memory-safety issue.
