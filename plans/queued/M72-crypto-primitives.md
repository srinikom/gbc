---
id: M72-crypto-primitives
title: Hashes, ciphers and randomness of crypto
status: queued
priority: 62
summary: crypto, subtle, sha1, sha512, sha3, md5, hmac, hkdf, pbkdf2, aes, cipher, des, rc4 and crypto/rand, over the fips140 internals, pure Go
---

# M72: Hashes, ciphers and randomness of crypto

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

**Tier:** 1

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

## Open questions (planning)
- Constant-time guarantees: `crypto/subtle` and the fips140 code rely on the Go compiler not adding branches; what does GBC's C (and gcc -O2) preserve? Needs a stated position and tests, or a clear limitation.
- `crypto.Hash` registry (`RegisterHash` at init: global mutation) and `hash.Hash` as an interface over GBC values.
- Performance bar for pure Go versus Go's assembly (AES-NI, SHA-NI): record, do not block.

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
Public-key algorithms and TLS (M76).
