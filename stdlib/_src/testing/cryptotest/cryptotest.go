// Package cryptotest: GBC standard library (M76 T7,
// docs/design/0077-public-key-crypto.md decision 6). Deterministic
// random source testing, with Go's behaviour.
//
// SetGlobalRandom sets crypto/internal/rand's testing reader (a
// mutex-guarded hook in crypto/internal/fips140/drbg, which
// crypto/rand.Read, crypto/rand.Reader and every implicit source of the
// crypto packages read), as Go's does through go:linkname; GBC allows
// this package's import of crypto/internal/rand for it.
// crypto/rand.Reader itself is not replaced (GBC globals are
// read-only): it reads the same source. GBC has no testing.Testing(), so
// the check that the binary is a test is left out (a *testing.T exists
// only in a test).
package cryptotest

import (
	"crypto/internal/rand"
	"internal/byteorder"
	mathrand "math/rand/v2"
	"testing"
)

// SetGlobalRandom sets a global, deterministic cryptographic randomness source
// for the duration of test t. It affects crypto/rand, and all implicit sources
// of cryptographic randomness in the crypto/... packages.
//
// SetGlobalRandom may be called multiple times in the same test to reset the
// random stream or change the seed.
//
// Because SetGlobalRandom affects the whole process, it cannot be used in
// parallel tests or tests with parallel ancestors.
//
// Note that the way cryptographic algorithms use randomness is generally not
// specified and may change over time. Thus, if a test expects a specific output
// from a cryptographic function, it may fail in the future even if it uses
// SetGlobalRandom.
func SetGlobalRandom(t mut[testing.T], seed uint64) {
	t.CheckParallel()
	var s [32]byte
	byteorder.LEPutUint64(mut(s[:8]), seed)
	r := &lockedReader{r: mutex(mathrand.NewChaCha8(s))}
	rand.SetTestingReader(r)
	t.Cleanup(&func() { rand.SetTestingReader(nil) })
}

// lockedReader is a ChaCha8 stream behind a mutex: an io.Reader reads
// through a shared receiver.
type lockedReader struct {
	r mutex[*mathrand.ChaCha8]
}

func (lr ref[lockedReader]) Read(b mutview[byte]) (n int, err error) {
	g := lr.r.Lock()
	n, err = (*g).Read(b)
	g.Unlock()
	return n, err
}
