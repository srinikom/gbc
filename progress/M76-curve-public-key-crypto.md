# Progress: M76-curve-public-key-crypto

## Current State  (rewritten each session)
T1 done (2026-12-10, lane c): edwards25519 and field lowered, drbg stub, TestStdDifferentialEdwards25519 (goDiffInternal: probe vs Go's own sources), constant-time check extended, base-point tables in once[T] cells. Next ready: T5 (ML-KEM), T2 (ed25519), T3 (NIST curves).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0077 decision 1: M76 split into M76-curve-public-key-crypto (ed25519, ecdh, mlkem, hpke, cryptotest), M102-rsa-ecdsa-x509 and M103-crypto-tls (queued).
- 2026-12-09 (planning, delegated): 0077 decisions 2-3: Go 1.26.2 purego sources; FIPS self-tests, boring, fips140cache and MultiScalarMult left out; 0070's receiver rules, Point's incomparable field removed.
- 2026-12-09 (planning, delegated): 0077 decision 4: Once-guarded tables use 0072 1b or their initializer (decided per table in T1/T3, start-up cost measured); P-256's table decoded at init.
- 2026-12-09 (planning, delegated): 0077 decision 5: constant-time check extended to the curve code's named select and conditional-move functions.
- 2026-12-09 (planning, delegated): 0077 decision 6: every `rand io.Reader` parameter pinned `//gbc:param rand=ref`; a non-nil rand is ignored (Go's default).
- 2026-12-09 (planning, delegated): 0077 decision 7: owned key bytes, curves as Copy values, `ecdh.PrivateKey.PublicKey()` a borrow of the key.
- 2026-12-09 (planning): the human's cross-plan rule (library types' pointers as `//gbc:shared arc` handles, 0076) is available to M102/M103, not needed in M76.

- 2026-12-10 (T1): the base-point tables are package-level once[T] cells (basepoint_gbc.go, Go twin basepoint.go) built on first use: 0072 1b does not cover package-level groups and initializers cost ~18 ms start-up (0077 unresolved question 1, answered for edwards25519).
- 2026-12-10 (T1): SetBytes-style methods return the receiver with the error (Go: nil), as math/big's SetString; ref results elide to every reference argument, so Go's `return v.M(&local)` and chained arguments are split into statements.
- 2026-12-10 (T1): internal packages are tested with goDiffInternal: a probe library package under crypto/ lowered by the test (registerProbe) against the same probe built by Go over GOROOT's sources (imports respelled, byteorder/subtle/constanttime shims).
- 2026-12-10 (T1): crypto/ed25519.GenerateKey reads a non-nil random in Go 1.26 (only nil uses the internal source); 0077 decision 6's "non-nil rand ignored" holds for ecdh (rand.CustomReader), so T2 keeps Go's behaviour.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0077 accepted, tasks written.
- 2026-12-10 (T1, lane c): crypto/internal/fips140/edwards25519 and field from Go 1.26.2 purego (GBC (M76) edits: receiver results, outlined Bytes, split aliased statements, value conversions of fiat limbs, constant initializers, no incomparable, once[T] tables), drbg.Read; translator: stdPkgs, stdBoxed (Element, Point, Scalar), zero-length arrays cloneable; tests TestStdDifferentialEdwards25519 (1934 lines), TestConstantTimeNoBranches (curve functions; negative check), sanitize. Start-up: 18 ms in initializers vs lazy once cells.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
