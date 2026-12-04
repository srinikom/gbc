// Package shapes is the M52 T4 fixture's library: gbc test and go test
// must report the same results for it (TestGbcTest).
package shapes

// Rect is a rectangle.
type Rect struct{ W, H int }

// Area returns the rectangle's area.
func (r Rect) Area() int { return r.W * r.H }

// Perimeter returns the rectangle's perimeter; it is wrong for squares,
// so that a test fails.
func (r Rect) Perimeter() int {
	if r.W == r.H {
		return 3 * r.W
	}
	return 2 * (r.W + r.H)
}

func scale(r Rect, k int) Rect { return Rect{r.W * k, r.H * k} }
