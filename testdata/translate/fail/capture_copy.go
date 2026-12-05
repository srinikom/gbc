package main

// Escaping function literals (returned, stored, appended, started with
// go outside the wg.Go form) that change a
// captured Copy variable other code also uses (maintenance, 2026-12-04):
// Go shares the variable, GBC would give the owning closure its own
// copy, so the program is rejected rather than printing other values.
// Integers and bools are shared instead since M56
// (testdata/translate/shared_captures.go); other Copy types stay
// rejected without //gbc:shared.

import "fmt"

type point struct{ x, y int }

func counter() (func(), func() float64) {
	n := 0.0
	inc := func() {
		n++ // CANNOT "n is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 22)"
	}
	get := func() float64 {
		return n // CANNOT "n is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 19)"
	}
	return inc, get
}

func stored() {
	p := point{}
	fs := []func(){func() {
		p.x++ // CANNOT "p is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 33)"
	}}
	fs[0]()
	fmt.Println(p)
}

func changedLater() {
	n := int8(1)
	var fs []func() int8
	fs = append(fs, func() int8 {
		return n // CANNOT "Go shares the variable, GBC would give the literal its own copy"
	})
	n = 5
	fmt.Println(fs[0]())
}

func inLoop() {
	total := 0.0
	var fs []func()
	for i := 0; i < 3; i++ {
		fs = append(fs, func() {
			total += float64(i) // CANNOT "total is captured by a function literal created in a loop and changed in it: Go's closures share the variable, GBC would give each its own copy"
		})
	}
	for j := range fs {
		fs[j]()
	}
}

func goroutine() {
	m := [2]int{}
	done := make(chan bool)
	go func() {
		m[0] += 2 // CANNOT "m is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 67)"
		done <- true
	}()
	<-done
	fmt.Println(m)
}

func nested() func() func() float64 {
	count := float64(0)
	return func() func() float64 {
		return func() float64 {
			count++ // CANNOT "count is captured by a function literal created inside another function literal (each call creates one) and changed in it"
			return count
		}
	}
}

func main() {
	inc, get := counter()
	inc()
	fmt.Println(get())
	stored()
	changedLater()
	inLoop()
	goroutine()
	_ = nested()
}
