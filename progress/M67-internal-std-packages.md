# Progress: M67-internal-std-packages

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation; tasks T1-T5 todo.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): gosrc spells internal imports `gbc/stdlib/gosrc/<path>` (Go's tools refuse `internal/...` in module gbc); the translator type-checks them against Go's package of `<path>` and the lowering drops the prefix.
- 2026-12-05 (planning, delegated): GODEBUG=fips140=on|only|debug panics at start-up in programs importing crypto/internal/fips140 instead of silently running without FIPS mode; the mode stays always off.
- 2026-12-05 (planning, delegated): the internal rule applies to embedded library paths and to dotless Go library paths outside the main module (Go's message before "cannot find package"); user modules' own internal packages are not checked (out of scope).
- 2026-12-05 (planning, delegated): consumers proving the mechanism are encoding/base64 and crypto/sha256 (existing packages with local byte-order copies); no new public package.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none open)

## Plan change requests
- (none)

## Blockers
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Spiked the mechanism before planning: go vet refuses `internal/byteorder` in module gbc; `importer.Default` and the source importer resolve Go's internal packages; Go's byteorder lowers as written; saferio needs `io.ReaderAt` and `unsafe.Sizeof` of a type parameter for two functions; godebugs.Lookup returns a pointer into a global.
- Wrote the plan (decisions, design pointers, acceptance) and tasks T1-T5.

### Session 2: 2026-12-05, implementation (T1-T5)
- T1: loader rule and StdRoot, translator importer mapping and module walk, lowering rewrite; fail fixtures; 0014/0041 amendments.
