# Progress: M76-curve-public-key-crypto

## Current State  (rewritten each session)
Approved 2026-12-09 (design 0077 accepted under the delegation; no soundness decision needed). No task started. Next ready tasks: T1 (edwards25519 and field internals) and T5 (ML-KEM, independent).

## Decisions  (append-only, one line each)
- 2026-12-09 (planning, delegated): 0077 decision 1: M76 split into M76-curve-public-key-crypto (ed25519, ecdh, mlkem, hpke, cryptotest), M102-rsa-ecdsa-x509 and M103-crypto-tls (queued).
- 2026-12-09 (planning, delegated): 0077 decisions 2-3: Go 1.26.2 purego sources; FIPS self-tests, boring, fips140cache and MultiScalarMult left out; 0070's receiver rules, Point's incomparable field removed.
- 2026-12-09 (planning, delegated): 0077 decision 4: Once-guarded tables use 0072 1b or their initializer (decided per table in T1/T3, start-up cost measured); P-256's table decoded at init.
- 2026-12-09 (planning, delegated): 0077 decision 5: constant-time check extended to the curve code's named select and conditional-move functions.
- 2026-12-09 (planning, delegated): 0077 decision 6: every `rand io.Reader` parameter pinned `//gbc:param rand=ref`; a non-nil rand is ignored (Go's default).
- 2026-12-09 (planning, delegated): 0077 decision 7: owned key bytes, curves as Copy values, `ecdh.PrivateKey.PublicKey()` a borrow of the key.
- 2026-12-09 (planning): the human's cross-plan rule (library types' pointers as `//gbc:shared arc` handles, 0076) is available to M102/M103, not needed in M76.

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0077 accepted, tasks written.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
