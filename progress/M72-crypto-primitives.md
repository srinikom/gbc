# Progress: M72-crypto-primitives

## Current State  (rewritten each session)
**Closed 2026-12-06** (close-out under the human's delegation): all tasks done; full check and sanitize green on the merge (f115aac) except the pre-existing load-dependent TestSchedNetExit (0/8 failures at low load); T7 plan change recorded in the plan; plan in plans/done/.

- Plan approved 2026-12-05 under the human's delegation (0062, tasks T1-T7). T1 done (internals, crypto/subtle, constant-time check). T2 done (md5, sha1, sha256, sha512, sha3, crypto.Hash; hashes behind a mutex, Clone and binary marshaling). T3 done (hmac, hkdf, pbkdf2). T4 done (crypto/cipher modes, aes, des, rc4; in-place forms rejected by fixtures). T6 done (fuzz, crypto_usage, docs, performance, ecosystem). T7 done (crypto.RegisterHash over a mutex-guarded table of prototype hashes; plan change request below). All tasks done; close-out is the coordinator's (planning session).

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
- 2026-12-05 (T3): hkdf.*, pbkdf2.Key and the internal hmac.New take `h func() hash.Hash` (Go: generic `func() H`): a type parameter's value cannot become an interface value (it is not a heap box). Callers with constructors of concrete types (sha3.New256) wrap them; documented in limitations.
- 2026-12-05 (T3): GBC's HMAC resets and rewrites its pads instead of restoring marshaled states, and drops Go's "same value twice" check (owned results are distinct); Clone's error has Go's message but does not wrap errors.ErrUnsupported (GBC's errors has none); HMAC over SHA-3 is a hash.Cloner (Go's is not); crypto/internal/fips140hash is not ported (its only role is unwrapping *sha3.SHA3).
- 2026-12-05 (T4): a mode stores the cipher.Block it is given, so the Block moves into it (an owned interface value); one Block per mode. Borrowing modes (lifetime-parameterized Stream/BlockMode values) were not attempted: more machinery for no safety gain.
- 2026-12-05 (T4): every cipher, AES included, runs Go's generic mode code over the Block interface (same output); Go's AES-specific CBC/CTR/GCM are not ported (copying a borrowed *aes.Block into a struct gives "invalid indirect" in the translator, see Bugs); internal aes/gcm keeps only GHASH. AES-CTR keeps crypto/aes's panic messages.
- 2026-12-05 (T4): cipher.StreamWriter.Close is on *StreamWriter (//gbc:recv mut) and closes through a helper taking the Writer `mut` (a type switch on a mutable interface reference lends the closer mutable); StreamReader.Read decrypts from a copy of the bytes read.
- 2026-12-05 (T4): NewGCMWithRandomNonce is //gbc:unsupported until T5 (it needs random nonces); T5 provides it.
- 2026-12-05 (T5): rand.Int and rand.Prime are absent rather than //gbc:unsupported (their signatures need math/big); rand.Reader is a read-only global; sysrand.Read panics on getrandom failure.
- 2026-12-05 (T6): fuzz targets run with -fuzztime 150s: each fuzz worker builds the gbc program (~30-55 s) inside the fuzz time, so 60 s gave as few as 0 inputs for FuzzCryptoCiphers.
- 2026-12-05 (T7): crypto's hash table is a sync.Mutex-guarded global of prototype hash.Hash values (New clones), not M90's //gbc:registry: RegisterHash calls a function value, and 0059 rule R then rejects every program whose function literals or function values call Hash.New. A registered hash must be a hash.Cloner; its constructor runs once.

## Proposed AGENTS.md changes  (human reviews, then edits)
- (none)

## Plan change requests
- 2026-12-05 (T7, decided under delegation; not a soundness option): T7 acceptance 1 "M90's registry is in main; crypto.RegisterHash writes it at init only (M90's checks)" becomes "crypto.RegisterHash writes a sync.Mutex-guarded table of prototype hashes (0062 decision 6 as implemented)". With //gbc:registry, RegisterHash calls a function value, and 0059 rule R then rejects any program in which a function literal or function value calls crypto.Hash.New. To record in the plan's Plan changes table at close-out.

## Blockers
- (none)

## Bugs found, not fixed
- A `[]*sha3.SHAKE` composite literal, and a helper returning `*sha3.SHAKE`, were typed as SHAKE values by the translator (test worked around with an inline switch); not minimized.
- `*p` of a pointer parameter (`func New(cipher *aes.Block) { g.cipher = *cipher }`, also through a local) is "invalid indirect of (*cipher) (type aes.Block)": the translator dereferences the parameter once already. Receivers work (`c.s = *d`). Not minimized; worked around in T4 by not porting Go's AES-specific GCM.
- `slices.Clone` is not provided (bytes.Clone is).
- `errors.ErrUnsupported` is missing from GBC's errors package (Go 1.21); a sentinel also cannot be held in an Unwrap field ("errors.ErrUnsupported can only be called directly").
- `crypto.MD5.New` as a method value of a constant is "temporary value dropped while borrowed" (`h := crypto.MD5; f := h.New` works).
- (fixed on main by ba97d72) M89 T8 had edited stdlib/_src/reflect/value_gbc.go without its stdlib/gosrc source, so TestLoweredCurrent failed on 2d6496d.
- Passing untyped nil where a library function takes a view (`subtle.XORBytes(nil, nil, y)`) is "cannot use nil (untyped nil) as mutview[uint8] value" (known for bytes, docs/limitations.md); Go accepts it.

## Log  (append-only; compact entries older than ~10 sessions into a summary)

### Session 1: 2026-12-05, planning (delegated)
- Spiked the lowering of constanttime, fips140/alias, fips140deps/byteorder, fips140/subtle and fips140/sha512 (unsafe, in-place XOR, block(d, d.x) borrow conflicts, cast.go self-tests); wrote 0062, the plan and tasks T1-T7.

### Session 2: 2026-12-05, implementation (T1)
- Rebased onto main 681b7d1 (M90, M64, M87). T1: internals and crypto/subtle, TestConstantTimeNoBranches, TestStdDifferentialSubtle. A full `go run ./stdlib/lower` takes ~10 min per pass here; lower only the touched packages.

### Session 3: 2026-12-05, implementation (T2)
- T2: fips140 sha256/sha512/sha3 internals, crypto (no registry), sha1, md5, sha256 (re-lowered), sha512, sha3; TestStdDifferentialCryptoHashes. Lowered only the touched packages; TestLoweredCurrent ~590 s under load.

### Session 4: 2026-12-05, implementation (T3)
- T3: crypto/hmac, crypto/hkdf, crypto/pbkdf2 over GBC's internal hmac (simplified, non-generic); TestStdDifferentialMACs. hkdf.Extract's nil-salt substitution dropped (HMAC zero-pads the key, same output).

### Session 5: 2026-12-05, implementation (T4)
- T4: crypto/cipher (CBC, CTR, OFB, CFB, GCM, StreamReader/Writer), crypto/aes, crypto/des, crypto/rc4, internal aes Block and GHASH; TestStdDifferentialCiphers, fail fixtures crypto_inplace and crypto_open_inplace, run fixture crypto_cipher (gocompat).

### Session 6: 2026-12-05, implementation (T5)
- The crypto/rand test first overwrote M41's stdlib_godiff_rand_test.go (math/rand); restored before committing, the new test is stdlib_godiff_cryptorand_test.go and both pass under sanitize (24 s).
- T5: crypto/internal/sysrand (getrandom extern from T1), crypto/rand (Read, Reader, Text), cipher.NewGCMWithRandomNonce; TestStdDifferentialCryptoRand, run/crypto_rand (gocompat, GC-free), fail/crypto_rand_int.

### Session 7: 2026-12-05, implementation (rebase, T6)
- Rebased onto 2d6496d (M85, M89): package lists merged keeping both sides, testing.md counts recounted, relowered (the only other change: main's stdlib/_src/reflect/value_gbc.go, edited by M89 T8 without stdlib/gosrc, would be regenerated; left as main has it, reported), stdcov refreshed.
- T6: FuzzCrypto{Hashes,MACs,Ciphers,GCM}, run/crypto_usage, performance, gbc_vs_go section 10, ecosystem re-run.

### Session 8: 2026-12-05, implementation (T7)
- T7: crypto.RegisterHash, Hash.New/Available over a mutex-guarded prototype table; hash packages register at init; TestStdDifferentialHashRegistry; Available restored in TestStdDifferentialCryptoHashes.
- Plan change request (T7 acceptance 1, decided under delegation, not a soundness option: the mutex is checked by the compiler): replace "M90's registry is in main; crypto.RegisterHash writes it at init only (M90's checks)" with "crypto.RegisterHash writes a sync.Mutex-guarded table of prototype hashes (0062 decision 6 as implemented)". Reason: with //gbc:registry, rule R's over-approximation of function-value calls rejects `crypto.SHA256.New` used in any function literal or as a function value. The coordinator's planning session should record it in the plan's Plan changes table.
- Found: `crypto.MD5.New` as a method value of a constant gives "temporary value dropped while borrowed" (translator; `h := crypto.MD5; h.New` works). Blank imports (`import _ "crypto/sha256"`) are rejected, so a hash registers only when imported by name.

### Session 9: 2026-12-06, rebase onto ba97d72 (M70)
- Rebased: hash.go conflict was comments only (took M70's); package lists merged; relowered everything (no diff), stdcov refreshed (81 of 176 packages, 60%), gbc_vs_go section 10 updated.
- M70 added its own TestStdDifferentialHashes (hash/crc32 etc.): M72's is renamed TestStdDifferentialCryptoHashes (evidence and docs updated).
- After the rebase: TestLoweredCurrent ok, go test ./internal/translate ok, driver subset ok except time_timer_deadlock/threads under load average ~40 (passes alone; not crypto).
- 2026-12-06 — close-out: plan change for T7 recorded, plan moved to plans/done/, retrospective written (coordinator).
