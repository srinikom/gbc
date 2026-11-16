// gocompat
package main

// fmt %T, * widths and precisions, the space flag and # (M22,
// docs/design/0024-go-compat-gaps.md decisions 2 and 3), with constant and
// run-time formats; the output is Go's.

import (
	"errors"
	"fmt"
)

type P struct {
	X int
	S string
}

type Pair[A any, B any] struct {
	a A
	b B
}

type Shape interface{ Area() int }

type Sq struct{ n int }

func (s Sq) Area() int { return s.n * s.n }

type Celsius float64
type ID uint8

func main() {
	p := P{1, "a"}
	var sh Shape = &Sq{2}
	var a any = 7
	var e error = errors.New("x")
	m := map[string]int{"a": 1}
	xs := []int{1, 2}
	arr := [2]bool{true, false}
	bp := &P{2, "b"}
	pr := Pair[int, string]{1, "a"}
	pp := Pair[P, []int]{P{3, "c"}, nil}
	var c Celsius = 1.5
	var id ID = 3
	fmt.Printf("%T|%T|%T|%T|%T|%T\n", 1, "s", 2.5, true, 'r', byte(1))
	fmt.Printf("%T|%T|%T|%T|%T\n", p, bp, xs, arr, m)
	fmt.Printf("%T|%T|%T|%T\n", pr, pp, c, id)
	fmt.Printf("%T|%T|%T\n", sh, a, e != nil)
	fmt.Printf("[%10T][%-6T]\n", 1, "s")

	fmt.Printf("[%*d][%-*d][%.*f][%*.*f][%*s]\n", 5, 42, 5, 42, 2, 3.14159, 8, 3, 2.71828, -6, "ab")
	fmt.Printf("[%0*d][%*d]\n", 6, -42, int64(4), 7)

	fmt.Printf("[% d][% d][%+ d][% 5d][% 05d][% x][% X]\n", 5, -5, 5, 5, 5, "hi", []byte("ok"))
	fmt.Printf("[% f][% .2f][% g][% v][% e]\n", 1.5, -1.5, 2.0, 3, 1e6)
	fmt.Printf("[%#x][%#X][%#o][%#o][%#b][%#08x][%#x][%# x][% #X]\n", 255, 255, 8, 0, 5, 255, "hi", "hi", "hi")
	fmt.Printf("[%#q][%#q][%q][%+q][%#U][%U][%#U][%#14U]\n", "back", "tab\there`", "ä", "ä", 'x', 0x1F600, 0x263A, 'y')
	fmt.Printf("[%#f][%#.0f][%#g][%#g][%#.3g][%#e]\n", 1.0, 2.0, 1.5, 123456789.0, 1.0, 3.0)
	fmt.Printf("[%.3d][%8.3d][%-8.3x][%.0d][%5.0d][%08.3d]\n", 7, -7, 255, 0, 0, 5)
	fmt.Printf("[%05s][%-05d][%05q][%05c][%06x][%5t][%.2s][%.1q]\n", "ab", 3, "a", 'x', "hi", true, "héllo", "日本")
	fmt.Printf("[%c][%q][%x][%X][%o][%b]\n", 'é', 'é', -255, 255, -8, 5)
	fmt.Printf("[%+.2e][%08.3f][%-8.2f][%+d][%+v]\n", 12345.678, -3.14159, 2.5, 3, 4)

	f := "%T %*d|%.*f|%#x|% d|%#q|%#U\n"
	fmt.Printf(f, p, 4, 9, 1, 2.25, 255, 3, "q", 'z')
	g := "[%*d][%.*d][%*d][%.*f]\n"
	fmt.Printf(g, "x", 1, "y", 2, 2000000, 3, -1, 1.5)
	fmt.Printf(g, uint8(3), 1, int32(-4), 2, -3, 3, 1, 9.99)
	h := "%T %T %T %*d %d\n"
	fmt.Printf(h, a, sh, xs, 3)
	fmt.Printf("%s\n", fmt.Sprintf(f, pr, -4, 9, 0, 2.0, 16, -3, "a`b", 0x1F600))
}
