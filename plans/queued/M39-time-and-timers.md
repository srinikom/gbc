---
id: M39-time-and-timers
title: Time, timers and context
status: queued
priority: 39
summary: Calendar time (Date, UTC/Local, Format/Parse, Weekday, Hour…, String), channel timers (After, Tick, NewTimer, NewTicker) in the scheduler, and a minimal context package
---

# M39: Time, timers and context (draft)

Queued 2026-11-21 from the Go by Example run (M37 has the table).

## Goal
Make these examples build, translate and match `go run` (modulo the
current time): time, time-formatting-parsing, epoch (printing a
`time.Time`), switch (`time.Now().Weekday()`, `time.Saturday`,
`t.Hour()`), timers, tickers, timeouts, rate-limiting, and the
`time.After` part of context and signals.

Missing today (0014): `time.Date`, `time.UTC`/`Local`, `Time.Year …
Nanosecond`, `Weekday`, `YearDay`, `Format`/`Parse` with layouts
(`RFC3339` …), `Time.String`, `Add`/`Sub`/`Before`/`After`/`Equal`
coverage, `Month`/`Weekday` `String`; `time.After`, `time.Tick`,
`time.NewTimer` (`Stop`, `Reset`), `time.NewTicker` (`Stop`); `context`
(`Background`, `WithCancel`, `WithTimeout`, `Done`, `Err`).

## Open questions (resolve before activating)
- **Time zones:** UTC and Local only (Local from `TZ`/`/etc/localtime`
  via libc), or the tz database? Monotonic clock reading in `String`
  (`m=+0.000030169`) printed like Go?
- **Timer channels in the scheduler:** a timer heap per worker or
  global; deadlock detection (a goroutine waiting on a timer channel is
  not deadlocked); interplay with M34's poller (one wait path for both).
- **Ownership:** a `Timer`/`Ticker` owns its channel; `Stop` on `Drop`?
  `time.Tick` leaks in Go, so is it allowed?
- **context:** cancellation tree ownership (parent owns children?
  children hold `arc`?), `ctx.Done()` channel shared by many receivers
  (needs `arc[chan]` or a broadcast channel). Overlaps M34 (requests
  carry contexts); order the two.
- **Verification:** deterministic tests need an injectable clock or
  tolerance; sanitize/tsan for timers.

Tasks are written when this plan is activated, not before.
