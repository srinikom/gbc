package main

import "fmt"

// Borrow, lifetime and mutability errors for slice views
// (docs/design/0003-slice-views.md). A view returned from or stored
// past its local slice, and a reassigned mutable view:
// gbcsyntax/fail/views_gbc.go. A view declared before it is assigned
// (M60, 0047): declaredView.

//gbc:param s=own
//gbc:result borrows(s)
func owned(s []int) []int {
	return s[:] // ERROR lifetime "parameter s is owned by this function"
}

//gbc:param v=view
func readOnly(v []int) {
	v[0] = 1 // ERROR mutability "cannot assign to v[_]: v is a shared view"
}

//gbc:param s=ref
func viaRef(s *[]int) {
	m := (*s)[:] // ERROR mutability "behind a shared reference"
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
	m := s[1:]
	fmt.Println(s[0]) // ERROR borrow "cannot use s[_] because it is mutably borrowed"
	m[0] = 1
}

func twoMutViews() {
	s := []int{1, 2, 3, 4}
	a := s[:2]
	b := s[2:] // ERROR borrow "cannot borrow s as mutable more than once"
	a[0] = b[0]
	b[0] = 1
}

func moveWhileViewed() {
	s := []int{1, 2}
	v := s[:]
	//gbc:move
	t := s // ERROR borrow "cannot move out of s because it is borrowed"
	fmt.Println(v, t)
}

func temporary() {
	v := make([]int, 3)[1:] // ERROR lifetime "temporary value dropped while borrowed"
	fmt.Println(v)
}

func selfCopy() {
	s := []int{1, 2, 3}
	copy(s, s[1:]) // ERROR borrow "cannot borrow s as shared because it is also borrowed as mutable"
}

//gbc:param v=view
func mutOfShared(v []int) {
	m := v[1:] // ERROR mutability "cannot borrow elements of v as mutable: v is a shared view"
	m[0] = 1
}

//gbc:param v=view
func moveOut(v []string) string {
	//gbc:move
	return v[0] // ERROR move "cannot move out of v[_], which is behind a view"
}

//gbc:param m=mutview
func mutviewMoved(m []int) {
	//gbc:move
	n := m
	m[0] = 1 // ERROR move "use of moved value: m"
	n[0] = 2
}

//gbc:param v=view
func takeShared(v []string) string {
	//gbc:take
	return v[0] // ERROR mutability "cannot take v[_]: v is a shared view"
}

type H struct{ S []int }

//gbc:param m=mutview
//gbc:result borrows(m)
func half(m []int) []int { return m[:1] }

//gbc:param s=mutview
//gbc:result borrows(s)
func getv(s []int) []int { return s[:] }

func deferred() {
	s := []int{1}
	defer readOnly(s[:])
	s = append(s, 2) // ERROR borrow "cannot assign to s because it is borrowed"
}

//gbc:param m=mutview
func returnedReborrow(m []int) {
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
	v := getv(x)
	x = append(x, 1) // ERROR borrow "cannot assign to x because it is borrowed"
	fmt.Println(v)
}

func copiedView() {
	s := []int{1}
	v := s[:]
	v2 := v
	m := s[:] // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	m[0] = 1
	fmt.Println(v2)
}

func appendWhileRanging() {
	s := []int{1, 2}
	for _, x := range s[:] {
		s = append(s, x) // ERROR borrow "cannot assign to s because it is borrowed"
	}
}

//gbc:param m=mutview
func shrinkingWindow(m []int) {
	for len(m) > 1 {
		m = m[1:] // ok: reborrow through m, then overwrite m
		m[0] = 1
	}
}

func declaredView() {
	var w []int
	{
		t := []int{1}
		w = t[:] // ERROR lifetime "t does not live long enough"
	}
	fmt.Println(w)
}

func main() {}
