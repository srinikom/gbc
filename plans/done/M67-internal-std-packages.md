---
id: M67-internal-std-packages
title: Go's internal standard-library packages
status: done
approved: 2026-12-05
shipped: 2026-12-05
approval: delegated by the human (2026-12-05)
priority: 59
summary: Go's internal-import rule for the embedded library, the gosrc spelling of internal imports, and the small shared internal packages (internal/byteorder, internal/saferio, internal/godebug with internal/godebugs, crypto/internal/boring, crypto/internal/fips140, crypto/internal/fips140only)
---

# M67: Go's internal standard-library packages

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
The human reviewed the scope on 2026-12-05 (below). Planned and
approved 2026-12-05 under the human's delegation (design: amendments
of 0014 and 0041, tasks below).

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


## Retrospective
Closed 2026-12-05 (close-out under the human's delegation of 2026-12-05).
- **Shipped:** Go's internal-import rule for the embedded library, with `gbc/stdlib/gosrc/<path>` spelling rewritten by the lowering (T1, 0014/0041 amendments); `internal/byteorder`, imported by `encoding/base64` and `crypto/sha256` (T2); `internal/godebugs` and `internal/godebug` reading GODEBUG once at start-up (T3); `internal/saferio` and the crypto switches, BoringCrypto and FIPS 140-3 always off (T4); docs (T5).
- **Results:** full test suite green at c19fa3a and d54fcd5; sanitize green for TestInternal* (d54fcd5).
- **Surprises:** `go vet` refuses `internal/...` imports inside module gbc (hence the spelling rewrite); `GODEBUG=fips140=on` panics at start-up rather than running without FIPS mode.
- **Follow-ups:** a constant referring to a later one (`const A = b; const b = false`) is rejected by GBC's checker (maintenance fix); `saferio.ReadDataAt` waits for `io.ReaderAt`; proposed stdlib/AGENTS.md note on adding an internal package (progress).
- Commits: `git log --grep '^M67'`.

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

## Decided (2026-12-05, human review)
- **Scope: mechanism plus on demand.** M67 adds Go's internal-import rule
  for the embedded library (an internal package is importable only by
  library packages under its parent; never by user code) and lowers the
  small shared internal packages (`internal/byteorder`,
  `internal/saferio`, `internal/godebug`, and the fips140 core stubs
  below). Each consumer plan lowers the other internal packages it needs
  (crypto internals in M72/M76, `net/http/internal/*` in M75,
  `go/internal/*` in M77, ...), so no package lands without a caller
  and its tests.
- **Switches:** `crypto/internal/boring` is a stub with BoringCrypto
  always off; FIPS-only mode is always off (`fips140only`, `fips140.Enabled()`
  false), documented in docs/limitations.md; `internal/godebug` is
  reimplemented to read `GODEBUG` once at start-up so GODEBUG settings
  behave as in Go, without Go's runtime metrics hooks.
- Measured need (2026-12-05): the queued plans import ~55 internal
  packages (~37 600 lines, 12 300 of them the generated
  `crypto/internal/fips140/nistec/fiat`, needed only by public-key
  crypto); Tier 1 needs ~9 000 lines.

## Decided (2026-12-05, delegated)
The open questions of the queued plan, answered under the delegation:
- **Which internal packages.** M67 lowers only those the human named:
  `internal/byteorder`, `internal/saferio`, `internal/godebug` (with
  `internal/godebugs`, the settings table it checks names against),
  `crypto/internal/boring`, `crypto/internal/fips140` and
  `crypto/internal/fips140only`. The survey of the other ~50 internal
  packages is left to the consumer plans, which size their own (M72
  decides the crypto ones).
- **Stubs or real.** `crypto/internal/boring`: stub, `Enabled` false
  (only `Unreachable` and `UnreachableExceptTests`; the panicking
  `New*` stubs land with the crypto package that calls them).
  `crypto/internal/fips140`: `Enabled` is the constant false,
  `Supported` returns an error, `Name`/`Version` as Go; GODEBUG
  `fips140=on|only|debug`, which would enable the mode in Go, makes a
  program importing it panic at start-up rather than run silently
  without FIPS mode (other values panic as in Go). `fips140only`:
  `Enforced` false; `ApprovedHash`/`ApprovedRandomReader` false (no GBC
  implementation is validated; consulted only when enforced).
  `internal/godebug`: reimplemented (Go's uses runtime hooks, sync.Map,
  atomics and internal/bisect): `$GODEBUG` read once at start-up through
  a runtime extern; no go.mod-dependent defaults (Go's defaults for a
  main module at the current Go version); later `os.Setenv("GODEBUG")`
  ignored; bisect patterns ignored; `IncNonDefault` counts nothing but
  panics like Go's for unlisted or opaque settings; `Value` panics like
  Go's for names `godebugs.All` does not list.
- **How internal packages are named and imported.**
  1. *Import rule:* Go's, applied by the loader to the embedded library:
     a path whose last `internal` element has parent P is importable only
     by library packages in P's tree (any library package when P is
     empty); user code gets Go's "use of internal package X not allowed"
     at the import, also for Go library internals GBC does not provide
     (before "cannot find package").
  2. *Spelling in `stdlib/gosrc`:* Go's tools refuse
     `import "internal/byteorder"` in module `gbc`, so library Go sources
     write `import "gbc/stdlib/gosrc/internal/byteorder"` (`go vet` checks
     it against the gosrc copy); the translator, when lowering a library
     package (`Options.StdPath`), type-checks that import against Go's
     own `internal/byteorder` (as every other library import is checked
     against Go's package) and does not translate it as a module package;
     the lowering rewrites the prefix away; the checker of a lowered
     package loads it as the library package itself, so its internal
     imports are allowed.
  3. *C tree and build cache (0041):* nothing new: an internal package is
     a library package, so its units are `std/<path>/...`
     (`std/internal/byteorder/byteorder.c`), its C names use the path
     mangling (`Pinternal_byteorder__`), and its objects are cached like
     any library unit. A test checks the tree paths.
  4. Users can never import them (as in Go).
- **Proof consumers.** `encoding/base64` and `crypto/sha256` drop their
  local copies of the byte-order helpers and import `internal/byteorder`
  as Go's sources do; their differential tests are the evidence. No new
  public package (M70's scope is untouched).
- **Design doc.** No new user-visible semantics beyond Go's rule: dated
  amendments of 0014 (internal packages, spelling, switches) and 0041
  (paths); no new design number.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
- Deterministic output: the loader resolves imports in source order;
  the lowering's rewrite is textual and gofmt-sorted.

## Design
[0014 amendment (2026-12-05, delegated)](../../docs/design/0014-stdlib.md)
and [0041 amendment](../../docs/design/0041-c-package-tree.md); the
decisions above.

## Out of scope
- Internal packages without a caller in M67 (each consumer plan lowers
  its own: crypto internals M72/M76, `net/http/internal/*` M75,
  `go/internal/*` M77, `image/internal/imageutil` M82, ...).
- Go's internal rule for packages of user modules (GBC's loader keeps
  resolving them as before; Go's tools still enforce it there).
- `io.ReaderAt` (so `saferio.ReadDataAt` stays Go-only) and
  `unsafe.Sizeof` of a type parameter (so `saferio.SliceCap` is
  `//gbc:unsupported`); `godebugs.Lookup` (returns a pointer into a
  global) is `//gbc:unsupported`.
- Real FIPS 140-3 mode, BoringCrypto, GODEBUG metrics and bisection.

## Acceptance (milestone)
- A user program (Go and GBC syntax) importing an internal library
  package is rejected with "use of internal package ... not allowed"
  (fail fixtures); a library package under the parent imports it; a
  library package outside the parent cannot.
- `encoding/base64` and `crypto/sha256` import `internal/byteorder`;
  their differential tests pass; the C tree places it under
  `std/internal/byteorder/`.
- `internal/godebug`: unit tests of the parsing and the documented
  defaults (Go), and an end-to-end GBC test with `GODEBUG` set;
  `internal/saferio` and the crypto stubs compile and behave as
  documented in a GBC test through a library package.
- `make stdcov` lists only public packages; docs/limitations.md (FIPS,
  BoringCrypto, GODEBUG), docs/testing.md, 0014 and 0041 updated;
  `go vet ./...`, gofmt, roadmap check and the affected packages' tests
  green; `make sanitize` for the affected fixtures.

## Tasks
[M67-internal-std-packages.tasks.yaml](M67-internal-std-packages.tasks.yaml).

| ID | Task | Deps |
|------|--------|-------------|
| T1 | Import rule and gosrc spelling: loader rule (Go's words), `StdRoot` for lowered packages, translator importer mapping and module walk, lowering rewrite; fail fixtures; C tree paths; 0014/0041 amendments | — |
| T2 | `internal/byteorder` (Go's source) and its consumers `encoding/base64`, `crypto/sha256`; differential tests; stdcov keeps internal packages out | T1 |
| T3 | `internal/godebugs` (Go's table) and `internal/godebug` (reimplemented, `$GODEBUG` read once at start-up, runtime extern); Go unit tests; GBC end-to-end test with `GODEBUG` | T1 |
| T4 | `internal/saferio`, `crypto/internal/boring`, `crypto/internal/fips140`, `crypto/internal/fips140only`; GBC tests through a library package; docs/limitations.md | T3 |
| T5 | Milestone wrap-up: docs/testing.md, stdcov, sanitize of the affected tests, acceptance evidence | T2, T3, T4 |

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
