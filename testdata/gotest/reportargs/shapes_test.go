package shapes

import "testing"

// Slices, maps, arrays and structs passed to testing's reporting
// methods are formatted as Go formats them and stay usable after the
// call (M52 T13).

func TestLog(t *testing.T) {
	xs := []int{1, 2, 3}
	m := map[string]int{"a": 1, "b": 2}
	p := Point{1, 2, "p"}
	g := Grid{{1, 2}, {3, 4}}
	t.Log(xs, m, p, g)
	t.Logf("xs=%v len=%d m=%v p=%+v g=%v", xs, len(xs), m, p, g)
	xs = append(xs, 4)
	p.X++
	t.Log("after:", xs, p.X, p)
}

func TestError(t *testing.T) {
	want := []string{"a", "b"}
	got := []string{"a", "c"}
	t.Error("mismatch:", got, want)
	t.Errorf("got %q, want %q", got, want)
	if len(got) != 2 || want[1] != "b" {
		t.Fatal("values changed")
	}
}

func TestSkip(t *testing.T) {
	p := Point{Name: "skipped"}
	t.Skip("skipping", p)
}

func TestFatal(t *testing.T) {
	pts := []Point{{1, 1, "a"}, {2, 2, "b"}}
	t.Fatalf("points %v", pts)
}

func TestSub(t *testing.T) {
	for _, tc := range []Point{{1, 0, "one"}, {2, 0, "two"}} {
		t.Run(tc.Name, func(t *testing.T) {
			t.Logf("case %+v", tc)
		})
	}
}
