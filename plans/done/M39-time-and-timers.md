---
id: M39-time-and-timers
title: Calendar time, timers and context
status: active
approved: 2026-11-21
priority: 39
summary: Calendar time with Go's TZif zones, Format/Parse and Time.String; channel timers (After, Tick, Timer, Ticker, AfterFunc) in the scheduler; context as an owned, counted handle (0035)
---

# M39: Calendar time, timers and context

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
