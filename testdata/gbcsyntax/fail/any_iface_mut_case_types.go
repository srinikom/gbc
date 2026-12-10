//go:build gbc

package main

// case Counter over a ref[any] binds a ref[Counter]: its mutating method
// cannot be called; over a mut[any] the mut[Counter] binding is a borrow
// and cannot become an owned Counter or reach a goroutine (maintenance
// 2026-12-10; run fixture any_iface_mut_case).

type Counter interface {
	Inc(mut)
	Get() int
}

type K struct{ N int }

func (k mut[K]) Inc()     { k.N++ }
func (k ref[K]) Get() int { return k.N }

func shared(x ref[any]) {
	switch v := x.(type) {
	case Counter:
		v.Inc() // ERROR mutability "cannot call mutating method Counter.Inc through a shared reference v"
	}
}

func sharedAssert(x ref[any]) {
	x.(Counter).Inc() // ERROR mutability "cannot call mutating method Counter.Inc through a shared reference"
}

func spawn(x mut[any]) {
	switch v := x.(type) {
	case Counter:
		go func() { v.Inc() }() // ERROR lifetime "owning closure cannot capture v (type mut[Counter])"
	}
}

func main() {
	k := K{1}
	shared(&k)
	sharedAssert(&k)
	spawn(mut(k))
}
