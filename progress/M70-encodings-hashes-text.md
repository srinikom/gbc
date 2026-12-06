# Progress: M70-encodings-hashes-text

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation (no design doc: library ports per 0014). Next: T1.

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): lazily built tables keep Go's sync.Once/OnceFunc/OnceValues shapes, turned into initializers by 0055 (built at start-up); rejected shapes get the smallest rewrite, recorded.
- 2026-12-05 (planning, delegated): hash digests keep their state behind a sync.Mutex (Write is io.Writer's, shared receiver), as crypto/sha256; hash gains Go's Cloner and XOF only.
- 2026-12-05 (planning, delegated): crc32/crc64 digests copy their table (Go keeps the pointer).
- 2026-12-05 (planning, delegated): maphash uses Go's purego wyhash with seeds from math/rand/v2 (not cryptographically random).
- 2026-12-05 (planning, delegated): NewEncoder/NewDecoder returning interfaces that hold the caller's stream are unsupported in M70; concrete-pointer wrappers (csv, tabwriter, scanner, quotedprintable) are borrowing structs like bufio.
- 2026-12-05 (planning, delegated): encoding/binary's struct Read/Decode wait for M64's reflect setters (T9, last).
- 2026-12-05 (planning, delegated): mime's registries are mutex-guarded maps loaded on first use under the lock.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed
- (none)

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Re-surveyed by lowering Go 1.26.2's sources on main (8408acb); wrote decisions, design, acceptance and tasks T1-T10.
