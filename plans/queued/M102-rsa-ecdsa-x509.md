---
id: M102-rsa-ecdsa-x509
title: RSA, ECDSA, DSA, elliptic, asn1 and X.509
status: queued
priority: 75
summary: crypto/rsa, ecdsa, dsa, elliptic, encoding/asn1, crypto/x509 and pkix over math/big and the M76 curves; split from M76
---

# M102: RSA, ECDSA, DSA, elliptic, asn1 and X.509

Queued 2026-12-09, split from M76 (0077 decision 1, delegated). Not
planned or approved yet.

## Goal
The `math/big`-based half of public-key crypto and certificate
parsing, from Go 1.26.2's purego source, differential against Go:

| package | lines | diagnostics (survey, 2026-12-05) | blockers |
|---|---|---|---|
| `crypto/rsa` | 1441 | 18 | borrowing-struct 17, translate 1 |
| `crypto/ecdsa` | 868 | 4 | translate 4 |
| `crypto/dsa` | 330 | 3 | missing internal packages, math/big |
| `crypto/elliptic` | 884 | 4 | global-mutation 4 |
| `encoding/asn1` | 2107 | 22 | reflect 12, borrowing-struct 8, translate 2 |
| `crypto/x509` | 7765 | 4 | translate 4 |
| `crypto/x509/pkix` | 320 | 9 | translate 7, encoding/asn1, math/big |

Internals: `fips140/bigmod` (1 250 lines), `fips140/rsa` (1 714),
`fips140/ecdsa` (836), x/crypto `cryptobyte` (1 404), `boring/bbig`.
About 10-12 sessions.

## Open questions (planning)
From 0077 "Later plans":
1. Keys over `math/big`: `Public()` returns `&priv.PublicKey`, a
   pointer into the receiver, as an owned `crypto.PublicKey`: a clone
   (differs from Go only in pointer identity)? `bigmod.Nat`'s aliased
   receivers follow 0070 decision 1.
2. `encoding/asn1` decodes into structs through reflection (M64's
   setters, M92); `rest` as a borrow of the input, `RawValue.FullBytes`
   and `RawContent` owning copies?
3. X.509's certificate graph: chains of clones, or shared certificate
   handles in pools and chains. Library types' pointers may be
   thread-safe shared handles through the library-only
   `//gbc:shared arc` directive (the human, 2026-12-09; 0076). Building
   certificates by writing a template's fields then sharing it would
   need writes through a uniquely held `arc` (Rust's `Arc::get_mut`): a
   **soundness question for the human** if proposed; alternatives
   without a new rule: copies, or an owned builder moved into an `arc`.
4. System roots (`/etc/ssl/certs`, `SSL_CERT_FILE`/`SSL_CERT_DIR`)
   loaded once behind `sync.Once`.

## Depends on
- M76-curve-public-key-crypto
- M73-math-big (done), M64-reflect-setters (done), M68 (done)
- M92-reflect-build-then-store (encoding/asn1's decoding into structs)
