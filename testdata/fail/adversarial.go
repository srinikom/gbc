package main

// Soundness regression cases: each would cause a use-after-free or aliasing
// violation if accepted. Cases with cells: gbcsyntax/fail/adversarial_gbc.go.

import "sync"

type N struct {
	V    int
	Next *N
}

type S struct{ A []int }

func (s *S) Reset() { s.A = nil }

//gbc:result borrows(s)
func (s *S) First() *int { return &s.A[0] }

func get(s []string) *string { return &s[0] }

//gbc:param b=mutview
//gbc:result borrows(a, b)
func pick(a *int, b []int) *int { return a }

func elem(xs []int) *int { return &xs[0] }

func boxFieldThenFree() {
	b := &N{V: 1}
	r := &b.V
	b = nil // ERROR borrow "cannot assign to b because it is borrowed"
	println(*r)
}

func returnedElemThenClear() {
	xs := []string{"a"}
	r := get(xs)
	xs = nil // ERROR borrow "cannot assign to xs because it is borrowed"
	println(*r)
}

func methodRefThenMutate() {
	s := S{A: []int{1}}
	f := s.First()
	s.Reset() // ERROR borrow "cannot borrow s as mutable because it is also borrowed as shared"
	println(*f)
}

func conservativeResult() {
	x := 1
	v := []int{1}
	r := pick(&x, v)
	v = append(v, 2) // ERROR borrow "cannot assign to v because it is borrowed"
	println(*r)
}

func reborrowThenGrow() {
	v := []int{1}
	m := &v
	r := elem(*m)
	*m = append(*m, 5) // ERROR borrow "cannot assign to *m because it is borrowed"
	println(*r)
}

func boxAliasAfterMove() {
	b := &N{V: 1}
	//gbc:move
	c := b
	b.V = 2 // ERROR move "cannot assign to b.V: b was moved"
	println(c.V)
}

//gbc:param p=ref
func mutThroughShared(p *[]int) {
	q := &(*p) // ERROR mutability "cannot borrow *p as mutable, as it is behind a shared reference"
	*q = append(*q, 1)
	println(len(*q))
}

func takeWhileBorrowed() {
	s := "a"
	r := &s
	//gbc:take
	t := s // ERROR borrow "cannot take s because it is borrowed"
	println(*r, t)
}

//gbc:param s=own
func consume(s S) {}

func moveWhileFieldBorrowed() {
	t := S{A: []int{1}}
	r := &t.A
	//gbc:move
	consume(t) // ERROR borrow "cannot move out of t because it is borrowed"
	println(len(*r))
}

func mutRefMovedThenUsed() {
	x := 1
	m := &x
	//gbc:move
	m2 := m
	*m = 2 // ERROR move "use of moved value: m"
	println(*m2)
}

func appendWhileElemBorrowed() {
	xs := []int{1, 2, 3}
	for i := range xs {
		r := &xs[i]
		xs = append(xs, *r) // ERROR borrow "cannot assign to xs because it is borrowed"
		println(*r)
	}
}

func nestedBoxFreed() {
	n := &N{Next: &N{V: 2}}
	r := &n.Next.V
	n.Next = nil // ERROR borrow "cannot assign to n.Next because it is borrowed"
	println(*r)
}

//gbc:param a=mut b=mut
func swapSame(a *int, b *int) {}

func aliasedMutArgs() {
	x := 1
	swapSame(&x, &x) // ERROR borrow "cannot borrow x as mutable more than once at a time"
}

// Per-field lifetimes (M55, 0049): a value stored through a method lands
// in the position of its lifetime, and a read of that position keeps it
// borrowed (more cases in gbcsyntax/fail/adversarial_gbc.go).

//gbc:borrows k v
type NEntry struct {
	key []byte //gbc:lifetime k
	val []byte //gbc:lifetime v
}

func NewNEntry(key, val []byte) *NEntry { return &NEntry{key: key, val: val} }

