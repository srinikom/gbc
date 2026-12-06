---
id: M72-crypto-primitives
title: Hashes, ciphers and randomness of crypto
status: done
approved: 2026-12-05
shipped: 2026-12-06
approval: delegated by the human (2026-12-05)
priority: 62
summary: crypto, subtle, sha1, sha512, sha3, md5, hmac, hkdf, pbkdf2, aes, cipher, des, rc4 and crypto/rand, over the fips140 internals, pure Go
---

# M72: Hashes, ciphers and randomness of crypto

Queued 2026-12-05 from the standard-library survey (the human approved
the tiering of the missing packages and asked for them to be queued).
Planned and approved 2026-12-05 under the human's delegation (design:
docs/design/0062-crypto-primitives.md; tasks below).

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

**Tier:** 1


## Retrospective
Closed 2026-12-06 (close-out under the human's delegation).
- **Shipped:** crypto/subtle and the constant-time internals with a machine-code branch check (T1); md5, sha1, sha256, sha512, sha3 and crypto.Hash over the fips140 internals (T2); hmac, hkdf, pbkdf2 (T3); cipher, aes, des, rc4 (T4); crypto/rand over getrandom(2) through syscall, NewGCMWithRandomNonce (T5); fuzz targets, crypto_usage fixture, performance, docs, corpus (T6); crypto.RegisterHash (T7).
- **Results:** differential tests equal to Go; four fuzz targets 150 s each with no difference; stdlib coverage 81/176 packages (60%); SHA-256 on par with Go's purego build, AES-128-CTR 15-30x slower than Go's AES-NI path.
- **Plan change (delegated, recorded below):** T7 uses a mutex-guarded table of prototype hashes instead of M90's `//gbc:registry`: with the registry, `hmac.New(h.New, key)` (Hash.New as a function value) was rejected by the reachability rule. Sound: the compiler checks the mutex.
- **Surprises:** fuzz workers spend 30-55 s building the program inside the fuzz time (60 s ran zero cipher inputs); the full check on the merge hit TestSchedNetExit, a pre-existing load-dependent failure (progress/maintenance.md, open).
- **Follow-ups:** `rand.Int`/`Prime` (need math/big, M73); blank imports to register hashes; `crypto.MD5.New` as a method value on a constant; `errors.ErrUnsupported`, `slices.Clone`, `io.MultiWriter`/`WriteString`, `bufio.Reader.WriteTo`; translator bugs listed in progress.
- Commits: `git log --grep '^M72'`.

## Goal
Lower the symmetric half of `crypto` from Go's source with the
`purego` fallbacks (no assembly): slower than Go, recorded in
docs/performance.md. Since Go 1.24 the algorithms live under
`crypto/internal/fips140/...`, so most public packages are thin and
blocked only by missing internal packages (M67); `crypto/cipher`'s GCM
wrappers also hit pointers into a value outliving a borrow, and
`sha1`/`md5` hit type errors in their block functions (to read).
`crypto/rand` reads `getrandom(2)`.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `crypto` | 273 | 1 | global-mutation 1 |
| `crypto/subtle` | 134 | 9 | pkg:crypto/internal/fips140/subtle 2, translate 2, unsupported 2, pkg:crypto/internal/constanttime 1 |
| `crypto/sha1` | 378 | 24 | type 20, pkg:crypto 1, pkg:crypto/internal/boring 1, pkg:crypto/internal/fips140only 1 |
| `crypto/sha512` | 123 | 7 | translate 4, pkg:crypto 1, pkg:crypto/internal/boring 1, pkg:crypto/internal/fips140/sha512 1 |
| `crypto/sha3` | 274 | 8 | translate 4, pkg-member:hash 1, pkg:crypto 1, pkg:crypto/internal/fips140/sha3 1 |
| `crypto/md5` | 348 | 22 | type 17, pkg:internal/byteorder 2, pkg:crypto 1, pkg:crypto/internal/fips140only 1 |
| `crypto/hmac` | 65 | 5 | pkg:crypto/internal/boring 1, pkg:crypto/internal/fips140/hmac 1, pkg:crypto/internal/fips140hash 1, pkg:crypto/internal/fips140only 1 |
| `crypto/hkdf` | 84 | 3 | pkg:crypto/internal/fips140/hkdf 1, pkg:crypto/internal/fips140hash 1, pkg:crypto/internal/fips140only 1 |
| `crypto/pbkdf2` | 54 | 3 | pkg:crypto/internal/fips140/pbkdf2 1, pkg:crypto/internal/fips140hash 1, pkg:crypto/internal/fips140only 1 |
| `crypto/aes` | 48 | 3 | pkg:crypto/cipher 1, pkg:crypto/internal/boring 1, pkg:crypto/internal/fips140/aes 1 |
| `crypto/cipher` | 1040 | 66 | translate 46, pkg:crypto/internal/fips140/alias 5, pkg:crypto/internal/fips140only 5, pkg:crypto/subtle 5 |
| `crypto/des` | 556 | 1 | global-mutation 1 |
| `crypto/rc4` | 83 | 2 | pkg:crypto/internal/fips140/alias 1, pkg:crypto/internal/fips140only 1 |
| `crypto/rand` | 198 | 11 | pkg:crypto/internal/rand 3, translate 2, pkg:crypto/internal/boring 1, pkg:crypto/internal/fips140/drbg 1 |
| **total** | 3658 | 165 | |

## Depends on
- M67-internal-std-packages (crypto/internal/fips140/*: size unknown until surveyed)
- the existing crypto/sha256 (whose GBC version predates fips140: re-lower it over the same internals?)

## Decided (2026-12-05, delegated)
The open questions of the queued plan, answered under the delegation
(details and examples in 0062):
- **Constant time.** `crypto/internal/constanttime` (a compiler
  intrinsic in Go) is rewritten with arithmetic and shifts only, Go's
  results for every input; `crypto/subtle` and the fips140 code keep
  Go's branch-free source. Stated position: GBC's C for the
  `constanttime` and `crypto/subtle` functions has no conditional jump
  after gcc -O2, checked on the machine code by a test; no promise
  beyond those functions (docs/limitations.md).
- **`hash.Hash` over GBC values.** Every public hash keeps the internal
  `Digest` behind a `sync.Mutex` (0037's `crypto/sha256` pattern:
  `hash.Hash` lends its receiver shared); `crypto/sha256` is re-lowered
  over `crypto/internal/fips140/sha256` like the others. Each hash also
  implements `hash.Cloner` and Go's binary marshaling; `hash.Cloner` and
  `hash.XOF` join `hash` with Go's definitions. Stateful ciphers
  (CTR, OFB, CFB, CBC, RC4) lock the same way; no interface method
  becomes `//gbc:mut`.
- **`crypto.RegisterHash`.** An init-only registry (M90). Until M90's
  `//gbc:registry` is in main, `crypto.Hash` works without it
  (`Available` false, `New` panics with Go's message); T7 registers the
  hashes over M90's registry.
- **Buffer aliasing.** No new rule: lending one buffer as `dst`
  (`mutview`) and `src` (`view`) is the existing borrow error, so Go's
  in-place forms are rejected; `Seal`/`Open` take `dst` owned like
  `append`. Go's `InexactOverlap` checks and panics stay (an extern
  comparing addresses). Fail fixtures record the rejections.
- **Performance bar.** Recorded, never blocking: SHA-256/512 and
  AES-CTR/GCM throughput against Go (docs/performance.md).
- **`crypto/rand`.** `getrandom(2)` through `syscall(2)` (no new libc
  symbol); `Read`/`Reader`/`Text`; `Int` and `Prime` wait for
  `math/big` (M73, `//gbc:unsupported`).
- **FIPS self-tests** (`cast.go`) are left out (FIPS mode is never on,
  M67); service-indicator functions are no-ops.

## Design
docs/design/0062-crypto-primitives.md (accepted, delegated
2026-12-05). The internal packages are copied from Go 1.26.2 with
`purego` (the `go:build` line dropped), imports spelled
`gbc/stdlib/gosrc/...` (M67), and the edits GBC needs marked
`GBC (M72)`: `unsafe` reinterpretations replaced by byte-order loads,
in-place steps by explicit in-place helpers, `block(d *Digest, d.x)`
calls by the state array alone, `//gbc:param`/`//gbc:result` pins where
inference differs from Go's intent.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Out of scope
Public-key algorithms and TLS (M76). `crypto/rand.Int` and `Prime`
(math/big, M73). FIPS 140-3 mode, the DRBG and the self-tests.
`crypto/ecdh`, `crypto/mlkem`, `crypto/chacha20poly1305` (not in the
survey). Assembly (AES-NI, SHA-NI): pure Go only.

## Acceptance (milestone)
- The 14 packages of the survey compile and run from Go's sources
  (`purego`), each with a differential test against Go: known-answer
  vectors from Go's tests plus pseudo-random inputs compared with
  `go run`.
- Fuzz targets for the hashes and the ciphers, run ≥ 60 s each without
  a difference from Go.
- gocompat run fixtures for typical programs (hash a file, HMAC, AES-GCM
  round trip, random token); a fail fixture for the in-place forms
  rejected by 0062 decision 3.
- `TestConstantTimeNoBranches` green; `make sanitize` green for the new
  tests; `TestNoGCDependencies` green with crypto/rand linked.
- docs: limitations, gbc_vs_go §10, testing counts, performance
  (sha256/aes throughput vs Go), stdlib coverage (`make stdcov`).
- Ecosystem: corpus packages blocked on crypto re-run, results
  recorded.

## Tasks
See M72-crypto-primitives.tasks.yaml: T1 internals and `crypto/subtle`;
T2 hashes; T3 HMAC, HKDF, PBKDF2; T4 AES, cipher modes, DES, RC4; T5
`crypto/rand`; T6 fuzzing, fixtures, docs, performance, ecosystem; T7
`crypto.RegisterHash` over M90's registry (waits for M90 in main).

## Plan changes
| date | change | approved |
|---|---|---|
| 2026-12-06 | T7 acceptance: crypto.RegisterHash over a mutex-guarded table instead of M90's //gbc:registry (Hash.New used as a function value was rejected by the registry's reachability rule) | approved under the human's delegation at close-out |
