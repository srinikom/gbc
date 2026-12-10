//go:build gbc

package main

// case Counter (an interface with a mutating method) over a mut[any]
// binds a mut[Counter], an exclusive borrow of the dynamic value
// (maintenance 2026-12-10; run fixture any_iface_mut_case): while it is
// used, the subject cannot be lent again or read, and the lent value
// cannot be written or replaced. The mutability and lifetime rejections
// are in any_iface_mut_case_types.go.

type Counter interface {
	Inc(mut)
	Get() int
}

type K struct{ N int }

func (k mut[K]) Inc()     { k.N++ }
func (k ref[K]) Get() int { return k.N }

func alias(x mut[any], y ref[any]) {}

func lendAgain(x mut[any]) {
	switch v := x.(type) {
	case Counter:
		alias(x, x) // ERROR borrow "cannot borrow *x as mutable more than once at a time" // ERROR borrow "cannot borrow *x as shared because it is also borrowed as mutable"
		v.Inc()
	}
}

// the assertion's binding is used after the subject is lent again
func readSubject(x mut[any]) {
	c := x.(Counter)
	alias(x, nil) // ERROR borrow "cannot borrow *x as mutable more than once at a time"
	c.Inc()
}

func main() {
	k := K{1}
	var x mut[any] = mut(k)
	switch v := x.(type) {
	case Counter:
		k.N = 5 // ERROR borrow "cannot assign to k.N because it is borrowed"
		v.Inc()
	}
	var a any = &K{2}
	switch v := mut(a).(type) {
	case Counter:
		a = nil // ERROR borrow "cannot assign to a because it is borrowed"
		v.Inc()
	}
	lendAgain(mut(k))
	readSubject(mut(k))
}
