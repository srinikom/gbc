// gocompat

package main

// Writing through a pointer parameter to a library value type (*q = v
// with q *time.Duration, *image.Rectangle): GBC lends the value
// (mut[time.Duration]) and Go's * is the dereference (maintenance fix
// of 2026-12-10; the translator used to add a second one).

import (
	"fmt"
	"image"
	"time"
)

func set(q *time.Duration, t *time.Time) {
	*q = 5 * time.Second
	*t = t.Add(*q)
}

func clip(r *image.Rectangle, sp *image.Point, b image.Rectangle) {
	orig := r.Min
	*r = r.Intersect(b)
	sp.X += r.Min.X - orig.X
	*sp = sp.Add(image.Pt(0, r.Min.Y-orig.Y))
}

func main() {
	var d time.Duration
	t := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	set(&d, &t)
	fmt.Println(d, t.Format(time.RFC3339))
	r := image.Rect(-2, -3, 5, 5)
	sp := image.Pt(10, 10)
	clip(&r, &sp, image.Rect(0, 0, 3, 3))
	fmt.Println(r, sp)
}
