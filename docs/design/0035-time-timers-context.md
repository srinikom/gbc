# 0035 — Calendar time, timers and context

Status: implemented (M39, 2026-11-22); decision 6's clone(ctx) relies on 0039 (cloneable interfaces). Builds on 0010 (channels), 0014 (stdlib),
0017 (scheduler).

## Motivation

GBC's `time` has `Now`, `Since`, `Sleep`, `Duration` and a `Time` that
holds wall and monotonic nanoseconds (`stdlib/_src/time`). Go by Example
needs the rest: calendar fields and zones (time, switch,
time-formatting-parsing), printing a `Time` (epoch: GBC currently
prints the struct fields, the only *wrong output* the corpus found),
channel timers (timers, tickers, timeouts, rate-limiting) and `context`
(context; also needed by M34's HTTP server).

## Decisions

Taken in the 2026-11-21 planning session.

1. **Calendar time as in Go.** `Time` gains a location; `Date`, `Unix`,
   `UnixMilli/Micro/Nano`, `Year … Nanosecond`, `Weekday`, `YearDay`,
   `ISOWeek`, `Clock`, `Date()`, `Add`, `AddDate`, `Sub`, `Before`,
   `After`, `Equal`, `Compare`, `Truncate`, `Round`, `In`, `UTC`,
   `Local`, `Location`, `Zone`, `IsZero`, `Month`/`Weekday` `String`,
   and `Time.String` printing exactly Go's format (including the
   `m=+0.000030169` monotonic suffix). Written in GBC, ported from Go's
   algorithms (days-since-epoch arithmetic), tested differentially.
2. **Zones like Go: TZif.** `UTC`, `Local` (from `$TZ`, else
   `/etc/localtime`), `FixedZone`, `LoadLocation` reading
   `/usr/share/zoneinfo` (and `$ZONEINFO`), parsed by a TZif reader in
   GBC (v1–v3, including the POSIX TZ footer rule). A `*Location` is an
   immutable, shared value: `Local` and `UTC` are package-level
   read-only globals; `LoadLocation` returns an owned handle with an
   atomic count (same model as channels: assignment moves, `clone`
   adds a handle), so a `Time` can carry its location and be copied.
   `Time` is therefore not Copy when it holds a loaded location; it is
   Copy-like via `clone`, and the translator inserts clones (as for
   channels). *Decision to confirm in T1:* whether to make `Time` Copy by
   interning loaded locations in a never-freed table instead (Go's
   `Location`s are effectively immortal); recommended if T1 shows the
   clone churn is heavy.
3. **Format and Parse** with Go's layout language and constants
   (`RFC3339`, `Kitchen`, …), ported from Go.
4. **Timers in the scheduler.** The runtime's timer heap (used today by
   `time.Sleep`) gains channel timers: a timer entry either wakes a
   goroutine or sends the current time on a channel (non-blocking, buffer
   1, as Go 1.23+). API: `time.After(d) <-chan Time`, `time.Tick(d)
   <-chan Time`, `NewTimer(d) *Timer` (`C`, `Stop`, `Reset`),
   `NewTicker(d) *Ticker` (`C`, `Stop`, `Reset`), `AfterFunc(d, f
   *func())` (f runs on its own goroutine, must be Send).
5. **Timer ownership.** A `*Timer`/`*Ticker` is an owned box whose
   `Drop` stops it. `C` is a channel handle field: receiving through
   `t.C` borrows the timer. For `After`/`Tick` the runtime keeps the
   timer and holds a channel handle; when the last user handle of the
   channel is destroyed the runtime's timer is stopped and freed (Go
   1.23's "unreferenced timers are collected"), so `time.Tick` does not
   leak. Deadlock detection: a goroutine blocked on a channel that a
   live timer will send to is not deadlocked.
6. **context: owned handle, like chan.** `context.Context` is an
   interface as in Go, whose implementations are Send+Sync handles with
   an atomic count: assignment moves, `clone(ctx)` adds a handle, the
   translator inserts `clone` where Go copies a context. Provided:
   `Background`, `TODO`, `WithCancel`, `WithCancelCause`, `WithTimeout`,
   `WithDeadline`, `WithValue` (keys compared by `==` on comparable
   values), `Cause`, `AfterFunc`, `WithoutCancel`, and the methods
   `Done() <-chan struct{}` (a cloned receive handle), `Err`,
   `Deadline`, `Value`. `CancelFunc` is an owning closure `*func()`;
   destroying it does not cancel (as in Go, `defer cancel()` is the
   idiom). A child holds a handle to its parent; the parent holds weak
   entries for its children, removed on cancel or destruction, so no
   cycle keeps a tree alive.
