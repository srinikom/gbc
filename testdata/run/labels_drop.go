package main

import "fmt"

// Cleanup on labeled break/continue, goto and fallthrough (M16): every
// jump destroys exactly the values that go out of scope.

type T struct{ name string }

//gbc:drop
func (t *T) Drop() { fmt.Println("drop", t.name) }

func breakOuter() {
	a := T{"a"}
outer:
	for i := 0; i < 3; i++ {
		b := T{fmt.Sprint("b", i)}
		for j := 0; j < 3; j++ {
			c := T{fmt.Sprint("c", i, j)}
			if j == 1 {
				continue outer
			}
			if i == 1 {
				break outer
			}
			fmt.Println("body", c.name, b.name)
		}
	}
	fmt.Println("after", a.name)
}

func backward() {
	n := 0
top:
	x := T{fmt.Sprint("x", n)}
	{
		y := T{fmt.Sprint("y", n)}
		n++
		if n < 3 {
			goto top // destroys y then x
		}
		fmt.Println("leaving", y.name)
	}
	fmt.Println("end", x.name)
}

func forward(skip bool) {
	a := T{"fa"}
	if skip {
		b := T{"fb"}
		fmt.Println("skipping with", b.name)
		goto out // destroys b, keeps a
	}
	fmt.Println("not skipped")
out:
	fmt.Println("out", a.name)
}

func falls(k int) {
	switch k {
	case 0:
		a := T{"case0"}
		fmt.Println("in", a.name)
		fallthrough // destroys a first
	case 1:
		b := T{"case1"}
		fmt.Println("in", b.name)
	}
}

func moved() {
	var keep []T
	i := 0
again:
	t := T{fmt.Sprint("m", i)}
	if i%2 == 0 {
		keep = append(keep, t) // moved: not destroyed by the jump
	}
	i++
	if i < 4 {
		goto again
	}
	fmt.Println("kept", len(keep))
}

func panics() {
	defer func() {
		r := recover()
		fmt.Println("recovered", r)
	}()
	i := 0
loop:
	v := T{fmt.Sprint("p", i)}
	if i == 2 {
		panic("stop")
	}
	i++
	fmt.Println("iter", v.name)
	goto loop
}

func main() {
	breakOuter()
	backward()
	forward(true)
	forward(false)
	falls(0)
	falls(1)
	moved()
	panics()
}
