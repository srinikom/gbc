// Locals whose address outlives the function (M37): Go moves p to the
// heap for return &p; GBC declares p as an owned box. And a local pointer
// that writes through &s borrows s mutably (sp := mut(s)).
package main

import "fmt"

type person struct {
	name string
	age  int
}

func newPerson(name string) *person {
	p := person{name: name}
	p.age = 42
	return &p
}

func older(p *person) *person {
	var q person
	q.name = p.name + " Sr."
	q.age = p.age + 30
	return &q
}

func main() {
	jon := newPerson("Jon")
	fmt.Println(jon, jon.age)
	fmt.Println(older(jon).name)
	s := person{name: "Sean", age: 50}
	sp := &s
	sp.age = 52
	fmt.Println(sp.age)
	fmt.Println(s)
}
