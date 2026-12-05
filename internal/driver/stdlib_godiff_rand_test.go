package driver_test

import "testing"

// TestStdDifferentialRand: math/rand and math/rand/v2 (M41 T6) seeded
// generators produce Go's sequences: Go 1's source through every Rand
// method (bounds near powers of two and 2^31, Perm, Shuffle, Read,
// NormFloat64, ExpFloat64, Zipf), and v2's PCG and ChaCha8 (Uint64,
// Read, and the Rand methods, N excepted: it draws from the global
// generator). The global functions are only called for their ranges.
func TestStdDifferentialRand(t *testing.T) {
	src := `package main

import (
	"fmt"
	r1 "math/rand"
	r2 "math/rand/v2"
)

func v1(seed int64) {
	r := r1.New(r1.NewSource(seed))
	for i := 0; i < 20; i++ {
		fmt.Println(r.Int63(), r.Uint32(), r.Uint64(), r.Int31(), r.Int())
	}
	for _, n := range []int64{1, 2, 3, 7, 10, 100, 1000, 1 << 20, 1<<31 - 1, 1 << 31, 1<<31 + 1, 1<<62 + 5, 1<<63 - 1} {
		fmt.Println(n, r.Int63n(n), r.Intn(int(n)))
		if n < 1<<31 {
			fmt.Println(r.Int31n(int32(n)))
		}
	}
	for i := 0; i < 10; i++ {
		fmt.Println(r.Float64(), r.NormFloat64(), r.ExpFloat64())
	}
	fmt.Println(r.Perm(0), r.Perm(1), r.Perm(10))
	xs := []string{"a", "b", "c", "d", "e", "f", "g"}
	r.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] })
	fmt.Println(xs)
	p := make([]byte, 13)
	r.Read(p)
	fmt.Println(p)
	r.Read(p[:3])
	fmt.Println(p)
	r.Seed(seed + 1)
	fmt.Println(r.Int63(), r.Intn(1000))
	z := r1.NewZipf(r, 1.5, 2, 1000)
	for i := 0; i < 10; i++ {
		fmt.Print(z.Uint64(), " ")
	}
	fmt.Println()
}

func v2(r *r2.Rand) {
	for i := 0; i < 20; i++ {
		fmt.Println(r.Int64(), r.Uint32(), r.Uint64(), r.Int32(), r.Int(), r.Uint())
	}
	for _, n := range []int64{1, 2, 3, 7, 10, 100, 1000, 1 << 20, 1<<31 - 1, 1 << 31, 1<<31 + 1, 1<<62 + 5, 1<<63 - 1} {
		fmt.Println(n, r.Int64N(n), r.Uint64N(uint64(n)), r.IntN(int(n)), r.UintN(uint(n)))
		if n < 1<<31 {
			fmt.Println(r.Int32N(int32(n)), r.Uint32N(uint32(n)))
		}
	}
	for i := 0; i < 10; i++ {
		fmt.Println(r.Float64(), r.NormFloat64(), r.ExpFloat64())
	}
	fmt.Println(r.Perm(0), r.Perm(1), r.Perm(10))
	xs := []int{1, 2, 3, 4, 5, 6, 7, 8, 9}
	r.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] })
	fmt.Println(xs)
	z := r2.NewZipf(r, 1.5, 2, 1000)
	for i := 0; i < 10; i++ {
		fmt.Print(z.Uint64(), " ")
	}
	fmt.Println()
}

func main() {
	for _, seed := range []int64{0, 1, 42, -7, 1 << 40} {
		v1(seed)
	}
	pcg := r2.NewPCG(42, 1024)
	for i := 0; i < 10; i++ {
		fmt.Println(pcg.Uint64())
	}
	pcg.Seed(1, 2)
	v2(r2.New(pcg))
	var seed [32]byte
	for i := range seed {
		seed[i] = byte(i*7 + 3)
	}
	c := r2.NewChaCha8(seed)
	for i := 0; i < 300; i++ {
		fmt.Print(c.Uint64(), " ")
	}
	fmt.Println()
	buf := make([]byte, 21)
	c.Read(buf)
	fmt.Println(buf)
	c.Read(buf[:5])
	fmt.Println(buf, c.Uint64())
	c.Seed(seed)
	v2(r2.New(c))
	fmt.Println(r1.Intn(10) < 10, r1.Float64() < 1, len(r1.Perm(5)), r2.IntN(10) < 10, r2.Float64() < 1, len(r2.Perm(5)))
}
`
	goDiffRun(t, src)
}
