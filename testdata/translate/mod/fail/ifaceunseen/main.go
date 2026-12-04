package main

import (
	"fmt"

	"example.com/ifaceunseen/counter"
	"example.com/ifaceunseen/store"
)

func main() {
	c := &counter.Counter{}
	store.Fill(c, []string{"a", "bb"}) // CANNOT "c is used as store.Store, but (*Counter).Add takes its parameter name as ref and Store.Add (store/store.go:7) takes it as own; add //gbc:param name=own above counter.go:8"
	fmt.Println(c)
}
