---
id: M109-test-suite-speed
title: Test suite speed
status: queued
priority: 68
summary: Make make check-driver (the full internal/driver suite) several times faster without checking less - parallel std differentials and fuzz seeds, the cost of the slowest run fixtures, scoped driver runs for lanes, and sleep-ordered fixtures made deterministic
---

# M109: Test suite speed

Queued 2026-12-11 at the human's request (after fe7a41fe split the slow
internal/driver tests out of `make check` into `make check-driver`).
Not planned or approved yet.

## Goal
`make check-driver` gates every plan's close-out. Profiled on a quiet
8-core machine (`go test -json ./internal/driver`, 353dd587, wall
4696 s), its time went to:

| Part | Time | Runs |
|------|------|------|
| TestMutations | 1824 s | serial; now parallel (fe7a41fe): 484 s |
| TestRunFixtures (320) | 1067 s wall | parallel; mail_mime 695 s, html_template_shared 365 s, about ten http_*/expvar_* at 135-196 s |
| TestStdDifferential* (128) | 950 s | sequential, none calls t.Parallel |
| Fuzz* seed corpora (41) | 158 s | sequential |
| the other 67 tests | ~194 s | the `make check` fast subset |

Make `make check-driver` take well under half of its current time
without removing any check: every program, variant and comparison it
runs today still runs.

## Candidate work (drafts; tasks are written at approval)
1. **Parallel std differentials.** `t.Parallel` in `goDiffRun`,
   `diffRun` and their callers. Expected 950 s -> ~200 s.
2. **Why are mail_mime and html_template_shared so slow?** A 50-line
   fixture taking 695 s suggests the stdlib closure it imports (mime,
   quotedprintable, html) is compiled with no object-cache reuse, or
   compiled more than once (both runtimes? sanitizer builds?). Measure
   with phase timings, then fix the cause (cache, or shared prebuilt
   stdlib objects across fixtures). Likely helps every http_*/expvar_*
   fixture too and so ordinary `gbc build` users.
3. **Parallel fuzz seeds.** The Fuzz* seed runs as parallel subtests,
   or one test running all seed corpora concurrently. 158 s -> ~30 s.
4. **Scoped driver runs for lanes.** A script mapping changed packages
   (stdlib package, runtime, codegen) to the run fixtures and
   differential tests that exercise them, so a lane runs its share of
   the slow suite per task instead of only at close-out.
5. **Deterministic sleep-ordered fixtures.** `sched_sleep_deadlock`
   and `sched_sleep` order output by sleeps, as `time_timer_deadlock`
   did before 73612c38; make them order by synchronization instead.

## Open questions
- Isolation for parallel differentials: some tests bind fixed
  loopback ports (stdlib_godiff_net_test.go), and several set
  environment or working directory (os, user, cgi, debug,
  httphelpers, jsonv2 tests). Fix them (port 0, per-test dirs,
  per-process env) or keep those few serial?
- Memory: 15 GB RAM, 8 cores. How many cc and Go builds may run at
  once (cap with `-parallel`, or a semaphore around builds)?
- Item 2 may change the driver's object cache, which users see
  (build times, cache layout). If so it needs a design note; does it
  belong here or in its own plan?
- Target: what wall time counts as done (proposal: under 30 min on a
  quiet machine)?

## Depends on
- fe7a41fe (the check / check-driver split).
