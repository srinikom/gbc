package geom

import (
	"fmt"
	"sync/atomic"

	"example.com/basic/config"
)

type Point struct{ X, Y int }

func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

func (p Point) String() string { return fmt.Sprintf("(%d, %d)", p.X, p.Y) }

type Shape interface {
	Area() int
	Name() string
}

type Rect struct{ W, H int }

func (r Rect) Area() int    { return r.W * r.H }
func (r Rect) Name() string { return "rect" }

type Square struct{ S int }

func (s Square) Area() int    { return s.S * s.S }
func (s Square) Name() string { return "square" }

var Unit = Point{1, 1}

// scale depends on config.Max: package config is initialized first.
var scale = config.Max * 2

var made atomic.Int64

func NewRect(w, h int) Shape {
	made.Add(1)
	return &Rect{w * scale, h}
}

func Made() int64 { return made.Load() }

// Sum takes ownership of both shapes.
func Sum(a, b Shape) int { return a.Area() + b.Area() }

func init() { fmt.Println("init func geom", scale) }
