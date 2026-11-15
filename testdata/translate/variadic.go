package main

import (
	"fmt"
	"strings"
)

// Variadic functions: read-only parameters stay ...T (GBC views); a
// parameter the body keeps becomes an owned []T.

type Logger struct{ lines []string }

func (l *Logger) Logf(format string, args ...any) {
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func joinUpper(sep string, parts ...string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += strings.ToUpper(p)
	}
	return out
}

func collect(xs ...int) []int {
	xs = append(xs, len(xs))
	return xs
}

func main() {
	var l Logger
	l.Logf("%d+%d", 1, 2)
	l.Logf("%s", "x")
	words := []string{"a", "b"}
	fmt.Println(joinUpper("-", words...), joinUpper(",", "c", "d"))
	fmt.Println(collect(1, 2), l.lines)
}
