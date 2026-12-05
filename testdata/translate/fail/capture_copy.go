package main

// Escaping function literals (returned, stored, appended) that change a
// captured Copy variable other code also uses (maintenance, 2026-12-04):
// Go shares the variable, GBC would give the owning closure its own
// copy, so the program is rejected rather than printing other values.

import "fmt"

func counter() (func(), func() int) {
	n := 0
	inc := func() {
		n++ // CANNOT "n is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 16)"
	}
	get := func() int {
		return n // CANNOT "n is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 13)"
	}
	return inc, get
}

func stored() {
	n := 0
	fs := []func(){func() {
		n++ // CANNOT "n is captured by a function literal that outlives its statement and is changed while code outside the literal also uses it (line 27)"
	}}
	fs[0]()
	fmt.Println(n)
}

func changedLater() {
	n := 1
	var fs []func() int
	fs = append(fs, func() int {
		return n // CANNOT "Go shares the variable, GBC would give the literal its own copy"
	})
	n = 5
	fmt.Println(fs[0]())
}

func inLoop() {
	total := 0
	var fs []func()
	for i := 0; i < 3; i++ {
		fs = append(fs, func() {
			total += i // CANNOT "total is captured by a function literal created in a loop and changed in it: Go's closures share the variable, GBC would give each its own copy"
		})
	}
	for j := range fs {
		fs[j]()
	}
}

func main() {
	inc, get := counter()
	inc()
	fmt.Println(get())
	stored()
	changedLater()
	inLoop()
}
