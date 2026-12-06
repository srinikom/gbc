# Progress: M72-crypto-primitives

## Current State  (rewritten each session)
- Plan approved 2026-12-05 under the human's delegation (0062, tasks T1-T7). T1 done (internals, crypto/subtle, constant-time check). T2 done (md5, sha1, sha256, sha512, sha3, crypto.Hash; hashes behind a mutex, Clone and binary marshaling). Next: T3 (hmac, hkdf, pbkdf2).

## Decisions  (append-only, one line each)
- 2026-12-05 (planning, delegated): constant time — constanttime rewritten with arithmetic only; machine-code check for constanttime and crypto/subtle; no promise beyond (0062 decision 4).
- 2026-12-05 (planning, delegated): every stateful hash and cipher mode keeps its state behind a sync.Mutex; no interface method becomes //gbc:mut (0062 decision 2).
- 2026-12-05 (planning, delegated): in-place cipher calls stay rejected by the existing borrow rule; Seal/Open dst owned like append (0062 decision 3). No new aliasing rule (the permissive options were rejected as a soundness risk).
- 2026-12-05 (planning, delegated): crypto.RegisterHash waits for M90's registry (T7); crypto.Hash works without it meanwhile.
- 2026-12-05 (planning, delegated): crypto/sha256 is re-lowered over crypto/internal/fips140/sha256 like the other hashes.
- 2026-12-05 (planning, delegated): crypto/rand reads getrandom(2) through syscall(2); Int/Prime wait for math/big (M73).

- 2026-12-05 (T1): Go's in-place internal steps (XORBytes(d, d, x)) use a GBC-only fips140/subtle.XORBytesInPlace; the constant-time check reads machine code (gcc turns a branchy == into SETcc, so a source check would mislead).
- 2026-12-05 (T7 shape, from M90's finding): registries cannot hold func values; crypto's registry will keep one hash.Hash made by the registered constructor at init and New will Clone and Reset it (every library hash is a hash.Cloner).
- 2026-12-05 (T2): XORBytesInPlace removed again: internal packages are type-checked against Go's real package of the same path, so GBC cannot add exports to them; in-place steps use package-local helpers (sha3's xorInPlace).
- 2026-12-05 (T2): public hashes wrap the internal digest by value (`wrap(d)`: new, lock, assign) behind `mu sync.Mutex //gbc:guards`; the internal Digests lose Clone (their Reset is mut, so they are not hash.Cloner); md5/sha1 keep Go's code in a `state` type under the same wrapper.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)

## Blockers
- (none)

## Bugs found, not fixed
- A `[]*sha3.SHAKE` composite literal, and a helper returning `*sha3.SHAKE`, were typed as SHAKE values by the translator (test worked around with an inline switch); not minimized.
- Passing untyped nil where a library function takes a view (`subtle.XORBytes(nil, nil, y)`) is "cannot use nil (untyped nil) as mutview[uint8] value" (known for bytes, docs/limitations.md); Go accepts it.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Spiked the lowering of constanttime, fips140/alias, fips140deps/byteorder, fips140/subtle and fips140/sha512 (unsafe, in-place XOR, block(d, d.x) borrow conflicts, cast.go self-tests); wrote 0062, the plan and tasks T1-T7.

### Session 2: 2026-12-05, implementation (T1)
- Rebased onto main 8c94cce (M90, M64, M87). T1: internals and crypto/subtle, TestConstantTimeNoBranches, TestStdDifferentialSubtle. A full `go run ./stdlib/lower` takes ~10 min per pass here; lower only the touched packages.

### Session 3: 2026-12-05, implementation (T2)
- T2: fips140 sha256/sha512/sha3 internals, crypto (no registry), sha1, md5, sha256 (re-lowered), sha512, sha3; TestStdDifferentialHashes. Lowered only the touched packages; TestLoweredCurrent ~590 s under load.
