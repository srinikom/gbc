# 0062 — Hashes, ciphers and randomness of `crypto`

Status: accepted (delegated by the human, 2026-12-05). Plan:
M72-crypto-primitives. Builds on 0005 (interfaces), 0011 (sync), 0014
(standard library, amendment of 2026-12-05: internal packages), 0037
(utility packages: `hash`, `crypto/sha256`), 0054 (empty slices), 0055
(set-once globals).

## Motivation

`crypto/sha256` is GBC's only `crypto` package. Programs that hash with
SHA-1, SHA-512, SHA-3 or MD5, authenticate with HMAC, derive keys with
HKDF or PBKDF2, encrypt with AES (CBC, CTR, GCM) or read
`crypto/rand` fail with "cannot find package". Since Go 1.24 the
algorithms live in `crypto/internal/fips140/...`; the public packages
are thin wrappers. This document records how GBC lowers them and the
three places where GBC's rules meet the crypto API: hash and cipher
state behind shared receivers, buffers that Go lets alias, and
constant-time code.

## Decisions

1. **Go's sources, `purego`.** The packages are lowered from Go
   1.26.2's sources with the `purego` build tag (no assembly):
   `crypto/internal/{constanttime, fips140/alias, fips140/subtle,
   fips140deps/byteorder, fips140/sha256, fips140/sha512, fips140/sha3,
   fips140/aes, fips140/aes/gcm, sysrand}` and the public `crypto`,
   `crypto/{subtle, sha1, sha256, sha512, sha3, md5, hmac, hkdf,
   pbkdf2, aes, cipher, des, rc4, rand}`. Every change from Go's source
   carries a `GBC (M72)` comment and a line in docs/limitations.md. The
   FIPS 140-3 self-tests (`cast.go`) are left out: they run only in
   FIPS mode, which GBC never enables (M67); the service indicator
   functions are no-ops (`ServiceIndicator` reports false).

2. **State behind a mutex.** `hash.Hash`'s `Write` is `io.Writer`'s and
   lends its receiver shared (0037), and so do `Reset`, `Sum` and the
   other methods; `cipher.Stream.XORKeyStream` and
   `cipher.BlockMode.CryptBlocks` are called through `cipher.StreamReader`
   and `StreamWriter`, whose `Read`/`Write` are `io.Reader`'s and
   `io.Writer`'s. So, as `crypto/sha256` has done since M41, every
   stateful implementation keeps its state behind a `sync.Mutex`
   (`//gbc:guards`): the public hash of each package wraps the internal
   `Digest`, whose methods take `mut` receivers, and the CTR, OFB, CFB,
   CBC and RC4 implementations lock around their counters and IVs. The
   interfaces keep Go's method sets; nothing is `//gbc:mut`. Stateless
   values (`cipher.Block`, `cipher.AEAD`) take shared receivers without
   a lock. Each hash also implements `hash.Cloner` (Go 1.25), and
   `encoding.BinaryMarshaler`, `BinaryAppender` and `BinaryUnmarshaler`
   where Go's does. The dynamic types differ from Go's (`*sha512.digest`,
   not `*sha512.Digest` of the internal package); a type switch on
   them is not supported. `hash.Cloner` and `hash.XOF` join the `hash`
   package with Go's definitions.

