// gocompat
package main

// Local type declarations (docs/design/0033-go-language-gaps.md decision
// 1): block scope, shadowing a package-level type, a local type using the
// enclosing type parameter, recursive and non-struct local types, and %T
// printing the source name.

import "fmt"

type Person struct{ id int }

func tag[T any](x T, n int) string {
	type tagged struct {
		v T
		n int
	}
	t := tagged{x, n}
	return fmt.Sprintf("%T %d:%v", t, t.n, t.v)
}

func other() string {
	type Person struct{ name string }
	p := Person{"inner"}
	return fmt.Sprintf("%T %v", p, p)
}

type shape interface{ area() int }

func main() {
	fmt.Printf("%T\n", Person{1})
	type Person struct {
		name string
		age  int
	}
	people := []Person{{"Jax", 37}, {"TJ", 25}, {"Alex", 72}}
	oldest := 0
	for i := range people {
		if people[i].age > people[oldest].age {
			oldest = i
		}
	}
	fmt.Println(people, people[oldest].name)
	fmt.Printf("%T %+v %v\n", people[0], people[0], people[1:])
	type node struct {
		v    int
		next *node
	}
	n := &node{1, &node{2, nil}}
	fmt.Println(n.v, n.next.v)
	{
		type Person int
		var q Person = 5
		fmt.Printf("%T %v\n", q, q)
	}
	fmt.Println(other(), tag("a", 1), tag(2.5, 2))
	type named map[string][]int
	m := named{"a": {1}}
	m["b"] = append(m["b"], 2)
	fmt.Println(len(m), m["b"])
}
