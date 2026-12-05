// gocompat

// Owning method values (M57, docs/design/0044-consuming-receivers.md
// decisions 4-5): a method value that outlives its statement (returned,
// stored in a field or a slice, sent) owns its receiver (&x.M in GBC);
// go v.M() of a value receiver gives the goroutine the receiver, and
// go f() of a local closure makes it owning.
package main

import "fmt"

type T struct{ xs []int }

func (t T) Len() int { return len(t.xs) }

// lenOf returns a method value owning t.
func lenOf(t T) func() int { return t.Len }

type Button struct {
	Label   string
	OnClick func() int
}

type Counter struct {
	name string
	n    int
}

func (c Counter) Report(done chan<- string) {
	done <- fmt.Sprint(c.name, "=", c.n)
}

func (c Counter) Get() int { return c.n }

type Tally struct{ n int }

func (t *Tally) Add() int {
	t.n++
	return t.n
}

// counter returns a method value owning its tally (Go shares the tally
// with nothing else).
func counter() func() int {
	t := Tally{}
	return t.Add
}

func main() {
	f := lenOf(T{xs: []int{1, 2, 3}})
	fmt.Println(f())

	c := Counter{"hits", 42}
	b := Button{Label: "+", OnClick: c.Get}
	fmt.Println(b.Label, b.OnClick())

	var getters []func() int
	for i := 0; i < 3; i++ {
		k := Counter{"k", i * 10}
		getters = append(getters, k.Get)
	}
	for i := range getters {
		fmt.Print(getters[i](), " ")
	}
	fmt.Println()

	ch := make(chan func() int, 1)
	t := T{xs: []int{4, 5}}
	ch <- t.Len
	fmt.Println((<-ch)())

	next := counter()
	next()
	next()
	fmt.Println(next())

	done := make(chan string)
	r := Counter{"runs", 7}
	go r.Report(done)
	fmt.Println(<-done)

	k := 5
	report := func(out chan<- string) { out <- fmt.Sprint("closure k=", k) }
	go report(done)
	fmt.Println(<-done)
}
