// gocompat

// Package-level *big.Int values built by receiver-returning methods on
// temporary receivers (docs/design/0072-translator-corpus-gaps-4.md
// decision 2): go-humanize's BigByte .. BigYiByte chain, each global an
// initializer function binding its temporary; a map of them (one global
// twice), each entry an exact clone of a read-only global; a
// new(big.Int).SetInt64(...).Lsh(...) chain and a global initialized
// from another directly.
package main

import (
	"fmt"
	"math/big"
	"sort"
)

var bigIECExp = big.NewInt(1024)

var (
	BigByte   = big.NewInt(1)
	BigKiByte = (&big.Int{}).Mul(BigByte, bigIECExp)
	BigMiByte = (&big.Int{}).Mul(BigKiByte, bigIECExp)
	BigGiByte = (&big.Int{}).Mul(BigMiByte, bigIECExp)
	BigTiByte = (&big.Int{}).Mul(BigGiByte, bigIECExp)
	BigPiByte = (&big.Int{}).Mul(BigTiByte, bigIECExp)
	BigEiByte = (&big.Int{}).Mul(BigPiByte, bigIECExp)
	BigZiByte = (&big.Int{}).Mul(BigEiByte, bigIECExp)
	BigYiByte = (&big.Int{}).Mul(BigZiByte, bigIECExp)
)

var bigSIExp = big.NewInt(1000)

var (
	BigSIByte = big.NewInt(1)
	BigKByte  = (&big.Int{}).Mul(BigSIByte, bigSIExp)
	BigMByte  = (&big.Int{}).Mul(BigKByte, bigSIExp)
	BigZByte  = (&big.Int{}).Mul(BigMByte, (&big.Int{}).Exp(bigSIExp, big.NewInt(5), nil))
)

var bigBytesSizeTable = map[string]*big.Int{
	"b":   BigByte,
	"kib": BigKiByte,
	"kb":  BigKByte,
	"mib": BigMiByte,
	"mb":  BigMByte,
	"yib": BigYiByte,
	"zb":  BigZByte,
	"ki":  BigKiByte,
	"k":   BigKByte,
}

var (
	Shifted = new(big.Int).SetInt64(5).Lsh(big.NewInt(5), 3)
	Chained = new(big.Int).SetInt64(7).Add(big.NewInt(1), big.NewInt(2)).Neg(BigKByte)
	Same    = BigYiByte
	Pair    = [2]*big.Int{BigByte, BigMiByte}
)

func humanate(n *big.Int) string {
	sizes := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB", "ZiB", "YiB"}
	val := new(big.Int).Set(n)
	i := 0
	for val.Cmp(bigIECExp) >= 0 && i < len(sizes)-1 {
		val.Div(val, bigIECExp)
		i++
	}
	return fmt.Sprintf("%v %s", val, sizes[i])
}

func main() {
	fmt.Println(BigByte, BigKiByte, BigMiByte, BigGiByte, BigTiByte)
	fmt.Println(BigPiByte, BigEiByte, BigZiByte, BigYiByte)
	fmt.Println(BigKByte, BigMByte, BigZByte)
	var keys []string
	for k := range bigBytesSizeTable {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Println(k, bigBytesSizeTable[k], bigBytesSizeTable[k].Cmp(BigKiByte))
	}
	fmt.Println(len(bigBytesSizeTable))
	fmt.Println(Shifted, Chained, Same, Pair[0], Pair[1])
	fmt.Println(humanate(BigYiByte), humanate(new(big.Int).Mul(BigMiByte, big.NewInt(3))))
	x := new(big.Int).Set(bigBytesSizeTable["ki"])
	x.Mul(x, big.NewInt(2))
	fmt.Println(x, bigBytesSizeTable["ki"], BigKiByte)
}
