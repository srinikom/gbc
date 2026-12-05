// regexp (M41 T4): ReplaceAllFunc's callback borrows a view of the match
// (func(view[byte]) []byte), so a function literal's []byte parameter
// becomes a view; ReplaceAllStringFunc's borrows a string. Ranging over
// a []*T and passing each element to a *T parameter borrows the box.
package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

type rule struct {
	name string
	hits int
}

func count(r *rule, n int) {
	r.hits += n
}

func total(rs []*rule) int {
	t := 0
	for _, r := range rs {
		t += show(r)
	}
	return t
}

func show(r *rule) int {
	fmt.Println(r.name, r.hits)
	return r.hits
}

func main() {
	re := regexp.MustCompile(`[a-z]+`)
	out := re.ReplaceAllFunc([]byte("ab 12 cd"), func(m []byte) []byte {
		return bytes.Repeat(m, 2)
	})
	fmt.Println(string(out))
	fmt.Println(re.ReplaceAllStringFunc("x1y", func(s string) string { return strings.ToUpper(s) + "!" }))
	rs := []*rule{{name: "a"}, {name: "b"}}
	count(rs[0], 2)
	fmt.Println(total(rs))
}
