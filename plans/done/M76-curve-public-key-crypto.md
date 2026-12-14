---
id: M76-curve-public-key-crypto
title: Curve-based public-key crypto
status: done
priority: 68
approved: 2026-12-09
shipped: 2026-12-11
approval: delegated by the human (2026-12-09); no soundness decisions (design 0077)
summary: crypto/ed25519, crypto/ecdh (X25519 and the NIST curves), crypto/mlkem, crypto/hpke and testing/cryptotest from Go's purego sources, differential against Go; unblocks x/mod/sumdb/note
---

# M76: Curve-based public-key crypto

Queued 2026-12-05 from the standard-library survey as "Public-key
crypto, X.509 and TLS" (the human approved the tiering of the missing
packages and asked for them to be queued). Approved 2026-12-09 under
the human's delegation (design 0077), on main 897265f8, split into
three plans: this one (the curves), M102-rsa-ecdsa-x509 and
M103-crypto-tls (both queued).

**Tier:** 2

## Retrospective
Closed 2026-12-11 (close-out under the human's delegation, by the
coordinator).
- **Shipped:** edwards25519 and its field from Go 1.26.2 purego with
  once-cell base-point tables (T1, e13ccc9f); `crypto/ed25519` with
  `rand` pinned `ref` and `crypto.Signer` modes (T2, c7487613); fiat
  and nistec, P-256's table decoded on first use (T3, ddec29e8);
  `crypto/ecdh` (T4, 40be1827) and the shared-result directive
  `//gbc:result ref` it needed (T4 follow-up, 5a457feb); ML-KEM (T5,
  85dff9e7); HPKE over Go's vendored x/crypto chacha20poly1305 (T6,
  06af615c); `testing/cryptotest`, five fuzz targets, the
  `crypto_pubkey_usage` fixture, benchmarks and docs (T7, 9c921354).
  Design 0077 (now implemented).
- **Results:** every package differential-equal to Go
  (`TestStdDifferential{Edwards25519,Ed25519,Nistec,ECDH,MLKEM,ChaCha20Poly1305,HPKE}`,
  `TestGbcTestCryptotest`); `TestConstantTimeNoBranches` covers the
  curve and ML-KEM code; fuzzing clean (10k-102k inputs per target).
  Curve operations 2-5x Go's purego code under load, ML-KEM on par
  (docs/performance.md). Corpus: x/mod/sumdb/note
  `blocked:pkg:crypto/ed25519` -> `blocked:translate` (`note.go:259`,
  a sub-slice stored in an owned variable: no plan, listed in M108).
