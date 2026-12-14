# Progress: M67-internal-std-packages

## Current State  (rewritten each session)
**Closed 2026-12-05** (close-out under the human's delegation): full test suite green at d5468b9; plan in plans/done/ with a retrospective.

- All tasks T1-T5 done (2026-12-05). Left for the coordinator: full `make check` on the merged tree, and the close-out (retrospective, move to plans/done).
- Mechanism in place: consumer plans add an internal package by writing it under `stdlib/gosrc/<path>` (importing others as `gbc/stdlib/gosrc/<path>`), adding it to `stdlib/lower` Packages and `internal/translate/stdsig.go` stdPkgs, and running `go run ./stdlib/lower` (twice for a new package: the lower tool embeds the library it was built with).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): gosrc spells internal imports `gbc/stdlib/gosrc/<path>` (Go's tools refuse `internal/...` in module gbc); the translator type-checks them against Go's package of `<path>` and the lowering drops the prefix.
- 2026-12-05 (planning, delegated): GODEBUG=fips140=on|only|debug panics at start-up in programs importing crypto/internal/fips140 instead of silently running without FIPS mode; the mode stays always off.
- 2026-12-05 (planning, delegated): the internal rule applies to embedded library paths and to dotless Go library paths outside the main module (Go's message before "cannot find package"); user modules' own internal packages are not checked (out of scope).
- 2026-12-05 (planning, delegated): consumers proving the mechanism are encoding/base64 and crypto/sha256 (existing packages with local byte-order copies); no new public package.

- 2026-12-05 (T1): the loader's StdRoot loads a lowered package under its library path, so a library dependency importing that same path is now an import cycle (before, the embedded copy was loaded as a second package); none exists today.
- 2026-12-05 (T3): godebug.Value re-scans the start-up $GODEBUG string on each call instead of caching per setting (GBC has no sync.Map/atomic pointers here); cheap for the usual empty or short GODEBUG.
- 2026-12-05 (T4): crypto/internal/fips140.Enabled is a constant (Go: a variable set at init), so "always off" holds at compile time; fips140only.ApprovedHash/ApprovedRandomReader return false (nothing in GBC is validated).
- 2026-12-05 (T4): saferio.ReadDataAt is Go-only (readat.go) and SliceCap is //gbc:unsupported; godebugs.Lookup is //gbc:unsupported.

## Proposed AGENTS.md changes  (human reviews, then edits)
- stdlib/AGENTS.md: "A package written in Go imports another library package that Go's tools consider internal as `gbc/stdlib/gosrc/<path>`; adding a new package to `stdlib/lower` Packages needs two `go run ./stdlib/lower` runs (the tool embeds the library it was built with) and an entry in `internal/translate/stdsig.go` stdPkgs."

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed
- A constant referring to one declared later (`const A = b; const b = false`) is rejected by GBC's checker ("undefined: b", "b is not constant"); Go accepts it. Worked around in crypto/internal/boring by declaring `available` first. Needs a maintenance fix in internal/types (constant declaration order).

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Spiked the mechanism before planning: go vet refuses `internal/byteorder` in module gbc; `importer.Default` and the source importer resolve Go's internal packages; Go's byteorder lowers as written; saferio needs `io.ReaderAt` and `unsafe.Sizeof` of a type parameter for two functions; godebugs.Lookup returns a pointer into a global.
- Wrote the plan (decisions, design pointers, acceptance) and tasks T1-T5.

### Session 2: 2026-12-05, implementation (T1-T5)
- T1 (5ec1c4c): loader rule and StdRoot, translator importer mapping and module walk, lowering rewrite; fail fixtures; 0014/0041 amendments.
- T2 (31e1817): internal/byteorder; base64 and sha256 use it; stdcov filters internal packages.
- T3 (3b24185): internal/godebugs, internal/godebug (extern getenv in runtime/gbc_std.h); Go unit tests.
- T4 (c837f53): internal/saferio, crypto/internal/{boring,fips140,fips140only}; driver tests over testdata/stdprobe library packages; limitations.
- T5: docs/testing.md; checks (fmt, vet, roadmap, stdcov, translate/stdlib/driver subsets, sanitize) green. Commits were split per task from one working tree; the tests ran on the final tree.
- 2026-12-05 — close-out: plan moved to plans/done/, retrospective written (coordinator).
