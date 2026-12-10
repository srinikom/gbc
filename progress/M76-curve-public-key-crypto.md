# Progress: M76-curve-public-key-crypto

## Current State  (rewritten each session)
T1 (3e0c6087), T5 (cb6f5c34), T2 (1f0626bc), T3 done (2026-12-10, lane c): crypto/internal/fips140/nistec and nistec/fiat lowered (pure-Go P-256 everywhere, generator tables in once[T] cells, P-256's embedded table decoded on first use), TestStdDifferentialNistec, constant-time check over the fiat/point/table selects; scalar multiplication 3.4-7.6x Go's pure-Go code. Next ready: T4 (ecdh), then T6, T7.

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
- 2026-12-10 (T5): crypto.Decapsulator.Decapsulate borrows its ciphertext (//gbc:param ciphertext=view): implementations only read it; owned would move callers' ciphertexts. Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T5): ML-KEM's static fieldReduceOnce/compress are inlined at -O2 into encoders that branch on lengths; the constant-time check builds the probe a second time with -fno-inline (CC wrapper) to check them as functions, allowing only the jump on the public shift count d; polyAdd/polySub are checked in the real -O2 build.
- 2026-12-10 (T2): crypto.Signer.Sign pins rand=ref digest=view opts=ref and MessageSigner.SignMessage rand=ref msg=view opts=ref (implementations only read them; ed25519's Sign infers them borrowed, so owned interface parameters would leave it unimplemented). Default taken under the human's delegation of 2026-12-10 (pending review).
- 2026-12-10 (T2): fips140cache left out (0077 decision 2): ed25519 Sign expands the private key per call.
- 2026-12-10 (T3): nistec's b constants are initializers and its generator tables once[T] cells (generatortable_gbc.go, Go twin); P-256's embedded table (a string in Go 1.26.2, reinterpreted with unsafe) is decoded on first use from its Montgomery limbs with SetBytes and a multiplication by R^-1 (0077 decision 4).
- 2026-12-10 (T3): the table Select loops select coordinate by coordinate (Go: p.Select(table[i-1], p, cond)), so the receiver-aliasing argument is not copied (and its boxes cloned) 15 times per lookup; same values.
- 2026-12-10 (T3): TestConstantTimeNoBranches allows a conditional jump into the function's cold section (.text.unlikely, directly or through a jmp stub: nil-box and bounds panics, landing pads) and checks GCC clones (.isra/.constprop/.part) as their function; object patterns cover split generated files. The template curves' boxed coordinates make every table Select test pointers for nil; those jumps depend on pointers, not secret data. Default taken under the human's delegation of 2026-12-10 (pending review).

## Blockers
- (none)

## Log
- 2026-12-09: approved; design 0077 accepted, tasks written.
- 2026-12-10 (T1, lane c): crypto/internal/fips140/edwards25519 and field from Go 1.26.2 purego (GBC (M76) edits: receiver results, outlined Bytes, split aliased statements, value conversions of fiat limbs, constant initializers, no incomparable, once[T] tables), drbg.Read; translator: stdPkgs, stdBoxed (Element, Point, Scalar), zero-length arrays cloneable; tests TestStdDifferentialEdwards25519 (1934 lines), TestConstantTimeNoBranches (curve functions; negative check), sanitize. Start-up: 18 ms in initializers vs lazy once cells.
- 2026-12-10 (T5, lane c): ML-KEM from Go 1.26.2 (GBC (M76) edits: owned ciphertext/key results instead of outlined arrays, array-pointer conversions as copies or slices, helpers fill keys and return errors, ntt indices instead of aliased subslices, growZero for sliceForAppend, no CAST/PCT); crypto.Decapsulator pinned view; stdBoxed += the eight key types; tests TestStdDifferentialMLKEM, run fixture crypto_mlkem, TestConstantTimeNoBranches third build. Note: `go run ./stdlib/lower A B` embeds the old _src of A when lowering B; lower a dependent package in a second run.
- 2026-12-10 (T2, lane c): crypto/ed25519, crypto/internal/fips140/ed25519 (setters named before use, helpers return errors, owned Seed/PublicKey/Bytes, no CAST/PCT/cache), crypto/internal/rand.Reader; crypto.Signer/MessageSigner/SignMessage pins; stdBoxed += fips ed25519 keys and ed25519.Options; tests TestStdDifferentialEd25519, run fixture crypto_ed25519 (gocompat, TestNoGCDependencies), fail fixture crypto_rand_borrowed. x/mod/sumdb/note re-run: blocked:pkg:crypto/ed25519 -> blocked:translate (own and tests); next blocker note.go:259 `key[1:]` stored in an owned variable (no plan), then 318 PrivateKey assigned to a []byte variable, 417 Verifier copied in a range; manifest and docs/ecosystem.md updated.
- 2026-12-10 (lane c) T3: NIST curves. fiat wrappers and nistec lowered from Go 1.26.2 purego (edits marked GBC (M76), mechanical splits summarised per file); stdBoxed += 4 element and 4 point types; TestStdDifferentialNistec (589 lines, 0 differences, also under GBC_SANITIZE=1); TestConstantTimeNoBranches extended (checker: cold-section jumps, GCC clones, object globs); performance recorded in docs/performance.md (3.4-7.6x Go purego, unprofiled). Surprise: the template curves' table Select copied the aliased point each iteration; rewritten per coordinate.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- (none)
