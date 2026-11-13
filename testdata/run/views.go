package main

// Slice views (docs/design/0003-slice-views.md): borrowed windows into
// slices and arrays. Built with the leak check: views never allocate or
// free; clone/copy own their results.

import "fmt"

type Point struct{ X, Y int }

type File struct{ Name string }

func (f mut[File]) Drop() { fmt.Println("close", f.Name) }

func sum(v view[int]) int {
	t := 0
	for _, x := range v {
		t += x
	}
	return t
}

func fill(m mutview[int], x int) {
	for i := range m {
		m[i] = x
	}
}

func tail(v view[int]) view[int] { return v[1:] }

func firstHalf(m mutview[int]) mutview[int] { return mut(m[:len(m)/2]) }

func fromRef(s ref[[]int]) view[int] { return s[1:] }

// Binary search over a sorted view, narrowing by re-slicing.
func search(v view[int], x int) bool {
	for len(v) > 0 {
		mid := len(v) / 2
		if v[mid] == x {
			return true
		}
		if v[mid] < x {
			v = v[mid+1:]
		} else {
			v = v[:mid]
		}
	}
	return false
}

// Top-down merge sort: sorts m using buf (same length) as scratch space.
func mergeSort(m mutview[int], buf mutview[int]) {
	n := len(m)
	if n < 2 {
		return
	}
	mid := n / 2
	mergeSort(mut(m[:mid]), mut(buf[:mid]))
	mergeSort(mut(m[mid:]), mut(buf[mid:]))
	i, j, k := 0, mid, 0
	for i < mid && j < n {
		if m[i] <= m[j] {
			buf[k] = m[i]
			i++
		} else {
			buf[k] = m[j]
			j++
		}
		k++
	}
	for i < mid {
		buf[k] = m[i]
		i++
		k++
	}
	for j < n {
		buf[k] = m[j]
		j++
		k++
	}
	copy(m, buf)
}

func longest(v view[string]) string {
	best := ""
	for _, i := range []int{0, 1, 2} {
		if i < len(v) && len(v[i]) > len(best) {
			best = clone(v[i])
		}
	}
	return best
}

func shiftX(m mutview[Point], dx int) {
	for i := range m {
		m[i].X += dx
	}
}

func bump(p mut[int]) { *p += 100 }

func main() {
	s := []int{1, 2, 3, 4}
	fmt.Println(sum(s[1:3]), sum(s[:]), sum(s[4:]))
	fill(mut(s[2:]), 0)
	fmt.Println(s, tail(s[:]), tail(tail(s[:])))
	fmt.Println(fromRef(&s), sum(&s))

	// views of views; len, indexing
	v := s[1:]
	w := v[1:2]
	fmt.Println(len(v), len(w), v[0], w[0])

	// mutview reborrowed implicitly across calls
	m := mut(s[:])
	fill(m, 9)
	m[0] = 1
	fill(firstHalf(m), 5)
	h := firstHalf(m)
	h[1] = 6
	bump(mut(m[3]))
	fmt.Println(s)

	// clone gives an owned slice; copy copies min(len) elements
	part := clone(s[1:3])
	part = append(part, 42)
	n := copy(mut(s[:]), part)
	fmt.Println(n, part, s)
	n = copy(s, part[2:]) // Go style: a slice destination is borrowed mutably
	fmt.Println(n, s)

	// arrays
	arr := [6]int{9, 3, 7, 1, 8, 2}
	buf := make([]int, 6)
	mergeSort(mut(arr[:]), mut(buf[:]))
	fmt.Println(arr, search(arr[:], 7), search(arr[:], 4), search(arr[2:4], 3))

	// strings: copy clones elements and destroys the overwritten ones
	words := []string{"alpha", "be", "gamma", "pi"}
	fmt.Println(longest(words[1:]), longest(words[:0]))
	src := []string{"x", "y"}
	copy(mut(words[2:]), src)
	fmt.Println(words, src, clone(words[:2]))

	// struct elements, field access through a mutview
	pts := []Point{{1, 2}, {3, 4}, {5, 6}}
	shiftX(mut(pts[1:]), 10)
	pv := pts[:]
	fmt.Println(pts, pv[2].X, pv[1:])
	fmt.Printf("%v %d\n", pts[:1], len(pts[1:]))

	// take through a mutview, element borrows through views
	ws := mut(words[:])
	t := take(ws[0])
	fmt.Println(t, words)
	r := &words[1]
	fmt.Println(*r)

	// views of Drop-type elements: borrowing never destroys anything
	files := []File{{"a"}, {"b"}, {"c"}}
	fv := files[1:]
	fmt.Println(len(fv), fv[0].Name)
	for i := range fv {
		fmt.Println("visit", fv[i].Name)
	}
	fmt.Println("end")
}