7. **Ordering with M34.** M39 lands `context` first; M34's server uses it.

## Implementation notes

* **Decision 2 settled (T1): `Time` is Copy, locations are interned.**
  `Location` is a Copy handle (`struct{ id int32 }`) into a process-wide
  table of immutable zones (`rwmutex[zoneTable]`, never shrunk); index 0
  is UTC (the zero `Location`, Go's nil `*Location`), index 1 `Local`
  (loaded on first use). `LoadLocation` and `FixedZone` return the entry
  loaded before for the same name (and offset), so the table holds each
  zone once and a loop calling them does not grow it. `Time` is Go's
  `{wall uint64; ext int64; loc}` and Copy. GBC spells Go's
  `*time.Location` as `time.Location`: `time.UTC`, `time.Local`,
  `LoadLocation` (returns `(Location, error)`; UTC on error),
  `t.In(loc)`; the translator maps the type (T6). Measurements (one
  `Hour()` call after an `Add`, 20M iterations, -O2, this machine):

  | | GBC | Go |
  |---|---|---|
  | UTC | 18-19 ns | 13 ns |
  | loaded zone, near load time (one-zone cache) | 76 ns | 13 ns |
  | loaded zone, over 231 days (binary search) | 82 ns | 29 ns |
  | `arc` clone + drop (a counted handle's cost per `Time` copy) | 13.5 ns | — |

  A zone lookup pays a read lock (about 32 ns uncontended) and call
  overhead; the counted-handle design (decision 2's original wording)
  would instead charge 13.5 ns to every `Time` copy and make `Time`
  non-Copy (every Go `t2 := t` a `clone`). Lookups are a small part of
  `Format`, so interning was chosen; a lock-free read path for
  published zones is a possible later optimization
  (`docs/performance.md`).
* **Zone files**: `LoadLocation` reads `$ZONEINFO/<name>` (a directory;
  Go also accepts a zip file), then `/usr/share/zoneinfo/`,
  `/usr/share/lib/zoneinfo/`, `/usr/lib/locale/TZ/`, `/etc/zoneinfo`,
  through narrow externs (`zoneOpen`/`zoneRead`/`zoneClose`/
  `zoneGetenv`/`zoneHasenv`, the `os` implementations). Go's embedded
  `time/tzdata` and `$GOROOT/lib/time/zoneinfo.zip` fallbacks are not
  provided. Errors match Go's text (`unknown time zone X`, `time:
  invalid location name`, `is a directory`, `not a directory`,
  `malformed time zone information`). `Local` follows Go's `initLocal`
  (`$TZ` unset: `/etc/localtime` named `Local`; `""`: UTC; `:name`,
  `/path`; an unknown name: UTC).
* Differential test: `TestStdDifferentialZones` (zones of both
  hemispheres and odd rules, transition edges, `Date` across gaps and
  overlaps, `ZoneBounds`, error texts, `Local` under six `TZ` values,
  truncated TZif data).
* **Decision 6 (T5): `context`** (`stdlib/_src/context`). `Context` is a
  cloneable interface (0039) whose implementations hold `arc` handles to
  immutable nodes; a cancelable context's state is a separate
  `arc[mutex[cstate]]` (code, cause, Done channel, children's states,
  AfterFunc functions, deadline timer). A parent's state holds its live
  children's states and a child's node its parent's handle; states never
  point up, so trees are freed when their handles go. Canceling closes
  Done, stops the deadline timer (a `time.AfterFunc`), starts the
  AfterFunc functions (one goroutine each) and cancels the children
  after releasing the lock; a cancel function also removes its context
  from the parent's state. A parent implemented outside the package is
  watched by a goroutine, as in Go. Signatures where GBC differs from
  Go:
  * `Value(key any) ref[any]`: the value stays in the context; the
    result borrows the context (a nil interface if absent). Keys are
    compared by dynamic type and `==` (descriptor `gbc_type.eq`, set for
    basic types and empty structs); `WithValue` panics with Go's "key
    is not comparable" for other keys. Empty-struct keys are written
    boxed (`&ctxKey{}`), as any struct converted to an interface.
  * `Cause(c ref[Context])` and `AfterFunc(c ref[Context], f *func()) (stop *func() bool)`
    borrow the context; `With*` take the parent (the child keeps it:
    `WithCancel(clone(ctx))` to keep using `ctx`).
  * A cause given to a `CancelCauseFunc` (or `With*Cause`) is kept in
    an `arc[error]`; `Cause` returns `Canceled`/`DeadlineExceeded` as
    themselves and a program's cause wrapped (printing and `errors.Is`
    see the original; `==` with the original does not hold, since
    errors cannot be copied).
  * `CancelFunc` is `*func()` and `CancelCauseFunc` `*func(cause error)`
    (named types; converting a func literal needs the explicit
    conversion inside the package, and a `CancelFunc` is not assignable
    to a `*func()` parameter: limitation).
  * `String` of Background/TODO/WithCancel/WithDeadline/WithoutCancel
    contexts matches Go's except that `WithDeadline` prints like
    `WithCancel`'s name (Go adds the deadline and remaining time) and
    `WithValue` prints a non-string key or value as `<not Stringer>`
    (Go prints the type name).
  * Externs `keyEqual`/`keyComparable` take `ref[any]` (0014 Extern
    ABI).

## Accepted examples

Go (since M53):

```go
func worker(ctx context.Context) {
	<-ctx.Done()
}

func main() {
	t := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	fmt.Println(t) // 2009-11-10 23:00:00 +0000 UTC
	fmt.Println(t.Format(time.RFC3339), t.Weekday())

	c1 := make(chan string, 1)
	timer := time.NewTimer(10 * time.Millisecond)
	<-timer.C
	select {
	case res := <-c1:
		fmt.Println(res)
	case <-time.After(10 * time.Millisecond):
		fmt.Println("timeout 1")
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	go worker(ctx) // Go keeps using ctx: a cloned handle
	select {
	case <-ctx.Done():
		fmt.Println(ctx.Err()) // context deadline exceeded
	}
}
```

`gbc run` prints what `go run` prints. In the inferred form (`gbc
translate -emit-gbc`) the goroutine gets `go worker(clone(ctx))` (a
`Context` is a cloneable interface, 0039) and the layout is borrowed,
`t.Format(&time.RFC3339)`.

## Rejected examples

Go input clones a context or timer channel that Go keeps using, so these
rejections show only in the escape-hatch dialect (a `//go:build gbc`
file):

```go
//go:build gbc

ctx := context.Background()
go worker(ctx)
use(ctx)                     // error[move]: use of moved value: ctx (clone it: clone(ctx))

t := time.NewTimer(time.Second)
c := t.C
t.Stop()                     // fine; but:
go func() { <-t.C }()        // error: t.C borrows t; a goroutine may outlive it (move t or use clone(t.C))
```

## Ownership invariants

* Timer entries in the runtime never outlive their channel's last user
  handle (stopped on that handle's destruction) or their owning
  `*Timer`/`*Ticker`.
* Context trees have no strong cycles: children own parent handles;
  parents reference children weakly.
* Locations are immutable after creation; sharing them is data-race
  free.

## Compatibility impact

`fmt.Println(t)` of a `Time` changes from the struct form to Go's
format (a bug fix). `Time`'s Copy-ness may change (decision 2). Other
changes only add API.

## Tests

Differential tests against Go for calendar arithmetic, `Format`/`Parse`
over a layout × time matrix, and zone conversions for a set of zones
(with `TZ` pinned); timer fixtures (order, Stop/Reset, After in select,
Tick collection under `-leakcheck`), `make tsan`; context cancellation
trees, timeouts, values. Go by Example: time, epoch, switch,
time-formatting-parsing, timers, tickers, timeouts, rate-limiting,
context (with M34). Time-dependent corpus output is compared by shape.

## Unresolved questions

* Monotonic clock suffix in `String` when the program runs under a
  frozen clock in tests.
