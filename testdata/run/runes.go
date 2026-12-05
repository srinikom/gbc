// gocompat
// Rune conversions (docs/design/0043-translator-corpus-gaps.md decision
// 6): []rune(s) decodes UTF-8 as a range loop does (an invalid byte is
// U+FFFD), string(runes) encodes (an invalid code point or a surrogate
// is U+FFFD); conversions of borrowed strings and byte slices copy.
package main

import (
	"fmt"
	"strings"
)

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// a rune slice parameter that is only read becomes a view
func joinRunes(rs []rune, sep string) string {
	var b strings.Builder
	for i := range rs {
		if i > 0 {
			b.WriteString(sep)
		}
		b.WriteString(string(rs[i : i+1]))
	}
	return b.String() + "|" + string(rs)
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}

type word struct{ text string }

// a borrowed string and byte slice converted
func (w *word) bytes() []byte { return []byte(w.text) }

func asString(b []byte) string { return string(b) }

// a type switch on a borrowed interface binds borrows (ref[string],
// ref[[]byte]) that are converted
func scan(src any) string {
	switch x := src.(type) {
	case string:
		b := []byte(x)
		b[0] = '#'
		return string(b) + "/" + string([]rune(x))
	case []byte:
		return string(x) + "/" + string([]rune(string(x)))
	}
	return "?"
}

func main() {
	for _, s := range []string{"", "hello", "héllo, 世界", "a\xffb", "\xe2\x82", "🙂x"} {
		r := []rune(s)
		fmt.Println(len(r), r, reverse(s), upperFirst(s), string(r) == s)
	}
	fmt.Println(joinRunes([]rune("abc"), "-"))
	bad := []rune{'a', 0xD800, 0x110000, -1, 'z', 0x10FFFF}
	fmt.Printf("%q %d\n", string(bad), len(string(bad)))
	w := word{"wörd"}
	b := w.bytes()
	b[0] = 'W'
	fmt.Println(string(b), w.text, asString(b[:3]), len(asString(b)))
	fmt.Println(scan("añb"), scan([]byte("xÿz")), scan(3))
}
