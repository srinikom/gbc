package shapes

import "testing"

func wantInt(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", what, got, want)
	}
}

func TestArea(t *testing.T) {
	wantInt(t, "area", Rect{2, 3}.Area(), 6)
}

func TestPerimeter(t *testing.T) {
	wantInt(t, "rectangle", Rect{2, 3}.Perimeter(), 10)
	wantInt(t, "square", Rect{2, 2}.Perimeter(), 8)
}

func TestLong(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	t.Log("long test ran")
}
