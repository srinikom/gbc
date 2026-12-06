---
id: M76-public-key-crypto-tls
title: Public-key crypto, X.509 and TLS
status: queued
priority: 69
summary: ecdh, ecdsa, ed25519, elliptic, rsa, dsa, mlkem, hpke, encoding/asn1, x509, pkix and crypto/tls
---

# M76: Public-key crypto, X.509 and TLS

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

**Tier:** 2

## Goal
The asymmetric half of `crypto` and TLS (`crypto/tls` is 14 400
lines, `x509` 7 800). Depends on the primitives (M72), `math/big`
(M73), and `encoding/asn1`, which decodes into structs with reflection
(12 reflect diagnostics: M64's setters). TLS connections hold shared
mutable state (config, session caches, handshake state) that needs an
ownership design.

## Packages (survey, 2026-12-05)

| package | lines | diagnostics | blockers |
|---|---|---|---|
| `crypto/ecdh` | 551 | 44 | translate 33, pkg:crypto/internal/boring 2, pkg:crypto/internal/fips140/ecdh 2, pkg:crypto/internal/fips140only 2 |
| `crypto/ecdsa` | 868 | 4 | translate 4 |
| `crypto/ed25519` | 257 | 14 | translate 5, pkg:crypto 1, pkg:crypto/internal/fips140/ed25519 1, pkg:crypto/internal/fips140cache 1 |
| `crypto/elliptic` | 884 | 4 | global-mutation 4 |
| `crypto/rsa` | 1441 | 18 | borrowing-struct 17, translate 1 |
| `crypto/dsa` | 330 | 3 | pkg:crypto/internal/fips140only 1, pkg:crypto/internal/rand 1, pkg:math/big 1 |
| `crypto/mlkem` | 221 | 2 | pkg:crypto 1, pkg:crypto/internal/fips140/mlkem 1 |
| `crypto/mlkem/mlkemtest` | 53 | 7 | translate 4, pkg:crypto/internal/fips140/mlkem 1, pkg:crypto/internal/fips140only 1, pkg:crypto/mlkem 1 |
| `crypto/hpke` | 1482 | 1 | translate 1 |
| `encoding/asn1` | 2107 | 22 | reflect 12, borrowing-struct 8, translate 2 |
| `crypto/x509` | 7765 | 4 | translate 4 |
| `crypto/x509/pkix` | 320 | 9 | translate 7, pkg:encoding/asn1 1, pkg:math/big 1 |
| `crypto/tls` | 14392 | 4 | translate 4 |
| `testing/cryptotest` | 76 | 14 | translate 6, unsupported 3, pkg:crypto/rand 2, pkg-member:testing 1 |
| **total** | 30747 | 150 | |

## Depends on
- M72-crypto-primitives
- M73-math-big
- M64-reflect-setters (encoding/asn1)
- M68-owning-struct-fields

## Open questions (planning)
- Split into two plans (asymmetric + X.509, then TLS) at planning time.
- `tls.Config` shared between connections and goroutines: arc and immutable after first use (as Go documents)?
- System root certificates on Linux (`/etc/ssl/certs`) and `net/http`'s HTTPS client.

## Constraints
- Never weaken a borrow-checker rejection; new ownership rules need an
  accepted design doc with accepted and rejected examples.
- Prefer lowering Go's own source (stdlib/gosrc, `go run
  ./stdlib/lower`) over rewriting; record every divergence from Go in
  docs/limitations.md.
- Differential tests against Go for each package; `make sanitize` for
  new library code (`make tsan` where goroutines are involved);
  `make stdcov` refreshed.
