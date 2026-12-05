---
id: M67-internal-std-packages
title: Go's internal standard-library packages
status: queued
priority: 59
summary: Lower the internal packages Go's public std packages import (internal/byteorder, crypto/internal/fips140/*, internal/saferio, ...) as hidden GBC packages
---

# M67: Go's internal standard-library packages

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

**Tier:** enabler (needed by Tiers 1-2)

## Goal
Go's public packages import internal ones that GBC cannot import today
("cannot find package": ~180 survey diagnostics). The most imported:
`crypto/internal/fips140only` (17 packages), `internal/byteorder` (9),
`crypto/internal/boring` and `crypto/internal/rand` (7 each),
`crypto/internal/fips140/alias` (6), `internal/godebug` (4),
`crypto/internal/fips140/aes`, `internal/saferio`,
`image/internal/imageutil`, `net/http/internal/ascii`. Since Go 1.24
the crypto algorithms themselves live under
`crypto/internal/fips140/...`. Lower the ones the Tier 1-2 plans need
as hidden standard-library packages (importable by the library only, as
Go's internal rule), so each public package lowers with its Go
structure intact.

## Open questions (planning)
- Which internal packages: survey each (same method) before planning; the crypto ones decide M72's size.
- Stubs or real: `crypto/internal/boring` (BoringCrypto off: stub), `internal/godebug` (read GODEBUG or fixed defaults?), `crypto/internal/fips140only` (FIPS mode never enabled?).
- How hidden packages are named in the C tree and the build cache (0041), and whether `gbc` users can ever import them (no, as in Go).

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
