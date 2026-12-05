---
id: M84-os-runtime-extras
title: os/user, log/syslog, time/tzdata and the useful parts of runtime/debug
status: queued
priority: 76
summary: Linux-only system packages: users and groups, syslog, embedded time zones, runtime/debug's portable calls
---

# M84: os/user, log/syslog, time/tzdata and the useful parts of runtime/debug

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Not planned or approved yet.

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

## Open questions (planning)
- Which `runtime/debug` calls get a GBC meaning and which are rejected (`SetGCPercent`, `FreeOSMemory`, `SetMemoryLimit`)?
- Which `syscall` functions, driven by the corpus and Go by Example.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
