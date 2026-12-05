// gocompat
// regexp (docs/design/0037-utility-packages.md, M41 T4); verified against
// Go by TestStdDifferentialRegexp. A package-level Regexp, one in a
// struct field and in a slice, and the borrowing callbacks of
// ReplaceAllStringFunc (a literal) and ReplaceAllFunc (bytes.ToUpper).
package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

var validID = regexp.MustCompile(`^[a-z]+\[[0-9]+\]$`)

type matcher struct {
	re   *regexp.Regexp
	name string
}

func find(m *matcher, s string) []string {
	return m.re.FindAllString(s, -1)
}

func main() {
	fmt.Println(validID.MatchString("adam[23]"), validID.MatchString("Job[48]"))
	m := matcher{re: regexp.MustCompile(`\d+`), name: "digits"}
	fmt.Println(m.name, find(&m, "a1 b22 c333"))
	res := []*regexp.Regexp{regexp.MustCompile("a+"), regexp.MustCompile("b+")}
	for _, re := range res {
		fmt.Println(re.String(), re.FindStringIndex("xaabb"))
	}
	out := m.re.ReplaceAllStringFunc("a1 b22", func(s string) string { return "<" + s + ">" })
	fmt.Println(out, strings.Count(out, "<"))
	fmt.Println(string(regexp.MustCompile("[a-z]").ReplaceAllFunc([]byte("x9y"), bytes.ToUpper)))
	if sm := validID.FindStringSubmatch("abc[1]"); sm != nil {
		fmt.Println(len(sm), sm[0])
	}
}
