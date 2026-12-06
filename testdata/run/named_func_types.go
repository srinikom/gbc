// gocompat
// Named function types (docs/design/0063-translator-corpus-gaps-2.md
// decision 7): a Go defined function type becomes an owning closure
// type in GBC (type F *func(...)), so its values own their closures,
// may be nil and are kept by the callee: the options pattern
// (doublestar's GlobOption), a handler table (httprouter's Handle), an
// optional callback field (backoff's Notify), named functions and
// conversions.
package main

import (
	"errors"
	"fmt"
	"strings"
)

type glob struct {
	caseInsensitive bool
	limit           int
	prefix          string
}

type GlobOption func(*glob)

func WithCaseInsensitive() GlobOption {
	return func(g *glob) {
		g.caseInsensitive = true
	}
}

func WithLimit(n int) GlobOption {
	return func(g *glob) { g.limit = n }
}

func WithPrefix(p string) GlobOption {
	return func(g *glob) { g.prefix = p }
}

func newGlob(opts ...GlobOption) *glob {
	g := &glob{limit: -1}
	for _, opt := range opts {
		opt(g)
	}
	return g
}

type Handle func(path string, n int) string

type route struct {
	method string
	h      Handle
}

type Router struct {
	routes   []route
	notFound Handle
}

func (r *Router) Handle(method string, h Handle) {
	if h == nil {
		panic("nil handle")
	}
	r.routes = append(r.routes, route{method, h})
}

func (r *Router) Serve(method, path string, n int) string {
	for i := range r.routes {
		if r.routes[i].method == method {
			return r.routes[i].h(path, n)
		}
	}
	if r.notFound != nil {
		return r.notFound(path, n)
	}
	return "404 " + path
}

type Notify func(err error, attempt int)

type Retry struct {
	max    int
	notify Notify
}

func (r *Retry) Do(op func(int) error) error {
	var err error
	for i := 1; i <= r.max; i++ {
		if err = op(i); err == nil {
			return nil
		}
		if r.notify != nil {
			r.notify(err, i)
		}
	}
	return err
}

func shout(path string, n int) string { return strings.ToUpper(path) + strings.Repeat("!", n) }

type Op func(a, b int) int

func apply(f Op, a, b int) int { return f(a, b) }

func add(a, b int) int { return a + b }

func main() {
	g := newGlob(WithCaseInsensitive(), WithLimit(3), WithPrefix("src/"))
	fmt.Println(g.caseInsensitive, g.limit, g.prefix)
	g = newGlob()
	fmt.Println(g.caseInsensitive, g.limit, g.prefix == "")

	r := &Router{}
	r.Handle("GET", func(path string, n int) string { return "get " + path })
	r.Handle("SHOUT", shout)
	fmt.Println(r.Serve("GET", "/a", 1), r.Serve("SHOUT", "/b", 2), r.Serve("PUT", "/c", 0))
	suffix := "?"
	r.notFound = Handle(func(path string, n int) string { return "none " + path + suffix })
	fmt.Println(r.Serve("PUT", "/c", 0))

	rt := &Retry{max: 3}
	err := rt.Do(func(i int) error { return errors.New("fail") })
	fmt.Println(err)
	rt.notify = func(err error, attempt int) { fmt.Println("retry", attempt, err) }
	err = rt.Do(func(i int) error {
		if i < 3 {
			return fmt.Errorf("attempt %d", i)
		}
		return nil
	})
	fmt.Println(err)

	var o Op
	fmt.Println(o == nil)
	o = add
	fmt.Println(o != nil, apply(o, 2, 3), apply(Op(add), 4, 5))
	k := 10
	mul := Op(func(a, b int) int { return a * b * k })
	fmt.Println(apply(mul, 2, 3))
}
