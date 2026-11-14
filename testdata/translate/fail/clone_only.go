package main

import "fmt"

type Team struct {
	Name    string
	Members []string
}

func main() {
	t := Team{Name: "x", Members: []string{"a"}}
	u := t
	u.Members[0] = "z"
	fmt.Println(t.Members, u.Members) // CANNOT "t is used after it was moved (at line 12)"
	q := []int{1, 2, 3}
	q2 := q[1:]
	q = append(q, 4) // CANNOT "a view or borrow of q is still used later"
	fmt.Println(q2, q)
}
