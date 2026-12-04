//go:build gbc

package lib

type Point struct {
	X, Y int
	tag  string
}

func (p ref[Point]) Tag() string  { return clone(p.tag) }
func (p ref[Point]) secret() int  { return p.X }
func helper() int                 { return 1 }

type hidden struct{ v int }

var count = 3

const limit = 10

type Shape interface{ Area() int }
