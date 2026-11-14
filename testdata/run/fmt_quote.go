// gocompat
package main

import "fmt"

// %q follows strconv.Quote/QuoteRune: invalid UTF-8 bytes as \xNN,
// non-printable runes as \a..\v, \xNN, \uNNNN or \UNNNNNNNN.
func main() {
	fmt.Printf("%q\n", "plain \"quoted\" \\ back")
	fmt.Printf("%q\n", "a\xffb\xe2\x82c\xed\xa0\x80")
	fmt.Printf("%q\n", "\a\b\f\n\r\t\v\x00\x7f")
	fmt.Printf("%q\n", "héllo 世界 🌍   ​\U000e0001")
	fmt.Printf("%q %q %q %q %q %q\n", 'x', '\'', '"', '\n', ' ', rune(0x110000))
	fmt.Printf("%q %q\n", '🌍', '\U000e0001')
	fmt.Printf("%q\n", []string{"a\x01", "\xc0\x80", "ok"})
}
