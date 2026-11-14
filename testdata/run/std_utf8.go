// unicode/utf8 (docs/design/0014-stdlib.md); results checked against Go by hand and by TestStdDifferential.
package main

import (
	"fmt"
	"unicode/utf8"
)

func main() {
	s := "héllo, 世界 🌍"
	fmt.Println(len(s), utf8.RuneCountInString(&s), utf8.ValidString(&s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(&s)
		_ = r
		i += n
		break
	}
	bad := "a\xffb\xe2\x82"
	fmt.Println(utf8.ValidString(&bad), utf8.RuneCountInString(&bad))
	r, n := utf8.DecodeLastRuneInString(&s)
	fmt.Println(r, n)
	r, n = utf8.DecodeLastRuneInString(&bad)
	fmt.Println(r, n)
	fmt.Println(utf8.RuneLen('a'), utf8.RuneLen('é'), utf8.RuneLen('世'), utf8.RuneLen(0x1F30D), utf8.RuneLen(0xD800), utf8.RuneLen(-1))
	b := []byte{}
	b = utf8.AppendRune(b, '世')
	b = utf8.AppendRune(b, 0xD800)
	fmt.Println(b, utf8.Valid(b[:]), utf8.RuneCount(b[:]))
	var buf [4]byte
	k := utf8.EncodeRune(mut(buf[:]), 0x1F30D)
	fmt.Println(k, buf)
	r, n = utf8.DecodeRune(buf[:k])
	fmt.Println(r, n, utf8.FullRuneInString(&"\xe2\x82"), utf8.FullRuneInString(&"\xe2a"))
}
