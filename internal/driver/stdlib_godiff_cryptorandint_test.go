package driver_test

import "testing"

// TestStdDifferentialCryptoRandInt: crypto/rand's Int and Prime over
// math/big (M73 T5). rand.Int below 1, 2, 255, 256, 2^64 and a 2048-bit
// bound, 50 draws each, every result in [0, max); rand.Prime of 2..512
// bits has that bit length and is ProbablyPrime; Go's error for bits < 2
// and Go's panic for max <= 0. The program prints only these checks, so
// its output equals go run's.
func TestStdDifferentialCryptoRandInt(t *testing.T) {
	src := `package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

func main() {
	big2048 := new(big.Int).Lsh(big.NewInt(1), 2047)
	big2048.Add(big2048, big.NewInt(12345))
	big64 := new(big.Int).Lsh(big.NewInt(1), 64)
	bounds := []*big.Int{big.NewInt(1), big.NewInt(2), big.NewInt(255), big.NewInt(256), big64, big2048}
	for _, max := range bounds {
		ok := true
		for i := 0; i < 50; i++ {
			n, err := rand.Int(rand.Reader, max)
			if err != nil || n.Sign() < 0 || n.Cmp(max) >= 0 {
				ok = false
			}
		}
		fmt.Println("int", max.BitLen(), ok)
	}
	for _, bits := range []int{2, 3, 7, 8, 9, 16, 17, 64, 65, 128, 256, 512} {
		p, err := rand.Prime(rand.Reader, bits)
		fmt.Println("prime", bits, err == nil && p.BitLen() == bits && p.ProbablyPrime(20))
	}
	for _, bits := range []int{-1, 0, 1} {
		_, err := rand.Prime(rand.Reader, bits)
		fmt.Println("prime", bits, err)
	}
	func() {
		defer func() { fmt.Println("recovered", recover()) }()
		rand.Int(rand.Reader, big.NewInt(0))
	}()
}
`
	goDiffRun(t, src)
}
