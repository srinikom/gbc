package main

// Package-level *big.Int values (docs/design/0072-translator-corpus-gaps-4.md
// decision 2): a receiver-returning method on a temporary receiver in a
// global's initializer becomes an initializer literal binding the
// temporary; another read-only global named where an owned value is
// needed (a map literal's value, a global initialized from another) is
// cloned.

import (
	"fmt"
	"math/big"
)

var bigIECExp = big.NewInt(1024)

var (
	BigByte   = big.NewInt(1)
	BigKiByte = (&big.Int{}).Mul(BigByte, bigIECExp)
	BigMiByte = (&big.Int{}).Mul(BigKiByte, bigIECExp)
	Shifted   = new(big.Int).SetInt64(5).Lsh(big.NewInt(5), 3)
	Same      = BigMiByte
)

var table = map[string]*big.Int{"b": BigByte, "kib": BigKiByte, "ki": BigKiByte, "mib": BigMiByte}

func main() {
	fmt.Println(BigByte, BigKiByte, BigMiByte, Shifted, Same)
	fmt.Println(table["ki"], table["mib"], len(table))
}
