package main

// f(g()) with parameters the translator would otherwise borrow: they stay
// owned, since the results of g are temporaries of the call
// (docs/design/0024-go-compat-gaps.md).

import (
	"fmt"
	"strings"
)

type Point struct {
	X, Y int
	Tag  string
}

func origin() (Point, string) { return Point{0, 0, "o"}, "origin" }
func names() (string, string) { return "ada", "lovelace" }

func describe(p Point, label string) string {
	return fmt.Sprintf("%s=(%d,%d,%s)", label, p.X, p.Y, p.Tag)
}

func full(first, last string) string { return strings.ToUpper(first[:1]) + first[1:] + " " + last }

type Book struct{ shelf []string }

func (b *Book) add(first, last string) { b.shelf = append(b.shelf, first+" "+last) }

func count(xs ...string) int { return len(xs) }

func main() {
	fmt.Println(describe(origin()))
	fmt.Println(full(names()))
	fmt.Println(full("grace", "hopper"))
	var b Book
	b.add(names())
	fmt.Println(b.shelf, count(names()))
}
