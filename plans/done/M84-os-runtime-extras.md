---
id: M84-os-runtime-extras
title: os/user, log/syslog, time/tzdata and the useful parts of runtime/debug
status: done
approved: 2026-12-06
shipped: 2026-12-06
approval: delegated by the human (2026-12-06)
priority: 68
summary: Linux-only system packages: users and groups, syslog, embedded time zones, runtime/debug's portable calls
---

# M84: os/user, log/syslog, time/tzdata and the useful parts of runtime/debug

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-06 under the human's delegation (no new
language rule; library semantics in docs/design/0068-os-runtime-extras.md,
which also decides the `runtime/debug` members 0064 left open).

**Survey method:** for each package, Go 1.26.2's source files for
linux/amd64 with the `purego` tag (`go list -tags purego`) were copied
into a module and checked with `gbc check`. The counts are first-gate
diagnostics: the translator's rejections hide later borrow and move
errors, so a package that translates cleanly may still fail later, and
fixing the listed blockers can reveal more. "Blockers" names the
largest diagnostic classes (borrowing-struct: a struct holding a
pointer or slice it does not own; global-mutation: a package-level
variable written after initialization; pkg: a missing package;
pkg-member: a missing function of a GBC package; translate: other
translator rejections).

**Tier:** 3 (Linux-only by design)


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** syscall/os process identity calls, Exit, Go's Errno table (T1); runtime/debug: ReadBuildInfo from driver-recorded build info, Stack, Set* knobs with Go's return values, ReadGCStats, FreeOSMemory via malloc_trim, WriteHeapDump/SetPanicOnFault/SetCrashOutput/CrashOptions rejected by design (amendment to 0064) (T2); runtime/metrics over four metrics (T3); time/tzdata linking Go's zone database and ZONEINFO zip support (T4); os/user from Go's pure-Go implementation (T5); log/syslog over Unix sockets and TCP (T6); fixture, stdcov, docs (T7).
- **Results:** differential tests equal to Go for every package; stdlib coverage 101/176 packages (64% of functions).
- **Surprises:** a mid-branch TestNoGCDependencies failure (syslog's C pulled in stddef.h and sys/un.h), folded into T2 on rebase; the branch conflicted with M74 and was rebased by the agent.
- **Follow-ups:** syslog UDP and NewLogger; `errors.As` inside larger expressions; `have[d.Name] = d` partial move; strconv.QuotedPrefix; metrics' goroutine count excludes Go's runtime goroutines.
- Full check, sanitize and tsan green on c7c511bf.
- Commits: `git log --grep '^M84'`.

## Goal
Small Linux-facing packages: `os/user` (pure-Go `/etc/passwd` and
`/etc/group` parsing; its cgo path is out), `log/syslog` (Unix socket),
`time/tzdata` (embedded zoneinfo), and the parts of `runtime/debug` and
`runtime/metrics` that mean something without a tracing GC (`Stack`,
`PrintStack`, `ReadBuildInfo`, `SetMaxStack`, a few metrics). Also
grow `syscall` where programs need it (6 of 259 functions today).

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `os/user` | 422 | 10 | type 8, send 1, waitgroup 1 |
| `log/syslog` | 371 | 2 | translate 2 |
| `time/tzdata` | 115 | 4 | pkg-member:syscall 1, pkg:unsafe 1, translate 1, unsupported 1 |
| `runtime/debug` | 644 | 39 | translate 21, unsupported 11, pkg-member:runtime 4, pkg-member:strconv 1 |
| `runtime/metrics` | 1301 | 1 | unsafe 1 |
| **total** | 2853 | 56 | |

## Decided (2026-12-06, delegated)
- **runtime/debug** (open question 1; 0068 decision 5): `Stack` and
  `PrintStack` give `goroutine [running]:` plus a line saying GBC
  records no call frames; `ReadBuildInfo` from a Go-format modinfo the
  driver embeds when the program imports runtime/debug (path, main
  module `(devel)`, deps with go.sum hashes, settings `-compiler=gbc`,
  GOOS/GOARCH; GoVersion `go1.26.2`), `ParseBuildInfo`/`String` from
  Go's mod.go; `SetMaxStack`/`SetMaxThreads`/`SetMemoryLimit`/
  `SetTraceback` record the value and return the previous one (Go's
  defaults first) without effect; `SetGCPercent` keeps -1;
  `FreeOSMemory` calls `malloc_trim(0)`; `ReadGCStats` says no
  collection ran; `WriteHeapDump`, `SetPanicOnFault`, `SetCrashOutput`
  rejected by design (0064 table).
- **syscall** (open question 2; 0068 decision 1): the corpus calls no
  Linux syscall function and Go by Example only `Exec` and the signals
  (present). Added: `Getuid`, `Geteuid`, `Getgid`, `Getegid`,
  `Getppid`, `Getpagesize`, `Getgroups`, `Exit`, Go's common `Errno`
  constants with Go's message table (1-133), `Errno.Temporary`/
  `Timeout`; `os` gets `Getuid`, `Geteuid`, `Getgid`, `Getegid`,
  `Getppid`, `Getpagesize`, `Getgroups`.
- **runtime/metrics** (0068 decision 6): Go's API with four metrics
  (goroutines, gomaxprocs, gc cycles 0, gomemlimit); other names read
  as `KindBad`, as Go does for unknown names.
- **time/tzdata** (0068 decision 4): Go's zoneinfo.zip in the repo,
  emitted by codegen as a C unit when the program imports time/tzdata;
  time reads it through copy-out externs with Go's zip reader, which
  also gives `ZONEINFO=<file>.zip`; lookup order as Go's.
- **os/user** (0068 decision 2): Go's pure-Go (osusergo) files; no NSS.
- **log/syslog** (0068 decision 3): Go's source with a GBC connection
  type (Unix socket externs, `net.Dial` for TCP); UDP waits for M75;
  `NewLogger` not provided (log.Logger borrows its writer).
- **Tests**: differential against Go per package; os/user against Go
  on this machine (Current, Lookup, LookupId, LookupGroup,
  LookupGroupId, GroupIds, unknown names); syslog with a Unix datagram
  listener in the test process receiving both programs' messages
  (timestamps, pid and hostname normalized); tzdata with the system
  zoneinfo hidden in a private mount namespace (`unshare -rm`, skipped
  where unavailable) and with `ZONEINFO` pointing at Go's zip.

## Goal
Small Linux-facing packages with Go's API: `os/user`, `log/syslog`,
`time/tzdata`, `runtime/debug` and `runtime/metrics` (the parts that
mean something without Go's runtime), and the `syscall`/`os` process
identity calls they and common programs need.

## Design
docs/design/0068-os-runtime-extras.md. Go 1.26.2's source in
`stdlib/gosrc` where it exists for Linux without cgo (os/user,
log/syslog, runtime/debug's mod.go), with recorded edits; hand-written
GBC packages where Go's source is runtime internals (runtime/metrics,
runtime/debug's knobs, syscall). New externs in `runtime/gbc_std.h`
take integers, borrowed strings or a mutview to fill. The driver
embeds the modinfo text (runtime/debug) and the tzdata unit
(time/tzdata) only for programs importing those packages.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
- Parallel plans: M91 (translator gaps) and M74 edit the translator,
  `stdlib/lower` Packages and doc counts: keep both sides on conflicts.

## Out of scope
os/user's cgo/NSS path; syslog over UDP (needs M75's UDP) and
`NewLogger`; Go's other 250 syscall functions; runtime/metrics beyond
the four; `runtime.Stack`, `runtime.ReadMemStats`; goroutine numbers.

## Acceptance (milestone)
- Every package in the survey table is provided (or its unprovided
  members listed with the reason in docs/limitations.md and
  docs/stdlib-coverage.md), with a differential test against Go.
- A gocompat run fixture using the new packages.
- `make sanitize` green for the new tests; `make stdcov` refreshed;
  docs/limitations.md, docs/gbc_vs_go.md §10, README package list,
  docs/testing.md counts updated.

## Tasks
[M84-os-runtime-extras.tasks.yaml](M84-os-runtime-extras.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | syscall and os: process identity calls, Exit, Errno constants and Go's messages; differential test | — |
| T2 | runtime/debug: Stack, PrintStack, ReadBuildInfo (driver-embedded modinfo), ParseBuildInfo, Set* knobs, ReadGCStats, FreeOSMemory; rejections; differential test | — |
| T3 | runtime/metrics: All, Read and four metrics; differential test | T2 |
| T4 | time/tzdata and zip zone loading in time; differential tests (hidden system zoneinfo, ZONEINFO zip) | — |
| T5 | os/user from Go's pure-Go source; differential test on this machine | T1 |
| T6 | log/syslog with a Unix-socket connection; differential test with a datagram listener | T1 |
| T7 | Wrap-up: gocompat fixture, sanitize, stdcov, limitations, gbc_vs_go §10, README, testing counts | T1-T6 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
