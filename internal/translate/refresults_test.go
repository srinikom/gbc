package translate

import (
	"strings"
	"testing"
)

// TestNarrow: a function returning parts of some of its slice or pointer
// parameters keeps an elided signature until a call site fails to check;
// narrowing then names a lifetime on exactly the parameters the returned
// values come from (docs/design/0025-translator-lifetimes.md decision 3).
func TestNarrow(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"elided", `
func tail(xs []int) []int { return xs[1:] }
func main() {
	xs := []int{1, 2, 3}
	fmt.Println(tail(xs))
}`, "func tail(xs view[int]) view[int]"},
		{"first and third", `
func pick(a, b, c []int, first bool) []int {
	if first {
		return a[1:]
	}
	r := c[:1]
	return r
}
func main() {
	a, b, c := []int{1, 2}, []int{3}, []int{4, 5}
	r := pick(a, b, c, false)
	b[0] = 9
	fmt.Println(r, b)
}`, "func pick[d lifetime](a view[int, d], b view[int], c view[int, d], first bool) view[int, d]"},
		{"pointer into the second", `
type P struct{ x, y int }
func pt(n []int, p *P) *int {
	if len(n) > 0 {
		return &p.x
	}
	return &p.y
}
func main() {
	n := []int{1}
	p := P{1, 2}
	r := pt(n, &p)
	n[0] = 5
	fmt.Println(*r, n)
}`, "func pt[a lifetime](n view[int], p ref[P, a]) ref[int, a]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "package main\n\nimport \"fmt\"\n" + c.src + "\n"
			res, err := TranslateSources([]string{"m.go"}, map[string][]byte{"m.go": []byte(src)}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed:\n%s", diagList(res.Errors))
			}
			out := string(res.Files["m.go"])
			if !strings.Contains(out, c.want) {
				t.Errorf("want %q in:\n%s", c.want, out)
			}
		})
	}
}
