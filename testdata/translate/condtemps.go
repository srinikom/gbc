// Temporaries for borrowed call and slice expressions where Go has no
// statement to put them before: && and || operands, else-if conditions,
// conditions after an init statement, for conditions and package-level
// initializers (docs/design/0043-translator-corpus-gaps.md decision 1).
package main

import (
	"fmt"
	"os"
	"strings"
)

type recorder struct{ calls []string }

func (r *recorder) note(s string) string {
	r.calls = append(r.calls, s)
	return s
}

func isX(s string) bool { return s == "x" }

func hasDot(s string) bool { return strings.Contains(s, ".") }

// a package-level initializer with a temporary in an && operand
var inTest = len(os.Args) > 0 && strings.HasSuffix(strings.TrimSuffix(os.Args[0], ".exe"), ".test")

var long = len(strings.Repeat("ab", 3)+"c") > 4

func classify(m []string) string {
	if len(m) < 2 {
		return "short"
	} else if isX(strings.TrimPrefix(m[1], ".")) || m[1] == "" {
		return "x"
	} else if n := len(m); n > 2 && hasDot(m[n-1][1:]) {
		return "dot"
	}
	return "other"
}

func prefixLen(p, q string) int {
	n := 0
	for n < len(p) && n < len(q) && strings.HasPrefix(q[n:], p[n:n+1]) {
		n++
	}
	return n
}

func skipSpaces(s string) int {
	i := 0
	for ; i < len(s) && strings.TrimSpace(s[i:i+1]) == ""; i++ {
		if s[i] == '\t' {
			continue
		}
	}
	return i
}

func kind(s string) string {
	switch t := strings.TrimSpace(s); strings.ToUpper(t[:1]) {
	case "A":
		return "a-word"
	}
	return "word"
}

func main() {
	fmt.Println(inTest, long)
	fmt.Println(classify([]string{"a"}), classify([]string{"a", ".x"}), classify([]string{"a", "b", "c.d"}), classify([]string{"a", "b", "cd"}))
	fmt.Println(prefixLen("abcd", "abxd"), prefixLen("", "x"))
	fmt.Println(skipSpaces("  \t x"), skipSpaces("x"))
	fmt.Println(kind(" apple "), kind("pear"))

	// short-circuit evaluation: the right operand runs only when Go runs it
	r := &recorder{}
	words := []string{"", "go", "gbc"}
	for _, w := range words {
		if w != "" && strings.HasPrefix(r.note(w+"!"), "g") {
			fmt.Println("g-word", w)
		}
		if w == "" || hasDot(r.note(w+"?")[1:]) {
			fmt.Println("empty or dotted", w)
		}
	}
	fmt.Println(r.calls)

	// nested operands and a negation
	path, other := "/users/list", "/USERS/x"
	n := 6
	if len(path) >= n && (n == 0 || strings.EqualFold(path[1:n], other[1:n])) {
		fmt.Println("same prefix")
	}
	ok := len(path) > 1 && !strings.HasSuffix(path[1:], "/")
	fmt.Println(ok)

	// a local var block keeps its statement-level temporaries
	var (
		six = strings.HasPrefix(fmt.Sprint(n), "6")
		one = 1
	)
	fmt.Println(six, one)
}
