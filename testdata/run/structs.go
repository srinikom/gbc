package main

import "fmt"

type Vec struct{ X, Y int }

func (v Vec) Add(o Vec) Vec { return Vec{v.X + o.X, v.Y + o.Y} }

func (v ref[Vec]) Len2() int { return v.X*v.X + v.Y*v.Y }

func (v mut[Vec]) Scale(k int) {
	v.X *= k
	v.Y *= k
}

type Person struct {
	Name string
	Age  int
	Tags []string
}

func (p ref[Person]) Describe() string {
	return fmt.Sprintf("%s (%d) %v", p.Name, p.Age, p.Tags)
}

func (p mut[Person]) Birthday() { p.Age++ }

func (p mut[Person]) Tag(t string) { p.Tags = append(p.Tags, t) }

type Line struct {
	From, To Vec
}

func main() {
	a := Vec{1, 2}
	b := a // Vec is Copy: a stays usable
	b.X = 10
	fmt.Println(a, b, a.Add(b), a.Len2())
	a.Scale(3)
	fmt.Println(a)
	l := Line{From: a, To: Vec{Y: 5}}
	l.To.Scale(2)
	fmt.Printf("%v %+v\n", l, l)
	p := Person{Name: "Ada", Age: 36}
	p.Birthday()
	p.Tag("math")
	p.Tag("engines")
	fmt.Println(p.Describe())
	q := p // move
	fmt.Println(q.Name, len(q.Tags))
	arr := [3]Vec{{1, 1}, {2, 2}}
	arr2 := arr
	arr2[0].X = 99
	fmt.Println(arr, arr2, len(arr))
}