- **Decisions (defaults under the delegation of 2026-12-10, pending
  the human's review; progress/M76 Decisions):** Decapsulator and
  Signer parameter modes; ecdh `PublicKey()` a shared borrow through
  the new `//gbc:result ref`; HPKE key constructors take ownership;
  the constant-time check's allowance for cold-section jumps; the
  cryptotest import exception and `T.CheckParallel`.
- **Surprises:** interface `==` is unsupported (curves and KEMs
  compared by IDs); exported pointer results were always `mut`
  (hence the directive); Go's ed25519 reads a non-nil rand; struct
  borrow inference is flow-insensitive (HPKE's context split); go
  test's default 10-minute timeout cut narrowed driver runs.
- **Lesson:** a library twin cannot change a function's modes, so a
  design that assumes a shared result needs the directive first;
  record such assumptions as unresolved questions in the design.
- Full check green at b6ffe0a4 (coordinator batch run 2026-12-11);
  per-task sanitize runs in the tasks' evidence.
- Commits: `git log --grep '^M76'`.

## Goal
Ed25519, X25519 and NIST ECDH, ML-KEM and HPKE from Go 1.26.2's
source with the `purego` tag, each differential against Go, and
`testing/cryptotest`; unblock `golang.org/x/mod/sumdb/note` (the one
corpus package blocked on M76: `cannot find package "crypto/ed25519"`).

## Packages

| package | lines | first-gate diagnostics (survey, 2026-12-05) |
|---|---|---|
| `crypto/ed25519` | 257 | 14 |
| `crypto/ecdh` | 551 | 44 |
| `crypto/mlkem` | 221 | 2 |
| `crypto/mlkem/mlkemtest` | 53 | 7 |
| `crypto/hpke` | 1482 | 1 |
| `testing/cryptotest` | 76 | 14 |

The survey's counts are first-gate and predate M72/M73. The internal
packages add about 19 000 lines (12 300 of them generated fiat code;
0077's table): `fips140/edwards25519` and `field`, `fips140/ed25519`,
`fips140/nistec` and `fiat`, `fips140/ecdh`, `fips140/mlkem`, x/crypto
`chacha20`, `poly1305`, `chacha20poly1305` (Go's vendor copy),
`randutil`, `internal/rand`, `drbg`. A first-gate check of the Ed25519
stack on 2026-12-09: `field` 3 diagnostics, `edwards25519` 8 (0070
shapes, a `Once` table), the rest hidden.

## Decided
Answers to the queued plan's open questions (details in 0077; all
delegated, 2026-12-09; no soundness decision is needed):

- **Split:** three plans: M76 (curves), M102-rsa-ecdsa-x509 (RSA,
  ECDSA, DSA, `elliptic`, `encoding/asn1`, X.509), M103-crypto-tls.
- **`tls.Config` sharing; system roots; HTTPS client:** carried to
  M102/M103 with options (0077 "Later plans"). Library types there may
  use the human's `//gbc:shared arc` handles (0076).
- **Constant time:** 0062's position extended to the curve code's
  selects and conditional moves, checked on machine code by
  `TestConstantTimeNoBranches`.
- **Field/point arithmetic:** 0070's receiver rules (the human's
  aliasing rule), no new rule; `Point`'s `incomparable` field removed
  so the copy is a stack copy.
- **Precomputed tables:** 0072 1b once-guarded globals or
  initializers, decided per table in T1/T3; P-256's embedded table
  decoded at init.
- **`rand io.Reader` parameters:** `//gbc:param rand=ref` everywhere,
  so `GenerateKey(rand.Reader)` and `GenerateKey(nil)` both work; a
  non-nil rand is ignored as by Go's default.
- **Keys and curves:** owned key bytes; curves as Copy values;
  `ecdh.PrivateKey.PublicKey()` a borrow of the key.
- **Sources:** Go 1.26.2 `purego`; FIPS self-tests, `boring` and
  `fips140cache` left out (Ed25519 re-expands keys per Sign);
  `MultiScalarMult` left out.

## Out of scope
- Everything in M102 (`rsa`, `ecdsa`, `dsa`, `elliptic`,
  `encoding/asn1`, `x509`, `pkix`, `bigmod`, `cryptobyte`) and M103
  (`crypto/tls`, HTTPS in `net/http`).
- FIPS mode and self-tests; `fips140cache`; `MultiScalarMult`; GODEBUG
  `cryptocustomrand`; assembly.

## Depends on
- M72-crypto-primitives (done). Uses 0072 decision 1b (M94 T1, done)
  for the `Once`-guarded tables. (M73, M64 and M68 move to M102.)

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.

## Tasks
[M76-curve-public-key-crypto.tasks.yaml](M76-curve-public-key-crypto.tasks.yaml).
Design: [0077](../../docs/design/0077-public-key-crypto.md).

| ID | Task | Deps |
|----|------|------|
| T1 | edwards25519 and field internals; 0070 rules; base-point tables; constant-time check | — |
| T2 | `crypto/ed25519`; `rand` parameters `ref`; sumdb/note re-run | T1 |
| T3 | NIST curves: fiat and nistec; P-256 table; constant-time check | T1 |
| T4 | `crypto/ecdh` (X25519, P-256/384/521) | T1, T3 |
| T5 | ML-KEM (`mlkem`, `mlkemtest`) | — |
| T6 | HPKE with x/crypto chacha20poly1305 | T4, T5 |
| T7 | `testing/cryptotest`, fuzzing, fixtures, docs, performance, corpus | T2, T4, T6 |

Estimate: 9-10 sessions. T1-T2 alone (3 sessions) unblock the corpus
package; T5 can run in parallel with T1.

## Plan changes
| Date | Change | Approved by |
|------|--------|-------------|
| 2026-12-09 | Split (0077 decision 1): M76 renamed from M76-public-key-crypto-tls ("Public-key crypto, X.509 and TLS") to M76-curve-public-key-crypto and narrowed to the curves; RSA/ECDSA/DSA/`elliptic`/ASN.1/X.509 queued as M102-rsa-ecdsa-x509, `crypto/tls` as M103-crypto-tls | planning, delegated |
