// gocompat
package main

import (
	"fmt"
	"unicode"
)

func main() {
	n := 0
	for r := rune(0); r <= unicode.MaxRune; r++ {
		h := 0
		if unicode.IsLetter(r) {
			h |= 1
		}
		if unicode.IsDigit(r) {
			h |= 2
		}
		if unicode.IsNumber(r) {
			h |= 4
		}
		if unicode.IsSpace(r) {
			h |= 8
		}
		if unicode.IsUpper(r) {
			h |= 16
		}
		if unicode.IsLower(r) {
			h |= 32
		}
		if unicode.IsTitle(r) {
			h |= 64
		}
		if unicode.IsPunct(r) {
			h |= 128
		}
		if unicode.IsControl(r) {
			h |= 256
		}
		if unicode.IsPrint(r) {
			h |= 512
		}
		if unicode.IsGraphic(r) {
			h |= 1024
		}
		if unicode.IsSymbol(r) {
			h |= 2048
		}
		if unicode.IsMark(r) {
			h |= 4096
		}
		n = n*31 + h + int(unicode.ToUpper(r))*7 + int(unicode.ToLower(r))*11 + int(unicode.ToTitle(r))*13 + int(unicode.SimpleFold(r))*17
		n &= 0xFFFFFFFFFFFF
	}
	fmt.Println(n, unicode.ToUpper('ß'), unicode.SimpleFold('k'), unicode.SimpleFold('K'), unicode.ToLower(-5), unicode.IsLetter(0x110000))
}
