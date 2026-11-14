// gocompat
package main

// Multi-package program (docs/design/0013-packages.md) that is also valid
// Go: imports resolved through go.mod, exported names, cross-package
// interfaces, package-level variables, and Go's initialization order.

import (
	"fmt"

	cfg "example.com/basic/config"
	"example.com/basic/geom"
)

// a depends on b, so b is initialized first although declared later.
var a = b + 1
var b = compute()

func compute() int {
	fmt.Println("init var main.b")
	return 41
}

func init() { fmt.Println("init func main 1", a, b) }
func init() { fmt.Println("init func main 2") }

type Circle struct{ R int }

func (c Circle) Area() int    { return 3 * c.R * c.R }
func (c Circle) Name() string { return "circle" }

func describe(s geom.Shape) string {
	return fmt.Sprintf("%s:%d", s.Name(), s.Area())
}

func main() {
	fmt.Println("version", cfg.Version, cfg.Limits[1], cfg.Max)
	p := geom.Point{X: 2, Y: 3}.Add(geom.Unit)
	fmt.Println(p.String(), p.X+p.Y)
	fmt.Println(describe(geom.NewRect(1, 2)))
	fmt.Println(describe(&geom.Square{S: 3}))
	fmt.Println(describe(&Circle{R: 2}))
	fmt.Println("total", geom.Sum(geom.NewRect(1, 1), &Circle{R: 1}), "made", geom.Made())
	fmt.Println(a, b)
}
