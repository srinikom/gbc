---
id: M39-time-and-timers
title: Calendar time, timers and context
status: done
approved: 2026-11-21
shipped: 2026-11-22
priority: 39
summary: Calendar time with Go's TZif zones, Format/Parse and Time.String; channel timers (After, Tick, Timer, Ticker, AfterFunc) in the scheduler; context as an owned, counted handle (0035)
---

# M39: Calendar time, timers and context

## Retrospective
- **Shipped:** time zones through a TZif v1-v3 reader written in GBC (POSIX footer, `UTC`/`Local`/`FixedZone`/`LoadLocation`; locations interned, `Time` Copy) (T1); calendar time, arithmetic, `Time.String` with the monotonic suffix, `GoString`/`%#v` (T2); `Format`, `Parse`, `ParseInLocation`, `ParseDuration` with Go's layouts and errors (T3); channel timers as entries of the scheduler's timer heap (`After`, `Tick`, `Timer`, `Ticker`, `AfterFunc`), collected with their channel, deadlock detection aware of timers, a timer thread under `-sched=threads` (T4); cloneable interfaces (0039, added as T7 by plan change on the human's decision when T5 found interface values could not be cloned) (T7); `context` as a cloneable interface of counted handles: Background/TODO, WithCancel(Cause), WithTimeout/Deadline(Cause), WithValue, AfterFunc, WithoutCancel (T5); translator mappings for time and context (context clones, owning closures for `*func()` parameters, `ctx.Value(k).(T)` copies, timer channels given to goroutines) and docs (T6). 0035 `Status: implemented (M39)`; 0039 implemented.
- **Results:** differential tests against Go with `TZ` pinned: zones (~6000 lines x 7 `TZ` settings, 39 zones/names), calendar (~16k lines, 69 instants x 8 locations), Format/Parse (3423 lines, 34 layouts x 30 instants, ~450 error messages); `FuzzTimeParse` 120 s (3.14M executions) and `FuzzTranslate` 120 s (55,946 executions) clean. Run fixtures `time_zones`, `time_monotonic`, `time_timers`, `context_tree`, `clone_iface` equal to their Go equivalents (timer/context ones on both goroutine runtimes, 48 parallel runs each without failure); `time_timer_deadlock`, `time_after_deadlock` (exit 2); fail fixtures `clone_iface` (9 errors), `context_moved`; translate fixture `context.go` equal to `go run`. Go by Example: switch, timers, timeouts `ok`; epoch, tickers, rate-limiting `shape`; context stays `rejected:M34-networking`. Channel benchmarks unchanged by T4 (within noise); a loaded zone's `Hour()` costs 76-82 ns vs Go's 13-29 ns (read lock on the zone table; UTC 18 vs 13 ns). `make check`, `make sanitize`, `make tsan` green at T6 (05c8b41).
- **Deviation (approved as a plan change 2026-12-03):** the milestone and T6 acceptance ask for Go by Example time and time-formatting-parsing to be `ok`; both print `time.Now()`, so their output can only be compared by `shape`, which is what they are. Recorded in Progress at T2/T3/T6; the "Plan changes" row was approved on 2026-12-03.
- **Surprises:** T5 could not start because GBC could not clone interface values, which 0035 decision 6 assumed (planning decision: cloneable interfaces, T7). Context values exposed two Send/Sync holes in interfaces, both data races fixed as maintenance: a non-Sync value (`cell`) inside an owned interface (788918a) and a non-Sync value lent as a borrowed interface (376434a, option A; option B queued as M44). Also found in T5: comma-ok `&m[k]` inside a closure in a return statement was a type error (checker flag leaked into the function literal; fixed as maintenance, f969ab9); a named owning-closure type (`context.CancelFunc`) is not assignable to `*func()`, which turned out to be Go's general assignability rule (identical underlying types, one side unnamed) missing from GBC entirely (not fixed). T4: `Stop` right after `<-t.C` returned true under load (fixed by a one-shot firing protocol with a sequence number); frees made on the timer thread were lost from the leak counters under ASan. The driver suite outgrew `go test`'s 10-minute default (`make test`/`make sanitize` now use `-timeout 30m`). `fmt` calls `String`/`Error`/`GoString` on values in unexported struct fields where Go prints the fields (pre-existing, now in limitations; the translator rejects printing a `time.Time` there).
- **Follow-ups:** Go's assignability between a named type and an unnamed type with the same underlying type (needs a planning decision; today `CancelFunc` cannot be passed as `*func()`, docs/limitations.md); M44 (borrowed interface Send/Sync per borrow, option B); the zone table grows with each distinct (abbreviation, offset) seen by `Parse` (revisit before M34 parses untrusted input); a lock-free read path for published zones; `AfterFunc` runs serialized, `WithDeadline`/`WithValue` print less than Go; context with net/http in M34.
- **Lessons promoted:** interface Send/Sync rules → `testdata/fail/shared_types.go` (`cellBehindIfaceShared`, `cellBehindIfaceRef`, `rcBehindIfaceMut`) and 0010/0011/0012; comma-ok in a returned closure → `testdata/run/maps_own.go` `remover`; timer Stop/Reset semantics and deadlock accounting → `time_timers`, `time_*_deadlock`; Parse vs Go → `FuzzTimeParse`; Copy-vs-interned measurements and context ABI in 0035 implementation notes; extern ABI widening (owning `*func()`, channel results, `ref[any]`) in 0014; timers in 0017. Proposed (open, for the human): plan acceptance for Go by Example entries that print the clock should say `shape`.
- Commits: `562fd79` (T1), `50bd14f` (T2), `8971b69` (T3), `4ab07ec` (T4), `1951392` (T7), `4874e3b` (T5), `05c8b41` (T6); plan change `3c118ee`; maintenance `788918a`, `376434a`, `f969ab9`.

Queued 2026-11-21 from the Go by Example run (M37 has the table);
planned in the 2026-11-21 planning session.

## Goal
Go by Example's time, epoch, switch, time-formatting-parsing, timers,
tickers, timeouts and rate-limiting build, translate and match `go run`
(time-dependent output by shape, fixed-time output exactly), and
`context` exists for M34.

## Design
[0035-time-timers-context](../../docs/design/0035-time-timers-context.md)
(`Status: accepted`). Decisions taken in the 2026-11-21 planning session:
- **Zones like Go**: UTC, Local, FixedZone, LoadLocation from the
  system zoneinfo through a TZif reader written in GBC.
- **context is an owned handle like chan**: Send+Sync, atomic count,
  `clone` adds a handle, translator inserts clones.
- Timers live in the scheduler's existing timer heap; unreferenced
  `After`/`Tick` timers are freed with their channel.

## Constraints
- Output identical to Go for every formatting and calendar function
  (differential tests with `TZ` pinned).
- Scheduler changes keep `TestSchedStress`, `make sanitize` and
  `make tsan` green; deadlock detection stays correct with timers.
- Depends on M37; M34 depends on this milestone's context.

## Out of scope
`time.Pull`-style APIs, leap seconds, non-Linux zoneinfo locations,
`context` integration with networking (M34).

## Acceptance (milestone)
- `make gobyexample`: time, switch, time-formatting-parsing (`ok`);
  epoch, timers, tickers, timeouts, rate-limiting (`ok` or `shape`);
  context stays rejected for M34 (net/http).
- Differential tests for calendar, Format/Parse and zones; timer and
  context fixtures; `make check`, `make sanitize`, `make tsan` green;
  FuzzTranslate 120 s clean.
- 0035 `Status: implemented (M39)`; 0014, 0017, 0016, gbc_vs_go,
  `docs/limitations.md`, `docs/performance.md` (timer costs),
  `docs/testing.md` updated.

## Tasks
[M39-time-and-timers.tasks.yaml](M39-time-and-timers.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Locations (0035 decision 2): TZif reader, UTC/Local/FixedZone/LoadLocation; decide `Time` Copy vs interned locations (record in 0035) | — |
| T2 | Calendar time (decision 1): fields, arithmetic, `Time.String`, `Month`/`Weekday` strings; differential tests | T1 |
| T3 | Format and Parse (decision 3) with Go's layouts and constants; differential tests | T2 |
| T4 | Channel timers in the scheduler (decisions 4–5): After, Tick, Timer, Ticker, AfterFunc, collection with the channel, deadlock detection; tsan | — |
| T5 | context (decision 6): Background/TODO, WithCancel(Cause), WithTimeout/Deadline, WithValue, AfterFunc, WithoutCancel; tsan | T4 |
| T6 | Translator (time APIs, `clone` of contexts and locations), manifest flips, docs, milestone acceptance | T3, T5 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-11-21 | Add T7: cloneable interfaces (0039), a dependency of T5. Context.Context is an interface that programs clone (decision 6), and GBC could not clone interface values. | human (2026-11-21) |
| 2026-12-03 | Milestone and T6 acceptance: Go by Example time and time-formatting-parsing are `shape`, not `ok` (both print `time.Now()`, so no run matches go run exactly). | human (2026-12-03) |
