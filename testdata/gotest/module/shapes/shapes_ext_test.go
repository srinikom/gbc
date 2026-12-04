package shapes_test

import (
	"testing"

	"example.com/module/shapes"
)

func TestScale(t *testing.T) {
	r := shapes.Scale(shapes.Rect{W: 1, H: 2}, 3)
	if r.Area() != 18 {
		t.Fatalf("scaled area %d", r.Area())
	}
}