func (e *NEntry) Key() []byte { return e.key[:] }

func (e *NEntry) Val() []byte { return e.val[:] }

func (e *NEntry) SetVal(v []byte) { e.val = v }

func (e *NEntry) SetKey(k []byte) { e.key = k }

func namedSetVal() {
	keys := []byte("k")
	vals := []byte("v")
	other := []byte("o")
	e := NewNEntry(keys, vals)
	e.SetVal(other)
	v := e.Val()
	other[0] = 'w' // ERROR borrow "cannot assign to other[_] because it is borrowed"
	println(len(v))
}

func namedSetKey() {
	keys := []byte("k")
	vals := []byte("v")
	other := []byte("o")
	e := NewNEntry(keys, vals)
	e.SetKey(other)
	k := e.Key()
	other[0] = 'w' // ERROR borrow "cannot assign to other[_] because it is borrowed"
	println(len(k))
}

// Generic borrows (M59, 0045): an element of a generic //gbc:borrows
// iterator, or the result of a generic //gbc:result function, keeps its
// source alive and unchanged in the instance.

//gbc:borrows
type GIter[T any] struct {
	s []T
	i int
}

func NewGIter[T any](s []T) *GIter[T] { return &GIter[T]{s: s} }

func (it *GIter[T]) Next() *T {
	it.i++
	return &it.s[it.i-1]
}

//gbc:result borrows(x)
func gFirst[T any](x, y *T) *T { return x }

func genericElemThenGrow() {
	xs := []string{"a"}
	it := NewGIter(xs)
	e := it.Next()
	xs = append(xs, "b") // ERROR borrow "cannot assign to xs because it is borrowed"
	println(*e)
}

func genericResultThenFree() {
	s1, s2 := "a", "b"
	r := gFirst(&s1, &s2)
	s2 = "c"
	s1 = "d" // ERROR borrow "cannot assign to s1 because it is borrowed"
	println(*r)
}

// Map-entry borrows (M59, 0045): an entry returned by a //gbc:result
// function would dangle if the map could drop or replace it.

type MBox struct{ V int }

//gbc:result borrows(m)
func mEntry(m map[string]*MBox, k string) *MBox { return m[k] }

func entryThenDelete() {
	m := map[string]*MBox{"a": {1}}
	e := mEntry(m, "a")
	delete(m, "a") // ERROR borrow "cannot delete from map m because it is borrowed"
	println(e.V)
}

func entryThenOverwrite() {
	m := map[string]*MBox{"a": {1}}
	e := mEntry(m, "a")
	m["a"] = &MBox{2} // ERROR borrow "cannot insert into map m because it is borrowed"
	println(e.V)
}

// References declared before they are assigned (M60, 0047): the
// reference, or a deferred call holding it, must not outlive or survive
// the move of its referent.

func showN(n *N) { println(n.V) }

func declRefBlockScoped() {
	var r *int
	{
		x := 1
		r = &x // ERROR lifetime "x does not live long enough"
	}
	println(*r)
}

func declRefDeferredBlockScoped() {
	var r *N
	{
		n := N{V: 1}
		r = &n // ERROR lifetime "n does not live long enough"
		defer showN(r)
	}
}

func declRefDeferredMoved() {
	n := N{V: 1}
	var r *N
	r = &n
	defer showN(r)
	//gbc:move
	m := n // ERROR borrow "cannot move out of n because it is borrowed"
	println(m.V)
}

//gbc:result borrows(r)
func idRef(r *[]int) *[]int { return r }

func declRefLoopScoped() {
	var r *int
	for i := 0; i < 3; i++ {
		x := i
		r = &x // ERROR lifetime "x does not live long enough"
	}
	println(*r) // ERROR init "use of possibly uninitialized r"
}

func declRefThroughIdentity() {
	var out *[]int
	{
		v := []int{1}
		out = idRef(&v) // ERROR lifetime "v does not live long enough"
	}
	println(len(*out))
}

