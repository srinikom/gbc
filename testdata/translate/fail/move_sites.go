// //gbc:move (M53 T2, P1): a marked statement moves the values it
// assigns or passes, as GBC does, where Go copies them; a later use is
// GBC's "use of moved value", not repaired with a copy. An argument
// moves when the parameter is owned (pinned here: inferred, it would be
// borrowed and nothing would move).
package main

import "fmt"

type Point struct {
	X, Y int
	Name string
}

//gbc:param s=own
func consume(s string) int { return len(s) }

//gbc:param p=own
func keep(p Point) string { return p.Name }

// a marked move out of a place GBC cannot move from is GBC's error, not
// repaired with a copy
func nameOf(p *Point) string {
	//gbc:move
	return p.Name // CANNOT "cannot move out of p.Name, which is behind a reference"
}

// a marked move of a type parameter's value: T stays any (without the
// directive the translator would constrain it copyable)
//
//gbc:param xs=own
func first[T any](xs []T) T {
	//gbc:move
	return xs[0] // CANNOT "cannot move out of element xs[_] of a slice or array (type parameter T"
}

func main() {
	s := "hello"
	//gbc:move
	t := s
	fmt.Println(t, s) // CANNOT "use of moved value: s (moved at line 40, //gbc:move)"

	p := Point{1, 2, "p"}
	//gbc:move
	q := p
	fmt.Println(q.X, p.X) // CANNOT "use of moved value: p"

	name := "arg"
	//gbc:move
	n := consume(name)
	fmt.Println(n, name) // CANNOT "use of moved value: name"

	xs := []int{1, 2}
	//gbc:move
	ys := xs
	fmt.Println(ys, xs) // CANNOT "use of moved value: xs"

	r := Point{Name: "r"}
	//gbc:move
	fmt.Println(keep(r))
	fmt.Println(r.Name) // CANNOT "use of moved value: r"
	pt := Point{Name: "pt"}
	fmt.Println(nameOf(&pt), first([]string{"e"}))

	// without the directive the translator copies (exact clones)
	u := "copied"
	v := u
	fmt.Println(u, v)

	// a marked move of a captured variable in a closure that may be
	// called again
	w := "captured"
	f := func() int {
		//gbc:move
		x := w // CANNOT "cannot move captured variable w out of a borrowing closure"
		return len(x)
	}
	fmt.Println(f(), f())
}
