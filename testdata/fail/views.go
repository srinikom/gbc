package main

import "fmt"

// Borrow, lifetime and mutability errors for slice views
// (docs/design/0003-slice-views.md).

func local() view[int] {
	s := []int{1}
	return s[:] // ERROR lifetime "cannot return a reference to local variable s"
}

func owned(s []int) view[int] {
	return s[:] // ERROR lifetime "parameter s is owned by this function"
}

func readOnly(v view[int]) {
	v[0] = 1 // ERROR mutability "cannot assign to v[_]: v is a shared view"
}

func viaRef(s ref[[]int]) {
	m := mut(s[:]) // ERROR mutability "behind a shared reference"
	m[0] = 1
}

func growth() {
	s := []int{1, 2, 3}
	v := s[1:]
	s = append(s, 4) // ERROR borrow "cannot assign to s because it is borrowed"
	fmt.Println(v)
}

func writeWhileViewed() {
	s := []int{1, 2, 3}
	v := s[:]
	s[0] = 9 // ERROR borrow "cannot assign to s[_] because it is borrowed"
	fmt.Println(v[0])
}

func readWhileMut() {
	s := []int{1, 2, 3}
	m := mut(s[1:])
	fmt.Println(s[0]) // ERROR borrow "cannot use s[_] because it is mutably borrowed"
	m[0] = 1
}

func twoMutViews() {
	s := []int{1, 2, 3, 4}
	a := mut(s[:2])
	b := mut(s[2:]) // ERROR borrow "cannot borrow s as mutable more than once"
	a[0] = b[0]
}

func moveWhileViewed() {
	s := []int{1, 2}
	v := s[:]
	t := s // ERROR borrow "cannot move out of s because it is borrowed"
	fmt.Println(v, t)
}

func outlives() {
	var w view[int]
	{
		t := []int{1}
		w = t[:] // ERROR lifetime "t does not live long enough"
	}
	fmt.Println(w)
}

func temporary() {
	v := make([]int, 3)[1:] // ERROR lifetime "temporary value dropped while borrowed"
	fmt.Println(v)
}

func selfCopy() {
	s := []int{1, 2, 3}
	copy(s, s[1:]) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
}

func mutOfShared(v view[int]) {
	m := mut(v[1:]) // ERROR mutability "cannot borrow elements of v as mutable: v is a shared view"
	m[0] = 1
}

func moveOut(v view[string]) string {
	return v[0] // ERROR move "cannot move out of v[_], which is behind a view"
}

func mutviewMoved(m mutview[int]) {
	n := m
	m[0] = 1 // ERROR move "use of moved value: m"
	n[0] = 2
}

func takeShared(v view[string]) string {
	return take(v[0]) // ERROR mutability "cannot take v[_]: v is a shared view"
}

type H struct{ S []int }

func half(m mutview[int]) mutview[int] { return mut(m[:1]) }

func getv(s mut[[]int]) view[int] { return s[:] }

func deferred() {
	s := []int{1}
	defer readOnly(s[:])
	s = append(s, 2) // ERROR borrow "cannot assign to s because it is borrowed"
}

func returnedReborrow(m mutview[int]) {
	h := half(m)
	m[0] = 1 // ERROR borrow "cannot assign to m[_] because it is borrowed"
	h[0] = 2
}

func viewInsideBox() {
	b := &H{S: []int{1}}
	v := b.S[:]
	b = nil // ERROR borrow "cannot assign to b because it is borrowed"
	fmt.Println(v)
}

func viewThroughCall() {
	x := []int{1}
	v := getv(mut(x))
	x = append(x, 1) // ERROR borrow "cannot assign to x because it is borrowed"
	fmt.Println(v)
}

func copiedView() {
	s := []int{1}
	v := s[:]
	v2 := v
	m := mut(s[:]) // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	m[0] = 1
	fmt.Println(v2)
}

func appendWhileRanging() {
	s := []int{1, 2}
	for _, x := range s[:] {
		s = append(s, x) // ERROR borrow "cannot assign to s because it is borrowed"
	}
}

func reassignedViewKeepsSource() {
	s := []int{1, 2, 3}
	other := []int{4}
	m := mut(s[:])
	w := mut(m[1:])
	m = mut(other[:]) // ok: kills the loan on *m, w still borrows s
	m[0] = 0
	s = append(s, 1) // ERROR borrow "cannot assign to s because it is borrowed"
	w[0] = 1
}

func shrinkingWindow(m mutview[int]) {
	for len(m) > 1 {
		m = mut(m[1:]) // ok: reborrow through m, then overwrite m
		m[0] = 1
	}
}

func main() {}
