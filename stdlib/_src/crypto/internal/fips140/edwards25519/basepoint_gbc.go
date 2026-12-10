//go:build gbc

package edwards25519

// The basepoint tables, built the first time they are used (GBC (M76),
// docs/design/0077-public-key-crypto.md decision 4; basepoint.go is the
// Go twin): each lives in a once[T] cell (0072 decision 1), filled by
// the first Do and read through Get by any goroutine after it.

// basepointTablePrecomp is a set of 32 affineLookupTables, where table i
// is generated from 256i * basepoint.
var basepointTablePrecomp once[[32]affineLookupTable]

// basepointNafTablePrecomp is the nafLookupTable8 for the basepoint.
var basepointNafTablePrecomp once[nafLookupTable8]

// basepointSelectInto sets dest to x * 256^i * B, where -8 <= x <= 8,
// in constant time.
func basepointSelectInto(dest mut[affineCached], i int, x int8) {
	basepointTablePrecomp.Do(func(table mut[[32]affineLookupTable]) {
		p := NewGeneratorPoint()
		for i := 0; i < 32; i++ {
			table[i].FromP3(&*p)
			for j := 0; j < 8; j++ {
				q := *p
				p.Add(&q, &q)
			}
		}
	})
	basepointTablePrecomp.Get()[i].SelectInto(dest, x)
}

// basepointNafSelectInto sets dest to x * B, for odd x with 0 < x < 2^7
// (in variable time).
func basepointNafSelectInto(dest mut[affineCached], x int8) {
	basepointNafTablePrecomp.Do(func(table mut[nafLookupTable8]) {
		g := NewGeneratorPoint()
		table.FromP3(&*g)
	})
	basepointNafTablePrecomp.Get().SelectInto(dest, x)
}