func declRefConditionalThenMove() {
	s := "abc"
	var r *string
	if len(s) > 1 {
		r = &s
	}
	//gbc:move
	t := s // ERROR borrow "cannot move out of s because it is borrowed"
	if len(t) > 0 {
		println(*r) // ERROR init "use of possibly uninitialized r"
	}
}

func declViewThenGrow() {
	xs := []int{1}
	var v []int
	v = xs[:]
	xs = append(xs, 2) // ERROR borrow "cannot assign to xs because it is borrowed"
	println(len(v))
}

// //gbc:locked helpers (M60, 0047 decision 5) use the caller's guard: a
// call captured by a closure or a goroutine written in the region still
// borrows it, so the region cannot unlock while the call may run later
// (it would touch the data unlocked).

type LStats struct {
	mu    sync.Mutex //gbc:guards total
	total int
}

//gbc:locked mu
func (s *LStats) addLocked(n int) { s.total += n }

func (s *LStats) lockedClosureAfterUnlock() {
	s.mu.Lock()
	f := func() { s.addLocked(1) }
	s.mu.Unlock() // ERROR borrow "cannot unlock s.mu while a reference into the data it guards is still used"
	f()
}

func (s *LStats) lockedGoroutineInRegion() {
	var wg sync.WaitGroup
	s.mu.Lock()
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.addLocked(1)
	}()
	s.mu.Unlock() // ERROR borrow "cannot unlock s.mu while a reference into the data it guards is still used"
	wg.Wait()
}

// Borrowing structs across functions (M68, 0052 decision 3): a struct
// returned by a function, or a buffer stored through a *S parameter,
// keeps the buffer borrowed for as long as the struct is used.

type advCursor struct {
	src []byte
	pos int
}

func advNew(src []byte) *advCursor { return &advCursor{src: src[1:]} }

func (c *advCursor) first() byte { return c.src[0] }

func advStore(c *advCursor, src []byte) { c.src = src[1:] }

func structResultThenFree() {
	buf := []byte{1, 2}
	c := advNew(buf)
	buf = []byte{3} // ERROR borrow "cannot assign to buf because it is borrowed"
	println(c.first(), len(buf))
}

func structParamStoreThenFree() {
	keep := []byte{1, 2}
	c := advNew(keep)
	{
		tmp := []byte{3, 4}
		advStore(c, tmp) // ERROR lifetime "tmp does not live long enough"
	}
	println(c.first())
}

// Scan destinations (M80 T2, 0076 decision 1 (A)): ...mut[any] lists.

//gbc:param v=mut
func advSet(v any) {
	switch d := v.(type) {
	case *int:
		*d = 1
	}
}

//gbc:param dest=mut
func advScan(dest ...any) {
	for i := range dest {
		advSet(dest[i])
	}
}

// replacing an element would leave the forwarding caller holding a
// borrow of advReplace's dead local
//
//gbc:param dest=mut
func advReplace(dest ...any) {
	var local int
	dest[0] = &local // ERROR mutability "cannot assign to dest[_]: the elements of a ...mut[any] list are the caller's borrows"
}

//gbc:param dest=mut
func advForward(dest ...any) {
	advReplace(dest...)
	advSet(dest[0])
}

func scanAliases() {
	var a int
	s := struct{ X, Y int }{}
	advScan(&a, &a)     // ERROR borrow "cannot borrow a as mutable more than once at a time"
	advScan(&s, &s.Y)   // ERROR borrow "cannot borrow s.Y as mutable more than once at a time"
	advForward(&a, &s.X)
}

// an any destination is lent itself and may be replaced (0076 decision
// 1 (A)): a borrow of its old value cannot be held across the call
func scanHeldAny() {
	var v any = "old"
	if old, ok := v.(string); ok {
		advScan(&v) // ERROR borrow "cannot borrow v as mutable because it is also borrowed as shared"
		println(len(old))
	}
}

func main() {}