3. **Buffers: one mutable borrow, as everywhere.** Go's cipher
   interfaces allow `dst` and `src` to overlap exactly ("Dst and src
   must overlap entirely or not at all") and panic on inexact overlap
   (`alias.InexactOverlap`). In GBC `dst` is a `mutview[byte]` and `src`
   a `view[byte]`; a call lending the same buffer as both is the
   ordinary conflicting-borrow error, so the in-place forms are rejected
   at compile time:

   ```go
   block.Encrypt(buf, buf)          // rejected: cannot borrow buf as shared because it is also borrowed as mutable
   stream.XORKeyStream(buf, buf)    // rejected (same)
   mode.CryptBlocks(ct, ct)         // rejected (same)
   aead.Seal(nonce, nonce, pt, ad)  // rejected: nonce moves into dst and is lent as the nonce
   aead.Open(ct[:0], nonce, ct, ad) // rejected: dst is owned (append's rule), ct[:0] is not
   ```

   Accepted, with the same output as Go:

   ```go
   out := make([]byte, len(buf))
   block.Encrypt(out, buf)
   stream.XORKeyStream(out, buf)
   ct := aead.Seal(bytes.Clone(nonce), nonce, pt, ad) // nonce || ciphertext, Go's idiom
   pt, err := aead.Open(nil, nonce, ct, ad)
   ```

   `Seal` and `Open` take `dst` owned (`//gbc:param dst=own`), as
   `append` does, and return it grown. No new rule is introduced; the
   rejection is not weakened for crypto. The library keeps Go's
   `InexactOverlap` checks and panics (an extern comparing addresses
   only); in safe code they cannot fire, as the borrow checker already
   keeps the views apart. Inside the library, Go's in-place steps
   (`XORBytes(d, d, x)`, `encryptBlock(b, d, d)`) become explicit
   in-place helpers over one `mutview`.

   A mode (`NewCBCEncrypter`, `NewCTR`, `NewGCM`, ...) stores the
   `cipher.Block` it is given, so the Block moves into it (an interface
   value owns its dynamic value); a program using one key in two modes
   makes two Blocks. As implemented (T4), every block cipher, AES
   included, runs Go's generic mode code over the `Block` interface
   (Go's AES-specific CBC, CTR and GCM in `crypto/internal/fips140/aes`
   give the same output; GBC ports only Go's generic GHASH from
   `aes/gcm`); AES-CTR keeps Go's `crypto/aes` panic messages.
   `cipher.StreamWriter.Close` has a pointer receiver (closing mutates
   the Writer). `NewGCMWithRandomNonce` draws its nonces from
   `crypto/internal/sysrand` (T5).

4. **Constant time.** Go's `crypto/internal/constanttime` relies on a
   compiler intrinsic (`boolToUint8`, SETcc/CMOV). GBC has none: its
   functions compute their 0/1 with arithmetic and shifts only
   (`(z | -z) >> 63` for `z != 0`; Hacker's Delight's signed
   less-than), with Go's results for every input (a Go test compares
   them). `crypto/subtle` and the fips140 code keep Go's branch-free
   source unchanged ("do not simplify"). Position: GBC promises that
   its C for these functions has no secret-dependent branch, and checks
   the machine code of `constanttime` and `crypto/subtle`'s functions
   for conditional jumps after gcc -O2 (`TestConstantTimeNoBranches`;
   bounds checks branch on public lengths only and are allowed in
   `ConstantTimeCompare`'s loop). Neither C nor gcc promises constant
   time in general, and GBC adds no barrier against a future compiler
   turning arithmetic back into branches: a limitation, as for Go's
   `purego` builds on compilers without the intrinsic.

5. **`crypto/rand`** reads `getrandom(2)` through `syscall(2)` (an
   extern in runtime/gbc_std.h; `syscall` and `sys/syscall.h` are
   already allowed by `TestNoGCDependencies`, so no new libc symbol).
   `Read` never returns an error: on a getrandom failure the program
   panics with Go's message ("crypto/rand: failed to read random data
   ..."), where Go crashes irrecoverably (a GBC panic still runs
   deferred cleanup). `Reader` is a value of an unexported type whose
   `Read` is the same. `Text` is provided. `Int` and `Prime` need
   `math/big` (M73) and are not provided until it lands (as
   implemented, T5: they cannot be declared without math/big's types,
   so a program using them is rejected at its math/big import and at
   the call, `testdata/fail/crypto_rand_int.go`). No DRBG: FIPS mode
   is never on.

6. **`crypto.RegisterHash`** writes a package-level table during other
   packages' `init`: an init-only registry (M90). Until M90's
   `//gbc:registry` lands, `crypto.Hash`'s constants, `Size`,
   `String` and `HashFunc` work, `Available` reports false and `New`
   panics with Go's message for an unavailable hash; the hash packages
   register themselves once the registry exists (task T7).

   *As implemented (T7, 2026-12-05, delegated).* Globals cannot hold
   function values (0013), so the table holds one prototype hash per
   constant: `RegisterHash(h, f)` calls `f` once and stores the result;
   `Hash.New` returns the prototype's `Clone()` (never written, so a
   clone is a fresh hash). The table is a `sync.Mutex`-guarded global
   (0013's `mutex[...]` form), not an M90 `//gbc:registry`: because
   `RegisterHash` calls a function value, 0059's rule R treats every
   function literal and function used as a value as reachable from
   initialization, so a program calling `crypto.SHA256.New` in a
   function literal, or passing `h.New` as a value
   (`hmac.New(h.New, key)`), would be rejected as reading the registry
   during initialization. The mutex keeps Go's behavior in those
   programs, and in programs that register after `main` starts, at the
   cost of a lock per `New` and `Available`. Differences from Go: a
   registered hash must implement `hash.Cloner` (else `New` panics as
   for an unavailable hash; every standard-library hash does), and the
   constructor runs once, at registration.

7. **Performance** is informational: pure Go without AES-NI or SHA-NI
   is several times slower than Go's assembly (docs/performance.md).

## Ownership invariants

- A `hash.Hash`, `cipher.Stream` or `cipher.BlockMode` value owns its
  state; concurrent calls through shared references serialize on its
  mutex (as Go's documentation requires callers to do, GBC enforces it).
- `dst` buffers are borrowed mutably for the call only; no
  implementation keeps a reference to `dst`, `src`, a key or a nonce
  past the call (keys are copied into the expanded schedule, IVs into
  the mode's state).
- `Seal`/`Open` results are owned slices: the grown `dst`.

## Compatibility impact

Go programs that encrypt in place or append to the nonce's own backing
array are rejected with the borrow error and need a second buffer
(examples above); all other uses lower as in Go. Fixtures:
`testdata/fail/crypto_inplace.go` (rejections), gocompat run fixtures
for the accepted forms.

## Rejected alternatives

- A parameter mode allowing a `mutview` and a `view` of the same buffer
  ("in-place lending"): a new aliasing rule for every function, a
  soundness risk for code that reads `src` after writing `dst`; not
  needed for the API to be usable.
- Copying `src` implicitly when it aliases `dst`: a hidden allocation
  and a silent change of the borrow rules for one family of calls.
- `//gbc:mut` on `Stream.XORKeyStream`: `StreamReader.Read` (a shared
  receiver) could no longer call it.

## Unresolved questions

- `hash.Hash` values from other packages (user types) in `hmac.New`
  work; a user hash whose `Write` needs a `mut` receiver cannot
  implement `hash.Hash` at all (0037; unchanged).
- Constant-time checks cover the named functions only; a wider audit
  (gcm's GHASH, AES's table lookups, which are not constant time in Go's
  generic code either) is out of scope.
