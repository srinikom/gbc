// strings (docs/design/0014-stdlib.md); verified against Go by TestStdDifferentialStrings.
package main

import (
	"fmt"
	"strings"
)

func main() {
	s := "  Hello, World! héllo wörld  "
	fmt.Println(strings.Contains(&s, &"World"), strings.Index(&s, &"o"), strings.LastIndex(&s, &"o"), strings.Count(&s, &"l"), strings.Count(&s, &""))
	fmt.Printf("%q\n", strings.TrimSpace(&s))
	fmt.Printf("%q\n", strings.Fields(&s))
	fmt.Printf("%q\n", strings.Split(&"a,b,,c", &","))
	fmt.Printf("%q\n", strings.SplitN(&"a,b,,c", &",", 2))
	fmt.Printf("%q\n", strings.SplitAfter(&"a,b,,c", &","))
	fmt.Printf("%q\n", strings.Split(&"héllo", &""))
	parts := []string{"x", "y", "z"}
	fmt.Println(strings.Join(parts[:], &"-"), strings.Repeat(&"ab", 5), strings.ToUpper(&s), strings.ToLower(&"ÀÉÎ ABC"))
	fmt.Println(strings.Replace(&"oink oink oink", &"k", &"ky", 2), strings.ReplaceAll(&"oink oink", &"oink", &"moo"), strings.Replace(&"abc", &"", &"-", -1))
	k, v, ok := strings.Cut(&"key=value", &"=")
	fmt.Println(k, v, ok, strings.EqualFold(&"Go", &"GO"), strings.EqualFold(&"σ", &"Σ"), strings.HasPrefix(&s, &"  He"), strings.HasSuffix(&s, &"d  "))
	fmt.Println(strings.Trim(&"xxhixx", &"x"), strings.TrimLeft(&"¡¡hi!!", &"!¡"), strings.TrimPrefix(&"prefix-body", &"prefix-"), strings.IndexAny(&"golang", &"ny"), strings.IndexRune(&"chicken", 'k'))
	var b strings.Builder
	for i := 0; i < 3; i++ {
		b.WriteString(&"ab")
		b.WriteByte('-')
		b.WriteRune('é')
	}
	fmt.Println(b.String(), b.Len(), strings.Map(func(r rune) rune {
		if r == 'a' {
			return -1
		}
		return r + 1
	}, &"banana"), strings.Compare(&"a", &"b"))
	fmt.Printf("%q %q\n", strings.ToUpper(&"a\xffb"), strings.TrimFunc(&"123abc456", func(r rune) bool { return r >= '0' && r <= '9' }))
}
