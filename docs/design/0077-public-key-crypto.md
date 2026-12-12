# 0077 — Public-key crypto: curves, keys, constant time; the plan split for X.509 and TLS

Status: implemented (M76, 2026-12-11; accepted under the human's delegation, 2026-12-09). No soundness decision is
needed. Decided under the delegation: 1, the split into three plans
(M76 curves, M102 RSA/ECDSA/DSA/`elliptic`/ASN.1/X.509, M103
`crypto/tls`); 2-8 as written, including `ecdh.PrivateKey.PublicKey()`
as a borrow of the key (7) and the once-guarded or initializer tables
per table (4). Plan: M76-curve-public-key-crypto. Builds on 0014 (standard library, internal packages),
0055 (set-once globals), 0058 (nil-able references), 0062 (hashes,
ciphers, constant time, `crypto/rand`), 0070 (`math/big`: receiver
aliasing, decided by the human; receiver-returning methods), 0072
decision 1 (`sync.Once`, decided by the human).

This document decides the curve-based half (Ed25519, ECDH over X25519
and the NIST curves, ML-KEM, HPKE) in full and records, as unresolved
questions for their own planning sessions, the parts of RSA/ECDSA/X.509
and TLS that need a design. **No item of the curve-based plan needs a
soundness decision**: every lowering below is checked again by GBC's
checkers, and the one aliasing rule it relies on (an argument that is
the receiver is copied) is 0070 decision 1, which the human decided.
Candidates for the human in the later plans are flagged in
"Later plans".

## Motivation

GBC has the symmetric half of `crypto` (M72) and `math/big` (M73).
Programs that sign, verify, agree on keys or parse certificates fail
with `cannot find package "crypto/ed25519"` (`x/mod/sumdb/note`,
`note.go:178`, the one corpus package blocked on M76) and the like.
The queued plan covers 14 public packages, 30 747 lines with 150
first-gate diagnostics; their internal packages add about 29 000
lines more, measured on Go 1.26.2 with `purego` (`go list -deps`):

| group | public packages (lines) | internal packages GBC lacks (lines) | needs |
|---|---|---|---|
| curves | `ed25519` 257, `ecdh` 551, `mlkem` 221, `mlkemtest` 53, `hpke` 1 482 | `fips140/edwards25519` 2 289, `edwards25519/field` 704, `fips140/ed25519` 404, `fips140/nistec` 2 339, `nistec/fiat` 12 323 (generated), `fips140/ecdh` 360, `fips140/mlkem` 1 573, x/crypto `chacha20`, `poly1305`, `chacha20poly1305` 1 176, `fips140cache`, `randutil`, `internal/rand`, `drbg` ~540 | M72 only |
| RSA, ECDSA, X.509 | `rsa` 1 441, `ecdsa` 868, `dsa` 330, `elliptic` 884, `encoding/asn1` 2 107, `x509` 7 765, `pkix` 320 | `fips140/bigmod` 1 250, `fips140/rsa` 1 714, `fips140/ecdsa` 836, x/crypto `cryptobyte` 1 404, `boring/bbig` | M73 (`math/big`), M64 (asn1's reflection), the curves group |
| TLS | `tls` 14 392 | `fips140/tls12`, `tls13`, `fips140tls` ~360 | all of the above, `net`, `x509` roots |
| tests | `testing/cryptotest` 76 | — | curves group |

A first-gate check of the Ed25519 stack (Go 1.26.2 copies with stub
internals, 2026-12-09) shows what the curve code needs: `field` 3
diagnostics, `edwards25519` 8, the rest hidden behind them, e.g.

```
edwards25519/scalarmult.go:...: error[translate]: cannot translate: package-level variable basepointTablePrecomp is modified after initialization; GBC globals are read-only (...)
edwards25519/edwards25519.go:...: error[translate]: cannot translate: s is both the receiver and an argument of Add; GBC copies the argument before the statement, which is only exact when the call is the statement's first effect (t.Multiply runs before it; move the call into its own statement)
edwards25519/edwards25519.go:...: error[translate]: cannot translate: p is both the receiver and an argument of Add, and edwards25519.Point cannot be copied
field/fe.go:228: error[translate]: cannot translate: cannot use out[:] (type view[uint8]) as type []uint8 in return statement; a sub-slice borrows its slice in GBC (add //gbc:result borrows(out) above line 228 to return a borrow of out)
```

These are 0070's shapes (`v.Multiply(v, v)`, receiver-returning
methods), Go's lazily built tables, and Go's "outlined `Bytes`" idiom
(a fixed array returned as a slice).

## Decisions

### 1. Split M76 into three plans — Decided (delegated, 2026-12-09)

At ~60 000 lines with three different design problems, M76 is too
large for one plan (M73, 9 700 lines, took six tasks and two agents
for its lowering task). Split:

* **M76 (this plan, re-titled "Curve-based public-key crypto"):**
  `crypto/ed25519`, `crypto/ecdh`, `crypto/mlkem`,
  `crypto/mlkem/mlkemtest`, `crypto/hpke`, `testing/cryptotest`, and
  their internals. Needs only M72; no `math/big`, no ASN.1, no
  reflection. Unblocks `x/mod/sumdb/note`. About 9-10 sessions.
* **M102-rsa-ecdsa-x509 "RSA, ECDSA, DSA, `elliptic`, `encoding/asn1`, X.509"**
  (queued, priority after M76): needs M73 and M64; its
  design questions are listed under "Later plans" below. About 10-12
  sessions.
* **M103-crypto-tls "`crypto/tls`"** (queued, after M102): TLS's
  connection state, `Config` sharing, the HTTPS client and server in
  `net/http`, system roots. Its own design. 10+ sessions.

The queued plan's open questions are answered here for M76 and
carried to M102 and M103 for the rest.

### 2. Go's sources with `purego` — Decided (delegated, 2026-12-09)

As 0062 decision 1: Go 1.26.2's sources with the `purego` tag, under
`stdlib/gosrc`, imports spelled `gbc/stdlib/gosrc/...`, every change
marked `GBC (M76)` and listed in docs/limitations.md. Left out: the
FIPS 140-3 self-tests (`cast.go`, `fipsPCT`, `fipsSelfTest`: FIPS mode
is never on, M67), `boring` (always disabled), and
`crypto/internal/fips140cache` (a cache of expanded private keys keyed
by `weak.Pointer` with `runtime.AddCleanup` eviction, which GBC has
neither of): `ed25519.Sign` re-expands the private key on each call
(one SHA-512 and one fixed-base scalar multiplication more; measured,
docs/performance.md). The x/crypto packages HPKE needs
(`chacha20`, `internal/poly1305`, `chacha20poly1305`,
`internal/alias`) are lowered from Go's `vendor/` copy as internal
packages of the standard library; a module's own
`golang.org/x/crypto` stays the module's.

### 3. Field and point arithmetic: 0070's rules, no new rule — Decided (delegated, 2026-12-09)

`field.Element`, `edwards25519.Point`/`Scalar`, `nistec.P256Point` and
the fiat elements follow `math/big`'s API style: methods return their
receiver (`func (v *Element) Multiply(x, y *Element) *Element`) and are
called with the receiver as an argument (`v.Square(v)`,
`p.Add(p, q)`).

* Receiver-returning methods are inferred (0070 decision 2); calls on
  temporaries (`new(field.Element).One()`) bind the temporary.
* An argument that is the receiver is copied before the call (0070
  decision 1, the human's rule). The elements are small plain-data
  structs (`Element` is five `uint64`s, `Point` four `Element`s), so
  the copy is a stack copy, not an allocation, once Go's `_
  incomparable` field (`[0]func()`, which only forbids `==`) is
  removed from `Point` (`GBC (M76)`; Go code that compared Points does
  not compile in Go, so nothing observable changes). Without that edit
  `Point` is not copyable ("p is both the receiver and an argument of
  Add, and edwards25519.Point cannot be copied").
* Statements where an earlier call precedes the aliased call
  (`s.Add(s, t.Multiply(x, y))`: "only exact when the call is the
  statement's first effect") are split into two statements in the
  library, Go's evaluation order kept. Hot loops where the copy costs
  (scalar multiplication) use a second temporary instead, as M73 did
  (0070 decision 4).
* Go's outlined `Bytes` idiom (`var out [32]byte; return v.bytes(&out)`,
  returning `out[:]`) becomes `out := make([]byte, 32)` (an owned
  slice; Go relies on escape analysis to the same effect).
* `MultiScalarMult(scalars []*Scalar, points []*Point)` and
  `VarTimeMultiScalarMult` take slices of pointers, which GBC cannot
  hold ("reference types ... cannot be stored in a slice or array");
  nothing public in M76 calls them (Ed25519 verification uses
  `VarTimeDoubleScalarBaseMult`), so they are left out (`GBC (M76)`).

### 4. Precomputed tables — Decided (delegated, 2026-12-09)

Go builds the base-point tables lazily behind `sync.Once`
(`basepointTablePrecomp.initOnce.Do(...)` in edwards25519,
`p224GeneratorTableOnce`, `_p256BOnce`, ...), and P-256 reinterprets
an embedded 88 KiB table with `unsafe.Pointer(&p256PrecomputedEmbed)`.

* The `Once`-guarded tables use 0072 decision 1b's once-guarded
  package-level groups (M94 T1, done: writes only in the `Do`
  function, reads dominated by `Do`). Where a table's shape does not
  fit (a read not dominated by `Do`), it is computed in its
  initializer (0055) instead: a few milliseconds at start-up for every
  program importing the package, measured; Go pays it on first use.
* `p256_table.bin` stays embedded (`//go:embed`, M40) and is decoded
  once into the typed table with byte-order loads (Go's own s390x path
  converts it the same way), not reinterpreted.

### 5. Constant time — Decided (delegated, 2026-12-09)

0062 decision 4's position, extended: Go's branch-free source is kept
unchanged; GBC promises no secret-dependent branch only in the C of
named functions, checked on the machine code after gcc -O2.
`TestConstantTimeNoBranches` is extended to `field.Element.Select`
and `Swap`, edwards25519's table lookups
(`projLookupTable.SelectInto`, `affineLookupTable.SelectInto`), the
fiat `Cmovznz` functions (edwards25519's scalar, each NIST curve), the
fiat elements' and `nistec`'s point and table `Select`, and ML-KEM's `fieldReduceOnce` and `compress`. Functions Go
documents as variable time (`VarTime*`, verification on public
inputs) are exempt, as in Go. Same limitations as 0062: neither C nor
gcc promises constant time, and GBC adds no barrier.

### 6. Randomness and `rand io.Reader` parameters — Decided (delegated, 2026-12-09)

* The DRBG (`crypto/internal/fips140/drbg`) reads
  `crypto/internal/sysrand` directly (FIPS mode is never on: 0062
  decision 5). `crypto/internal/rand`, `randutil.MaybeReadByte` keep
  Go's behaviour.
* Every `rand io.Reader` parameter (`ed25519.GenerateKey`,
  `ecdh.Curve.GenerateKey`, `crypto.Signer.Sign`,
  `crypto.MessageSigner.SignMessage`, `crypto.SignMessage`,
  `hpke`'s setup functions) is pinned `//gbc:param rand=ref`. With
  the inferred owned mode, the most common call is rejected today
  (repro, Go input):

  ```
  main.go:19:33: error[translate]: cannot translate: cannot move out of package-level variable rand.Reader (//gbc:clone on the statement copies it); the value has one owner in GBC (add //gbc:clone above line 19 to copy it)
  ```

  With `//gbc:param r=ref` both `gen(rand.Reader)` and `gen(nil)` are
  accepted and print what Go prints (checked, 2026-12-09). Go 1.26
  ignores a non-nil `rand` unless `GODEBUG=cryptocustomrand=1`; GBC
  has no GODEBUG and always ignores it, which is Go's default
  (docs/limitations.md).
* `testing/cryptotest.SetGlobalRandom` (tests only) replaces the
  global source for one test: a mutex-guarded hook in
  `crypto/internal/rand` (as M72 T7's hash table), not a global written
  without a lock.
  *Implemented (T7, 2026-12-10; default taken under the human's
  delegation of 2026-12-10, pending review).* The hook is Go's:
  `crypto/internal/fips140/drbg` keeps the testing reader in a
  package-level `io.Reader` behind a `sync.Mutex` (lowered to
  `mutex[io.Reader]`), and `Read` holds the lock while it reads it;
  `crypto/internal/rand.SetTestingReader` moves the reader in (nil
  restores the system source). `crypto/rand.Read`, `crypto/rand.Reader`
  (never replaced: GBC globals are read-only) and AES-GCM's random
  nonces read `drbg.Read`, as Go's, so a test sees one stream with Go's
  bytes. `testing/cryptotest` is written in GBC: its `lockedReader`
  holds the `ChaCha8` in a `mutex` (an `io.Reader` reads through a
  shared receiver). Go reaches `SetTestingReader` and
  `testing.checkParallel` through `go:linkname`; GBC allows
  `testing/cryptotest`'s import of `crypto/internal/rand` as the one
  exception to the internal rule (frontend `internalAllowed`), and
  `testing` gains the GBC-only method `CheckParallel` (Setenv's check,
  Go's panic message). `testing.Testing()` does not exist in GBC, so
  that check is left out.

### 7. Keys, curves and interfaces — Decided (delegated, 2026-12-09)

* `ed25519.PublicKey`, `PrivateKey` are named `[]byte` types, owned.
  `PrivateKey.Public()` returns a new `PublicKey` (Go copies too);
  `Seed()` a copy (Go too). `Equal(x crypto.PublicKey)` takes
  `x` borrowed (`ref[any]`).
* `ecdh.X25519()`, `P256()`, `P384()`, `P521()` return package-level
  singletons (`var x25519 = &x25519Curve{}`), which GBC cannot move out
  of a global. The curve types become zero-size (X25519) or
  read-only, Copy values returned by value (`return x25519Curve{}`;
  the NIST curves keep their parameters in package-level tables the
  methods read). Go compares curves by pointer identity
  (`k.curve == x.curve`); each curve type has one value, so value
  equality gives the same answers.
* `ecdh.PrivateKey.PublicKey()` returns a borrow of the key's public
  key (`//gbc:result borrows(k)`, Go returns the pointer it holds), so
  `priv.ECDH(peer.PublicKey())` and `pub := priv.PublicKey()` work; a
  program that keeps the public key after dropping the private key is
  rejected and is told to call `Bytes` or clone it. Alternative
  considered: return an owned copy (Go-incompatible only in pointer
  identity); the borrow is chosen because it costs nothing and the
  corpus has no case that outlives the key.
  *Shared result directive (2026-12-10; default taken under the human's
  delegation of 2026-12-10; accepted by the human 2026-12-11).* The
  translator makes an
  exported method's pointer result a mutable borrow, so this decision
  needs a way to declare the borrow shared: `//gbc:result ref
  borrows(k)` (the existing directive with the mode word `ref` of
  `//gbc:recv` and `//gbc:param` in front) makes the borrowed results
  `ref[T]`/`view[T]`, and `//gbc:result ref` on an interface method
  (no source: an interface method's result can borrow only its
  receiver) makes its results shared borrows of the receiver, so
  `KeyExchanger.PublicKey` is implemented by `*PrivateKey`. Sound
  because the result is checked as any shared borrow: other shared uses
  of the source are allowed, writes through the result, mutable uses
  and moves of the source while it is held, and outliving the source are
  rejected (fixtures `pkgs/run/sharedresult`, `pkgs/fail/sharedresult`,
  `fail/crypto_ecdh_exchanger_kept`). A same-package caller that writes
  through the result is rejected by the checker, never repaired.
* `crypto.Signer`, `MessageSigner`, `Decrypter`, `Encapsulator`,
  `Decapsulator` (already in GBC's `crypto`) are implemented by
  `ed25519.PrivateKey`, `ecdh` and `mlkem` keys with Go's method sets;
  `ed25519.Options` implements `SignerOpts`.
* HPKE's AEADs follow 0062 decision 3 (one mutable borrow per buffer:
  `Seal(dst, ...)` takes `dst` owned).

### 8. Testing — Decided (delegated, 2026-12-09)

Differential tests against Go per package (known-answer vectors from
Go's `testdata` and RFC 8032 / RFC 7748 / FIPS 203 / RFC 9180, plus
pseudo-random keys and messages through both implementations; for
randomized operations, compare the verification or decapsulation
results and Go's deterministic test hooks); fuzz targets ≥ 60 s each
(after the build, M72's lesson); gocompat run fixtures; the
constant-time check; `make sanitize`.

## Ownership invariants

* Keys own their bytes; no key, nonce or signature buffer keeps a
  reference to a caller's slice past the call (Go copies them too).
* Curve values hold no references; package-level tables are read-only
  after their `Once` (or initializer) and Sync.
* A `rand` argument is borrowed for the call only.
* Every aliased arithmetic call holds one `mut` receiver and distinct
  shared arguments (0070 decision 1).

## Accepted examples (Go input)

```go
pub, priv, err := ed25519.GenerateKey(nil)       // or rand.Reader
sig := ed25519.Sign(priv, msg)
ok := ed25519.Verify(pub, msg, sig)
sig2, err := priv.Sign(nil, msg, &ed25519.Options{Context: "ctx"})

alice, _ := ecdh.X25519().GenerateKey(rand.Reader)
bob, _ := ecdh.X25519().GenerateKey(rand.Reader)
s1, _ := alice.ECDH(bob.PublicKey())
s2, _ := bob.ECDH(alice.PublicKey())             // bytes.Equal(s1, s2)

dk, _ := mlkem.GenerateKey768()
shared, ct := dk.EncapsulationKey().Encapsulate()
shared2, _ := dk.Decapsulate(ct)
```

## Rejected examples

```go
var pub *ecdh.PublicKey
{
	priv, _ := ecdh.P256().GenerateKey(rand.Reader)
	pub = priv.PublicKey()   // borrowed from priv, which is dropped at the }: rejected
}
// accepted instead: pk, _ := ecdh.P256().NewPublicKey(priv.PublicKey().Bytes())

aead.Seal(nonce, nonce, pt, nil) // 0062 decision 3, unchanged
```

## Compatibility impact

* `ecdh.PrivateKey.PublicKey()` results are borrows (above).
* A non-nil `rand` is ignored (Go's default; no GODEBUG).
* Start-up cost where a table is computed in its initializer
  (measured); `ed25519.Sign` re-expands the key (no `fips140cache`).
* `MultiScalarMult` is not provided by the internal package (no
  public API affected).
* Performance: pure Go without assembly; recorded, not a bar.
* Each difference in docs/limitations.md; `gbc translate`'s report
  names the borrow advice.

## Later plans (unresolved here)

**RSA, ECDSA, DSA, `elliptic`, ASN.1, X.509 (M102-rsa-ecdsa-x509, queued).**
Design questions for its planning session:

1. *Keys over `math/big`.* `rsa.PrivateKey`, `ecdsa.PrivateKey` hold
   `*big.Int`s and embed their `PublicKey`; `Public()` returns
   `&priv.PublicKey`, a pointer into the receiver, as an owned
   `crypto.PublicKey`. An owned interface cannot hold a borrow, so it
   would return a clone (differs from Go only in pointer identity).
   `bigmod.Nat`'s methods alias their receiver (`x.Mul(x, m)`): 0070
   decision 1 applies.
2. *`encoding/asn1`* decodes into structs through reflection
   (`asn1.Unmarshal(b, &v)`: `mut[any]` and `reflect.MutValue`, as
   `encoding/json` in M42/M64). Go's `RawValue.FullBytes`,
   `RawContent` and the returned `rest` alias the input. Proposed:
   `rest` is a borrow of the input (`//gbc:result borrows(b)`), the
   raw fields own a copy (class 2: Go shares the input buffer).
3. *X.509's certificate graph.* `Certificate.Raw*` fields alias the
   DER input (copy, as above); `Verify` returns
   `[][]*Certificate` chains that share certificates with the pools
   and the leaf; `CertPool` stores lazy `getCert` closures. Options:
   chains of clones (memory), or `arc[Certificate]` handles inside
   pools and chains with an owned `*Certificate` for the user's own
   values. Users also build certificates by writing fields of a
   template (`tmpl.NotAfter = ...`), which an `arc` handle forbids.
   A design decision. Library types' pointers may be thread-safe
   shared handles through the library-only `//gbc:shared arc`
   directive (the human, 2026-12-09; recorded in 0076), which covers
   pools and chains; it becomes a **soundness** question only if a
   proposal lets a uniquely held `arc` be written (Rust's
   `Arc::get_mut`), which would be new.
4. System roots (`/etc/ssl/certs`, `SSL_CERT_FILE`/`SSL_CERT_DIR`)
   loaded once behind `sync.Once`.

**`crypto/tls` (M103-crypto-tls, queued).** Its design must settle:

1. `tls.Config` shared by connections and goroutines, documented by Go
   as not to be modified after first use: an `arc` handle read-only
   after construction (a `//gbc:shared arc` library type, 0076), with
   the same template-writing problem as X.509 (a possible soundness
   question, as above).
2. `tls.Conn`: one goroutine reading, one writing and a third closing
   at once (Go allows it): the input and output halves behind their
   own mutexes (`//gbc:guards`), a Sync `Conn` shared through `arc`.
3. Callbacks in `Config` (`GetCertificate`, `VerifyPeerCertificate`,
   ...) called from handshake goroutines: thread-safe function types
   (0048, M58).
4. Session ticket keys and the client session cache (mutex-guarded
   LRU), HTTPS in `net/http` (Transport and Server), ALPN.

## Unresolved questions (this plan)

1. Whether each `Once`-guarded table fits 0072 decision 1b or needs
   its initializer (decided per table in the task, measured).
2. Whether HPKE's hybrid KEMs (ML-KEM + X25519) need anything beyond
   decisions 3-7; Go 1.26's `crypto/hpke` is new and its first-gate
   count (1) hides the rest.

## Implementation notes

**T1 (edwards25519, field; 2026-12-10).** Lowered from Go 1.26.2
`purego` with the edits of decision 3 and these found on the way (each
marked `GBC (M76)`, listed in docs/limitations.md):

* *Tables (unresolved question 1).* Neither base-point table fits 0072
  1b: Go's `basepointTablePrecomp` is a package-level struct whose
  `Once` closure writes it and whose getter returns a pointer into it,
  and 0072 1b covers `Once` fields of variables, not package-level
  groups. Computed in their initializers they cost ~18 ms at start-up
  (docs/performance.md), so each is a package-level `once[T]` cell
  (0072's cell type, GBC syntax in `basepoint_gbc.go`, Go twin in
  `basepoint.go`): `basepointSelectInto(dest, i, x)` and
  `basepointNafSelectInto(dest, x)` call `Do` (which builds the table
  under the cell's lock, at most once) and select from `Get()`. No new
  rule: a `once[T]` needs only a shared borrow, so a read-only global
  may hold one.
* *Results.* `SetBytes`-style methods return the receiver with the
  error (`//gbc:result borrows(v)`; Go returns nil), as math/big's
  `SetString` (M73). A `ref` result elides to a borrow of every
  reference argument, so `return v.Multiply(&t, x)` with a local `t`,
  and chains passing a result as the next call's argument while the
  argument's owner is written (`v.points[i+1].FromP3(...(&v.points[i]))`),
  are split into statements returning or passing `v`.
* *Package-level pointers.* `var d, _ = new(field.Element).SetBytes(...)`
  and `var identity, _ = new(Point).SetBytes(...)` hold a borrow of a
  temporary; they become owned boxes built by small initializer
  functions (`newElementConst`, `newPointConst`).
* *Pointer conversions.* The fiat scalar code converts `&s.s` between
  `*[4]uint64` and the two named limb types; GBC converts the values
  instead (`setRawBytes`, `bytes`, `Equal`).
* *Variadic pointers.* `checkInitialized(points ...*Point)` checks one
  point per call (GBC cannot hold references in a slice).
* *Translator.* The packages join the translator's standard-library
  summaries (`stdPkgs`), `field.Element`, `Point` and `Scalar` are boxes
  for other packages (`stdBoxed`, as `big.Int`), and a zero-length
  array counts as cloneable (Go's `incomparable` field of the types
  other packages see through Go's own sources).
* `crypto/internal/fips140/drbg` has only `Read` (sysrand). Go's
  `crypto/ed25519.GenerateKey` reads a non-nil `random` (only `nil`
  means the internal source); decision 6's "a non-nil rand is ignored"
  applies to `ecdh` and the other `rand.CustomReader` callers.
* Tests: `TestStdDifferentialEdwards25519` runs one probe program,
  lowered as a library package under `crypto/`, through GBC and through
  Go's own sources of the two packages (`goDiffInternal`); the
  constant-time check reaches the internal functions through a probe
  the same way.

**T5 (ML-KEM; 2026-12-10).** `crypto/internal/fips140/mlkem` (768 and
the generated 1024 file, edited alike), `crypto/mlkem` and
`crypto/mlkem/mlkemtest` lowered from Go 1.26.2:

* *Outlined arrays.* Go's `encapsulate(cc *[N]byte)` and
  `pkeEncrypt(cc, ...)` write the ciphertext into a caller's array and
  return a subslice of it, and `kemEncaps` returns a subslice of the
  hash output; GBC returns a new ciphertext slice and a copy of the
  key. `DecapsulationKey.Bytes` returns a new slice.
* *Array-pointer conversions.* `(*[N]byte)(slice)` of the seed halves,
  the ciphertext and its parts become copies into arrays (seed,
  `mlkemtest`'s random) or slices passed to decoders that take slices
  (`//gbc:param ...=view` where inference needs it).
* *Helpers returning their argument.* `generateKey`, `newKeyFromSeed`
  and `parseEK` fill the key and return only the error; the exported
  constructors return the key (a helper returning its pointer
  argument would borrow it).
* *Aliasing subslices.* `ntt` and `inverseNTT` index one array
  (`f[j]`, `f[j+len]`) where Go takes two subslices of it;
  `sliceForAppend` (a slice and a view into it) becomes `growZero`
  plus indices; `kemKeyGen` writes `dk.a`, `dk.s`, `dk.t` directly
  instead of through local pointers.
* *Left out.* The FIPS CAST (`fipsSelfTest`) and the pairwise
  consistency test (`fips140.PCT`): FIPS mode is never on.
* *Interface.* `crypto.Decapsulator.Decapsulate` borrows its
  ciphertext (`//gbc:param ciphertext=view`): the implementations only
  read it, and an owned parameter would move every caller's
  ciphertext. Default taken under the human's delegation of
  2026-12-10 (pending review).
* *Constant time.* Both functions of decision 5 are static and inlined
  at -O2 into encoders whose appends and bounds checks branch on
  lengths; `TestConstantTimeNoBranches` checks the inlined
  `fieldReduceOnce` in `polyAdd`/`polySub` of the real build, and
  `fieldReduceOnce`, `fieldAdd`, `fieldSub`, `compress` and
  `decompress` as functions in a build of the same probe with the C
  compiler's `-fno-inline`, allowing only the jump on the public shift
  count `d` (Go's shift semantics; a constant once inlined).
* Tests: `TestStdDifferentialMLKEM` (Go's accumulated 10 000-vector
  hash, with Go's expected value, 1024 over 300 rounds, encodings,
  invalid lengths, a tampered ciphertext, random round trips, errors);
  run fixture `crypto_mlkem` (gocompat).

**T2 (Ed25519; 2026-12-10).** `crypto/internal/fips140/ed25519`,
`crypto/ed25519` and a minimal `crypto/internal/rand` (`Reader` over
the DRBG) lowered from Go 1.26.2:

* *Results of setters.* `NewScalar().SetUniformBytes(...)`,
  `(&Point{}).ScalarBaseMult(...)` and the like borrow a temporary;
  each scalar or point is named first and its setter called as a
  statement. Helpers (`generateKey`, `newPrivateKey`,
  `newPrivateKeyFromSeed`, `newPublicKey`) fill their key and return
  the error only, as in T5.
* *Left out.* `fips140cache` (decision 2): the expanded key is
  recomputed per signature; the CAST and PCT.
* *rand.* `GenerateKey`'s `random`, `Signer.Sign`'s and
  `MessageSigner.SignMessage`'s `rand` and `crypto.SignMessage`'s
  `rand` are `//gbc:param ...=ref` (decision 6). `Sign`'s `digest` and
  `opts` and `SignMessage`'s `msg` and `opts` are pinned `view`/`ref`
  too: `ed25519.PrivateKey.Sign` infers them borrowed, and an interface
  whose method takes them owned would not be implemented by it (and
  would move every caller's digest). Default taken under the human's
  delegation of 2026-12-10 (pending review). A user `Signer` that
  stores `rand` infers it owned and is rejected where it is converted
  to `crypto.Signer` (fail fixture `crypto_rand_borrowed`).
* *Translator.* `stdBoxed` += the internal `PrivateKey`/`PublicKey`
  and `crypto/ed25519.Options` (user code passes `&Options{...}` both
  to `VerifyWithOptions` and as a `SignerOpts`).
* Tests: `TestStdDifferentialEd25519` (RFC 8032 Ed25519, Ed25519ph
  and Ed25519ctx vectors, every line of Go's `sign.input.gz` read by
  the program, 64 pseudo-random keys and messages, invalid keys,
  signatures, hashes and contexts, panics); run fixture
  `crypto_ed25519` (gocompat, in `TestNoGCDependencies`).

**T3 (NIST curves; 2026-12-10).** `crypto/internal/fips140/nistec/fiat`
and `crypto/internal/fips140/nistec` lowered from Go 1.26.2 `purego`
(`p256.go` and `p256_ordinv_noasm.go` without their build constraint:
GBC always uses the pure-Go P-256):

* *fiat wrappers.* `Bytes` returns a new slice (Go: an outlined
  array); `SetBytes` is `//gbc:result borrows(e)` and returns `e`
  (unchanged) with the error; limb conversions copy values where Go
  converts pointers; `Select` and `Invert` work through value copies of
  aliased operands. The generated `*_fiat64.go` files are unchanged.
* *Points.* Chained `new(T).M(args)` calls are split into statements
  (decision 3); `SetBytes`, `ScalarMult` and `ScalarBaseMult` return
  their receiver with the error (`//gbc:result borrows(p)`);
  `pNNNPolynomial` sets its argument and returns nothing; `Bytes`,
  `BytesX` and `BytesCompressed` build owned slices; the square-root
  and table-building code copies operands that Go aliases. The table
  lookups (`pNNNTable.Select`, `p256Table.Select`) select coordinate by
  coordinate, so the result point is not copied on each of the 15
  iterations because it aliases the receiver (same values).
* *Tables (decision 4, unresolved question 1 answered for nistec).* The
  `b` constants are package-level initializers (`_pNNNB`, one field
  element each: no measurable start-up cost). The generator tables are
  `once[T]` cells built on first use (`generatortable_gbc.go`, Go twin
  `generatortable.go`), as edwards25519's in T1; 0072 1b does not
  cover package-level groups. P-256's precomputed table: Go 1.26.2
  ships it as the string `p256PrecomputedEmbed` (p256_table.go) and
  reinterprets it with `unsafe`; GBC decodes it on first use: each
  coordinate is four little-endian Montgomery limbs `l = a·R mod p`,
  read with `SetBytes` of the big-endian bytes of `l` and multiplied
  by `R⁻¹ = 2⁻²⁵⁶ mod p` (fiat's `Mul` is Montgomery multiplication,
  so `SetBytes(l)` then `Mul` by the `SetBytes` of `R⁻¹` yields the
  element Go reinterprets). All 2 752 coordinates were checked `< p`.
* *Translator.* `stdBoxed` += the four fiat element types and the four
  point types (other packages, e.g. T4's ecdh, pass `*PNNNPoint`).
* *Constant time.* `TestConstantTimeNoBranches` checks each curve's
  `pNNNSelectznz` (P-384's and P-521's `CmovznzU64` are separate
  functions; P-224's and P-256's are inlined), the elements' `Select`,
  `P256Point.Select` (inlined at -O2: checked in the build without
  inlining) and the four table `Select` loops. Two checker changes: a
  conditional jump into the function's cold section (`.text.unlikely`:
  a nil-box or bounds panic, never taken by a completed operation) is
  allowed, directly or through a `jmp` stub, as the checks of the
  template curves' boxed coordinates are such jumps on pointers, not
  data; a GCC clone (`.isra.0`, `.constprop.0`, `.part.0`) is checked
  as its function. Default taken under the human's delegation of
  2026-12-10 (pending review).
* Tests: `TestStdDifferentialNistec` (four curves: generator
  encodings, the point at infinity, `ScalarBaseMult`/`ScalarMult` of
  the generator and of a non-generator point for scalars 0, 1, all
  ones, the order n, n−1 (whose multiple of G has G's x, as Go's
  `TestScalarMult` edge cases) and pseudo-random scalars, `Add` with
  itself and the identity, `Double` in place, `SetBytes` round trips of
  uncompressed and compressed encodings, `BytesX`, 18 invalid encodings
  per curve (lengths, prefixes, off-curve, x ≥ p, compressed x without
  a square root), a short scalar, `P256OrdInverse`; 589 lines, 0
  differences). Performance (informational, docs/performance.md): 3.4-7.6×
  Go's pure-Go code.

**T4 (ECDH; 2026-12-10).** `crypto/internal/fips140/ecdh` and
`crypto/ecdh` lowered from Go 1.26.2:

* *Curves (decision 7).* `X25519()` returns `x25519Curve{}` and the
  NIST curves `nistCurve{id}`, Copy values implementing `Curve` with
  value receivers; `nistCurve`'s methods switch on the id where Go's
  singletons hold closures. GBC compares interface values only with
  nil, so `Curve` gains an unexported `curveID()` method and the
  package compares curves with it (`sameCurve`; Go: `k.curve ==
  remote.curve`); `Curve()` rebuilds the value from the id
  (`curveByID`: an interface value is not cloned). User code cannot
  write `key.Curve() == ecdh.P256()` (the translator's interface
  comparison error); comparing `String()`s works.
* *Keys (amended after T4, 2026-12-10).* `PrivateKey.PublicKey()` is
  now `//gbc:result ref borrows(k)` and `KeyExchanger.PublicKey`
  `//gbc:result ref` (decision 7's shared result directive): the
  result is a shared borrow, `k.ECDH(k.PublicKey())` works and
  `*PrivateKey` implements `KeyExchanger` (run fixture `crypto_ecdh`;
  `crypto_ecdh_self_agree` removed, `crypto_ecdh_exchanger_kept`
  added; the FIPS `PrivateKey.PublicKey` is `ref borrows(priv)` too).
  The rest of this item records T4 as first landed.
  T4: `PrivateKey.PublicKey()` was `//gbc:result borrows(k)`. Being
  the pointer result of an exported method, the borrow is *mutable*
  (the translator's rule for exported pointer results, `resultWritten`),
  not the shared borrow decision 7 describes: while the public key is
  held the private key cannot be used otherwise, so
  `k.ECDH(k.PublicKey())` and `k.Equal(x)` in the same call as
  `k.PublicKey()` are rejected (fail fixture `crypto_ecdh_self_agree`);
  `alice.ECDH(bob.PublicKey())` and `k.PublicKey().Bytes()` work. A GBC
  twin returning `ref[PublicKey]` was tried and refused (a `gbc` twin
  must lower to the Go function's modes). Default taken under the
  human's delegation of 2026-12-10 (pending review); a directive for a
  shared pointer result is a decision needed (Progress).
  `*PrivateKey` therefore does not implement `KeyExchanger` (an
  interface method's result cannot borrow its receiver): Go's `var _
  KeyExchanger = (*PrivateKey)(nil)` is dropped. `Public()` returns a
  new `*PublicKey` equal to `PublicKey()` (an owned `crypto.PublicKey`
  cannot hold a borrow; Go returns the same pointer). `Bytes()` returns
  new slices (Go: outlined arrays). `PublicKey` keeps only the curve and
  the bytes: the NIST shared secret decodes the remote key again (Go
  keeps the FIPS key decoded by `NewPublicKey`).
* *rand.* `GenerateKey` (interface and implementations) takes `rand`
  borrowed (`//gbc:param rand=ref`, decision 6) and reads
  `crypto/internal/rand.Reader`, as Go 1.26 does without GODEBUG
  `cryptocustomrand=1` (GBC has no GODEBUG). `NewPrivateKey` and
  `NewPublicKey` take their key as a view.
* *FIPS layer.* `Curve[P]` keeps its type parameter only to name the
  point type: GBC's generics do not see the `nistec` methods through
  `Point[P]` (their receivers and results are borrows), so
  `NewPrivateKey`, `NewPublicKey` and `ECDH` switch on the curve ID and
  call the concrete points (`scalarBaseMult`, `checkPoint`, `sharedX`);
  `crypto/ecdh` instantiates them explicitly (`ecdh.ECDH[*nistec.P256Point]`:
  GBC does not infer `P` from the curve's box). `N` is a copy of the
  order (a global cannot be moved); `GenerateKey` reads `rand` with
  `io.ReadFull` (Go's `drbg.ReadWithReader` reads the DRBG for its
  default reader, which is what callers pass); no self-test, PCT or
  service indicator. `PrivateKey.Bytes`, `PublicKey.Bytes` and
  `PrivateKey.PublicKey` are `//gbc:result borrows(...)`.
* *nistec fix.* `P256Point.SetBytes` returns Go's assembly P-256 error
  for a coordinate not below p ("invalid P256 element encoding", as on
  amd64 and arm64), where T3 returned the pure-Go fiat error; found by
  `TestStdDifferentialECDH` against Go on amd64.
* *Diagnostics.* A `PublicKey()` result kept past its key gets the
  advice "keep PublicKey().Bytes(), or NewPublicKey of them, instead"
  (`libBorrowAdvice` in internal/translate/suggest.go).
* *Translator.* `stdBoxed` += the FIPS `Curve`, `PrivateKey`,
  `PublicKey` and `crypto/ecdh`'s `PrivateKey`, `PublicKey`.
* Tests: `TestStdDifferentialECDH` (Go's NIST CAVS 14.1 and RFC 7748
  vectors with public keys and shared secrets, RFC 7748's iterated
  X25519 at 1 and 1000 rounds, Go's invalid private and public keys per
  curve, X25519's identity and low-order points, mismatched curves,
  six pseudo-random key pairs per curve with both shared secrets,
  `Bytes` round trips, `Equal`, `Public`, `Curve`/`String`,
  `GenerateKey` agreement; output equal to Go's); run fixture
  `crypto_ecdh` (gocompat); fail fixtures `crypto_ecdh_public_kept`,
  `crypto_ecdh_self_agree`.

**T6 (HPKE; 2026-12-10).** Go's vendored `golang.org/x/crypto`
(`chacha20`, `internal/poly1305`, `chacha20poly1305`, `internal/alias`)
and `crypto/hpke` lowered from Go 1.26.2:

* *Vendored packages (decision 2).* Go's tools reject a `vendor`
  element in an import path inside the gbc module, so the sources live
  in `stdlib/gosrc/govendor/golang.org/x/crypto/...` and import each
  other as `gbc/stdlib/gosrc/govendor/...`; the library package is
  Go's `vendor/golang.org/x/crypto/...` (`frontend.GoSrcStdPath` /
  `GoSrcDir`, applied by `stdlib/lower`, the translator's library
  importer and the frontend's library loader). Only library packages
  may import a `vendor/` path ("use of vendored package ... not
  allowed", as Go); a module's own `golang.org/x/crypto` stays the
  module's. `internal/alias` is a `gbc` twin with two externs
  (`runtime/gbc_std.h`, delegating to `crypto/internal/fips140/alias`'s).
* *Edits (each `GBC (M76)`).* `chacha20`: no `var _ cipher.Stream`
  (GBC's `Stream.XORKeyStream` has a shared receiver, M72; only
  `chacha20poly1305` uses the cipher, directly);
  `NewUnauthenticatedCipher` initialises through methods returning an
  error (Go's helper returns its pointer argument); the XChaCha key and
  nonce are new slices read by `setKeyNonce`, not assigned to the
  borrowed parameters; the in-place `xorKeyStreamBlocks(s.buf, s.buf)`
  goes through local arrays; `unaligned` is `true` (GBC's `runtime`
  has no constant `GOARCH`). `poly1305`: `Sum` copies `Sum(nil)` into
  `out`; `updateGeneric` takes `msg` as a view. `chacha20poly1305`:
  `sealGeneric`/`openGeneric` take `dst` owned and return
  `append(dst, ...)` (0062 decision 3, as `crypto/cipher`'s GCM); the
  Poly1305 key is the key stream XORed into a zero block; the tag is
  copied from `Sum(nil)`; `sliceForAppend` is gone. `stdBoxed` +=
  `poly1305.MAC`, `chacha20.Cipher`.
* *hpke: singletons (decision 7).* The KEMs, KDFs and AEADs are Copy
  values identified by their IDs (`dhKEM{id, Nsecret, Nsk, Nenc}`,
  `hkdfKDF{id}`, `shakeKDF{id}`, `aead{id}`, `hybridKEM{id}`,
  `mlkemKEM{id}`); Go's function and interface fields (hash
  constructors, curves, labels, ML-KEM constructors) are methods
  switching on the id, and Go's pointer comparisons (`kem ==
  dhKEMX25519`) compare ids. `DHKEM(curve)` switches on the curve's
  name (`fmt.Sprint`): GBC compares interface values only with nil and
  `ecdh`'s `curveID` is unexported; the set of curves is closed.
* *hpke: ownership.* `NewSender`, `NewRecipient`, `Seal`, `Open` borrow
  their key, KDF and AEAD (`ref`) and byte slices (`view`), so one
  suite value serves many calls (Go keeps none of them). The
  constructors over existing keys differ: `NewDHKEMPublicKey(pub)` and
  `NewHybridPublicKey(pq, t)` borrow the `*ecdh.PublicKey` and hold a
  new one with its bytes (an `ecdh.PrivateKey.PublicKey()` result is a
  borrow of its key and cannot be stored); `NewDHKEMPrivateKey`,
  `NewHybridPrivateKey`, `NewMLKEMPublicKey`, `NewMLKEMPrivateKey`
  and `NewHybridPublicKey`'s `pq` take ownership of the key (Go keeps a
  reference; a `KeyExchanger` or `Decapsulator` may hold state GBC
  cannot copy): a key used after it is moved is rejected (fail fixture
  `crypto_hpke_inplace`). `PrivateKey.PublicKey()` builds a new
  `ecdh.PublicKey` from the key's bytes; `hybridPrivateKey.Bytes`
  returns a copy of the seed (Go: the seed itself).
* *hpke: context.* Go's `export` closure over the exporter secret and
  the KDF is a method reading `expSecret` and `kdfID` stored in the
  context; the base nonce and exporter secret are copies of the derived
  secret's sub-slices; the one-stage key schedule is split into
  `newContextOneStage`. The AES-GCM AEADs use `crypto/cipher.NewGCM`
  over `crypto/aes` (Go: the FIPS module's `gcm.NewGCMForHPKE`, which
  differs only in FIPS 140-3 mode). `fips140.WithoutEnforcement`
  wrappers and the testing hooks (`testingOnlyGenerateKey`,
  `testingOnlyEncapsulate`) are left out.
* *Unresolved question 2 (hybrid KEMs).* Answered: nothing beyond
  decisions 3-7 (the hybrid KEMs combine `ecdh` and `mlkem` keys and
  SHA3; the only new points are the singletons and key constructors
  above).
* Tests: `TestStdDifferentialChaCha20Poly1305` (RFC 8439 2.4.2 and
  2.8.2, round trips of every length to 300 with dst prefixes,
  XChaCha20-Poly1305, tampering, errors and panics; against Go's own
  vendored sources through `goDiffInternal`); `TestStdDifferentialHPKE`
  (every mode-0 vector of Go's `rfc9180.json` and `hpke-pq.json` on the
  recipient side, as Go's sender side needs its testing hook: key
  encodings, `DeriveKeyPair`, `Open` of each ciphertext, the exports or
  Go's accumulated 1000 exports; sender/recipient and single-shot round
  trips; errors; the key constructors); run fixture `crypto_hpke`
  (gocompat); fail fixture `crypto_hpke_inplace`.
