//go:build gbc

package main

// Thread-safe owning closures *func(sync, ...)
// (docs/design/0078-os-net-http-slog-coverage.md decision 3 (C), the
// owning form of 0048 decision 3): made from an owning function literal
// whose captures are moved in and only read, all thread-safe, or from a
// named function. Calling one is a shared use, so a value stored in a
// struct field, an interface (a defined type with a ref-receiver
// method, as http.HandlerFunc) or an arc is called from several
// goroutines at once. It lends a borrowing func(sync, ...) and forgets
// its thread safety as a *func(...). The captured Res is destroyed once,
// with the closure's last owner, on the normal path, after a recovered
// panic in a call and at an early return (leak check).

import (
	"fmt"
	"sync"
	"sync/atomic"
)

type Res struct{ name string }

func (r mut[Res]) Drop() { fmt.Println("drop", r.name) }

type Server interface {
	Serve(n int) int
}

type double struct{}

func (d ref[double]) Serve(n int) int { return 2 * n }

// ServeFunc is a thread-safe owning closure with a shared method: it
// implements Server.
type ServeFunc *func(sync, n int) int

func (f ref[ServeFunc]) Serve(n int) int { return (*f)(n) }

type route struct {
	name string
	f    *func(sync, n int) int
}

func plus1(n int) int { return n + 1 }

// logging wraps next, counting its calls in an atomic shared with the
// caller.
func logging(hits arc[atomic.Int64], next Server) Server {
	return new(ServeFunc(&func(n int) int {
		hits.Add(1)
		return next.Serve(n)
	}))
}

// parallel calls work from n goroutines.
func parallel(n int, work func(sync, i int) int) int {
	var total atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Go(func() {
			total.Add(int64(work(i)))
		})
	}
	wg.Wait()
	return int(total.Load())
}

func early(stop bool) int {
	r := Res{"early"}
	f := ServeFunc(&func(n int) int { return n + len(r.name) })
	if stop {
		return 0
	}
	return f.Serve(1)
}

func main() {
	var a0 atomic.Int64
	hits := arc(a0)
	var h Server = logging(clone(hits), new(double{}))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			_ = h.Serve(i)
		})
	}
	wg.Wait()
	fmt.Println("hits", hits.Load(), "serve", h.Serve(5))

	// a field, called directly and lent as a func(sync, ...)
	res := Res{"captured"}
	base := 100
	rt := route{name: "r", f: &func(n int) int { return n + base + len(res.name) }}
	fmt.Println(rt.name, rt.f(1), parallel(4, rt.f))

	// a named function in an arc, called by goroutines
	var g *func(sync, n int) int = plus1
	shared := arc(g)
	var m sync.WaitGroup
	var sum atomic.Int64
	for i := 0; i < 4; i++ {
		m.Go(func() {
			sum.Add(int64((*shared)(i)))
		})
	}
	m.Wait()
	fmt.Println("sum", sum.Load())

	// forgetting: a plain owning closure, called exclusively
	var plain *func(n int) int = rt.f
	fmt.Println("plain", plain(2))

	// a panic in a call, recovered; the closure stays usable
	p := ServeFunc(&func(n int) int {
		if n < 0 {
			panic("negative")
		}
		return n
	})
	func() {
		defer func() { fmt.Println("recovered", recover()) }()
		p.Serve(-1)
	}()
	fmt.Println("after", p.Serve(3))
	fmt.Println(early(true), early(false))
}

// The equivalent Go program (a func value is shared by the goroutines):
//
//	package main
//
//	import (
//		"fmt"
//		"sync"
//		"sync/atomic"
//	)
//
//	type Res struct{ name string }
//
//	type Server interface {
//		Serve(n int) int
//	}
//
//	type double struct{}
//
//	func (d *double) Serve(n int) int { return 2 * n }
//
//	type ServeFunc func(n int) int
//
//	func (f ServeFunc) Serve(n int) int { return f(n) }
//
//	type route struct {
//		name string
//		f    func(n int) int
//	}
//
//	func plus1(n int) int { return n + 1 }
//
//	func logging(hits *atomic.Int64, next Server) Server {
//		return ServeFunc(func(n int) int {
//			hits.Add(1)
//			return next.Serve(n)
//		})
//	}
//
//	func parallel(n int, work func(i int) int) int {
//		var total atomic.Int64
//		var wg sync.WaitGroup
//		for i := 0; i < n; i++ {
//			wg.Go(func() {
//				total.Add(int64(work(i)))
//			})
//		}
//		wg.Wait()
//		return int(total.Load())
//	}
//
//	func early(stop bool) int {
//		r := Res{"early"}
//		f := ServeFunc(func(n int) int { return n + len(r.name) })
//		if stop {
//			fmt.Println("drop early")
//			return 0
//		}
//		v := f.Serve(1)
//		fmt.Println("drop early")
//		return v
//	}
//
//	func main() {
//		hits := new(atomic.Int64)
//		var h Server = logging(hits, &double{})
//		var wg sync.WaitGroup
//		for i := 0; i < 8; i++ {
//			wg.Go(func() {
//				_ = h.Serve(i)
//			})
//		}
//		wg.Wait()
//		fmt.Println("hits", hits.Load(), "serve", h.Serve(5))
//
//		res := Res{"captured"}
//		base := 100
//		rt := route{name: "r", f: func(n int) int { return n + base + len(res.name) }}
//		fmt.Println(rt.name, rt.f(1), parallel(4, rt.f))
//
//		var g func(n int) int = plus1
//		var m sync.WaitGroup
//		var sum atomic.Int64
//		for i := 0; i < 4; i++ {
//			m.Go(func() {
//				sum.Add(int64(g(i)))
//			})
//		}
//		m.Wait()
//		fmt.Println("sum", sum.Load())
//
//		var plain func(n int) int = rt.f
//		fmt.Println("plain", plain(2))
//
//		p := ServeFunc(func(n int) int {
//			if n < 0 {
//				panic("negative")
//			}
//			return n
//		})
//		func() {
//			defer func() { fmt.Println("recovered", recover()) }()
//			p.Serve(-1)
//		}()
//		fmt.Println("after", p.Serve(3))
//		fmt.Println(early(true), early(false))
//		fmt.Println("drop captured")
//	}
